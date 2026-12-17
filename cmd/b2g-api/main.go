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

	"github.com/google/uuid"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/pncp"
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

	jwtSecret := strings.TrimSpace(os.Getenv("AUTH_JWT_SECRET"))
	if jwtSecret == "" {
		jwtSecret = "b2g-dev-insecure-jwt-secret-change-in-prod"
		slog.Warn("AUTH_JWT_SECRET nao definido; usando segredo padrao de desenvolvimento")
	}
	cookieSecure := strings.EqualFold(strings.TrimSpace(os.Getenv("AUTH_COOKIE_SECURE")), "true")

	ch := storage.NewClickHouseStore(chURL, chDB, chUser, chPass)
	pg, err := storage.NewPostgresStore(ctx, pgDSN)
	if err != nil {
		slog.Error("falha ao conectar no Postgres", "err", err)
		os.Exit(1)
	}
	defer pg.Close()

	authSvc, err := auth.NewService(auth.Config{
		Secret:       jwtSecret,
		TTL:          24 * time.Hour,
		CookieSecure: cookieSecure,
	})
	if err != nil {
		slog.Error("falha ao inicializar auth.Service", "err", err)
		os.Exit(1)
	}

	seedInitialAdmin(ctx, pg)

	webDistDir := strings.TrimSpace(os.Getenv("WEB_DIST_DIR"))
	llmCfg := pncp.LoadLLMConfigFromEnv()
	if llmCfg.Enabled() {
		slog.Info("auditoria de edital com LLM estruturado ativa", "model", llmCfg.Model, "base_url", llmCfg.BaseURL)
	} else {
		slog.Info("auditoria de edital em modo deterministico (LLM_API_KEY nao configurada)")
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(ch, pg, api.WithAuth(authSvc), api.WithWebDistDir(webDistDir), api.WithLLMConfig(llmCfg)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("b2g-api iniciada", "addr", addr, "auth_enabled", true, "web_dist_dir", webDistDir)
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

func seedInitialAdmin(ctx context.Context, pg *storage.PostgresStore) {
	adminEmail := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	adminPass := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
	if adminEmail == "" || adminPass == "" {
		return
	}
	adminTenant := envOr("ADMIN_TENANT_ID", "default")
	adminName := envOr("ADMIN_NAME", "Administrador B2G")

	if err := pg.EnsureTenant(ctx, adminTenant, "Organizacao Principal"); err != nil {
		slog.Warn("seed admin ignorado (verifique migration 004_auth_rbac.sql)", "err", err)
		return
	}
	hash, err := auth.HashPassword(adminPass)
	if err != nil {
		slog.Error("falha ao gerar hash do admin inicial", "err", err)
		return
	}
	err = pg.UpsertUserByEmail(ctx, storage.UserRecord{
		ID:           uuid.NewString(),
		TenantID:     adminTenant,
		Email:        adminEmail,
		PasswordHash: hash,
		Name:         adminName,
		Role:         string(auth.RoleAdmin),
		Active:       true,
	})
	if err != nil {
		slog.Warn("falha ao executar seed do admin inicial", "err", err)
		return
	}
	slog.Info("admin inicial garantido no Postgres", "email", adminEmail, "tenant_id", adminTenant)
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
