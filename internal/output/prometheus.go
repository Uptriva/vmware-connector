package output

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/uptriva/vmware-connector/internal/config"
	"github.com/uptriva/vmware-connector/internal/model"
)

type PrometheusOutput struct {
	listen string
	mu     sync.Mutex
	latest map[string]model.MetricSample
	server *http.Server
}

func NewPrometheusOutput(cfg config.PrometheusOutput) *PrometheusOutput {
	listen := cfg.Listen
	if listen == "" {
		listen = ":9100"
	}
	return &PrometheusOutput{
		listen: listen,
		latest: map[string]model.MetricSample{},
	}
}

func (o *PrometheusOutput) Name() string { return "prometheus" }

func seriesKey(s model.MetricSample) string {
	keys := make([]string, 0, len(s.Labels))
	for k := range s.Labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(s.Name)
	for _, k := range keys {
		b.WriteString("|")
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(s.Labels[k])
	}
	return b.String()
}

func (o *PrometheusOutput) SendBatch(ctx context.Context, items []model.Item) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, item := range items {
		if s, ok := item.(model.MetricSample); ok {
			o.latest[seriesKey(s)] = s
		}
	}
	return nil
}

func escapeLabel(v string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(v)
}

func (o *PrometheusOutput) render() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var b strings.Builder
	seen := map[string]bool{}
	keys := make([]string, 0, len(o.latest))
	for k := range o.latest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s := o.latest[k]
		if !seen[s.Name] {
			b.WriteString("# TYPE ")
			b.WriteString(s.Name)
			b.WriteString(" gauge\n")
			seen[s.Name] = true
		}
		b.WriteString(s.Name)
		if len(s.Labels) > 0 {
			labelKeys := make([]string, 0, len(s.Labels))
			for lk := range s.Labels {
				labelKeys = append(labelKeys, lk)
			}
			sort.Strings(labelKeys)
			b.WriteString("{")
			for i, lk := range labelKeys {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(lk)
				b.WriteString("=\"")
				b.WriteString(escapeLabel(s.Labels[lk]))
				b.WriteString("\"")
			}
			b.WriteString("}")
		}
		fmt.Fprintf(&b, " %g %d\n", s.Value, s.Ts.UnixMilli())
	}
	return b.String()
}

func (o *PrometheusOutput) Start() {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		fmt.Fprint(w, o.render())
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	o.server = &http.Server{Addr: o.listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := o.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("prometheus listener: %v", err)
		}
	}()
	log.Printf("prometheus metrics on %s/metrics", o.listen)
}

func (o *PrometheusOutput) Stop(ctx context.Context) {
	if o.server != nil {
		o.server.Shutdown(ctx)
	}
}
