//go:build integration

package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/etl"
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
