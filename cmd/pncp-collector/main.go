package main

import (
	"log/slog"
	"os"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	temporalAddr := envOr("TEMPORAL_ADDRESS", "127.0.0.1:7233")
	brokers := strings.Split(envOr("KAFKA_BROKERS", "127.0.0.1:19092"), ",")

	kclient, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		slog.Error("falha ao conectar no Redpanda", "err", err)
		os.Exit(1)
	}
	defer kclient.Close()

	tclient, err := client.Dial(client.Options{HostPort: temporalAddr})
	if err != nil {
		slog.Error("falha ao conectar no Temporal", "err", err)
		os.Exit(1)
	}
	defer tclient.Close()

	acts := &pncp.Activities{
		Client:    pncp.NewClient(),
		Publisher: pncp.NewPublisher(kclient),
	}

	w := worker.New(tclient, pncp.TemporalTaskQueue, worker.Options{})
	w.RegisterWorkflow(pncp.PNCPBackfillWorkflow)
	w.RegisterActivity(acts)

	slog.Info("pncp-collector worker iniciado", "task_queue", pncp.TemporalTaskQueue, "temporal", temporalAddr)
	if err := w.Run(worker.InterruptCh()); err != nil {
		slog.Error("worker encerrado com erro", "err", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
