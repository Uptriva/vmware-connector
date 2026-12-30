package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/uptriva/vmware-connector/internal/collector"
	"github.com/uptriva/vmware-connector/internal/config"
	"github.com/uptriva/vmware-connector/internal/output"
	"github.com/uptriva/vmware-connector/internal/pipeline"
	"github.com/uptriva/vmware-connector/internal/updater"
)

var version = "dev"

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("vmware-connector %s\n", version)
		os.Exit(0)
	}

	updater.CheckPendingUpdate()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var outputs []pipeline.Output
	if cfg.Outputs.Uptriva.Enabled {
		if cfg.Outputs.Uptriva.Endpoint == "" || cfg.Outputs.Uptriva.Token == "" {
			log.Fatal("outputs.uptriva requires endpoint and token")
		}
		uptrivaOut, err := output.NewUptrivaOutput(cfg.Outputs.Uptriva)
		if err != nil {
			log.Fatalf("outputs.uptriva: %v", err)
		}
		outputs = append(outputs, uptrivaOut)
		log.Printf("output uptriva -> %s", cfg.Outputs.Uptriva.Endpoint)
	}
	if cfg.Outputs.Webhook.Enabled {
		if cfg.Outputs.Webhook.URL == "" {
			log.Fatal("outputs.webhook requires url")
		}
		outputs = append(outputs, output.NewWebhookOutput(cfg.Outputs.Webhook))
		log.Printf("output webhook -> %s", cfg.Outputs.Webhook.URL)
	}
	var promOut *output.PrometheusOutput
	if cfg.Outputs.Prometheus.Enabled {
		promOut = output.NewPrometheusOutput(cfg.Outputs.Prometheus)
		outputs = append(outputs, promOut)
		promOut.Start()
	}
	if len(outputs) == 0 {
		log.Fatal("no outputs enabled")
	}

	coll := collector.New(cfg)
	pipe := pipeline.New(2000, outputs, cfg.Batch.Size, cfg.Batch.FlushSeconds)
	go pipe.Run(ctx)

	in := pipe.In()
	if err := coll.Start(ctx, in); err != nil {
		log.Fatalf("collector: %v", err)
	}

	updater.Start(ctx, updater.Config{
		Enabled:       cfg.Update.Enabled != nil && *cfg.Update.Enabled,
		Repo:          cfg.Update.Repo,
		BinaryName:    "vmware-connector",
		IntervalHours: cfg.Update.IntervalHours,
	}, version)
	updater.ConfirmUpdate()

	log.Printf("vmware-connector %s running", version)
	<-ctx.Done()
	log.Printf("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if promOut != nil {
		promOut.Stop(shutdownCtx)
	}
}
