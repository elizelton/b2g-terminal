package api

import (
	"embed"
	"net/http"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

//go:embed web/index.html
var webFS embed.FS

// Server expoe a API REST modular do Terminal B2G, camada Auth/RBAC e a UI web.
type Server struct {
	ch      *storage.ClickHouseStore
	pg      *storage.PostgresStore
	auth    *auth.Service
	mux     *http.ServeMux
	handler http.Handler
}

// Option configura opcoes adicionais do servidor HTTP.
type Option func(*Server)

// WithAuth habilita autenticacao via Cookie HttpOnly JWT e controle RBAC nas rotas /api/v1/*.
func WithAuth(svc *auth.Service) Option {
	return func(s *Server) {
		s.auth = svc
	}
}

func NewServer(ch *storage.ClickHouseStore, pg *storage.PostgresStore, opts ...Option) *Server {
	s := &Server{
		ch:  ch,
		pg:  pg,
		mux: http.NewServeMux(),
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
	s.mux.HandleFunc("GET /", s.handleIndex)

	// Autenticacao
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.Handle("GET /api/v1/auth/me", s.protect(http.HandlerFunc(s.handleMe)))

	// Administracao (somente admin)
	adminOnly := []auth.Role{auth.RoleAdmin}
	s.mux.Handle("GET /api/v1/admin/users", s.protect(http.HandlerFunc(s.handleAdminListUsers), adminOnly...))
	s.mux.Handle("POST /api/v1/admin/users", s.protect(http.HandlerFunc(s.handleAdminCreateUser), adminOnly...))
	s.mux.Handle("PATCH /api/v1/admin/users/{id}", s.protect(http.HandlerFunc(s.handleAdminUpdateUser), adminOnly...))

	// Inteligencia B2G (viewer, analyst, admin)
	allRoles := []auth.Role{auth.RoleViewer, auth.RoleAnalyst, auth.RoleAdmin}
	s.mux.Handle("GET /api/v1/region/tenders", s.protect(http.HandlerFunc(s.handleRegionalTenders), allRoles...))
	s.mux.Handle("GET /api/v1/prices/curve", s.protect(http.HandlerFunc(s.handlePriceCurve), allRoles...))
	s.mux.Handle("GET /api/v1/competitors/{cnpj}", s.protect(http.HandlerFunc(s.handleCompetitor), allRoles...))
	s.mux.Handle("GET /api/v1/organs/{codigo_ibge}/fiscal", s.protect(http.HandlerFunc(s.handleOrganFiscal), allRoles...))
	s.mux.Handle("GET /api/v1/pre-edital/expiring", s.protect(http.HandlerFunc(s.handleExpiringContracts), allRoles...))
	s.mux.Handle("GET /api/v1/saude/intelligence", s.protect(http.HandlerFunc(s.handleSaudeIntelligence), allRoles...))

	// Operacao comercial por tenant (RBAC + anti-IDOR)
	writeRoles := []auth.Role{auth.RoleAnalyst, auth.RoleAdmin}
	s.mux.Handle("POST /api/v1/tenants/{tenant_id}/catalog",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleUpsertCatalog), writeRoles...))
	s.mux.Handle("GET /api/v1/tenants/{tenant_id}/alerts",
		s.protectTenant("tenant_id", http.HandlerFunc(s.handleListAlerts), allRoles...))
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

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "ui not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
