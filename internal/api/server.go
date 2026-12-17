package api

import (
	"context"
	"embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/enrichment"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

//go:embed web/index.html
var webFS embed.FS

// Server expoe a API REST modular do Terminal B2G, camada Auth/RBAC e a UI web.
type Server struct {
	ch         *storage.ClickHouseStore
	pg         *storage.PostgresStore
	auth       *auth.Service
	pncpClient *pncp.Client
	llmCfg     *pncp.LLMConfig
	cnpjClient *enrichment.CNPJClient
	ceisClient *enrichment.CEISClient
	rreoClient *fiscal.RREOPaymentClient
	webDistDir string
	mux        *http.ServeMux
	handler    http.Handler
}

// Option configura opcoes adicionais do servidor HTTP.
type Option func(*Server)

// WithAuth habilita autenticacao via Cookie HttpOnly JWT e controle RBAC nas rotas /api/v1/*.
func WithAuth(svc *auth.Service) Option {
	return func(s *Server) {
		s.auth = svc
	}
}

// WithWebDistDir configura o diretorio de arquivos estaticos do Next.js (output: 'export').
func WithWebDistDir(dir string) Option {
	return func(s *Server) {
		s.webDistDir = strings.TrimSpace(dir)
	}
}

// WithPNCPClient injeta um cliente PNCP customizado (ex.: stub HTTP em testes).
func WithPNCPClient(c *pncp.Client) Option {
	return func(s *Server) {
		s.pncpClient = c
	}
}

// WithLLMConfig configura o provedor LLM estruturado para auditoria de editais.
func WithLLMConfig(cfg *pncp.LLMConfig) Option {
	return func(s *Server) {
		s.llmCfg = cfg
	}
}

// WithCNPJClient injeta um cliente de enriquecimento CNPJ customizado (ex.: stub HTTP em testes).
func WithCNPJClient(c *enrichment.CNPJClient) Option {
	return func(s *Server) {
		s.cnpjClient = c
	}
}

// WithCEISClient injeta um cliente de sincronizacao CEIS customizado (ex.: stub HTTP em testes).
func WithCEISClient(c *enrichment.CEISClient) Option {
	return func(s *Server) {
		s.ceisClient = c
	}
}

// WithRREOClient injeta um cliente SICONFI RREO customizado (ex.: stub HTTP em testes).
func WithRREOClient(c *fiscal.RREOPaymentClient) Option {
	return func(s *Server) {
		s.rreoClient = c
	}
}

func NewServer(ch *storage.ClickHouseStore, pg *storage.PostgresStore, opts ...Option) *Server {
	s := &Server{
		ch:         ch,
		pg:         pg,
		cnpjClient: enrichment.NewCNPJClient(),
		ceisClient: enrichment.NewCEISClient(),
		rreoClient: fiscal.NewRREOPaymentClient(),
		mux:        http.NewServeMux(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	s.routes()
	s.handler = withRecovery(withRequestLogging(instrumentHTTP(s.mux)))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Infra & observabilidade (publicos na rede interna)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.Handle("GET /metrics", metricsHandler())

	// Autenticacao
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.Handle("GET /api/v1/auth/me", s.protect(http.HandlerFunc(s.handleMe)))

	// Administracao (somente admin)
	adminOnly := []auth.Role{auth.RoleAdmin}
	s.mux.Handle("GET /api/v1/admin/users", s.protect(http.HandlerFunc(s.handleAdminListUsers), adminOnly...))
	s.mux.Handle("POST /api/v1/admin/users", s.protect(http.HandlerFunc(s.handleAdminCreateUser), adminOnly...))
	s.mux.Handle("PATCH /api/v1/admin/users/{id}", s.protect(http.HandlerFunc(s.handleAdminUpdateUser), adminOnly...))
	s.mux.Handle("POST /api/v1/admin/sync/deep", s.protect(http.HandlerFunc(s.handleAdminDeepSync), adminOnly...))
	s.mux.Handle("POST /api/v1/admin/sync/ceis", s.protect(http.HandlerFunc(s.handleAdminCEISSync), adminOnly...))

	// Inteligencia B2G (viewer, analyst, admin)
	allRoles := []auth.Role{auth.RoleViewer, auth.RoleAnalyst, auth.RoleAdmin}
	s.mux.Handle("GET /api/v1/taxonomy/niches", s.protect(http.HandlerFunc(s.handleListTaxonomyNiches), allRoles...))
	s.mux.Handle("GET /api/v1/region/tenders", s.protect(http.HandlerFunc(s.handleRegionalTenders), allRoles...))
	s.mux.Handle("GET /api/v1/region/intelligence/rankings", s.protect(http.HandlerFunc(s.handleRegionalRankings), allRoles...))
	s.mux.Handle("GET /api/v1/tenders/items", s.protect(http.HandlerFunc(s.handleTenderItems), allRoles...))
	s.mux.Handle("GET /api/v1/tenders/{numero_controle}/items", s.protect(http.HandlerFunc(s.handleTenderItems), allRoles...))
	s.mux.Handle("GET /api/v1/tenders/dossier", s.protect(http.HandlerFunc(s.handleTenderDossier), allRoles...))
	s.mux.Handle("GET /api/v1/tenders/{numero_controle}/dossier", s.protect(http.HandlerFunc(s.handleTenderDossier), allRoles...))
	s.mux.Handle("GET /api/v1/tenders/audit", s.protect(http.HandlerFunc(s.handleTenderAudit), allRoles...))
	s.mux.Handle("POST /api/v1/tenders/compare", s.protect(http.HandlerFunc(s.handleCompareTenders), allRoles...))
	s.mux.Handle("GET /api/v1/prices/curve", s.protect(http.HandlerFunc(s.handlePriceCurve), allRoles...))
	s.mux.Handle("GET /api/v1/prices/search", s.protect(http.HandlerFunc(s.handlePriceSearchByText), allRoles...))
	s.mux.Handle("GET /api/v1/competitors/{cnpj}", s.protect(http.HandlerFunc(s.handleCompetitor), allRoles...))
	s.mux.Handle("GET /api/v1/organs/{codigo_ibge}/fiscal", s.protect(http.HandlerFunc(s.handleOrganFiscal), allRoles...))
	s.mux.Handle("GET /api/v1/pre-edital/expiring", s.protect(http.HandlerFunc(s.handleExpiringContracts), allRoles...))
	s.mux.Handle("GET /api/v1/saude/intelligence", s.protect(http.HandlerFunc(s.handleSaudeIntelligence), allRoles...))

	// Operacao comercial por tenant (RBAC + anti-IDOR)
	writeRoles := []auth.Role{auth.RoleAnalyst, auth.RoleAdmin}
	s.mux.Handle("GET /api/v1/tenants/{tenant_id}/workspace",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleGetTenantWorkspace), allRoles...))
	s.mux.Handle("PUT /api/v1/tenants/{tenant_id}/workspace",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handlePutTenantWorkspace), writeRoles...))
	s.mux.Handle("GET /api/v1/tenants/{tenant_id}/decisions",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleListTenantDecisions), allRoles...))
	s.mux.Handle("PUT /api/v1/tenants/{tenant_id}/decisions",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handlePutTenantDecision), writeRoles...))
	s.mux.Handle("PUT /api/v1/tenants/{tenant_id}/decisions/{numero_controle}",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handlePutTenantDecision), writeRoles...))
	s.mux.Handle("POST /api/v1/tenants/{tenant_id}/catalog",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleUpsertCatalog), writeRoles...))
	s.mux.Handle("GET /api/v1/tenants/{tenant_id}/alerts",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleListAlerts), allRoles...))

	// Frontend estatico Next.js (output: 'export') com fallback para UI embutida
	s.mux.HandleFunc("GET /", s.handleWeb)
}

func (s *Server) protect(h http.Handler, roles ...auth.Role) http.Handler {
	if s.auth == nil {
		return h
	}
	if len(roles) > 0 {
		h = auth.RequireRole(roles...)(h)
	}
	return s.auth.Authenticate(h)
}

func (s *Server) protectTenant(pathParam string, h http.Handler, roles ...auth.Role) http.Handler {
	if s.auth == nil {
		return h
	}
	h = auth.RequireTenantMatch(pathParam)(h)
	if len(roles) > 0 {
		h = auth.RequireRole(roles...)(h)
	}
	return s.auth.Authenticate(h)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"auth":   s.auth != nil,
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleWeb(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "endpoint nao encontrado"})
		return
	}

	if s.webDistDir != "" {
		if info, err := os.Stat(s.webDistDir); err == nil && info.IsDir() {
			s.serveStaticExport(w, r)
			return
		}
	}

	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "ui not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) serveStaticExport(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/_next/static/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}

	clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if clean == "." || clean == "" {
		http.ServeFile(w, r, filepath.Join(s.webDistDir, "index.html"))
		return
	}

	target := filepath.Join(s.webDistDir, clean)
	if info, err := os.Stat(target); err == nil {
		if info.IsDir() {
			idx := filepath.Join(target, "index.html")
			if _, err := os.Stat(idx); err == nil {
				http.ServeFile(w, r, idx)
				return
			}
		} else {
			http.ServeFile(w, r, target)
			return
		}
	}

	// Fallback SPA para index.html do static export
	http.ServeFile(w, r, filepath.Join(s.webDistDir, "index.html"))
}

const (
	paymentRateCacheTTL = 15 * 24 * time.Hour
	paymentRateTimeout  = 3500 * time.Millisecond
)

func (s *Server) resolvePaymentRate(ctx context.Context, codigoIBGE string) *fiscal.PaymentExecutionRate {
	raw := strings.TrimSpace(codigoIBGE)
	if raw == "" || raw == "0000000" {
		return nil
	}
	ibge, err := contracts.NormalizeCodigoIBGE(raw)
	if err != nil || ibge == "0000000" {
		return nil
	}

	resolveCtx, cancel := context.WithTimeout(ctx, paymentRateTimeout)
	defer cancel()

	if s.pg != nil {
		if rec, err := s.pg.GetPaymentRate(resolveCtx, ibge); err == nil && rec != nil {
			if time.Since(rec.FetchedAt) < paymentRateCacheTTL {
				return &fiscal.PaymentExecutionRate{
					CodigoIBGE:            strings.TrimSpace(rec.CodigoIBGE),
					Ano:                   rec.Ano,
					Bimestre:              rec.Bimestre,
					DespesasEmpenhadas:    rec.DespesasEmpenhadas,
					DespesasLiquidadas:    rec.DespesasLiquidadas,
					DespesasPagas:         rec.DespesasPagas,
					PctPagoSobreLiquidado: rec.PctPagoSobreLiquidado,
					StatusLabel:           fiscal.ClassifyPaymentRate(rec.PctPagoSobreLiquidado),
				}
			}
		}
	}

	if s.rreoClient == nil {
		return nil
	}

	rate, err := s.rreoClient.FetchLatestPaymentRate(resolveCtx, ibge, time.Now())
	if err != nil {
		return nil
	}

	if s.pg != nil {
		_ = s.pg.UpsertPaymentRate(resolveCtx, storage.PaymentRateRecord{
			CodigoIBGE:            rate.CodigoIBGE,
			Ano:                   rate.Ano,
			Bimestre:              rate.Bimestre,
			DespesasEmpenhadas:    rate.DespesasEmpenhadas,
			DespesasLiquidadas:    rate.DespesasLiquidadas,
			DespesasPagas:         rate.DespesasPagas,
			PctPagoSobreLiquidado: rate.PctPagoSobreLiquidado,
			FetchedAt:             time.Now().UTC(),
		})
	}

	return &rate
}
