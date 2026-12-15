//go:build integration

package pncp_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestPNCPPipelineE2E_Idempotency_DLQ_And_QueryLatency(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. Aplica migrations reais no ClickHouse e Postgres
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	chMigration, err := os.ReadFile("../../migrations/clickhouse/001_pncp_contratacoes.sql")
	if err != nil {
		t.Fatalf("ler migration clickhouse: %v", err)
	}
	if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS pncp_contratacoes"); err != nil {
		t.Fatalf("drop table clickhouse: %v", err)
	}
	if _, err := ch.Exec(ctx, string(chMigration)); err != nil {
		t.Fatalf("aplicar migration clickhouse: %v", err)
	}

	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	pgMigration, err := os.ReadFile("../../migrations/postgres/001_ingestion_state.sql")
	if err != nil {
		t.Fatalf("ler migration postgres: %v", err)
	}
	if err := pg.Exec(ctx, string(pgMigration)); err != nil {
		t.Fatalf("aplicar migration postgres: %v", err)
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE orgaos, ingestion_checkpoints"); err != nil {
		t.Fatalf("limpar tabelas postgres: %v", err)
	}

	// 2. Cria topicos no Redpanda
	broker := "127.0.0.1:19092"
	topic := contracts.TopicRawPNCPContratacoes
	dlqTopic := contracts.DLQTopic(topic)

	prodClient, err := kgo.NewClient(kgo.SeedBrokers(broker))
	if err != nil {
		t.Fatalf("conectar produtor redpanda: %v", err)
	}
	defer prodClient.Close()

	admin := kadm.NewClient(prodClient)
	_, _ = admin.CreateTopics(ctx, 1, 1, nil, topic, dlqTopic)

	// 3. Carrega fixture e publica o mesmo lote 2x (simulando reprocessamento) + 1 registro corrompido
	fixtureBytes, err := os.ReadFile("../../testdata/pncp/contratacoes_sample.json")
	if err != nil {
		t.Fatalf("ler fixture pncp: %v", err)
	}
	var page pncp.PageResponse
	if err := json.Unmarshal(fixtureBytes, &page); err != nil {
		t.Fatalf("decode fixture pncp: %v", err)
	}

	pub := pncp.NewPublisher(prodClient)
	for run := 1; run <= 2; run++ {
		res, err := pub.PublishBatch(ctx, page.Data)
		if err != nil {
			t.Fatalf("publish batch #%d: %v", run, err)
		}
		if res.Published != 2 || res.SentToDLQ != 0 {
			t.Fatalf("publish #%d inesperado: %+v", run, res)
		}
	}

	// Injeta 1 mensagem corrompida direto no topico principal para testar DLQ do consumidor
	if err := prodClient.ProduceSync(ctx, &kgo.Record{
		Topic: topic,
		Key:   []byte("XX"),
		Value: []byte("{corrupted-json"),
	}).FirstErr(); err != nil {
		t.Fatalf("injetar mensagem corrompida: %v", err)
	}

	// 4. Roda o consumidor real em cima do Redpanda
	consClient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumerGroup("test-pncp-e2e-group"),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		t.Fatalf("conectar consumidor redpanda: %v", err)
	}
	defer consClient.Close()

	consumer := pncp.NewConsumer(consClient, ch, pg)
	totalProcessed, totalDLQ := 0, 0
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && (totalProcessed < 4 || totalDLQ < 1) {
		pollCtx, pollCancel := context.WithTimeout(ctx, 3*time.Second)
		stats, err := consumer.PollOnce(pollCtx, 50)
		pollCancel()
		if err != nil {
			t.Fatalf("consumer poll once: %v", err)
		}
		totalProcessed += stats.Processed
		totalDLQ += stats.SentToDLQ
	}
	if totalProcessed < 4 || totalDLQ < 1 {
		t.Fatalf("esperado >=4 processados (2x2) e >=1 DLQ, obtido processed=%d dlq=%d", totalProcessed, totalDLQ)
	}

	// 5. Prova idempotencia no ClickHouse (count FINAL == 2)
	chCount, err := ch.Exec(ctx, "SELECT count() FROM pncp_contratacoes FINAL")
	if err != nil {
		t.Fatalf("query count clickhouse: %v", err)
	}
	if chCount != "2" {
		t.Fatalf("esperado 2 contratacoes unicas no ClickHouse apos reprocessamento 2x, obtido=%q", chCount)
	}

	// 6. Prova idempotencia no Postgres (2 orgaos unicos)
	pgCount, err := pg.CountOrgaos(ctx)
	if err != nil {
		t.Fatalf("count orgaos postgres: %v", err)
	}
	if pgCount != 2 {
		t.Fatalf("esperado 2 orgaos unicos no Postgres, obtido=%d", pgCount)
	}

	// 7. Valida mensagem na DLQ
	dlqClient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumeTopics(dlqTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("conectar leitor dlq: %v", err)
	}
	defer dlqClient.Close()

	dlqCtx, dlqCancel := context.WithTimeout(ctx, 5*time.Second)
	defer dlqCancel()
	dlqFetches := dlqClient.PollFetches(dlqCtx)
	if len(dlqFetches.Records()) < 1 {
		t.Fatalf("esperado >=1 registro na DLQ %q", dlqTopic)
	}

	// 8. Valida latencia de query por UF + codigo_ibge (< 50ms)
	start := time.Now()
	spCount, err := ch.Exec(ctx, "SELECT count() FROM pncp_contratacoes FINAL WHERE uf = 'SP' AND codigo_ibge = '3550308'")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("query SP clickhouse: %v", err)
	}
	if spCount != "1" {
		t.Fatalf("esperado 1 contratacao em SP/3550308, obtido=%q", spCount)
	}
	if elapsed > 50*time.Millisecond {
		t.Fatalf("query por UF/municipio excedeu 50ms: %v", elapsed)
	}
	t.Logf("[OK] Pipeline E2E validado: CH=%s (query %v), PG=%d orgaos, DLQ=%d", chCount, elapsed, pgCount, len(dlqFetches.Records()))
}
