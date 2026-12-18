package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/enrichment"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/pncp"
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
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), `"is_default":true`) || !strings.Contains(rec3.Body.String(), `"tax_rate_pct":6`) {
		t.Fatalf("esperado 200 default workspace com tax_rate_pct=6, obtido=%d body=%s", rec3.Code, rec3.Body.String())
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
	if res.Items[0].HasMEEPPBenefit || res.Items[0].MEEPPBenefitLabel != "Ampla concorrência" {
		t.Fatalf("esperado ampla concorrencia sem beneficio ME/EPP: %+v", res.Items[0])
	}
}

func TestComputeExplainableVerdict_MEEPPAndSigiloso(t *testing.T) {
	baseTender := storage.RegionalTenderRow{
		NumeroControlePNCP: "76175884000187-1-000100/2026",
		CodigoIBGE:         "4119905",
		ValorTotalEstimado: 500000,
	}
	fiscal := &storage.FiscalScoreRow{Score: 80, CAPAGNota: "A"}
	hist := storage.OrganHistoryStats{
		AmostrasDesconto: 10,
		DescontoMedioPct: 10.0,
		TopWinners:       []storage.CompetitorSummary{{CNPJVencedor: "11222333000181"}},
	}

	// Caso 1: itens sem beneficio vs itens com exclusivo ME/EPP + sigiloso
	plainItems := []storage.EditalItemRow{
		{ItemKey: "k1", NumeroItem: 1, CodigoCATMAT: "267203"},
	}
	vPlain := ComputeExplainableVerdict(baseTender, plainItems, fiscal, hist)

	meItems := []storage.EditalItemRow{
		{ItemKey: "k1", NumeroItem: 1, CodigoCATMAT: "267203", IsMEEPPExclusivo: 1, OrcamentoSigiloso: 1},
		{ItemKey: "k2", NumeroItem: 2, CodigoCATMAT: "267204", IsCotaReservada: 1, OrcamentoSigiloso: 1},
	}
	vME := ComputeExplainableVerdict(baseTender, meItems, fiscal, hist)

	if vME.CompetitionScore != min(100, vPlain.CompetitionScore+6) {
		t.Fatalf("esperado +6 em competitionScore com ME/EPP: plain=%d me=%d", vPlain.CompetitionScore, vME.CompetitionScore)
	}
	hasLC123 := false
	for _, p := range vME.FatoresPositivos {
		if strings.Contains(p, "LC 123/2006") {
			hasLC123 = true
			break
		}
	}
	if !hasLC123 {
		t.Fatalf("esperado fator positivo LC 123/2006: %+v", vME.FatoresPositivos)
	}
	hasSigiloso := false
	for _, r := range vME.Riscos {
		if strings.Contains(r, "Orçamento sigiloso em 2 itens") {
			hasSigiloso = true
			break
		}
	}
	if !hasSigiloso {
		t.Fatalf("esperado risco de orcamento sigiloso em 2 itens: %+v", vME.Riscos)
	}

	// Caso 2: edital ate R$ 80k sem itens exclusivos explicitos -> +4 em competitionScore
	smallTender := baseTender
	smallTender.ValorTotalEstimado = 75000
	vSmall := ComputeExplainableVerdict(smallTender, plainItems, fiscal, hist)
	if vSmall.CompetitionScore != min(100, vPlain.CompetitionScore+4) {
		t.Fatalf("esperado +4 em competitionScore para faixa <= 80k: plain=%d small=%d", vPlain.CompetitionScore, vSmall.CompetitionScore)
	}
	hasFaixa := false
	for _, p := range vSmall.FatoresPositivos {
		if strings.Contains(p, "Valor estimado até R$ 80 mil") {
			hasFaixa = true
			break
		}
	}
	if !hasFaixa {
		t.Fatalf("esperado fator positivo faixa <= 80k: %+v", vSmall.FatoresPositivos)
	}
}

func TestBuildComparison_MEEPPBonusAndLabels(t *testing.T) {
	ws := storage.TenantWorkspace{
		TenantID:      "t-1",
		UF:            "PR",
		IBGECodes:     []string{"4119905"},
		EnabledNiches: []string{"saude"},
	}

	baseFiscal := &storage.FiscalScoreRow{Score: 75, CAPAGNota: "B"}
	baseHist := storage.OrganHistoryStats{AmostrasDesconto: 5, DescontoMedioPct: 10.0}

	entries := []CompareInput{
		{
			Tender: storage.RegionalTenderRow{
				NumeroControlePNCP: "edital-ampla",
				UF:                 "PR",
				CodigoIBGE:         "4119905",
				Nicho:              "saude",
				ValorTotalEstimado: 250000,
			},
			Items:        []storage.EditalItemRow{{ItemKey: "a1", NumeroItem: 1, CodigoCATMAT: "111"}},
			FiscalScore:  baseFiscal,
			OrganHistory: baseHist,
		},
		{
			Tender: storage.RegionalTenderRow{
				NumeroControlePNCP: "edital-me-epp",
				UF:                 "PR",
				CodigoIBGE:         "4119905",
				Nicho:              "saude",
				ValorTotalEstimado: 250000,
			},
			Items: []storage.EditalItemRow{
				{ItemKey: "m1", NumeroItem: 1, CodigoCATMAT: "111", IsMEEPPExclusivo: 1, OrcamentoSigiloso: 1},
			},
			FiscalScore:  baseFiscal,
			OrganHistory: baseHist,
		},
	}

	res := BuildComparison(entries, ws)
	if res.Count != 2 {
		t.Fatalf("esperado 2 itens comparados, obtido %d", res.Count)
	}
	top := res.Items[0]
	second := res.Items[1]
	if top.Tender.NumeroControlePNCP != "edital-me-epp" {
		t.Fatalf("esperado edital-me-epp em 1o lugar, obtido %s", top.Tender.NumeroControlePNCP)
	}
	if !top.HasMEEPPBenefit || top.MEEPPBenefitLabel != "Exclusivo ME/EPP" || !top.HasOrcamentoSigiloso {
		t.Fatalf("metadados ME/EPP/sigiloso incorretos no 1o item: %+v", top)
	}
	if second.HasMEEPPBenefit || second.MEEPPBenefitLabel != "Ampla concorrência" || second.HasOrcamentoSigiloso {
		t.Fatalf("esperado Ampla concorrencia no 2o item: %+v", second)
	}
	if top.AdherenceScore <= second.AdherenceScore {
		t.Fatalf("bonus ME/EPP deveria elevar adherence_score: top=%d second=%d", top.AdherenceScore, second.AdherenceScore)
	}
}

func TestAPI_TenderAudit(t *testing.T) {
	pncpStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/orgaos/76175884000187/compras/2026/42/arquivos" {
			_ = json.NewEncoder(w).Encode([]pncp.ArquivoRaw{})
			return
		}
		http.NotFound(w, r)
	}))
	defer pncpStub.Close()

	authSvc, err := auth.NewService(auth.Config{
		Secret: "unit-test-audit-secret-32-bytes!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}

	pncpClient := pncp.NewClient(pncp.WithBaseURL(pncpStub.URL), pncp.WithRateLimit(50, 50))
	srv := NewServer(nil, nil, WithAuth(authSvc), WithPNCPClient(pncpClient))

	// Sem token -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/tenders/audit?numero_controle=76175884000187-1-000042/2026", nil)
	unauthRec := httptest.NewRecorder()
	srv.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token, obtido=%d", unauthRec.Code)
	}

	viewerTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-v", TenantID: "t-1", Email: "v@b2g.io", Name: "Viewer", Role: auth.RoleViewer,
	})

	// Sem numero_controle -> 400
	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/tenders/audit", nil)
	badReq.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	badRec := httptest.NewRecorder()
	srv.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperado 400 sem numero_controle, obtido=%d", badRec.Code)
	}

	// Com numero_controle valido -> 200
	okReq := httptest.NewRequest(http.MethodGet, "/api/v1/tenders/audit?numero_controle=76175884000187-1-000042/2026", nil)
	okReq.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	okRec := httptest.NewRecorder()
	srv.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("esperado 200 em /tenders/audit, obtido=%d body=%s", okRec.Code, okRec.Body.String())
	}

	var out pncp.EditalAuditResult
	if err := json.Unmarshal(okRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.NumeroControlePNCP != "76175884000187-1-000042/2026" || out.ContainerType != "none" || len(out.Findings) != 6 {
		t.Fatalf("resposta inesperada: %+v", out)
	}
}

func TestEnrichTopWinners_AndVerdictEnrichment(t *testing.T) {
	cnpjStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cnpj/v1/11222333000181":
			_, _ = w.Write([]byte(`{
				"razao_social": "LOCAL PHARMA LTDA",
				"porte": "ME",
				"municipio": "Ponta Grossa",
				"uf": "PR",
				"capital_social": 120000,
				"data_inicio_atividade": "2019-03-01",
				"cnae_fiscal_descricao": "Comercio de medicamentos",
				"descricao_situacao_cadastral": "ATIVA",
				"qsa": [{"nome_socio": "JOAO DA SILVA"}]
			}`))
		case "/api/cnpj/v1/22333444000199":
			_, _ = w.Write([]byte(`{
				"razao_social": "PAULISTA DISTRIBUIDORA SA",
				"porte": "DEMAIS",
				"municipio": "Sao Paulo",
				"uf": "SP",
				"capital_social": 900000,
				"data_inicio_atividade": "2010-07-15",
				"cnae_fiscal_descricao": "Atacadista",
				"descricao_situacao_cadastral": "ATIVA",
				"qsa": [{"nome_socio": "JOAO DA SILVA"}]
			}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer cnpjStub.Close()

	cnpjClient := enrichment.NewCNPJClientWithBases(cnpjStub.URL, cnpjStub.URL, cnpjStub.Client())
	srv := NewServer(nil, nil, WithCNPJClient(cnpjClient))

	tender := &storage.RegionalTenderRow{
		NumeroControlePNCP: "76175884000187-1-000042/2026",
		MunicipioNome:      "Ponta Grossa",
		UF:                 "PR",
	}
	winners := []storage.CompetitorSummary{
		{CNPJVencedor: "11222333000181", RazaoSocial: "LOCAL PHARMA LTDA", ItensGanhos: 5, ValorTotal: 50000},
		{CNPJVencedor: "22333444000199", RazaoSocial: "PAULISTA DISTRIBUIDORA SA", ItensGanhos: 3, ValorTotal: 30000},
		{CNPJVencedor: "33444555000103", RazaoSocial: "OFFLINE LTDA", ItensGanhos: 1, ValorTotal: 10000},
	}

	enriched, alerts := srv.enrichTopWinners(context.Background(), tender, winners)
	if len(enriched) != 3 {
		t.Fatalf("esperado 3 vencedores, obtido %d", len(enriched))
	}
	if !enriched[0].Enriched || enriched[0].ProximityLevel != "local" || len(enriched[0].SharedPartners) != 1 {
		t.Fatalf("vencedor 0 inesperado: %+v", enriched[0])
	}
	if !enriched[1].Enriched || enriched[1].ProximityLevel != "other_state" || len(enriched[1].SharedPartners) != 1 {
		t.Fatalf("vencedor 1 inesperado: %+v", enriched[1])
	}
	if enriched[2].Enriched || enriched[2].ProximityLevel != "unknown" {
		t.Fatalf("vencedor 2 offline deveria ter fallback unknown/false: %+v", enriched[2])
	}
	if len(alerts) != 1 || alerts[0].PartnerName != "JOAO DA SILVA" {
		t.Fatalf("alertas QSA inesperados: %+v", alerts)
	}

	verdict := DecisionVerdict{}
	applyEnrichmentToVerdict(&verdict, enriched, alerts)
	if len(verdict.FatoresPositivos) != 1 || !strings.Contains(verdict.FatoresPositivos[0], "outro estado") {
		t.Fatalf("fator positivo de outro estado ausente: %+v", verdict.FatoresPositivos)
	}
	if len(verdict.Riscos) != 1 || !strings.Contains(verdict.Riscos[0], "Alerta QSA: 1 sócio(s) em comum") {
		t.Fatalf("risco QSA ausente: %+v", verdict.Riscos)
	}
}

func TestAPI_AdminCEISSyncRBAC(t *testing.T) {
	ceisStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = w.Write([]byte("CPF OU CNPJ DO SANCIONADO;TIPO DE SANÇÃO;ÓRGÃO SANCIONADOR;DATA INÍCIO SANÇÃO;DATA FINAL SANÇÃO\n11.222.333/0001-81;Impedimento;CGU;01/01/2026;31/12/2027\n"))
	}))
	defer ceisStub.Close()

	authSvc, err := auth.NewService(auth.Config{
		Secret: "unit-test-ceis-rbac-secret-32b!!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}

	ceisClient := enrichment.NewCEISClientWithBase(ceisStub.URL, ceisStub.Client())
	srv := NewServer(nil, nil, WithAuth(authSvc), WithCEISClient(ceisClient))

	// Sem autenticacao -> 401
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/ceis", nil)
	unauthRec := httptest.NewRecorder()
	srv.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token, obtido=%d", unauthRec.Code)
	}

	// Viewer -> 403
	viewerTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-v", TenantID: "t-1", Email: "v@b2g.io", Name: "Viewer", Role: auth.RoleViewer,
	})
	viewerReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/ceis", nil)
	viewerReq.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	viewerRec := httptest.NewRecorder()
	srv.ServeHTTP(viewerRec, viewerReq)
	if viewerRec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em POST /admin/sync/ceis, obtido=%d", viewerRec.Code)
	}

	// Analyst -> 403
	analystTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-a", TenantID: "t-1", Email: "a@b2g.io", Name: "Analyst", Role: auth.RoleAnalyst,
	})
	analystReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/ceis", nil)
	analystReq.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: analystTok})
	analystRec := httptest.NewRecorder()
	srv.ServeHTTP(analystRec, analystReq)
	if analystRec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 para analyst em POST /admin/sync/ceis, obtido=%d", analystRec.Code)
	}

	// Admin passa pelo RBAC (sem Postgres -> 503 postgres indisponivel)
	adminTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-adm", TenantID: "t-1", Email: "adm@b2g.io", Name: "Admin", Role: auth.RoleAdmin,
	})
	adminReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/ceis", nil)
	adminReq.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: adminTok})
	adminRec := httptest.NewRecorder()
	srv.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503 para admin sem postgres, obtido=%d body=%s", adminRec.Code, adminRec.Body.String())
	}
}

func TestApplyEnrichmentToVerdict_CEISSanction(t *testing.T) {
	end := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	summaryWithDate := formatCEISSanctionSummary(storage.CEISSanctionRecord{
		CNPJ:             "11222333000181",
		TipoSancao:       "Impedimento",
		OrgaoSancionador: "Órgão X",
		DataFim:          &end,
	})
	if summaryWithDate != "Impedimento (Órgão X) — vigência até 31/12/2027" {
		t.Fatalf("resumo CEIS inesperado: %q", summaryWithDate)
	}

	summaryNoDate := formatCEISSanctionSummary(storage.CEISSanctionRecord{
		CNPJ:             "11222333000181",
		TipoSancao:       "Impedimento",
		OrgaoSancionador: "Órgão X",
	})
	if summaryNoDate != "Impedimento (Órgão X)" {
		t.Fatalf("resumo CEIS sem data fim inesperado: %q", summaryNoDate)
	}

	verdict := DecisionVerdict{}
	winners := []EnrichedCompetitor{
		{
			CNPJ:                "11222333000181",
			RazaoSocial:         "CONCORRENTE IMPEDIDO LTDA",
			IsSanctionedCEIS:    true,
			CEISSanctionSummary: summaryWithDate,
		},
	}
	applyEnrichmentToVerdict(&verdict, winners, nil)
	if len(verdict.FatoresPositivos) != 1 {
		t.Fatalf("esperado 1 fator positivo CEIS, obtido %+v", verdict.FatoresPositivos)
	}
	want := "Espaço competitivo aberto: concorrente habitual (CONCORRENTE IMPEDIDO LTDA) consta como impedido no CEIS (CGU)"
	if verdict.FatoresPositivos[0] != want {
		t.Fatalf("fator positivo CEIS inesperado:\nobtido: %q\ndesejado: %q", verdict.FatoresPositivos[0], want)
	}
}

func TestResolvePaymentRate_BestEffortAndValidation(t *testing.T) {
	rreoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/extrato_entregas":
			_, _ = w.Write([]byte(`{"items":[{"exercicio":2026,"periodo":4,"periodicidade":"B","entregavel":"RREO"}]}`))
		case "/rreo":
			if r.URL.Query().Get("id_ente") == "3550308" {
				_, _ = w.Write([]byte(`{
					"items": [
						{"conta":"TOTAL DAS DESPESAS","coluna":"DESPESAS EMPENHADAS ATÉ O BIMESTRE","valor":1000},
						{"conta":"TOTAL DAS DESPESAS","coluna":"DESPESAS LIQUIDADAS ATÉ O BIMESTRE","valor":1000},
						{"conta":"TOTAL DAS DESPESAS","coluna":"DESPESAS PAGAS ATÉ O BIMESTRE","valor":965}
					]
				}`))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer rreoSrv.Close()

	srv := NewServer(nil, nil, WithRREOClient(fiscal.NewRREOPaymentClientWithBase(rreoSrv.URL, rreoSrv.Client())))

	if got := srv.resolvePaymentRate(context.Background(), ""); got != nil {
		t.Fatalf("esperado nil para IBGE vazio, obtido: %+v", got)
	}
	if got := srv.resolvePaymentRate(context.Background(), "0000000"); got != nil {
		t.Fatalf("esperado nil para IBGE 0000000, obtido: %+v", got)
	}
	if got := srv.resolvePaymentRate(context.Background(), "4119905"); got != nil {
		t.Fatalf("esperado nil em falha SICONFI (best-effort), obtido: %+v", got)
	}

	got := srv.resolvePaymentRate(context.Background(), "3550308")
	if got == nil {
		t.Fatal("esperado PaymentExecutionRate nao nulo para 3550308")
	}
	if got.PctPagoSobreLiquidado != 96.5 || got.StatusLabel != "Pagamento em dia" || got.Bimestre != 4 {
		t.Fatalf("resultado inesperado: %+v", got)
	}
}

func TestEnrichTopWinners_CNAERerankFiltersIncompatibleAndKeepsTop3(t *testing.T) {
	cnpjStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cnpj/v1/11111111000111":
			_, _ = w.Write([]byte(`{"razao_social":"CARROCERIAS SUL LTDA","cnae_fiscal_descricao":"Fabricação de cabines, carrocerias e reboques para caminhões","municipio":"Ponta Grossa","uf":"PR"}`))
		case "/api/cnpj/v1/22222222000122":
			_, _ = w.Write([]byte(`{"razao_social":"AUTO ATACADO LTDA","cnae_fiscal_descricao":"Comércio por atacado de automóveis, camionetas e utilitários novos e usados","municipio":"Curitiba","uf":"PR"}`))
		case "/api/cnpj/v1/33333333000133":
			_, _ = w.Write([]byte(`{"razao_social":"PECAS CENTRO LTDA","cnae_fiscal_descricao":"Comércio varejista de peças e acessórios novos para veículos automotores","municipio":"Ponta Grossa","uf":"PR"}`))
		case "/api/cnpj/v1/44444444000144":
			_, _ = w.Write([]byte(`{"razao_social":"OFICINA MECANICA SPIN LTDA","cnae_fiscal_descricao":"Manutenção e reparação mecânica de veículos automotores","municipio":"Ponta Grossa","uf":"PR"}`))
		case "/api/cnpj/v1/55555555000155":
			_, _ = w.Write([]byte(`{"razao_social":"AUTO CENTER PARANA LTDA","cnae_fiscal_descricao":"Serviços de alinhamento e balanceamento e manutenção mecânica","municipio":"Ponta Grossa","uf":"PR"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer cnpjStub.Close()

	srv := NewServer(nil, nil, WithCNPJClient(enrichment.NewCNPJClientWithBases(cnpjStub.URL, cnpjStub.URL, cnpjStub.Client())))
	tender := &storage.RegionalTenderRow{
		NumeroControlePNCP: "76175884000187-1-000042/2026",
		ObjetoCompra:       "REVISÃO 60.000 KM - MANUTENÇÃO CORRETIVA E PREVENTIVA - Veículo SPIN",
		MunicipioNome:      "Ponta Grossa",
		UF:                 "PR",
	}
	winners := []storage.CompetitorSummary{
		{CNPJVencedor: "11111111000111", RazaoSocial: "CARROCERIAS SUL LTDA", ItensGanhos: 5, ValorTotal: 365000},
		{CNPJVencedor: "22222222000122", RazaoSocial: "AUTO ATACADO LTDA", ItensGanhos: 4, ValorTotal: 205000},
		{CNPJVencedor: "33333333000133", RazaoSocial: "PECAS CENTRO LTDA", ItensGanhos: 3, ValorTotal: 15000},
		{CNPJVencedor: "44444444000144", RazaoSocial: "OFICINA MECANICA SPIN LTDA", ItensGanhos: 2, ValorTotal: 6500},
		{CNPJVencedor: "55555555000155", RazaoSocial: "AUTO CENTER PARANA LTDA", ItensGanhos: 1, ValorTotal: 7000},
	}

	enriched, _ := srv.enrichTopWinners(context.Background(), tender, winners)
	if len(enriched) != 3 {
		t.Fatalf("esperado Top 3 apos filtro e rerank, obtido %d: %+v", len(enriched), enriched)
	}
	if enriched[0].CNPJ != "44444444000144" || enriched[1].CNPJ != "55555555000155" || enriched[2].CNPJ != "33333333000133" {
		t.Fatalf("esperado oficinas em #1/#2 e pecas em #3 (carroceria e atacado excluidos), obtido: %+v", enriched)
	}

	// Todos descartados -> syncOrganHistoryWithEnriched zera TopWinners e define WinnersScope = "none"
	hist := storage.OrganHistoryStats{
		TopWinners:        winners[:2],
		WinnersScope:      "same_niche",
		WinnersScopeLabel: "Em Frota",
	}
	noneEnriched, _ := srv.enrichTopWinners(context.Background(), tender, winners[:2])
	if len(noneEnriched) != 0 {
		t.Fatalf("esperado 0 vencedores quando todos tem CNAE incompativel, obtido %+v", noneEnriched)
	}
	syncOrganHistoryWithEnriched(&hist, noneEnriched)
	if len(hist.TopWinners) != 0 || hist.WinnersScope != "none" || hist.WinnersScopeLabel != "" {
		t.Fatalf("esperado OrganHistory limpo com WinnersScope=none, obtido %+v", hist)
	}
}

func TestHandleRegionalTenders_IncludeInexigibilidadeParam(t *testing.T) {
	var capturedQueries []string
	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		if strings.Contains(q, "FROM pncp_contratacoes") {
			capturedQueries = append(capturedQueries, q)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer chSrv.Close()

	ch := storage.NewClickHouseStore(chSrv.URL, "b2g", "b2g", "pass")
	srv := NewServer(ch, nil)

	// Default (ausente) -> false (exclui inexigibilidade)
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/region/tenders?uf=PR", nil)
	rec1 := httptest.NewRecorder()
	srv.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec1.Code, rec1.Body.String())
	}
	var res1 RegionalTendersResponse
	if err := json.Unmarshal(rec1.Body.Bytes(), &res1); err != nil {
		t.Fatalf("decode res1: %v", err)
	}
	if res1.IncludeInexigibilidade {
		t.Fatalf("esperado include_inexigibilidade=false por padrao")
	}
	if !strings.Contains(rec1.Body.String(), `"include_inexigibilidade":false`) {
		t.Fatalf("esperado campo JSON include_inexigibilidade=false na resposta: %s", rec1.Body.String())
	}
	if len(capturedQueries) != 1 || !strings.Contains(capturedQueries[0], "inexigibilidade") {
		t.Fatalf("esperado filtro de inexigibilidade na query default: %+v", capturedQueries)
	}

	// ?include_inexigibilidade=true -> true (nao filtra inexigibilidade)
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/region/tenders?uf=PR&include_inexigibilidade=true", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("esperado 200 em include_inexigibilidade=true, obtido %d", rec2.Code)
	}
	var res2 RegionalTendersResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &res2); err != nil {
		t.Fatalf("decode res2: %v", err)
	}
	if !res2.IncludeInexigibilidade {
		t.Fatalf("esperado include_inexigibilidade=true")
	}
	if len(capturedQueries) != 2 || strings.Contains(capturedQueries[1], "inexigibilidade") {
		t.Fatalf("nao deveria filtrar inexigibilidade quando include_inexigibilidade=true: %s", capturedQueries[1])
	}

	// ?include_inexigibilidade=1 -> true
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/region/tenders?uf=PR&include_inexigibilidade=1", nil)
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	var res3 RegionalTendersResponse
	if err := json.Unmarshal(rec3.Body.Bytes(), &res3); err != nil {
		t.Fatalf("decode res3: %v", err)
	}
	if !res3.IncludeInexigibilidade {
		t.Fatalf("esperado include_inexigibilidade=true para =1")
	}
}

func TestHandlePriceSearchByText(t *testing.T) {
	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		if strings.Contains(q, "FROM pncp_itens_resultados FINAL") {
			if strings.Contains(q, "uf = 'SC'") {
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write([]byte(
				`{"codigo_catmat":"","descricao":"Bandeira oficial poliester dupla face","unidade_medida":"UN","valor_unitario_homologado":120.0,"uf":"PR"}` + "\n" +
					`{"codigo_catmat":"","descricao":"Bandeira oficial do municipio poliester","unidade_medida":"UN","valor_unitario_homologado":140.0,"uf":"PR"}` + "\n",
			))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer chSrv.Close()

	authSvc, err := auth.NewService(auth.Config{
		Secret: "unit-test-secret-key-at-least-32b!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	ch := storage.NewClickHouseStore(chSrv.URL, "b2g", "b2g", "pass")
	srv := NewServer(ch, nil, WithAuth(authSvc))

	// Sem token -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/prices/search?q=bandeira+poliester", nil)
	unauthRec := httptest.NewRecorder()
	srv.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token, obtido %d", unauthRec.Code)
	}

	viewerTok, _ := authSvc.IssueToken(auth.Principal{
		UserID: "u-v", TenantID: "t-1", Email: "v@b2g.io", Name: "Viewer", Role: auth.RoleViewer,
	})

	// Query curta/ausente -> 400
	for _, target := range []string{"/api/v1/prices/search", "/api/v1/prices/search?q=ab"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperado 400 para %s, obtido %d: %s", target, rec.Code, rec.Body.String())
		}
	}

	// Match encontrado -> 200 com found=true
	reqOK := httptest.NewRequest(http.MethodGet, "/api/v1/prices/search?q=Bandeira+oficial+municipal+poliester&uf=pr", nil)
	reqOK.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	recOK := httptest.NewRecorder()
	srv.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", recOK.Code, recOK.Body.String())
	}
	var outOK PriceSearchResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &outOK); err != nil {
		t.Fatalf("decode PriceSearchResponse: %v", err)
	}
	if !outOK.Found || outOK.UF != "PR" || outOK.Reference == nil {
		t.Fatalf("resposta inesperada: %+v", outOK)
	}
	if outOK.Reference.MatchSource != "text_similarity" || outOK.Reference.SampleCount != 2 || outOK.Reference.Median != 130.0 {
		t.Fatalf("referencia inesperada: %+v", outOK.Reference)
	}

	// Sem amostras -> 200 com found=false e reference=null
	reqMiss := httptest.NewRequest(http.MethodGet, "/api/v1/prices/search?q=Bandeira+oficial+poliester&uf=SC", nil)
	reqMiss.AddCookie(&http.Cookie{Name: auth.DefaultCookieName, Value: viewerTok})
	recMiss := httptest.NewRecorder()
	srv.ServeHTTP(recMiss, reqMiss)
	if recMiss.Code != http.StatusOK {
		t.Fatalf("esperado 200 sem amostras, obtido %d", recMiss.Code)
	}
	var outMiss PriceSearchResponse
	if err := json.Unmarshal(recMiss.Body.Bytes(), &outMiss); err != nil {
		t.Fatalf("decode outMiss: %v", err)
	}
	if outMiss.Found || outMiss.Reference != nil || outMiss.UF != "SC" {
		t.Fatalf("esperado found=false e reference=nil, obtido %+v", outMiss)
	}
}

func TestHandleTenderDossier_IncludesPriceReferences(t *testing.T) {
	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		switch {
		case strings.Contains(q, "FROM pncp_contratacoes FINAL") && strings.Contains(q, "numero_controle_pncp ="):
			_, _ = w.Write([]byte(`{"numero_controle_pncp":"nc-ref-1","orgao_cnpj":"12345678000190","orgao_razao_social":"Prefeitura Teste","uf":"PR","codigo_ibge":"","municipio_nome":"Curitiba","modalidade_nome":"Pregao","situacao_nome":"Divulgada","objeto_compra":"Aquisicao de bandeiras","valor_total_estimado":1500,"valor_total_homologado":0,"data_publicacao":"2026-12-10"}` + "\n"))
		case strings.Contains(q, "FROM pncp_edital_itens FINAL"):
			_, _ = w.Write([]byte(`{"item_key":"nc-ref-1#1","numero_controle_pncp":"nc-ref-1","numero_item":1,"descricao":"Bandeira oficial municipal poliester","material_ou_servico":"M","codigo_catmat":"","unidade_medida":"UN","quantidade":10,"valor_unitario_estimado":150.0,"valor_total_estimado":1500.0,"uf":"PR"}` + "\n"))
		case strings.Contains(q, "SELECT\n\t\t\tcodigo_catmat,\n\t\t\tdescricao"):
			_, _ = w.Write([]byte(`{"codigo_catmat":"","descricao":"Bandeira oficial do Estado em poliester","unidade_medida":"UN","valor_unitario_homologado":120.0,"uf":"PR"}` + "\n"))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer chSrv.Close()

	pncpStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer pncpStub.Close()

	ch := storage.NewClickHouseStore(chSrv.URL, "b2g", "b2g", "pass")
	srv := NewServer(ch, nil, WithPNCPClient(pncp.NewClient(pncp.WithBaseURL(pncpStub.URL), pncp.WithRateLimit(50, 50))))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenders/dossier?numero_controle=nc-ref-1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 em dossier, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp TenderDossierResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode dossier: %v", err)
	}
	if len(resp.PriceReferences) != 1 {
		t.Fatalf("esperado 1 price_reference no dossie, obtido %+v", resp.PriceReferences)
	}
	ref := resp.PriceReferences[0]
	if ref.NumeroItem != 1 || ref.MatchSource != "text_similarity" || ref.Median != 120.0 || ref.DeltaVsEstimatedPct != 20.0 {
		t.Fatalf("price_reference inesperado no dossie: %+v", ref)
	}
}
