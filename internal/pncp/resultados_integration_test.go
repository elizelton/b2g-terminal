//go:build integration

package pncp_test

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestResultadosPipelineE2E_Idempotency_PriceCurve_And_Competitor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. Aplica migration 002 no ClickHouse
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	mig, err := os.ReadFile("../../migrations/clickhouse/002_pncp_itens_resultados.sql")
	if err != nil {
		t.Fatalf("ler migration 002: %v", err)
	}
	if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS pncp_itens_resultados"); err != nil {
		t.Fatalf("drop table resultados: %v", err)
	}
	if _, err := ch.Exec(ctx, string(mig)); err != nil {
		t.Fatalf("aplicar migration 002: %v", err)
	}

	// 2. Cria topicos no Redpanda
	broker := "127.0.0.1:19092"
	topic := contracts.TopicRawPNCPResultados
	dlq := contracts.DLQTopic(topic)

	prodClient, err := kgo.NewClient(kgo.SeedBrokers(broker))
	if err != nil {
		t.Fatalf("conectar produtor redpanda: %v", err)
	}
	defer prodClient.Close()

	admin := kadm.NewClient(prodClient)
	_, _ = admin.DeleteTopics(ctx, topic, dlq)
	time.Sleep(500 * time.Millisecond)
	_, _ = admin.CreateTopics(ctx, 1, 1, nil, topic, dlq)

	// 3. Carrega fixtures de itens e resultados e publica o mesmo lote 2x (reprocessamento)
	itensBytes, err := os.ReadFile("../../testdata/pncp/itens_sample.json")
	if err != nil {
		t.Fatalf("ler itens fixture: %v", err)
	}
	resBytes, err := os.ReadFile("../../testdata/pncp/resultados_sample.json")
	if err != nil {
		t.Fatalf("ler resultados fixture: %v", err)
	}

	var itens []pncp.ItemRaw
	var resultados []pncp.ResultadoRaw
	if err := json.Unmarshal(itensBytes, &itens); err != nil {
		t.Fatalf("decode itens: %v", err)
	}
	if err := json.Unmarshal(resBytes, &resultados); err != nil {
		t.Fatalf("decode resultados: %v", err)
	}

	pairs := make([]pncp.ItemResultadoPair, 0, len(itens))
	for i := range itens {
		pairs = append(pairs, pncp.ItemResultadoPair{Item: itens[i], Resultado: resultados[i]})
	}

	itemCtx := pncp.ItemContext{
		NumeroControlePNCP: "46395000000139-1-000123/2026",
		OrgaoCNPJ:          "46395000000139",
		UF:                 "SP",
		CodigoIBGE:         "3550308",
	}

	pub := pncp.NewResultadosPublisher(prodClient)
	for run := 1; run <= 2; run++ {
		pubRes, err := pub.PublishBatch(ctx, itemCtx, pairs)
		if err != nil {
			t.Fatalf("publish resultados #%d: %v", run, err)
		}
		if pubRes.Published != 3 || pubRes.SentToDLQ != 0 {
			t.Fatalf("publish resultados #%d inesperado: %+v", run, pubRes)
		}
	}

	// 4. Consome do Redpanda com o ResultadosConsumer real
	consClient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumerGroup("test-pncp-resultados-e2e"),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		t.Fatalf("conectar consumidor resultados: %v", err)
	}
	defer consClient.Close()

	consumer := pncp.NewResultadosConsumer(consClient, ch)
	totalProcessed := 0
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && totalProcessed < 6 {
		pollCtx, pollCancel := context.WithTimeout(ctx, 3*time.Second)
		stats, err := consumer.PollOnce(pollCtx, 50)
		pollCancel()
		if err != nil {
			t.Fatalf("poll resultados: %v", err)
		}
		totalProcessed += stats.Processed
	}
	if totalProcessed < 6 {
		t.Fatalf("esperado >=6 resultados processados (2x3), obtido=%d", totalProcessed)
	}

	// 5. Prova idempotencia: 3 itens unicos apos 2x reprocessamento
	chCount, err := ch.Exec(ctx, "SELECT count() FROM pncp_itens_resultados FINAL")
	if err != nil {
		t.Fatalf("count resultados clickhouse: %v", err)
	}
	if chCount != "3" {
		t.Fatalf("esperado 3 resultados unicos no ClickHouse, obtido=%q", chCount)
	}

	// 6. Valida Curva de Preco por CATMAT 267203 (Dipirona 500mg: 0.18 e 0.22) em < 50ms
	startCurve := time.Now()
	curve, err := ch.QueryPriceCurveByCATMAT(ctx, "267203", "SP")
	elapsedCurve := time.Since(startCurve)
	if err != nil {
		t.Fatalf("QueryPriceCurveByCATMAT erro: %v", err)
	}
	if curve.Amostras != 2 || math.Abs(curve.MinPrice-0.18) > 0.001 || math.Abs(curve.MaxPrice-0.22) > 0.001 {
		t.Fatalf("curva de preco inesperada: %+v", curve)
	}
	if elapsedCurve > 50*time.Millisecond {
		t.Fatalf("curva de preco excedeu 50ms: %v", elapsedCurve)
	}

	// 7. Valida Raio-X do Concorrente por CNPJ em < 50ms
	startComp := time.Now()
	comp, err := ch.QueryCompetitorByCNPJ(ctx, "11222333000181")
	elapsedComp := time.Since(startComp)
	if err != nil {
		t.Fatalf("QueryCompetitorByCNPJ erro: %v", err)
	}
	if comp.ItensGanhos != 1 || comp.IsMEEPP != 1 || math.Abs(comp.ValorTotal-18000.0) > 0.01 {
		t.Fatalf("resumo do concorrente inesperado: %+v", comp)
	}
	if elapsedComp > 50*time.Millisecond {
		t.Fatalf("query de concorrente excedeu 50ms: %v", elapsedComp)
	}

	t.Logf("[OK] Resultados E2E validado: CH=%s, Curva CATMAT 267203 p25=%.2f/p50=%.2f/p75=%.2f (%v), Concorrente=%s (%v)",
		chCount, curve.P25, curve.Median, curve.P75, elapsedCurve, comp.RazaoSocial, elapsedComp)
}
