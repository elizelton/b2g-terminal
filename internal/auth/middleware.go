package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const DefaultCookieName = "b2g_session"

type ctxKey struct{}

// Service gerencia emissao/validacao de sessoes JWT via Cookie HttpOnly e middlewares RBAC.
type Service struct {
	secret       []byte
	ttl          time.Duration
	cookieName   string
	cookieSecure bool
	nowFunc      func() time.Time
}

// Config configura o servico de autenticacao.
type Config struct {
	Secret       string
	TTL          time.Duration
	CookieName   string
	CookieSecure bool
}

func NewService(cfg Config) (*Service, error) {
	if len(cfg.Secret) < 16 {
		return nil, ErrInvalidToken
	}
	ttl := cfg.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	cookieName := strings.TrimSpace(cfg.CookieName)
	if cookieName == "" {
		cookieName = DefaultCookieName
	}
	return &Service{
		secret:       []byte(cfg.Secret),
		ttl:          ttl,
		cookieName:   cookieName,
		cookieSecure: cfg.CookieSecure,
		nowFunc:      time.Now,
	}, nil
}

func (s *Service) IssueToken(p Principal) (string, error) {
	return SignToken(s.secret, p, s.ttl, s.nowFunc())
}

func (s *Service) ParseToken(token string) (Principal, error) {
	return VerifyToken(s.secret, token, s.nowFunc())
}

func (s *Service) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.ttl.Seconds()),
	})
}

func (s *Service) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// Authenticate extrai o JWT do Cookie HttpOnly (ou fallback Authorization: Bearer) e injeta Principal no contexto.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := s.extractToken(r)
		if token == "" {
			writeAuthError(w, http.StatusUnauthorized, "autenticacao obrigatoria")
			return
		}
		p, err := s.ParseToken(token)
		if err != nil {
			writeAuthError(w, http.StatusUnauthorized, "sessao invalida ou expirada")
			return
		}
		ctx := WithPrincipal(r.Context(), p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Service) extractToken(r *http.Request) string {
	if c, err := r.Cookie(s.cookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return strings.TrimSpace(authz[7:])
	}
	return ""
}

// RequireRole restringe o acesso a uma ou mais roles RBAC.
func RequireRole(allowed ...Role) func(http.Handler) http.Handler {
	set := make(map[Role]struct{}, len(allowed))
	for _, r := range allowed {
		set[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "autenticacao obrigatoria")
				return
			}
			if _, permitted := set[p.Role]; !permitted {
				writeAuthError(w, http.StatusForbidden, "permissao insuficiente para esta operacao")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireTenantMatch impede IDOR validando que o usuario pertence ao tenant_id da rota (exceto admin).
func RequireTenantMatch(pathParam string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, "autenticacao obrigatoria")
				return
			}
			if p.Role == RoleAdmin {
				next.ServeHTTP(w, r)
				return
			}
			reqTenant := strings.TrimSpace(r.PathValue(pathParam))
			if reqTenant == "" || reqTenant != p.TenantID {
				writeAuthError(w, http.StatusForbidden, "acesso negado para este tenant")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

func writeAuthError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
