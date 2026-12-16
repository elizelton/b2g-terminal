package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/storage"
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

func TestAPI_StaticExportServing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>NEXT_ROOT</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "login"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "login", "index.html"), []byte("<html>NEXT_LOGIN</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "_next", "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_next", "static", "chunk.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(nil, nil, WithWebDistDir(dir))

	// Root
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "NEXT_ROOT") {
		t.Fatalf("esperado NEXT_ROOT em /, code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Subrota /login/
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/login/", nil))
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "NEXT_LOGIN") {
		t.Fatalf("esperado NEXT_LOGIN em /login/, code=%d", rec2.Code)
	}

	// Static asset imutavel
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/_next/static/chunk.js", nil))
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("esperado 200 immutable em /_next/static/chunk.js, code=%d cc=%s", rec3.Code, rec3.Header().Get("Cache-Control"))
	}

	// /api/* desconhecida retorna 404 JSON (nao index.html)
	rec4 := httptest.NewRecorder()
	srv.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/api/v1/nao-existe", nil))
	if rec4.Code != http.StatusNotFound || !strings.Contains(rec4.Body.String(), "endpoint nao encontrado") {
		t.Fatalf("esperado 404 JSON em /api/v1/nao-existe, code=%d body=%s", rec4.Code, rec4.Body.String())
	}
}

func TestTaxonomyAndRegionValidationUnit(t *testing.T) {
	srv := NewServer(nil, nil)

	// 1. GET /api/v1/taxonomy/niches retorna os 8 nichos B2B
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/taxonomy/niches", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 em /api/v1/taxonomy/niches, obtido=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"count":8`) || !strings.Contains(rec.Body.String(), `"obras_engenharia"`) {
		t.Fatalf("resposta inesperada de taxonomy/niches: %s", rec.Body.String())
	}

	// 2. GET /api/v1/region/tenders com nicho invalido -> 400
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/region/tenders?uf=PR&niches=invalido", nil))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("esperado 400 para nicho invalido, obtido=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// 3. GET /api/v1/tenants/demo/workspace sem Postgres retorna default inteligente
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/v1/tenants/demo/workspace", nil))
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), `"is_default":true`) {
		t.Fatalf("esperado 200 default workspace, obtido=%d body=%s", rec3.Code, rec3.Body.String())
	}
}

func TestComputeExplainableVerdict(t *testing.T) {
	tender := storage.RegionalTenderRow{
		NumeroControlePNCP: "76175884000187-1-000042/2026",
		CodigoIBGE:         "4119905",
		ValorTotalEstimado: 500000,
	}
	items := []storage.EditalItemRow{
		{ItemKey: "k1", NumeroItem: 1, CodigoCATMAT: "267203"},
	}
	fiscalBom := &storage.FiscalScoreRow{Score: 86, CAPAGNota: "A"}
	histBom := storage.OrganHistoryStats{
		AmostrasDesconto: 12,
		DescontoMedioPct: 9.5,
		TopWinners: []storage.CompetitorSummary{
			{CNPJVencedor: "11222333000181"},
			{CNPJVencedor: "33444555000103"},
		},
	}

	vGo := ComputeExplainableVerdict(tender, items, fiscalBom, histBom)
	if vGo.Verdict != "GO" || !strings.Contains(vGo.Resumo, "CAPAG A") || len(vGo.FatoresPositivos) < 3 {
		t.Fatalf("esperado veredito GO explicavel, obtido: %+v", vGo)
	}

	fiscalRuim := &storage.FiscalScoreRow{Score: 32, CAPAGNota: "D"}
	histRuim := storage.OrganHistoryStats{
		AmostrasDesconto: 15,
		DescontoMedioPct: 34.0,
	}
	vNoGo := ComputeExplainableVerdict(tender, nil, fiscalRuim, histRuim)
	if vNoGo.Verdict != "NO-GO" || len(vNoGo.Riscos) < 2 {
		t.Fatalf("esperado veredito NO-GO com riscos explicitos, obtido: %+v", vNoGo)
	}
}

func TestBuildComparisonAdherenceAndHighlights(t *testing.T) {
	ws := storage.TenantWorkspace{
		TenantID:      "t-1",
		UF:            "PR",
		IBGECodes:     []string{"4119905"},
		EnabledNiches: []string{"obras_engenharia"},
	}

	entries := []CompareInput{
		{
			Tender: storage.RegionalTenderRow{
				NumeroControlePNCP: "edital-fraco",
				UF:                 "SP",
				CodigoIBGE:         "3550308",
				Nicho:              "saude",
				ValorTotalEstimado: 900000,
			},
			FiscalScore: &storage.FiscalScoreRow{Score: 38, CAPAGNota: "D"},
			OrganHistory: storage.OrganHistoryStats{
				AmostrasDesconto: 10,
				DescontoMedioPct: 32.0,
			},
		},
		{
			Tender: storage.RegionalTenderRow{
				NumeroControlePNCP: "edital-forte",
				UF:                 "PR",
				CodigoIBGE:         "4119905",
				Nicho:              "obras_engenharia",
				ValorTotalEstimado: 650000,
			},
			Items:       []storage.EditalItemRow{{ItemKey: "k1", NumeroItem: 1, CodigoCATMAT: "123456"}},
			FiscalScore: &storage.FiscalScoreRow{Score: 88, CAPAGNota: "A"},
			OrganHistory: storage.OrganHistoryStats{
				AmostrasDesconto: 8,
				DescontoMedioPct: 8.5,
				TopWinners:       []storage.CompetitorSummary{{CNPJVencedor: "11222333000181"}},
			},
		},
	}

	res := BuildComparison(entries, ws)
	if res.Count != 2 || res.Highlights.BestOverall != "edital-forte" || res.Highlights.BestPayer != "edital-forte" {
		t.Fatalf("comparacao inesperada: %+v", res)
	}
	if res.Items[0].Tender.NumeroControlePNCP != "edital-forte" || !res.Items[0].NicheMatch || !res.Items[0].RegionMatch {
		t.Fatalf("esperado edital-forte em 1o lugar com match de nicho e regiao: %+v", res.Items[0])
	}
	if res.Items[0].AdherenceScore <= res.Items[1].AdherenceScore {
		t.Fatalf("aderencia do vencedor (%d) deveria superar o perdedor (%d)", res.Items[0].AdherenceScore, res.Items[1].AdherenceScore)
	}
}
