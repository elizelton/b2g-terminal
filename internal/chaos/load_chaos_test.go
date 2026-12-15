//go:build integration

package chaos_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

// TestLoadAndChaos_Burst5000_Duplicates_And_PoisonPills valida resiliencia real sob pico:
// - 5.000 eventos unicos + 1.000 duplicados (20% redelivery) + 100 poison pills (JSON corrompido)
// - Prova zero duplicacao no ClickHouse (count FINAL == 5000)
// - Prova que poison pills nao travam a particao e sao roteados para a DLQ (== 100)
// - Mede throughput real (events/s) e latencia p99 de agregacao OLAP no ClickHouse.
func TestLoadAndChaos_Burst5000_Duplicates_And_PoisonPills(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	const (
		uniqueEvents = 5000
		dupEvents    = 1000
		poisonEvents = 100
		totalSent    = uniqueEvents + dupEvents + poisonEvents
	)

	// 1. Prepara ClickHouse com migration 002 limpa
	ch := storage.NewClickHouseStore("http://127.0.0.1:8123", "b2g", "b2g", "b2g_dev_pass")
	mig, err := os.ReadFile("../../migrations/clickhouse/002_pncp_itens_resultados.sql")
	if err != nil {
		t.Fatalf("ler migration 002: %v", err)
	}
	if _, err := ch.Exec(ctx, "DROP TABLE IF EXISTS pncp_itens_resultados"); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if _, err := ch.Exec(ctx, string(mig)); err != nil {
		t.Fatalf("aplicar migration 002: %v", err)
	}

	// 2. Cria topicos isolados para o teste de carga/caos no Redpanda
	broker := "127.0.0.1:19092"
	topic := contracts.TopicRawPNCPResultados
	dlq := contracts.DLQTopic(topic)

	prod, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.MaxBufferedRecords(10000))
	if err != nil {
		t.Fatalf("conectar produtor redpanda: %v", err)
	}
	defer prod.Close()

	admin := kadm.NewClient(prod)
	_, _ = admin.DeleteTopics(ctx, topic, dlq)
	time.Sleep(500 * time.Millisecond)
	_, _ = admin.CreateTopics(ctx, 3, 1, nil, topic, dlq)

	// 3. Gera burst de 6.100 registros (5.000 unicos + 1.000 duplicados + 100 poison pills)
	now := time.Now().UTC()
	ufs := []string{"SP", "MG", "RJ", "PR", "RS"}
	records := make([]*kgo.Record, 0, totalSent)

	makeValidRecord := func(i int) *kgo.Record {
		uf := ufs[i%len(ufs)]
		item := pncp.ItemResultadoNormalized{
			ItemKey:                 fmt.Sprintf("chaos-nc-%05d#1#11222333000181", i),
			NumeroControlePNCP:      fmt.Sprintf("chaos-nc-%05d", i),
			OrgaoCNPJ:               "46395000000139",
			UF:                      uf,
			CodigoIBGE:              "3550308",
			NumeroItem:              1,
			CodigoCATMAT:            "267203",
			Descricao:               "DIPIRONA SODICA 500MG COMPRIMIDO",
			UnidadeMedida:           "COMPRIMIDO",
			CNPJVencedor:            "11222333000181",
			RazaoSocialVencedor:     "DISTRIBUIDORA FARMA PAULISTA LTDA",
			PorteVencedor:           "ME",
			IsMEEPP:                 1,
			QuantidadeHomologada:    1000,
			ValorUnitarioEstimado:   0.25,
			ValorUnitarioHomologado: 0.17 + float64(i%7)*0.01,
			ValorTotalHomologado:    (0.17 + float64(i%7)*0.01) * 1000,
			DataResultado:           now,
			IngestedAt:              now,
		}
		env, _ := contracts.NewEnvelope(uuid.NewString(), "chaos-burst", "chaos:"+item.ItemKey, item)
		raw, _ := json.Marshal(env)
		return &kgo.Record{Topic: topic, Key: []byte(uf), Value: raw}
	}

	for i := 0; i < uniqueEvents; i++ {
		records = append(records, makeValidRecord(i))
	}
	for i := 0; i < dupEvents; i++ {
		records = append(records, makeValidRecord(i))
	}
	for i := 0; i < poisonEvents; i++ {
		records = append(records, &kgo.Record{
			Topic: topic,
			Key:   []byte("POISON"),
			Value: []byte(fmt.Sprintf("{corrupted-payload-%d", i)),
		})
	}

	startIngest := time.Now()
	// Produz em blocos de 1.000 para alta vazao
	for start := 0; start < len(records); start += 1000 {
		end := start + 1000
		if end > len(records) {
			end = len(records)
		}
		if err := prod.ProduceSync(ctx, records[start:end]...).FirstErr(); err != nil {
			t.Fatalf("produce burst [%d:%d]: %v", start, end, err)
		}
	}

	// 4. Consome todo o burst com micro-batches de 500 + DLQ + commit manual
	consClient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumerGroup("chaos-burst-consumer-v1"),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
	)
	if err != nil {
		t.Fatalf("conectar consumidor chaos: %v", err)
	}
	defer consClient.Close()

	consumer := pncp.NewResultadosConsumer(consClient, ch)
	processed, sentDLQ := 0, 0
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) && (processed+sentDLQ) < totalSent {
		pollCtx, pollCancel := context.WithTimeout(ctx, 3*time.Second)
		stats, err := consumer.PollOnce(pollCtx, 500)
		pollCancel()
		if err != nil {
			t.Fatalf("consumer poll chaos: %v", err)
		}
		processed += stats.Processed
		sentDLQ += stats.SentToDLQ
	}
	elapsedIngest := time.Since(startIngest)

	if processed != uniqueEvents+dupEvents || sentDLQ != poisonEvents {
		t.Fatalf("esperado processed=%d dlq=%d, obtido processed=%d dlq=%d",
			uniqueEvents+dupEvents, poisonEvents, processed, sentDLQ)
	}

	// 5. Prova zero duplicacao no ClickHouse (count FINAL == 5000)
	chCount, err := ch.Exec(ctx, "SELECT count() FROM pncp_itens_resultados FINAL")
	if err != nil || chCount != fmt.Sprintf("%d", uniqueEvents) {
		t.Fatalf("esperado %d registros unicos no ClickHouse, obtido=%q err=%v", uniqueEvents, chCount, err)
	}

	// 6. Mede latencia p99 em 20 queries OLAP de curva de preco sobre 5.000 registros
	latencies := make([]time.Duration, 0, 20)
	for i := 0; i < 20; i++ {
		qStart := time.Now()
		curve, err := ch.QueryPriceCurveByCATMAT(ctx, "267203", "SP")
		latencies = append(latencies, time.Since(qStart))
		if err != nil || curve.Amostras != 1000 {
			t.Fatalf("query curva #%d falhou: amostras=%d err=%v", i, curve.Amostras, err)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)/2]
	p99 := latencies[len(latencies)-1]

	throughput := float64(totalSent) / elapsedIngest.Seconds()
	t.Logf("[OK] Carga & Caos validado: %d eventos (5000 unicos + 1000 dups + 100 poison->DLQ) em %v (%.0f events/s) | ClickHouse FINAL=%s | OLAP p50=%v p99=%v",
		totalSent, elapsedIngest.Round(time.Millisecond), throughput, chCount, p50, p99)
}
