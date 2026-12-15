package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("s3nha-fort3-b2g")
	if err != nil {
		t.Fatalf("HashPassword erro: %v", err)
	}
	if !VerifyPassword("s3nha-fort3-b2g", hash) {
		t.Fatalf("VerifyPassword deveria aceitar a senha correta")
	}
	if VerifyPassword("senha-errada", hash) {
		t.Fatalf("VerifyPassword deveria rejeitar senha incorreta")
	}
	if VerifyPassword("s3nha-fort3-b2g", "formato-invalido") {
		t.Fatalf("VerifyPassword deveria rejeitar hash malformado")
	}
	if _, err := HashPassword("123"); err == nil {
		t.Fatalf("HashPassword deveria rejeitar senha curta")
	}
}

func TestJWTSignAndVerify(t *testing.T) {
	secret := []byte("super-secret-key-at-least-32-bytes!!")
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	want := Principal{
		UserID:   "usr-1",
		TenantID: "tenant-pg",
		Email:    "analista@empresa.com.br",
		Name:     "Ana Silva",
		Role:     RoleAnalyst,
	}

	tok, err := SignToken(secret, want, time.Hour, now)
	if err != nil {
		t.Fatalf("SignToken erro: %v", err)
	}

	got, err := VerifyToken(secret, tok, now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("VerifyToken erro: %v", err)
	}
	if got != want {
		t.Fatalf("principal divergente: got=%+v want=%+v", got, want)
	}

	// Token expirado
	if _, err := VerifyToken(secret, tok, now.Add(2*time.Hour)); err != ErrExpiredToken {
		t.Fatalf("esperado ErrExpiredToken, obtido=%v", err)
	}

	// Segredo incorreto
	if _, err := VerifyToken([]byte("another-secret-key-32-bytes-long!!"), tok, now); err != ErrInvalidToken {
		t.Fatalf("esperado ErrInvalidToken com segredo errado, obtido=%v", err)
	}
}

func TestMiddlewares_AuthRBACAndTenantIsolation(t *testing.T) {
	svc, err := NewService(Config{
		Secret: "test-secret-key-with-32-bytes-min!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("NewService erro: %v", err)
	}

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. Sem cookie -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/region/tenders", nil)
	rec := httptest.NewRecorder()
	svc.Authenticate(okHandler).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token, obtido=%d", rec.Code)
	}

	// 2. Viewer em rota que exige analyst/admin -> 403
	viewerTok, _ := svc.IssueToken(Principal{UserID: "u1", TenantID: "t-a", Role: RoleViewer})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/tenants/t-a/catalog", nil)
	req2.AddCookie(&http.Cookie{Name: DefaultCookieName, Value: viewerTok})
	rec2 := httptest.NewRecorder()
	svc.Authenticate(RequireRole(RoleAnalyst, RoleAdmin)(okHandler)).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em rota analyst/admin, obtido=%d", rec2.Code)
	}

	// 3. Anti-IDOR: analyst de t-a tentando acessar t-b -> 403
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/tenants/{tenant_id}/alerts",
		svc.Authenticate(RequireTenantMatch("tenant_id")(okHandler)))

	analystTok, _ := svc.IssueToken(Principal{UserID: "u2", TenantID: "t-a", Role: RoleAnalyst})
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/t-b/alerts", nil)
	req3.AddCookie(&http.Cookie{Name: DefaultCookieName, Value: analystTok})
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 anti-IDOR para outro tenant, obtido=%d", rec3.Code)
	}

	// 4. Mesmo analyst acessando proprio tenant t-a -> 200
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/t-a/alerts", nil)
	req4.Header.Set("Authorization", "Bearer "+analystTok)
	rec4 := httptest.NewRecorder()
	mux.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK {
		t.Fatalf("esperado 200 para proprio tenant, obtido=%d", rec4.Code)
	}

	// 5. Admin pode acessar qualquer tenant -> 200
	adminTok, _ := svc.IssueToken(Principal{UserID: "u0", TenantID: "default", Role: RoleAdmin})
	req5 := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/t-b/alerts", nil)
	req5.AddCookie(&http.Cookie{Name: DefaultCookieName, Value: adminTok})
	rec5 := httptest.NewRecorder()
	mux.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusOK {
		t.Fatalf("esperado 200 para admin em qualquer tenant, obtido=%d", rec5.Code)
	}
}
