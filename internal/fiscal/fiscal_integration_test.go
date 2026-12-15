//go:build integration

package fiscal_test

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
	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestFiscalPipelineE2E_Score_Redpanda_ClickHouse_API(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. Aplica migration 003 no ClickHouse (statement por statement via HTTP)
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	_, _ = ch.Exec(ctx, "DROP TABLE IF EXISTS fiscal_indicadores_municipais")
	_, _ = ch.Exec(ctx, "DROP TABLE IF EXISTS orgaos_score_fiscal")

	migBytes, err := os.ReadFile("../../migrations/clickhouse/003_orgaos_fiscal.sql")
	if err != nil {
		t.Fatalf("ler migration 003: %v", err)
	}
	for _, stmt := range strings.Split(string(migBytes), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := ch.Exec(ctx, stmt); err != nil {
			t.Fatalf("executar migration 003 stmt: %v", err)
		}
	}

	// 2. Carrega fixture SICONFI/CAPAG/IBGE e calcula scores deterministicos v1.0
	now := time.Now().UTC()
	indicadores, err := fiscal.LoadIndicadoresFixture("../../testdata/siconfi/indicadores_sample.json", now)
	if err != nil {
		t.Fatalf("LoadIndicadoresFixture erro: %v", err)
	}

	indRows := make([]storage.FiscalIndicadorRow, 0, len(indicadores))
	scoreRows := make([]storage.FiscalScoreRow, 0, len(indicadores))
	scores := make([]fiscal.LiquidityScore, 0, len(indicadores))

	for _, ind := range indicadores {
		sc := fiscal.CalculateScoreV1(ind, now)
		scores = append(scores, sc)

		fatoresBytes, _ := json.Marshal(sc.Fatores)
		indRows = append(indRows, storage.FiscalIndicadorRow{
			CodigoIBGE:                  ind.CodigoIBGE,
			UF:                          ind.UF,
			MunicipioNome:               ind.MunicipioNome,
			Exercicio:                   ind.Exercicio,
			Periodo:                     ind.Periodo,
			ReceitaCorrenteLiquida:      ind.ReceitaCorrenteLiquida,
			RestosAPagarProcessados:     ind.RestosAPagarProcessados,
			DisponibilidadeCaixaLiquida: ind.DisponibilidadeCaixaLiquida,
			DespesaPessoalPct:           ind.DespesaPessoalPct,
			CAPAGNota:                   ind.CAPAGNota,
			Populacao:                   ind.Populacao,
			PIBPerCapita:                ind.PIBPerCapita,
			IngestedAt:                  storage.FormatCHTime(ind.IngestedAt),
		})
		scoreRows = append(scoreRows, storage.FiscalScoreRow{
			CodigoIBGE:        sc.CodigoIBGE,
			UF:                sc.UF,
			MunicipioNome:     sc.MunicipioNome,
			Exercicio:         sc.Exercicio,
			Periodo:           sc.Periodo,
			FormulaVersion:    sc.FormulaVersion,
			Score:             sc.Score,
			FaixaRisco:        sc.FaixaRisco,
			CAPAGNota:         sc.CAPAGNota,
			RAPSobreRCLPct:    sc.RAPSobreRCLPct,
			CoberturaCaixa:    sc.CoberturaCaixa,
			DespesaPessoalPct: sc.DespesaPessoalPct,
			Populacao:         sc.Populacao,
			PIBPerCapita:      sc.PIBPerCapita,
			FatoresJSON:       string(fatoresBytes),
			CalculatedAt:      storage.FormatCHTime(sc.CalculatedAt),
		})
	}

	// 3. Insere 2x no ClickHouse para provar idempotencia (ReplacingMergeTree)
	for run := 1; run <= 2; run++ {
		if err := ch.InsertFiscalIndicadoresBatch(ctx, indRows); err != nil {
			t.Fatalf("InsertFiscalIndicadoresBatch #%d: %v", run, err)
		}
		if err := ch.InsertFiscalScoresBatch(ctx, scoreRows); err != nil {
			t.Fatalf("InsertFiscalScoresBatch #%d: %v", run, err)
		}
	}

	cnt, err := ch.Exec(ctx, "SELECT count() FROM orgaos_score_fiscal FINAL")
	if err != nil || cnt != "3" {
		t.Fatalf("esperado 3 scores unicos no ClickHouse, obtido=%q err=%v", cnt, err)
	}

	// 4. Publica eventos em enriched.orgaos.fiscal no Redpanda e confirma entrega
	broker := "127.0.0.1:19092"
	topic := contracts.TopicEnrichedOrgaos

	kclient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("conectar redpanda: %v", err)
	}
	defer kclient.Close()

	admin := kadm.NewClient(kclient)
	_, _ = admin.CreateTopics(ctx, 1, 1, nil, topic)

	pub := fiscal.NewScorePublisher(kclient)
	if err := pub.PublishScores(ctx, scores); err != nil {
		t.Fatalf("PublishScores erro: %v", err)
	}

	pollCtx, pollCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pollCancel()
	fetches := kclient.PollFetches(pollCtx)
	if len(fetches.Records()) < 3 {
		t.Fatalf("esperado >=3 eventos em %s, obtido=%d", topic, len(fetches.Records()))
	}

	// 5. Valida endpoint REST /api/v1/organs/{codigo_ibge}/fiscal em < 50ms
	ts := httptest.NewServer(api.NewServer(ch, nil))
	defer ts.Close()

	checkOrgan := func(ibge, expectedBand string) api.OrganFiscalResponse {
		resp, err := http.Get(ts.URL + "/api/v1/organs/" + ibge + "/fiscal")
		if err != nil {
			t.Fatalf("GET fiscal %s: %v", ibge, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET fiscal %s status=%d", ibge, resp.StatusCode)
		}
		var out api.OrganFiscalResponse
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode OrganFiscalResponse %s: %v", ibge, err)
		}
		if !out.Found || out.Score.FaixaRisco != expectedBand || out.QueryMS > 50 {
			t.Fatalf("resposta fiscal inesperada para %s: %+v", ibge, out)
		}
		return out
	}

	sp := checkOrgan("3550308", fiscal.FaixaBaixoRisco)
	stress := checkOrgan("2999999", fiscal.FaixaAltoRiscoCalote)

	t.Logf("[OK] Fiscal E2E validado: SP=%.1f (%s, %.2fms), Estresse=%.1f (%s, %.2fms), EDA=%d eventos",
		sp.Score.Score, sp.Score.FaixaRisco, sp.QueryMS, stress.Score.Score, stress.Score.FaixaRisco, stress.QueryMS, len(fetches.Records()))
}
