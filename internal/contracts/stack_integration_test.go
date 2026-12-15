//go:build integration

package contracts_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestStackIntegration_Redpanda_ClickHouse_Postgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	t.Run("redpanda_produce_consume_envelope", func(t *testing.T) {
		broker := "127.0.0.1:19092"
		topic := contracts.TopicRawPNCPContratacoes

		cl, err := kgo.NewClient(
			kgo.SeedBrokers(broker),
			kgo.ConsumeTopics(topic),
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		)
		if err != nil {
			t.Fatalf("erro ao conectar no Redpanda: %v", err)
		}
		defer cl.Close()

		admin := kadm.NewClient(cl)
		_, _ = admin.CreateTopics(ctx, 1, 1, nil, topic)

		env, err := contracts.NewEnvelope(
			"evt-int-001",
			"pncp",
			"pncp:00000000000191-1-000001/2026",
			map[string]any{"uf": "SP", "codigo_ibge": "3550308"},
		)
		if err != nil {
			t.Fatalf("erro ao criar envelope: %v", err)
		}
		raw, err := json.Marshal(env)
		if err != nil {
			t.Fatalf("erro marshal envelope: %v", err)
		}

		res := cl.ProduceSync(ctx, &kgo.Record{
			Topic: topic,
			Key:   []byte("SP"),
			Value: raw,
		})
		if err := res.FirstErr(); err != nil {
			t.Fatalf("erro ao produzir no Redpanda: %v", err)
		}

		fetches := cl.PollFetches(ctx)
		if errs := fetches.Errors(); len(errs) > 0 {
			t.Fatalf("erro ao consumir do Redpanda: %v", errs)
		}

		found := false
		fetches.EachRecord(func(r *kgo.Record) {
			var got contracts.Envelope
			if err := json.Unmarshal(r.Value, &got); err == nil && got.IdempotencyKey == env.IdempotencyKey {
				found = true
			}
		})
		if !found {
			t.Fatalf("evento %q nao encontrado no topico %q", env.IdempotencyKey, topic)
		}
	})

	t.Run("clickhouse_idempotent_replacing_merge_tree", func(t *testing.T) {
		execCH := func(query string) string {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:8123/?database=b2g", bytes.NewBufferString(query))
			if err != nil {
				t.Fatalf("erro request clickhouse: %v", err)
			}
			req.SetBasicAuth("b2g", "b2g_dev_pass")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("erro chamada clickhouse: %v", err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("clickhouse status %d: %s", resp.StatusCode, string(body))
			}
			return strings.TrimSpace(string(body))
		}

		execCH("DROP TABLE IF EXISTS smoke_idempotency")
		execCH(`CREATE TABLE smoke_idempotency (
			idempotency_key String,
			uf LowCardinality(String),
			ingested_at DateTime64(3, 'UTC')
		) ENGINE = ReplacingMergeTree()
		ORDER BY (uf, idempotency_key)`)

		// Insere o mesmo evento 2x para provar deduplicacao no ReplacingMergeTree
		insertSQL := "INSERT INTO smoke_idempotency VALUES ('pncp:dup-1', 'SP', '2026-12-15 13:00:00.000')"
		execCH(insertSQL)
		execCH(insertSQL)

		count := execCH("SELECT count() FROM smoke_idempotency FINAL WHERE idempotency_key = 'pncp:dup-1'")
		if count != "1" {
			t.Fatalf("esperado count=1 apos reprocessamento duplicado no ClickHouse, obtido=%q", count)
		}
		execCH("DROP TABLE IF EXISTS smoke_idempotency")
	})

	t.Run("postgres_idempotent_on_conflict", func(t *testing.T) {
		conn, err := pgx.Connect(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
		if err != nil {
			t.Fatalf("erro ao conectar no Postgres: %v", err)
		}
		defer conn.Close(ctx)

		_, err = conn.Exec(ctx, `CREATE TEMP TABLE smoke_checkpoints (
			idempotency_key TEXT PRIMARY KEY,
			source TEXT NOT NULL
		)`)
		if err != nil {
			t.Fatalf("erro ao criar tabela temp no Postgres: %v", err)
		}

		for i := 0; i < 2; i++ {
			_, err = conn.Exec(ctx, `INSERT INTO smoke_checkpoints (idempotency_key, source)
				VALUES ($1, $2) ON CONFLICT (idempotency_key) DO NOTHING`,
				"pncp:dup-1", "pncp")
			if err != nil {
				t.Fatalf("erro insert idempotente #%d no Postgres: %v", i+1, err)
			}
		}

		var count int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM smoke_checkpoints WHERE idempotency_key = $1`, "pncp:dup-1").Scan(&count); err != nil {
			t.Fatalf("erro select count no Postgres: %v", err)
		}
		if count != 1 {
			t.Fatalf("esperado count=1 no Postgres, obtido=%d", count)
		}
		fmt.Println("[OK] Idempotencia validada em Redpanda, ClickHouse e PostgreSQL")
	})
}
