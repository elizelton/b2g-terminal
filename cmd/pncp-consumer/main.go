package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	brokers := strings.Split(envOr("KAFKA_BROKERS", "127.0.0.1:19092"), ",")
	group := envOr("KAFKA_GROUP", "pncp-contratacoes-consumer")
	chURL := envOr("CLICKHOUSE_URL", "http://127.0.0.1:8123")
	chDB := envOr("CLICKHOUSE_DB", "b2g")
	chUser := envOr("CLICKHOUSE_USER", "b2g")
	chPass := envOr("CLICKHOUSE_PASSWORD", "b2g_dev_pass")
	pgDSN := envOr("POSTGRES_DSN", "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")

	kclient, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(contracts.TopicRawPNCPContratacoes),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		slog.Error("falha ao conectar no Redpanda", "err", err)
		os.Exit(1)
	}
	defer kclient.Close()

	chStore := storage.NewClickHouseStore(chURL, chDB, chUser, chPass)
	pgStore, err := storage.NewPostgresStore(ctx, pgDSN)
	if err != nil {
		slog.Error("falha ao conectar no Postgres", "err", err)
		os.Exit(1)
	}
	defer pgStore.Close()

	consumer := pncp.NewConsumer(kclient, chStore, pgStore)
	slog.Info("pncp-consumer iniciado", "topic", contracts.TopicRawPNCPContratacoes, "group", group)

	for {
		select {
		case <-ctx.Done():
			slog.Info("pncp-consumer encerrado com graceful shutdown")
			return
		default:
			pollCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			stats, err := consumer.PollOnce(pollCtx, 200)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Error("erro ao processar micro-batch", "err", err)
				time.Sleep(time.Second)
				continue
			}
			if stats.Processed > 0 || stats.SentToDLQ > 0 {
				slog.Info("micro-batch persistido", "processed", stats.Processed, "dlq", stats.SentToDLQ)
			}
		}
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
