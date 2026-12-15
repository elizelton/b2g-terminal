//go:build integration

package saude_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/etl"
	"github.com/elizelton/b2g-terminal/internal/saude"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

func TestM4PreEditalAndSaudeIntelligenceE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. Aplica migrations ClickHouse (002, 003, 004) e Postgres (002)
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	for _, tbl := range []string{"pncp_contratos", "pca_demandas", "cmed_precos_teto", "cnes_infraestrutura", "pncp_itens_resultados"} {
		_, _ = ch.Exec(ctx, "DROP TABLE IF EXISTS "+tbl)
	}
	for _, migPath := range []string{
		"../../migrations/clickhouse/002_pncp_itens_resultados.sql",
		"../../migrations/clickhouse/003_orgaos_fiscal.sql",
		"../../migrations/clickhouse/004_preedital_saude.sql",
	} {
		b, err := os.ReadFile(migPath)
		if err != nil {
			t.Fatalf("ler migration %s: %v", migPath, err)
		}
		for _, stmt := range strings.Split(string(b), ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if _, err := ch.Exec(ctx, stmt); err != nil {
				t.Fatalf("executar migration %s: %v", migPath, err)
			}
		}
	}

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
	if _, _, err := etl.LoadFiles(ctx, pg, "../../testdata/receita/fornecedores_sample.csv", "../../testdata/ceis/ceis_sample.csv"); err != nil {
		t.Fatalf("carregar receita/ceis: %v", err)
	}

	// 2. Carrega fixtures Contratos (ajustando vencimento para +75 dias), CMED e CNES e insere 2x (idempotencia)
	now := time.Now().UTC()
	contratos, err := saude.LoadContratosJSON("../../testdata/preedital/contratos_sample.json", now)
	if err != nil {
		t.Fatalf("LoadContratosJSON: %v", err)
	}
	targetExpiry := now.AddDate(0, 0, 75).Format("2006-01-02")
	for i := range contratos {
		contratos[i].DataVigenciaFim = targetExpiry
	}

	cf, _ := os.Open("../../testdata/saude/cmed_sample.csv")
	cmedRows, err := saude.ParseCMEDCSV(cf, now)
	cf.Close()
	if err != nil {
		t.Fatalf("ParseCMEDCSV: %v", err)
	}

	nf, _ := os.Open("../../testdata/saude/cnes_sample.csv")
	cnesRows, err := saude.ParseCNESCSV(nf, now)
	nf.Close()
	if err != nil {
		t.Fatalf("ParseCNESCSV: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := ch.InsertContratosBatch(ctx, contratos); err != nil {
			t.Fatalf("InsertContratosBatch #%d: %v", run, err)
		}
		if err := ch.InsertCMEDBatch(ctx, cmedRows); err != nil {
			t.Fatalf("InsertCMEDBatch #%d: %v", run, err)
		}
		if err := ch.InsertCNESBatch(ctx, cnesRows); err != nil {
			t.Fatalf("InsertCNESBatch #%d: %v", run, err)
		}
	}

	// Insere 1 resultado homologado em SP para cruzar com o teto CMED
	if err := ch.InsertResultadosBatch(ctx, []storage.ItemResultadoRow{{
		ItemKey:                 "nc-m4#1#11222333000181",
		NumeroControlePNCP:      "nc-m4",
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
		ValorUnitarioHomologado: 0.19,
		ValorTotalHomologado:    19000,
		DataResultado:           storage.FormatCHTime(now),
		IngestedAt:              storage.FormatCHTime(now),
	}}); err != nil {
		t.Fatalf("InsertResultadosBatch: %v", err)
	}

	cntContratos, err := ch.Exec(ctx, "SELECT count() FROM pncp_contratos FINAL")
	if err != nil || cntContratos != "2" {
		t.Fatalf("esperado 2 contratos unicos no ClickHouse, obtido=%q err=%v", cntContratos, err)
	}

	// 3. Testa os 2 endpoints M4 via API real
	ts := httptest.NewServer(api.NewServer(ch, pg))
	defer ts.Close()

	// 3a. Radar Pre-Edital: contrato SP vencendo em 75d cujo fornecedor caiu no CEIS -> Contrato Orfao!
	resp, err := http.Get(ts.URL + "/api/v1/pre-edital/expiring?uf=SP&days=120")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET pre-edital falhou: err=%v resp=%v", err, resp)
	}
	defer resp.Body.Close()

	var expResp api.ExpiringContractsResponse
	if err := json.NewDecoder(resp.Body).Decode(&expResp); err != nil {
		t.Fatalf("decode ExpiringContractsResponse: %v", err)
	}
	if expResp.Count != 1 || !expResp.Contracts[0].ContratoOrfaoCEIS || expResp.QueryMS > 50 {
		t.Fatalf("esperado 1 contrato orfao CEIS em SP em <50ms, obtido: %+v", expResp)
	}

	// 3b. Vertical Saude: CATMAT 267203 + SP (3550308) -> PMVG 0.28, folga ~32%, 16420 leitos SUS
	resp2, err := http.Get(ts.URL + "/api/v1/saude/intelligence?catmat=267203&codigo_ibge=3550308")
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET saude intelligence falhou: err=%v resp=%v", err, resp2)
	}
	defer resp2.Body.Close()

	var saudeResp api.SaudeIntelligenceResponse
	if err := json.NewDecoder(resp2.Body).Decode(&saudeResp); err != nil {
		t.Fatalf("decode SaudeIntelligenceResponse: %v", err)
	}
	if saudeResp.CMED == nil || saudeResp.CNES == nil || saudeResp.DentroDoTeto == nil || !*saudeResp.DentroDoTeto || saudeResp.CNES.TotalLeitosSUS != 16420 {
		t.Fatalf("SaudeIntelligenceResponse inesperado: %+v", saudeResp)
	}

	t.Logf("[OK] M4 E2E validado: Pre-Edital SP (orfao_ceis=%v, %.2fms), Saude CMED PMVG=%.2f (folga=%.1f%%) + CNES %d leitos SUS (%.2fms)",
		expResp.Contracts[0].ContratoOrfaoCEIS, expResp.QueryMS, saudeResp.CMED.PMVGTeto, *saudeResp.FolgaPMVGPct, saudeResp.CNES.TotalLeitosSUS, saudeResp.QueryMS)
}
