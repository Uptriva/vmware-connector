package output

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/uptriva/vmware-connector/internal/config"
	"github.com/uptriva/vmware-connector/internal/model"
)

type UptrivaOutput struct {
	cfg    config.UptrivaOutput
	client *http.Client
}

func NewUptrivaOutput(cfg config.UptrivaOutput) (*UptrivaOutput, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid uptriva endpoint %q", cfg.Endpoint)
	}
	if u.Scheme != "https" {
		h := u.Hostname()
		if u.Scheme != "http" || (h != "localhost" && h != "127.0.0.1" && h != "::1") {
			return nil, fmt.Errorf("uptriva endpoint must use https (got %q) — refusing to send the bearer token in plaintext", cfg.Endpoint)
		}
	}
	return &UptrivaOutput{
		cfg: cfg,
		client: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (o *UptrivaOutput) Name() string { return "uptriva" }

func (o *UptrivaOutput) post(ctx context.Context, path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := o.cfg.Endpoint + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.cfg.Token)
	res, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("uptriva ingest %s returned %d", path, res.StatusCode)
	}
	return nil
}

type ingestEvent struct {
	Ts       string `json:"ts"`
	Kind     string `json:"kind"`
	Action   string `json:"action"`
	Target   string `json:"target"`
	Detail   string `json:"detail"`
	Severity string `json:"severity"`
	Count    int32  `json:"count"`
}

func (o *UptrivaOutput) SendBatch(ctx context.Context, items []model.Item) error {
	events := []ingestEvent{}
	var inventory *model.InventoryReport
	for _, item := range items {
		switch v := item.(type) {
		case model.Event:
			events = append(events, ingestEvent{
				Ts:       v.Ts.Format(time.RFC3339Nano),
				Kind:     "vmware",
				Action:   v.Kind,
				Target:   v.Target,
				Detail:   v.Detail,
				Severity: v.Severity,
				Count:    1,
			})
		case model.InventoryReport:
			report := v
			inventory = &report
		}
	}
	if inventory != nil && len(inventory.Items) > 0 {
		payload := map[string]any{
			"inventory": map[string]any{
				"vmware": inventory.Items,
			},
		}
		if err := o.post(ctx, "/api/v1/uptime/ingest/inventory", payload); err != nil {
			return err
		}
	}
	if len(events) > 0 {
		if err := o.post(ctx, "/api/v1/uptime/ingest/events", map[string]any{"events": events}); err != nil {
			return err
		}
	}
	return nil
}
