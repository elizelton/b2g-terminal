package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	addr := envOr("API_ADDR", "127.0.0.1:8090")
	chURL := envOr("CLICKHOUSE_URL", "http://127.0.0.1:8123")
	chDB := envOr("CLICKHOUSE_DB", "b2g")
	chUser := envOr("CLICKHOUSE_USER", "b2g")
	chPass := envOr("CLICKHOUSE_PASSWORD", "b2g_dev_pass")
	pgDSN := envOr("POSTGRES_DSN", "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")

	ch := storage.NewClickHouseStore(chURL, chDB, chUser, chPass)
	pg, err := storage.NewPostgresStore(ctx, pgDSN)
	if err != nil {
		slog.Error("falha ao conectar no Postgres", "err", err)
		os.Exit(1)
	}
	defer pg.Close()

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(ch, pg),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("b2g-api iniciada", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("erro no servidor HTTP", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	slog.Info("b2g-api encerrada")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
