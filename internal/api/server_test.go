package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
