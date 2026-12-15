package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
)

func TestAPI_HealthAndValidation(t *testing.T) {
	srv := NewServer(nil, nil)

	t.Run("healthz", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperado 200, obtido=%d", rec.Code)
		}
	})

	t.Run("metrics", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperado 200 em /metrics, obtido=%d", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "b2g_http_requests_total") {
			t.Fatalf("metrica b2g_http_requests_total ausente em /metrics")
		}
	})

	t.Run("ui_index", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "B2G INTELLIGENCE TERMINAL") {
			t.Fatalf("UI embutida nao retornada corretamente: code=%d", rec.Code)
		}
	})

	t.Run("bad_requests", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/prices/curve", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperado 400 sem catmat, obtido=%d", rec.Code)
		}

		req2 := httptest.NewRequest(http.MethodGet, "/api/v1/competitors/123", nil)
		rec2 := httptest.NewRecorder()
		srv.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusBadRequest {
			t.Fatalf("esperado 400 para cnpj invalido, obtido=%d", rec2.Code)
		}
	})
}

func TestAPI_WithAuthRBACRoutes(t *testing.T) {
	authSvc, err := auth.NewService(auth.Config{
		Secret: "unit-test-secret-key-at-least-32b!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	srv := NewServer(nil, nil, WithAuth(authSvc))

	// Rota protegida sem token -> 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token em /auth/me, obtido=%d", rec.Code)
	}

	// Viewer autenticado consegue /auth/me (200), mas nao consegue POST catalog (403) nem /admin/users (403)
	viewerTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-v", TenantID: "t-1", Email: "v@b2g.io", Name: "Viewer", Role: auth.RoleViewer,
	})

	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	reqMe.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	recMe := httptest.NewRecorder()
	srv.ServeHTTP(recMe, reqMe)
	if recMe.Code != http.StatusOK || !strings.Contains(recMe.Body.String(), `"role":"viewer"`) {
		t.Fatalf("esperado 200 com role viewer em /auth/me, code=%d body=%s", recMe.Code, recMe.Body.String())
	}

	reqCat := httptest.NewRequest(http.MethodPost, "/api/v1/tenants/t-1/catalog", strings.NewReader("[]"))
	reqCat.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	recCat := httptest.NewRecorder()
	srv.ServeHTTP(recCat, reqCat)
	if recCat.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em POST catalog, obtido=%d", recCat.Code)
	}

	reqAdm := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil)
	reqAdm.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	recAdm := httptest.NewRecorder()
	srv.ServeHTTP(recAdm, reqAdm)
	if recAdm.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em /admin/users, obtido=%d", recAdm.Code)
	}

	// Analyst tentando acessar outro tenant -> 403 anti-IDOR
	analystTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-a", TenantID: "tenant-a", Email: "a@b2g.io", Name: "Analyst", Role: auth.RoleAnalyst,
	})
	reqIDOR := httptest.NewRequest(http.MethodGet, "/api/v1/tenants/tenant-b/alerts", nil)
	reqIDOR.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: analystTok})
	recIDOR := httptest.NewRecorder()
	srv.ServeHTTP(recIDOR, reqIDOR)
	if recIDOR.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 anti-IDOR em alerts de outro tenant, obtido=%d", recIDOR.Code)
	}
}
