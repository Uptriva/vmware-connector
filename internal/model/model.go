package model

import "time"

type Kind string

const (
	KindMetric    Kind = "metric"
	KindEvent     Kind = "event"
	KindInventory Kind = "inventory"
)

type Item interface {
	ItemKind() Kind
}

type MetricSample struct {
	Ts     time.Time         `json:"ts"`
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
	Value  float64           `json:"value"`
}

func (MetricSample) ItemKind() Kind { return KindMetric }

type Event struct {
	Ts       time.Time `json:"ts"`
	Kind     string    `json:"kind"`
	Severity string    `json:"severity"`
	Target   string    `json:"target"`
	Detail   string    `json:"detail"`
}

func (Event) ItemKind() Kind { return KindEvent }

type InventoryReport struct {
	Ts    time.Time        `json:"ts"`
	Items []map[string]any `json:"items"`
}

func (InventoryReport) ItemKind() Kind { return KindInventory }
