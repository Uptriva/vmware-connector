package output

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/uptriva/vmware-connector/internal/config"
	"github.com/uptriva/vmware-connector/internal/model"
)

func TestPrometheusRender(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Unix(1700000000, 0).UTC()
	err := out.SendBatch(context.Background(), []model.Item{
		model.MetricSample{Ts: ts, Name: "vmware_vm_powered_on", Labels: map[string]string{"mo_ref": "100", "host": "esxi1"}, Value: 1},
		model.MetricSample{Ts: ts, Name: "vmware_vm_powered_on", Labels: map[string]string{"mo_ref": "101", "host": "esxi1"}, Value: 0},
	})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	rendered := out.render()
	if !strings.Contains(rendered, `vmware_vm_powered_on{host="esxi1",mo_ref="100"} 1`) {
		t.Fatalf("missing first series:\n%s", rendered)
	}
	if !strings.Contains(rendered, `vmware_vm_powered_on{host="esxi1",mo_ref="101"} 0`) {
		t.Fatalf("missing second series:\n%s", rendered)
	}
	if strings.Count(rendered, "# TYPE vmware_vm_powered_on") != 1 {
		t.Fatalf("TYPE header should appear once:\n%s", rendered)
	}
}

func TestPrometheusOverwriteSameSeries(t *testing.T) {
	out := NewPrometheusOutput(config.PrometheusOutput{Listen: ":0"})
	ts := time.Now().UTC()
	sample := model.MetricSample{Ts: ts, Name: "vmware_host_connected", Labels: map[string]string{"host": "esxi1"}, Value: 10}
	out.SendBatch(context.Background(), []model.Item{sample})
	sample.Value = 42
	out.SendBatch(context.Background(), []model.Item{sample})
	rendered := out.render()
	if !strings.Contains(rendered, "} 42 ") {
		t.Fatalf("series should be overwritten with latest value:\n%s", rendered)
	}
	if strings.Contains(rendered, "} 10 ") {
		t.Fatalf("stale value should be gone:\n%s", rendered)
	}
}

func TestLabelEscaping(t *testing.T) {
	if got := escapeLabel(`a"b\c` + "\n"); got != `a\"b\\c\n` {
		t.Fatalf("escapeLabel broken: %q", got)
	}
}
