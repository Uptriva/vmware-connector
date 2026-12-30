package pipeline

import (
	"context"
	"log"
	"time"

	"github.com/uptriva/vmware-connector/internal/model"
)

type Output interface {
	Name() string
	SendBatch(ctx context.Context, items []model.Item) error
}

type Pipeline struct {
	out     chan model.Item
	outputs []Output
	size    int
	flush   time.Duration
}

func New(buffer int, outputs []Output, size, flushSeconds int) *Pipeline {
	if buffer <= 0 {
		buffer = 2000
	}
	if size <= 0 {
		size = 200
	}
	if flushSeconds <= 0 {
		flushSeconds = 10
	}
	return &Pipeline{
		out:     make(chan model.Item, buffer),
		outputs: outputs,
		size:    size,
		flush:   time.Duration(flushSeconds) * time.Second,
	}
}

func (p *Pipeline) In() chan<- model.Item { return p.out }

func (p *Pipeline) Run(ctx context.Context) {
	batch := []model.Item{}
	timer := time.NewTimer(p.flush)
	defer timer.Stop()
	flush := func() {
		if len(batch) == 0 {
			return
		}
		for _, o := range p.outputs {
			if err := o.SendBatch(ctx, batch); err != nil {
				log.Printf("output %s: %v", o.Name(), err)
			}
		}
		batch = []model.Item{}
	}
	for {
		select {
		case <-ctx.Done():
			flush()
			return
		case item := <-p.out:
			batch = append(batch, item)
			if len(batch) >= p.size {
				flush()
			}
		case <-timer.C:
			flush()
			timer.Reset(p.flush)
		}
	}
}
