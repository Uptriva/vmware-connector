package collector

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/uptriva/vmware-connector/internal/config"
	"github.com/uptriva/vmware-connector/internal/model"
	"github.com/uptriva/vmware-connector/internal/vsphere"
)

const inventoryMaxItems = 500

type Collector struct {
	cfg    *config.Config
	client *vsphere.Client

	mu       sync.Mutex
	lastSeen map[string]string
}

func New(cfg *config.Config) *Collector {
	timeout := time.Duration(cfg.VSphere.TimeoutSeconds) * time.Second
	return &Collector{
		cfg:      cfg,
		client:   vsphere.NewClient(cfg.VSphere.URL, cfg.VSphere.Username, cfg.VSphere.Password, cfg.VSphere.InsecureSkipVerify, timeout),
		lastSeen: map[string]string{},
	}
}

func (c *Collector) Start(ctx context.Context, out chan<- model.Item) error {
	if _, err := c.client.Hosts(); err != nil {
		return fmt.Errorf("initial vsphere api check failed: %w", err)
	}
	log.Printf("vsphere api reachable: %s", c.cfg.VSphere.URL)

	type loop struct {
		name    string
		section config.SectionCollect
		run     func(context.Context, chan<- model.Item)
	}
	var loops []loop
	if c.cfg.Collect.Inventory.Enabled {
		loops = append(loops, loop{"inventory", c.cfg.Collect.Inventory, c.runInventory})
	}
	if c.cfg.Collect.Metrics.Enabled {
		loops = append(loops, loop{"metrics", c.cfg.Collect.Metrics, c.runMetrics})
	}
	if c.cfg.Collect.Events.Enabled {
		loops = append(loops, loop{"events", c.cfg.Collect.Events, c.runEvents})
	}
	if len(loops) == 0 {
		return fmt.Errorf("all collectors disabled")
	}
	for _, l := range loops {
		interval := time.Duration(l.section.IntervalSeconds) * time.Second
		if interval < 10*time.Second {
			interval = 10 * time.Second
		}
		go func(name string, run func(context.Context, chan<- model.Item), iv time.Duration) {
			run(ctx, out)
			ticker := time.NewTicker(iv)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					run(ctx, out)
				}
			}
		}(l.name, l.run, interval)
		log.Printf("collector %s every %s", l.name, interval)
	}
	return nil
}

func (c *Collector) snapshot() ([]map[string]any, map[string]map[string]any, error) {
	items := []map[string]any{}
	states := map[string]map[string]any{}

	hosts, err := c.client.Hosts()
	if err != nil {
		return nil, nil, fmt.Errorf("host list: %w", err)
	}
	for _, h := range hosts {
		name := vsphere.Str(h["name"])
		if name == "" {
			name = vsphere.Str(h["host"])
		}
		if name == "" {
			continue
		}
		state := strings.ToLower(vsphere.Str(h["connection_state"]))
		if state == "" {
			state = "unknown"
		}
		item := map[string]any{
			"itype": "host",
			"name":  name,
			"state": state,
			"power": strings.ToLower(vsphere.Str(h["power_state"])),
			"host":  vsphere.Str(h["host"]),
		}
		items = append(items, item)
		states["host/"+name] = item
	}

	vms, err := c.client.VMs()
	if err != nil {
		return nil, nil, fmt.Errorf("vm list: %w", err)
	}
	for _, v := range vms {
		name := vsphere.Str(v["name"])
		if name == "" {
			continue
		}
		state := strings.ToLower(vsphere.Str(v["power_state"]))
		if state == "" {
			state = "unknown"
		}
		item := map[string]any{
			"itype": "vm",
			"name":  name,
			"state": state,
			"vm":    vsphere.Str(v["vm"]),
			"cpu":   v["cpu_count"],
			"mem":   v["memory_size_MiB"],
		}
		items = append(items, item)
		states["vm/"+vsphere.Str(v["vm"])] = item
		if len(items) >= inventoryMaxItems {
			return items, states, nil
		}
	}

	stores, err := c.client.Datastores()
	if err != nil {
		return items, states, nil
	}
	for _, ds := range stores {
		name := vsphere.Str(ds["name"])
		if name == "" {
			continue
		}
		capacity, _ := vsphere.Float(ds["capacity"])
		free, _ := vsphere.Float(ds["free_space"])
		state := "ok"
		if capacity > 0 && free/capacity < 0.1 {
			state = "low_space"
		}
		item := map[string]any{
			"itype":    "datastore",
			"name":     name,
			"state":    state,
			"type":     vsphere.Str(ds["type"]),
			"capacity": int64(capacity),
			"free":     int64(free),
		}
		items = append(items, item)
		states["datastore/"+name] = item
		if len(items) >= inventoryMaxItems {
			break
		}
	}
	return items, states, nil
}

func (c *Collector) runInventory(ctx context.Context, out chan<- model.Item) {
	items, _, err := c.snapshot()
	if err != nil {
		log.Printf("inventory: %v", err)
		return
	}
	select {
	case out <- model.InventoryReport{Ts: time.Now().UTC(), Items: items}:
	case <-ctx.Done():
	}
}

func (c *Collector) runMetrics(ctx context.Context, out chan<- model.Item) {
	_, states, err := c.snapshot()
	if err != nil {
		log.Printf("metrics: %v", err)
		return
	}
	now := time.Now().UTC()
	emit := func(name string, labels map[string]string, value float64) {
		select {
		case out <- model.MetricSample{Ts: now, Name: name, Labels: labels, Value: value}:
		case <-ctx.Done():
		}
	}
	for _, item := range states {
		switch vsphere.Str(item["itype"]) {
		case "host":
			labels := map[string]string{"host": vsphere.Str(item["name"])}
			connected := 0.0
			if vsphere.Str(item["state"]) == "connected" {
				connected = 1
			}
			emit("vmware_host_connected", labels, connected)
			powered := 0.0
			if vsphere.Str(item["power"]) == "powered_on" {
				powered = 1
			}
			emit("vmware_host_powered_on", labels, powered)
		case "vm":
			labels := map[string]string{"vm": vsphere.Str(item["name"]), "mo_ref": vsphere.Str(item["vm"])}
			powered := 0.0
			if vsphere.Str(item["state"]) == "powered_on" {
				powered = 1
			}
			emit("vmware_vm_powered_on", labels, powered)
			if cpu, ok := vsphere.Float(item["cpu"]); ok {
				emit("vmware_vm_cpu_count", labels, cpu)
			}
			if mem, ok := vsphere.Float(item["mem"]); ok {
				emit("vmware_vm_memory_bytes", labels, mem*1024*1024)
			}
		case "datastore":
			labels := map[string]string{"datastore": vsphere.Str(item["name"])}
			if v, ok := item["capacity"].(int64); ok {
				emit("vmware_datastore_capacity_bytes", labels, float64(v))
			}
			if v, ok := item["free"].(int64); ok {
				emit("vmware_datastore_free_bytes", labels, float64(v))
			}
			capV, capOk := item["capacity"].(int64)
			freeV, freeOk := item["free"].(int64)
			if capOk && freeOk && capV > 0 {
				emit("vmware_datastore_free_percent", labels, float64(freeV)/float64(capV)*100)
			}
		}
	}
}

func (c *Collector) runEvents(ctx context.Context, out chan<- model.Item) {
	_, states, err := c.snapshot()
	if err != nil {
		log.Printf("events: %v", err)
		return
	}
	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.lastSeen) == 0 {
		c.lastSeen = map[string]string{}
		for key, item := range states {
			c.lastSeen[key] = vsphere.Str(item["state"])
		}
		return
	}
	emit := func(kind, severity, target, detail string) {
		select {
		case out <- model.Event{Ts: now, Kind: kind, Severity: severity, Target: target, Detail: detail}:
		case <-ctx.Done():
		}
	}
	current := map[string]string{}
	for key, item := range states {
		state := vsphere.Str(item["state"])
		current[key] = state
		prev, seen := c.lastSeen[key]
		if seen && prev != state {
			name := vsphere.Str(item["name"])
			severity := "info"
			if state != "connected" && state != "powered_on" && state != "ok" {
				severity = "warning"
			}
			emit("state_change", severity, key, fmt.Sprintf("%s changed from %s to %s", name, prev, state))
		}
		if !seen {
			emit("discovered", "info", key, fmt.Sprintf("%s %s discovered (%s)", vsphere.Str(item["itype"]), vsphere.Str(item["name"]), state))
		}
	}
	for key, prev := range c.lastSeen {
		if _, ok := current[key]; !ok {
			severity := "info"
			if prev == "connected" || prev == "powered_on" || prev == "ok" {
				severity = "warning"
			}
			emit("vanished", severity, key, fmt.Sprintf("%s vanished from inventory (was %s)", key, prev))
		}
	}
	c.lastSeen = current
}
