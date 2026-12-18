//go:build integration

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/etl"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

func TestB2GAPIE2E_HybridClickHouseAndPostgresWithCEIS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	// 1. Prepara Postgres (migration 002) e roda ETL Receita + CEIS 2x (idempotencia)
	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	pgMig, err := os.ReadFile("../../migrations/postgres/002_fornecedores_ceis.sql")
	if err != nil {
		t.Fatalf("ler migration postgres 002: %v", err)
	}
	if err := pg.Exec(ctx, string(pgMig)); err != nil {
		t.Fatalf("aplicar migration postgres 002: %v", err)
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE fornecedores, sancoes_ceis"); err != nil {
		t.Fatalf("truncate fornecedores/ceis: %v", err)
	}

	for run := 1; run <= 2; run++ {
		forn, ceis, err := etl.LoadFiles(ctx, pg, "../../testdata/receita/fornecedores_sample.csv", "../../testdata/ceis/ceis_sample.csv")
		if err != nil {
			t.Fatalf("LoadFiles #%d erro: %v", run, err)
		}
		if forn != 3 || ceis != 1 {
			t.Fatalf("LoadFiles #%d contagens inesperadas: forn=%d ceis=%d", run, forn, ceis)
		}
	}

	// 2. Prepara ClickHouse (migration 002 + registros reais)
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	chMig, err := os.ReadFile("../../migrations/clickhouse/002_pncp_itens_resultados.sql")
	if err != nil {
		t.Fatalf("ler migration clickhouse 002: %v", err)
	}
	if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS pncp_itens_resultados"); err != nil {
		t.Fatalf("drop table clickhouse: %v", err)
	}
	if _, err := ch.Exec(ctx, string(chMig)); err != nil {
		t.Fatalf("aplicar migration clickhouse 002: %v", err)
	}

	now := storage.FormatCHTime(time.Now().UTC())
	err = ch.InsertResultadosBatch(ctx, []storage.ItemResultadoRow{
		{
			ItemKey:                 "nc-1#1#11222333000181",
			NumeroControlePNCP:      "nc-1",
			OrgaoCNPJ:               "46395000000139",
			UF:                      "SP",
			CodigoIBGE:              "3550308",
			NumeroItem:              1,
			CodigoCATMAT:            "267203",
			Descricao:               "DIPIRONA 500MG",
			UnidadeMedida:           "COMPRIMIDO",
			CNPJVencedor:            "11222333000181",
			RazaoSocialVencedor:     "DISTRIBUIDORA FARMA PAULISTA LTDA",
			PorteVencedor:           "ME",
			IsMEEPP:                 1,
			QuantidadeHomologada:    100000,
			ValorUnitarioEstimado:   0.25,
			ValorUnitarioHomologado: 0.18,
			ValorTotalHomologado:    18000,
			DataResultado:           "2026-12-11 16:00:00.000",
			IngestedAt:              now,
		},
		{
			ItemKey:                 "nc-1#3#33444555000103",
			NumeroControlePNCP:      "nc-1",
			OrgaoCNPJ:               "46395000000139",
			UF:                      "SP",
			CodigoIBGE:              "3550308",
			NumeroItem:              3,
			CodigoCATMAT:            "267203",
			Descricao:               "DIPIRONA 500MG",
			UnidadeMedida:           "COMPRIMIDO",
			CNPJVencedor:            "33444555000103",
			RazaoSocialVencedor:     "SAUDE SUL MEDICAMENTOS EPP",
			PorteVencedor:           "EPP",
			IsMEEPP:                 1,
			QuantidadeHomologada:    50000,
			ValorUnitarioEstimado:   0.26,
			ValorUnitarioHomologado: 0.22,
			ValorTotalHomologado:    11000,
			DataResultado:           "2026-12-12 10:20:00.000",
			IngestedAt:              now,
		},
	})
	if err != nil {
		t.Fatalf("inserir resultados clickhouse: %v", err)
	}

	// 3. Testa API hibrida real
	ts := httptest.NewServer(api.NewServer(ch, pg))
	defer ts.Close()

	// 3a. Curva de preco CATMAT 267203
	resp, err := http.Get(ts.URL + "/api/v1/prices/curve?catmat=267203&uf=SP")
	if err != nil {
		t.Fatalf("GET price curve: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em price curve, obtido=%d", resp.StatusCode)
	}
	var curveResp api.PriceCurveResponse
	if err := json.NewDecoder(resp.Body).Decode(&curveResp); err != nil {
		t.Fatalf("decode curveResp: %v", err)
	}
	if curveResp.Curve.Amostras != 2 || curveResp.QueryMS > 50 {
		t.Fatalf("curva inesperada ou lenta: %+v", curveResp)
	}

	// 3b. Concorrente com sancao CEIS ativa (33444555000103)
	resp2, err := http.Get(ts.URL + "/api/v1/competitors/33444555000103")
	if err != nil {
		t.Fatalf("GET competitor: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em competitor, obtido=%d", resp2.StatusCode)
	}
	var compResp api.CompetitorResponse
	if err := json.NewDecoder(resp2.Body).Decode(&compResp); err != nil {
		t.Fatalf("decode compResp: %v", err)
	}
	if !compResp.Perfil.Found || !compResp.Perfil.TemSancao || len(compResp.Perfil.Sancoes) != 1 {
		t.Fatalf("esperado perfil encontrado + 1 sancao CEIS ativa, obtido: %+v", compResp.Perfil)
	}
	if compResp.Historico.ItensGanhos != 1 || compResp.QueryMS > 50 {
		t.Fatalf("historico PNCP inesperado ou lento: %+v", compResp)
	}

	t.Logf("[OK] API Hibrida E2E validada: curve=%.2fms (p25=%.2f/p50=%.2f), competitor=%.2fms (porte=%s, ceis=%v)",
		curveResp.QueryMS, curveResp.Curve.P25, curveResp.Curve.Median, compResp.QueryMS, compResp.Perfil.Cadastro.Porte, compResp.Perfil.TemSancao)
}

func TestB2GAPI_AuthRBACAndTenantIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	for _, migPath := range []string{
		"../../migrations/postgres/003_catalog_alerts.sql",
		"../../migrations/postgres/004_auth_rbac.sql",
	} {
		sqlBytes, err := os.ReadFile(migPath)
		if err != nil {
			t.Fatalf("ler migration %s: %v", migPath, err)
		}
		if err := pg.Exec(ctx, string(sqlBytes)); err != nil {
			t.Fatalf("aplicar migration %s: %v", migPath, err)
		}
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE users, tenants CASCADE"); err != nil {
		t.Fatalf("truncate auth tables: %v", err)
	}

	// Seed admin inicial no Postgres
	if err := pg.EnsureTenant(ctx, "default", "Organizacao Principal"); err != nil {
		t.Fatalf("EnsureTenant: %v", err)
	}
	adminHash, err := auth.HashPassword("admin-secret-123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if err := pg.UpsertUserByEmail(ctx, storage.UserRecord{
		ID:           "usr-admin-1",
		TenantID:     "default",
		Email:        "admin@b2g.io",
		PasswordHash: adminHash,
		Name:         "Admin B2G",
		Role:         string(auth.RoleAdmin),
		Active:       true,
	}); err != nil {
		t.Fatalf("UpsertUserByEmail: %v", err)
	}

	authSvc, err := auth.NewService(auth.Config{
		Secret: "integration-test-jwt-secret-32-bytes!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}

	ts := httptest.NewServer(api.NewServer(nil, pg, api.WithAuth(authSvc)))
	defer ts.Close()

	// 1. Sem cookie em rota protegida -> 401
	unauthResp, err := http.Get(ts.URL + "/api/v1/auth/me")
	if err != nil {
		t.Fatalf("GET /auth/me sem cookie: %v", err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem cookie, obtido=%d", unauthResp.StatusCode)
	}

	// Helper para client com CookieJar
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}

	// 2. Login do admin seta cookie HttpOnly e /auth/me retorna 200
	adminClient := newClient()
	loginResp, err := adminClient.Post(ts.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"admin@b2g.io","password":"admin-secret-123"}`))
	if err != nil {
		t.Fatalf("login admin: %v", err)
	}
	defer loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 no login admin, obtido=%d", loginResp.StatusCode)
	}
	var gotHttpOnly bool
	for _, c := range loginResp.Cookies() {
		if c.Name == auth.DefaultCookieName && c.HttpOnly {
			gotHttpOnly = true
		}
	}
	if !gotHttpOnly {
		t.Fatalf("cookie HttpOnly %s nao retornado no login", auth.DefaultCookieName)
	}

	meResp, err := adminClient.Get(ts.URL + "/api/v1/auth/me")
	if err != nil {
		t.Fatalf("GET /auth/me admin: %v", err)
	}
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em /auth/me, obtido=%d", meResp.StatusCode)
	}

	// 3. Admin cria viewer (tenant-a) e analyst (tenant-a) via POST /api/v1/admin/users
	createUser := func(payload string) string {
		r, err := adminClient.Post(ts.URL+"/api/v1/admin/users", "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatalf("POST /admin/users: %v", err)
		}
		defer r.Body.Close()
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("esperado 201 em /admin/users, obtido=%d", r.StatusCode)
		}
		var out struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		}
		_ = json.NewDecoder(r.Body).Decode(&out)
		return out.User.ID
	}

	viewerID := createUser(`{"tenant_id":"tenant-a","tenant_name":"Empresa A","email":"viewer@a.io","password":"viewer-pass-1","name":"Viewer A","role":"viewer"}`)
	_ = createUser(`{"tenant_id":"tenant-a","tenant_name":"Empresa A","email":"analyst@a.io","password":"analyst-pass-1","name":"Analyst A","role":"analyst"}`)
	if viewerID == "" {
		t.Fatalf("id do viewer nao retornado")
	}

	// 4. Viewer tentando POST /api/v1/tenants/tenant-a/catalog -> 403
	viewerClient := newClient()
	vLogin, _ := viewerClient.Post(ts.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"viewer@a.io","password":"viewer-pass-1"}`))
	vLogin.Body.Close()
	if vLogin.StatusCode != http.StatusOK {
		t.Fatalf("login viewer falhou: %d", vLogin.StatusCode)
	}
	vCatResp, err := viewerClient.Post(ts.URL+"/api/v1/tenants/tenant-a/catalog", "application/json",
		bytes.NewBufferString(`[{"sku_code":"SKU-1","descricao":"Dipirona","custo_unitario":1.5}]`))
	if err != nil {
		t.Fatalf("viewer POST catalog: %v", err)
	}
	vCatResp.Body.Close()
	if vCatResp.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em POST catalog, obtido=%d", vCatResp.StatusCode)
	}

	// 5. Analyst do tenant-a: consegue POST no tenant-a (200), mas recebe 403 no tenant-b (anti-IDOR)
	analystClient := newClient()
	aLogin, _ := analystClient.Post(ts.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"analyst@a.io","password":"analyst-pass-1"}`))
	aLogin.Body.Close()
	if aLogin.StatusCode != http.StatusOK {
		t.Fatalf("login analyst falhou: %d", aLogin.StatusCode)
	}
	aOwnResp, err := analystClient.Post(ts.URL+"/api/v1/tenants/tenant-a/catalog", "application/json",
		bytes.NewBufferString(`[{"sku_code":"SKU-1","descricao":"Dipirona","custo_unitario":1.5}]`))
	if err != nil {
		t.Fatalf("analyst POST own catalog: %v", err)
	}
	aOwnResp.Body.Close()
	if aOwnResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 para analyst no proprio tenant, obtido=%d", aOwnResp.StatusCode)
	}
	aOtherResp, err := analystClient.Get(ts.URL + "/api/v1/tenants/tenant-b/alerts")
	if err != nil {
		t.Fatalf("analyst GET other tenant alerts: %v", err)
	}
	aOtherResp.Body.Close()
	if aOtherResp.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 anti-IDOR para analyst acessando tenant-b, obtido=%d", aOtherResp.StatusCode)
	}

	t.Logf("[OK] Auth Cookie HttpOnly + RBAC + Anti-IDOR validados E2E contra Postgres")
}

func TestTenantWorkspaceAndMultiIBGERadarIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	// 1. Prepara Postgres (004_auth_rbac + 005_tenant_workspaces)
	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	for _, migPath := range []string{
		"../../migrations/postgres/004_auth_rbac.sql",
		"../../migrations/postgres/005_tenant_workspaces.sql",
		"../../migrations/postgres/006_tender_decisions.sql",
		"../../migrations/postgres/007_edital_audits.sql",
		"../../migrations/postgres/008_supplier_profiles.sql",
		"../../migrations/postgres/009_siconfi_payment_rates.sql",
		"../../migrations/postgres/010_edital_audits_structured.sql",
		"../../migrations/postgres/011_tender_decisions_simulation_checklist.sql",
		"../../migrations/postgres/012_workspace_tax_rate.sql",
	} {
		raw, err := os.ReadFile(migPath)
		if err != nil {
			t.Fatalf("ler %s: %v", migPath, err)
		}
		if err := pg.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("aplicar %s: %v", migPath, err)
		}
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE tenant_tender_decisions, tenant_workspaces, users, tenants CASCADE"); err != nil {
		t.Fatalf("truncate auth/workspace/decisions tables: %v", err)
	}

	// 2. Prepara ClickHouse (001_pncp_contratacoes + 002_pncp_itens_resultados) com 3 municipios e 3 nichos
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	for _, spec := range []struct {
		table string
		path  string
	}{
		{"pncp_contratacoes", "../../migrations/clickhouse/001_pncp_contratacoes.sql"},
		{"pncp_itens_resultados", "../../migrations/clickhouse/002_pncp_itens_resultados.sql"},
		{"pncp_edital_itens", "../../migrations/clickhouse/005_pncp_edital_itens.sql"},
		{"", "../../migrations/clickhouse/006_edital_itens_beneficios.sql"},
	} {
		raw, err := os.ReadFile(spec.path)
		if err != nil {
			t.Fatalf("ler %s: %v", spec.path, err)
		}
		if spec.table != "" {
			if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS "+spec.table); err != nil {
				t.Fatalf("drop %s: %v", spec.table, err)
			}
		}
		for _, stmt := range strings.Split(string(raw), ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := ch.Exec(ctx, stmt); err != nil {
				t.Fatalf("aplicar %s: %v", spec.path, err)
			}
		}
	}

	now := storage.FormatCHTime(time.Now().UTC())
	err = ch.InsertContratacoesBatch(ctx, []storage.ContratacaoRow{
		{
			NumeroControlePNCP:   "pncp-pg-obras-1",
			OrgaoCNPJ:            "76175884000187",
			OrgaoRazaoSocial:     "MUNICIPIO DE PONTA GROSSA",
			UF:                   "PR",
			CodigoIBGE:           "4119905",
			MunicipioNome:        "Ponta Grossa",
			AnoCompra:            2026,
			ModalidadeID:         6,
			ModalidadeNome:       "Pregão - Eletrônico",
			SituacaoNome:         "Divulgada no PNCP",
			ObjetoCompra:         "Pavimentação asfáltica com pedra rachão e drenagem conforme tabela SINAPI",
			ValorTotalEstimado:   1500000,
			ValorTotalHomologado: 0,
			DataPublicacao:       now,
			IngestedAt:           now,
		},
		{
			NumeroControlePNCP:   "pncp-castro-saude-2",
			OrgaoCNPJ:            "77001311000108",
			OrgaoRazaoSocial:     "MUNICIPIO DE CASTRO",
			UF:                   "PR",
			CodigoIBGE:           "4104907",
			MunicipioNome:        "Castro",
			AnoCompra:            2026,
			ModalidadeID:         6,
			ModalidadeNome:       "Pregão - Eletrônico",
			SituacaoNome:         "Divulgada no PNCP",
			ObjetoCompra:         "Aquisição de OPME e medicamentos hospitalares para UBS",
			ValorTotalEstimado:   800000,
			ValorTotalHomologado: 0,
			DataPublicacao:       now,
			IngestedAt:           now,
		},
		{
			NumeroControlePNCP:   "pncp-cwb-frota-3",
			OrgaoCNPJ:            "76417005000186",
			OrgaoRazaoSocial:     "MUNICIPIO DE CURITIBA",
			UF:                   "PR",
			CodigoIBGE:           "4106902",
			MunicipioNome:        "Curitiba",
			AnoCompra:            2026,
			ModalidadeID:         6,
			ModalidadeNome:       "Pregão - Eletrônico",
			SituacaoNome:         "Divulgada no PNCP",
			ObjetoCompra:         "Locação de máquinas pesadas, retroescavadeira e fornecimento de óleo diesel",
			ValorTotalEstimado:   2200000,
			ValorTotalHomologado: 0,
			DataPublicacao:       now,
			IngestedAt:           now,
		},
	})
	if err != nil {
		t.Fatalf("inserir contratacoes clickhouse: %v", err)
	}

	// 3. Configura Auth + usuarios viewer e analyst no tenant-cg
	if err := pg.EnsureTenant(ctx, "tenant-cg", "Campos Gerais Corp"); err != nil {
		t.Fatalf("EnsureTenant: %v", err)
	}
	seedUser := func(id, email, password, name string, role auth.Role) {
		hash, err := auth.HashPassword(password)
		if err != nil {
			t.Fatalf("HashPassword %s: %v", email, err)
		}
		if err := pg.UpsertUserByEmail(ctx, storage.UserRecord{
			ID:           id,
			TenantID:     "tenant-cg",
			Email:        email,
			PasswordHash: hash,
			Name:         name,
			Role:         string(role),
			Active:       true,
		}); err != nil {
			t.Fatalf("UpsertUserByEmail %s: %v", email, err)
		}
	}
	seedUser("usr-cg-viewer", "viewer@cg.io", "viewer-pass-1", "Viewer CG", auth.RoleViewer)
	seedUser("usr-cg-analyst", "analyst@cg.io", "analyst-pass-1", "Analyst CG", auth.RoleAnalyst)

	authSvc, err := auth.NewService(auth.Config{
		Secret: "test-secret-workspace-m91-2026-32b!",
		TTL:    time.Hour,
	})
	if err != nil {
		t.Fatalf("NewService auth: %v", err)
	}

	ts := httptest.NewServer(api.NewServer(ch, pg, api.WithAuth(authSvc)))
	defer ts.Close()

	loginClient := func(email, password string) *http.Client {
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar}
		r, err := c.Post(ts.URL+"/api/v1/auth/login", "application/json",
			strings.NewReader(`{"email":"`+email+`","password":"`+password+`"}`))
		if err != nil {
			t.Fatalf("login %s: %v", email, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("login %s status=%d", email, r.StatusCode)
		}
		return c
	}

	viewerClient := loginClient("viewer@cg.io", "viewer-pass-1")
	analystClient := loginClient("analyst@cg.io", "analyst-pass-1")

	// 4. GET workspace antes de salvar -> default inteligente
	wsGet1, err := viewerClient.Get(ts.URL + "/api/v1/tenants/tenant-cg/workspace")
	if err != nil {
		t.Fatalf("GET workspace default: %v", err)
	}
	defer wsGet1.Body.Close()
	if wsGet1.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em GET workspace, obtido=%d", wsGet1.StatusCode)
	}
	var wsDef storage.TenantWorkspace
	if err := json.NewDecoder(wsGet1.Body).Decode(&wsDef); err != nil {
		t.Fatalf("decode default workspace: %v", err)
	}
	if !wsDef.IsDefault || len(wsDef.EnabledNiches) != 8 || wsDef.TaxRatePct != 6.0 {
		t.Fatalf("esperado workspace default com 8 nichos e tax_rate_pct=6.0, obtido: %+v", wsDef)
	}

	// 5. Viewer tentando PUT workspace -> 403 RBAC
	putBody := `{"region_name":"Campos Gerais Core","uf":"PR","ibge_codes":["4119905","4104907"],"enabled_niches":["obras_engenharia","saude"]}`
	reqViewerPut, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/workspace", strings.NewReader(putBody))
	reqViewerPut.Header.Set("Content-Type", "application/json")
	respViewerPut, err := viewerClient.Do(reqViewerPut)
	if err != nil {
		t.Fatalf("viewer PUT workspace: %v", err)
	}
	respViewerPut.Body.Close()
	if respViewerPut.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em PUT workspace, obtido=%d", respViewerPut.StatusCode)
	}

	// 6. Analyst tentando PUT em outro tenant -> 403 anti-IDOR
	reqOtherPut, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-outro/workspace", strings.NewReader(putBody))
	reqOtherPut.Header.Set("Content-Type", "application/json")
	respOtherPut, err := analystClient.Do(reqOtherPut)
	if err != nil {
		t.Fatalf("analyst PUT other tenant: %v", err)
	}
	respOtherPut.Body.Close()
	if respOtherPut.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 anti-IDOR para outro tenant, obtido=%d", respOtherPut.StatusCode)
	}

	// 7. Analyst salva workspace no proprio tenant -> 200 e persiste no Postgres
	reqAnalystPut, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/workspace", strings.NewReader(putBody))
	reqAnalystPut.Header.Set("Content-Type", "application/json")
	respAnalystPut, err := analystClient.Do(reqAnalystPut)
	if err != nil {
		t.Fatalf("analyst PUT own workspace: %v", err)
	}
	defer respAnalystPut.Body.Close()
	if respAnalystPut.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em PUT workspace, obtido=%d", respAnalystPut.StatusCode)
	}
	var wsSaved storage.TenantWorkspace
	if err := json.NewDecoder(respAnalystPut.Body).Decode(&wsSaved); err != nil {
		t.Fatalf("decode saved workspace: %v", err)
	}
	if wsSaved.IsDefault || wsSaved.RegionName != "Campos Gerais Core" || len(wsSaved.IBGECodes) != 2 || len(wsSaved.EnabledNiches) != 2 || wsSaved.TaxRatePct != 6.0 {
		t.Fatalf("workspace salvo inesperado: %+v", wsSaved)
	}

	// 7b. Analyst tentando tax_rate_pct fora de [0, 40] -> 400; valido (11.5) -> 200; omitido preserva 11.5
	badTaxBody := `{"region_name":"Campos Gerais Core","uf":"PR","ibge_codes":["4119905"],"enabled_niches":["saude"],"tax_rate_pct":45}`
	reqBadTax, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/workspace", strings.NewReader(badTaxBody))
	reqBadTax.Header.Set("Content-Type", "application/json")
	respBadTax, err := analystClient.Do(reqBadTax)
	if err != nil {
		t.Fatalf("analyst PUT bad tax_rate_pct: %v", err)
	}
	respBadTax.Body.Close()
	if respBadTax.StatusCode != http.StatusBadRequest {
		t.Fatalf("esperado 400 para tax_rate_pct=45, obtido=%d", respBadTax.StatusCode)
	}

	validTaxBody := `{"region_name":"Campos Gerais Core","uf":"PR","ibge_codes":["4119905","4104907"],"enabled_niches":["obras_engenharia","saude"],"tax_rate_pct":11.5}`
	reqTaxPut, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/workspace", strings.NewReader(validTaxBody))
	reqTaxPut.Header.Set("Content-Type", "application/json")
	respTaxPut, err := analystClient.Do(reqTaxPut)
	if err != nil {
		t.Fatalf("analyst PUT tax_rate_pct=11.5: %v", err)
	}
	var wsTaxSaved storage.TenantWorkspace
	if err := json.NewDecoder(respTaxPut.Body).Decode(&wsTaxSaved); err != nil {
		respTaxPut.Body.Close()
		t.Fatalf("decode wsTaxSaved: %v", err)
	}
	respTaxPut.Body.Close()
	if respTaxPut.StatusCode != http.StatusOK || wsTaxSaved.TaxRatePct != 11.5 {
		t.Fatalf("esperado 200 e tax_rate_pct=11.5, obtido=%d ws=%+v", respTaxPut.StatusCode, wsTaxSaved)
	}

	reqKeepTaxPut, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/workspace", strings.NewReader(putBody))
	reqKeepTaxPut.Header.Set("Content-Type", "application/json")
	respKeepTaxPut, err := analystClient.Do(reqKeepTaxPut)
	if err != nil {
		t.Fatalf("analyst PUT omit tax_rate_pct: %v", err)
	}
	var wsKeepTax storage.TenantWorkspace
	if err := json.NewDecoder(respKeepTaxPut.Body).Decode(&wsKeepTax); err != nil {
		respKeepTaxPut.Body.Close()
		t.Fatalf("decode wsKeepTax: %v", err)
	}
	respKeepTaxPut.Body.Close()
	if respKeepTaxPut.StatusCode != http.StatusOK || wsKeepTax.TaxRatePct != 11.5 {
		t.Fatalf("esperado preservar tax_rate_pct=11.5 quando omitido, obtido=%d ws=%+v", respKeepTaxPut.StatusCode, wsKeepTax)
	}

	// 8. Consulta Radar com multi-IBGE (Ponta Grossa + Castro) e sem filtro de nicho -> exclui Curitiba
	radResp, err := analystClient.Get(ts.URL + "/api/v1/region/tenders?uf=PR&ibges=4119905,4104907")
	if err != nil {
		t.Fatalf("GET regional multi-ibge: %v", err)
	}
	defer radResp.Body.Close()
	if radResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em regional multi-ibge, obtido=%d", radResp.StatusCode)
	}
	var rad api.RegionalTendersResponse
	if err := json.NewDecoder(radResp.Body).Decode(&rad); err != nil {
		t.Fatalf("decode regional response: %v", err)
	}
	if rad.KPIs.TotalEditais != 2 || len(rad.Tenders) != 2 || len(rad.NicheBreakdown) != 2 {
		t.Fatalf("esperado 2 editais e 2 nichos em Ponta Grossa+Castro, obtido: kpis=%+v tenders=%d breakdown=%+v",
			rad.KPIs, len(rad.Tenders), rad.NicheBreakdown)
	}
	if rad.Tenders[0].Nicho != "obras_engenharia" || rad.Tenders[1].Nicho != "saude" {
		t.Fatalf("classificacao de nicho inesperada: [0]=%s [1]=%s", rad.Tenders[0].Nicho, rad.Tenders[1].Nicho)
	}

	// 9. Consulta Radar filtrando tambem por nicho=obras_engenharia -> 1 edital, breakdown ainda mostra os 2 da regiao
	radNicheResp, err := analystClient.Get(ts.URL + "/api/v1/region/tenders?uf=PR&ibges=4119905,4104907&niches=obras_engenharia")
	if err != nil {
		t.Fatalf("GET regional multi-ibge+niche: %v", err)
	}
	defer radNicheResp.Body.Close()
	var radNiche api.RegionalTendersResponse
	if err := json.NewDecoder(radNicheResp.Body).Decode(&radNiche); err != nil {
		t.Fatalf("decode regional niche response: %v", err)
	}
	if radNiche.KPIs.TotalEditais != 1 || len(radNiche.Tenders) != 1 || radNiche.Tenders[0].Nicho != "obras_engenharia" {
		t.Fatalf("filtro de nicho inesperado: kpis=%+v tenders=%+v", radNiche.KPIs, radNiche.Tenders)
	}
	if len(radNiche.NicheBreakdown) != 2 {
		t.Fatalf("esperado niche_breakdown com os 2 nichos da macrorregiao, obtido=%+v", radNiche.NicheBreakdown)
	}

	// 10. Esteira de Decisao da Equipe (Postgres + RBAC + anti-IDOR)
	decBody := `{"numero_controle_pncp":"pncp-pg-obras-1","status":"bidding","target_bid_value":1380000,"notes":"Margem validada via SINAPI"}`
	reqViewerDec, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/decisions", strings.NewReader(decBody))
	reqViewerDec.Header.Set("Content-Type", "application/json")
	respViewerDec, _ := viewerClient.Do(reqViewerDec)
	respViewerDec.Body.Close()
	if respViewerDec.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 para viewer em PUT decisions, obtido=%d", respViewerDec.StatusCode)
	}

	reqOtherDec, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-outro/decisions", strings.NewReader(decBody))
	reqOtherDec.Header.Set("Content-Type", "application/json")
	respOtherDec, _ := analystClient.Do(reqOtherDec)
	respOtherDec.Body.Close()
	if respOtherDec.StatusCode != http.StatusForbidden {
		t.Fatalf("esperado 403 anti-IDOR em PUT decisions de outro tenant, obtido=%d", respOtherDec.StatusCode)
	}

	reqAnalystDec, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/tenants/tenant-cg/decisions", strings.NewReader(decBody))
	reqAnalystDec.Header.Set("Content-Type", "application/json")
	respAnalystDec, err := analystClient.Do(reqAnalystDec)
	if err != nil {
		t.Fatalf("analyst PUT decision: %v", err)
	}
	defer respAnalystDec.Body.Close()
	if respAnalystDec.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em PUT decision, obtido=%d", respAnalystDec.StatusCode)
	}

	listDecResp, err := viewerClient.Get(ts.URL + "/api/v1/tenants/tenant-cg/decisions?status=bidding")
	if err != nil {
		t.Fatalf("viewer GET decisions: %v", err)
	}
	defer listDecResp.Body.Close()
	var listDec api.ListDecisionsResponse
	if err := json.NewDecoder(listDecResp.Body).Decode(&listDec); err != nil {
		t.Fatalf("decode decisions: %v", err)
	}
	if listDec.Count != 1 || listDec.Decisions[0].Status != "bidding" || listDec.Decisions[0].UpdatedBy != "analyst@cg.io" {
		t.Fatalf("esteira de decisoes inesperada: %+v", listDec)
	}

	// 11. Comparacao Lado a Lado (POST /api/v1/tenders/compare) cruzando com Workspace do tenant
	cmpResp, err := analystClient.Post(
		ts.URL+"/api/v1/tenders/compare",
		"application/json",
		strings.NewReader(`{"numero_controles":["pncp-pg-obras-1","pncp-cwb-frota-3"]}`),
	)
	if err != nil {
		t.Fatalf("POST compare: %v", err)
	}
	defer cmpResp.Body.Close()
	if cmpResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em POST compare, obtido=%d", cmpResp.StatusCode)
	}
	var cmpOut api.CompareTendersResponse
	if err := json.NewDecoder(cmpResp.Body).Decode(&cmpOut); err != nil {
		t.Fatalf("decode compare: %v", err)
	}
	if cmpOut.Count != 2 || cmpOut.Highlights.BestOverall != "pncp-pg-obras-1" || !cmpOut.Items[0].NicheMatch || !cmpOut.Items[0].RegionMatch {
		t.Fatalf("resultado de comparacao inesperado: %+v", cmpOut)
	}

	t.Logf("[OK] Workspace Postgres, Esteira de Decisoes, Comparador de Aderencia e Radar Multi-IBGE validados E2E")
}

func TestDeepSyncEditalItemsAndRankingsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	// 1. Prepara Postgres (auth) e ClickHouse (001, 002, 004, 005)
	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	for _, migPath := range []string{
		"../../migrations/postgres/004_auth_rbac.sql",
		"../../migrations/postgres/008_supplier_profiles.sql",
		"../../migrations/postgres/009_siconfi_payment_rates.sql",
	} {
		raw, err := os.ReadFile(migPath)
		if err != nil {
			t.Fatalf("ler %s: %v", migPath, err)
		}
		if err := pg.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("aplicar %s: %v", migPath, err)
		}
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE users, tenants CASCADE"); err != nil {
		t.Fatalf("truncate auth: %v", err)
	}
	if err := pg.EnsureTenant(ctx, "tenant-deep", "Deep Sync Corp"); err != nil {
		t.Fatalf("EnsureTenant: %v", err)
	}
	hash, _ := auth.HashPassword("viewer-pass-1")
	if err := pg.UpsertUserByEmail(ctx, storage.UserRecord{
		ID:           "usr-deep-viewer",
		TenantID:     "tenant-deep",
		Email:        "viewer@deep.io",
		PasswordHash: hash,
		Name:         "Viewer Deep",
		Role:         string(auth.RoleViewer),
		Active:       true,
	}); err != nil {
		t.Fatalf("seed viewer: %v", err)
	}

	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	for _, spec := range []struct {
		tables []string
		path   string
	}{
		{[]string{"pncp_contratacoes"}, "../../migrations/clickhouse/001_pncp_contratacoes.sql"},
		{[]string{"pncp_itens_resultados"}, "../../migrations/clickhouse/002_pncp_itens_resultados.sql"},
		{[]string{"pncp_contratos", "pca_demandas", "cmed_precos_teto", "cnes_infraestrutura"}, "../../migrations/clickhouse/004_preedital_saude.sql"},
		{[]string{"pncp_edital_itens"}, "../../migrations/clickhouse/005_pncp_edital_itens.sql"},
		{nil, "../../migrations/clickhouse/006_edital_itens_beneficios.sql"},
	} {
		raw, err := os.ReadFile(spec.path)
		if err != nil {
			t.Fatalf("ler %s: %v", spec.path, err)
		}
		for _, tbl := range spec.tables {
			if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS "+tbl); err != nil {
				t.Fatalf("drop %s: %v", tbl, err)
			}
		}
		for _, stmt := range strings.Split(string(raw), ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := ch.Exec(ctx, stmt); err != nil {
				t.Fatalf("aplicar %s: %v", spec.path, err)
			}
		}
	}

	now := storage.FormatCHTime(time.Now().UTC())
	nc := "76175884000187-1-000042/2026"
	if err := ch.InsertContratacoesBatch(ctx, []storage.ContratacaoRow{
		{
			NumeroControlePNCP: nc,
			OrgaoCNPJ:          "76175884000187",
			OrgaoRazaoSocial:   "MUNICIPIO DE PONTA GROSSA",
			UF:                 "PR",
			CodigoIBGE:         "4119905",
			MunicipioNome:      "Ponta Grossa",
			AnoCompra:          2026,
			ModalidadeID:       6,
			ModalidadeNome:     "Pregão - Eletrônico",
			SituacaoNome:       "Divulgada no PNCP",
			ObjetoCompra:       "Aquisição de medicamentos hospitalares e OPME",
			ValorTotalEstimado: 500000,
			DataPublicacao:     now,
			IngestedAt:         now,
		},
	}); err != nil {
		t.Fatalf("inserir contratacao: %v", err)
	}
	if err := ch.InsertResultadosBatch(ctx, []storage.ItemResultadoRow{
		{
			ItemKey:                 nc + "#1#11222333000181",
			NumeroControlePNCP:      nc,
			OrgaoCNPJ:               "76175884000187",
			UF:                      "PR",
			CodigoIBGE:              "4119905",
			NumeroItem:              1,
			CodigoCATMAT:            "267203",
			Descricao:               "DIPIRONA 500MG MEDICAMENTO HOSPITALAR",
			UnidadeMedida:           "COMPRIMIDO",
			CNPJVencedor:            "11222333000181",
			RazaoSocialVencedor:     "FARMA PARANA LTDA",
			PorteVencedor:           "EPP",
			IsMEEPP:                 1,
			QuantidadeHomologada:    10000,
			ValorUnitarioEstimado:   0.30,
			ValorUnitarioHomologado: 0.21,
			ValorTotalHomologado:    2100,
			DataResultado:           now,
			IngestedAt:              now,
		},
	}); err != nil {
		t.Fatalf("inserir resultado: %v", err)
	}

	// 2. Servidor HTTP stub do PNCP para /itens e /contratos
	pncpStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/itens") {
			_, _ = w.Write([]byte(`[
				{"numeroItem":1,"descricao":"Dipirona 500mg comprimido","materialOuServico":"M","codigoCatalogo":"267203","unidadeMedida":"COMPRIMIDO","quantidade":10000,"valorUnitarioEstimado":0.30,"valorTotal":3000,"criterioJulgamentoNome":"Menor Preço"},
				{"numeroItem":2,"descricao":"Seringa descartavel 5ml","materialOuServico":"M","codigoCatalogo":"440120","unidadeMedida":"UNIDADE","quantidade":5000,"valorUnitarioEstimado":0.80,"valorTotal":4000,"criterioJulgamentoNome":"Menor Preço"}
			]`))
			return
		}
		if r.URL.Path == "/v1/contratos" {
			_, _ = w.Write([]byte(`{
				"data": [
					{
						"numeroControlePNCP": "76175884000187-2-000099/2026",
						"orgaoEntidade": {"cnpj": "76175884000187", "razaoSocial": "MUNICIPIO DE PONTA GROSSA"},
						"unidadeOrgao": {"ufSigla": "PR", "codigoIbge": "4119905"},
						"niFornecedor": "11222333000181",
						"nomeRazaoSocialFornecedor": "FARMA PARANA LTDA",
						"objetoContrato": "Fornecimento de medicamentos basicos",
						"valorGlobal": 320000,
						"dataVigenciaInicio": "2026-01-01",
						"dataVigenciaFim": "2027-01-01"
					}
				],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"numeroPagina": 1,
				"paginasRestantes": 0
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer pncpStub.Close()

	// 3. Executa SyncRegionDeepData 2x (idempotencia)
	pncpClient := pncp.NewClient(pncp.WithBaseURL(pncpStub.URL), pncp.WithRateLimit(50, 50))
	for run := 1; run <= 2; run++ {
		sum, err := pncp.SyncRegionDeepData(ctx, pncpClient, ch, pncp.DeepSyncConfig{
			UF:            "PR",
			IBGECodes:     []string{"4119905"},
			MaxTenders:    10,
			ContractDays:  90,
			ContractPages: 1,
		})
		if err != nil {
			t.Fatalf("SyncRegionDeepData run #%d erro: %v", run, err)
		}
		if sum.TendersScanned != 1 || sum.ItemsIngested != 2 || sum.ContractsIngested != 1 || sum.Errors != 0 {
			t.Fatalf("SyncRegionDeepData run #%d resumo inesperado: %+v", run, sum)
		}
	}

	// 4. Valida endpoints protegidos por Auth/RBAC e zero duplicacao
	authSvc, _ := auth.NewService(auth.Config{Secret: "test-secret-deep-m101-32-bytes!!", TTL: time.Hour})
	ts := httptest.NewServer(api.NewServer(ch, pg, api.WithAuth(authSvc)))
	defer ts.Close()

	// 4a. Sem login -> 401
	unauth, _ := http.Get(ts.URL + "/api/v1/region/intelligence/rankings?uf=PR")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem login em rankings, obtido=%d", unauth.StatusCode)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	lResp, _ := client.Post(ts.URL+"/api/v1/auth/login", "application/json",
		strings.NewReader(`{"email":"viewer@deep.io","password":"viewer-pass-1"}`))
	lResp.Body.Close()
	if lResp.StatusCode != http.StatusOK {
		t.Fatalf("login viewer falhou: %d", lResp.StatusCode)
	}

	// 4b. GET /api/v1/tenders/items?numero_controle=... -> exatamente 2 itens (zero duplicacao apos 2x sync)
	itResp, err := client.Get(ts.URL + "/api/v1/tenders/items?numero_controle=" + nc)
	if err != nil {
		t.Fatalf("GET tender items: %v", err)
	}
	defer itResp.Body.Close()
	if itResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em tender items, obtido=%d", itResp.StatusCode)
	}
	var itOut api.TenderItemsResponse
	if err := json.NewDecoder(itResp.Body).Decode(&itOut); err != nil {
		t.Fatalf("decode tender items: %v", err)
	}
	if itOut.Count != 2 || len(itOut.Items) != 2 || itOut.Items[0].CodigoCATMAT != "267203" {
		t.Fatalf("itens do edital inesperados: %+v", itOut)
	}

	// 4c. GET /api/v1/region/intelligence/rankings?uf=PR&ibges=4119905&niches=saude
	rkResp, err := client.Get(ts.URL + "/api/v1/region/intelligence/rankings?uf=PR&ibges=4119905&niches=saude")
	if err != nil {
		t.Fatalf("GET rankings: %v", err)
	}
	defer rkResp.Body.Close()
	if rkResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em rankings, obtido=%d", rkResp.StatusCode)
	}
	var rkOut api.RegionalRankingsResponse
	if err := json.NewDecoder(rkResp.Body).Decode(&rkOut); err != nil {
		t.Fatalf("decode rankings: %v", err)
	}
	if len(rkOut.TopItems) != 1 || rkOut.TopItems[0].CodigoCATMAT != "267203" || len(rkOut.TopCompetitors) != 1 {
		t.Fatalf("rankings inesperados: %+v", rkOut)
	}

	// 4d. GET /api/v1/tenders/dossier?numero_controle=... -> edital + 2 itens + historico real do orgao + veredito explicavel
	dosResp, err := client.Get(ts.URL + "/api/v1/tenders/dossier?numero_controle=" + nc)
	if err != nil {
		t.Fatalf("GET dossier: %v", err)
	}
	defer dosResp.Body.Close()
	if dosResp.StatusCode != http.StatusOK {
		t.Fatalf("esperado 200 em dossier, obtido=%d", dosResp.StatusCode)
	}
	var dosOut api.TenderDossierResponse
	if err := json.NewDecoder(dosResp.Body).Decode(&dosOut); err != nil {
		t.Fatalf("decode dossier: %v", err)
	}
	if dosOut.Tender.NumeroControlePNCP != nc || len(dosOut.Items) != 2 || dosOut.OrganHistory.TotalEditais != 1 || len(dosOut.OrganHistory.TopWinners) != 1 {
		t.Fatalf("dossie inesperado: %+v", dosOut)
	}
	if dosOut.Decision.Verdict == "" || dosOut.Decision.Resumo == "" {
		t.Fatalf("veredito explicavel vazio: %+v", dosOut.Decision)
	}

	t.Logf("[OK] DeepSync (2x idempotente), /tenders/items, /region/intelligence/rankings e /tenders/dossier validados E2E")
}
