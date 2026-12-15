package pncp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kgo"
)

// ConsumerStats reporta o resultado de um ciclo de micro-batch do consumidor.
type ConsumerStats struct {
	Processed int
	SentToDLQ int
}

// Consumer le eventos do topico raw.pncp.contratacoes e persiste de forma idempotente em ClickHouse + Postgres.
type Consumer struct {
	kafka *kgo.Client
	ch    *storage.ClickHouseStore
	pg    *storage.PostgresStore
	dlq   string
}

func NewConsumer(kafka *kgo.Client, ch *storage.ClickHouseStore, pg *storage.PostgresStore) *Consumer {
	return &Consumer{
		kafka: kafka,
		ch:    ch,
		pg:    pg,
		dlq:   contracts.DLQTopic(contracts.TopicRawPNCPContratacoes),
	}
}

// ProcessBatch processa um conjunto de records do Redpanda, roteia corrompidos para DLQ
// e so retorna nil apos persistencia confirmada no ClickHouse e PostgreSQL.
func (c *Consumer) ProcessBatch(ctx context.Context, records []*kgo.Record) (ConsumerStats, error) {
	var stats ConsumerStats
	if len(records) == 0 {
		return stats, nil
	}

	chRows := make([]storage.ContratacaoRow, 0, len(records))
	orgaos := make([]storage.OrgaoRecord, 0, len(records))
	dlqRecords := make([]*kgo.Record, 0)

	sendDLQ := func(raw []byte, reason string) {
		payload, _ := json.Marshal(DLQMessage{
			FailedAt:  time.Now().UTC(),
			Source:    "pncp-consumer",
			Error:     reason,
			RawRecord: json.RawMessage(raw),
		})
		if !json.Valid(raw) {
			quoted, _ := json.Marshal(string(raw))
			payload, _ = json.Marshal(DLQMessage{
				FailedAt:  time.Now().UTC(),
				Source:    "pncp-consumer",
				Error:     reason,
				RawRecord: quoted,
			})
		}
		dlqRecords = append(dlqRecords, &kgo.Record{
			Topic: c.dlq,
			Key:   []byte("corrupt"),
			Value: payload,
		})
		stats.SentToDLQ++
	}

	for _, rec := range records {
		var env contracts.Envelope
		if err := json.Unmarshal(rec.Value, &env); err != nil {
			sendDLQ(rec.Value, fmt.Sprintf("invalid envelope json: %v", err))
			continue
		}
		if err := env.Validate(); err != nil {
			sendDLQ(rec.Value, fmt.Sprintf("invalid envelope contract: %v", err))
			continue
		}

		var item ContratacaoNormalized
		if err := json.Unmarshal(env.Payload, &item); err != nil {
			sendDLQ(rec.Value, fmt.Sprintf("invalid payload json: %v", err))
			continue
		}
		if item.NumeroControlePNCP == "" || len(item.OrgaoCNPJ) != 14 {
			sendDLQ(rec.Value, "payload faltando numero_controle_pncp ou orgao_cnpj valido")
			continue
		}

		chRows = append(chRows, storage.ContratacaoRow{
			NumeroControlePNCP:   item.NumeroControlePNCP,
			OrgaoCNPJ:            item.OrgaoCNPJ,
			OrgaoRazaoSocial:     item.OrgaoRazaoSocial,
			UF:                   item.UF,
			CodigoIBGE:           item.CodigoIBGE,
			MunicipioNome:        item.MunicipioNome,
			AnoCompra:            item.AnoCompra,
			ModalidadeID:         item.ModalidadeID,
			ModalidadeNome:       item.ModalidadeNome,
			SituacaoNome:         item.SituacaoNome,
			ObjetoCompra:         item.ObjetoCompra,
			ValorTotalEstimado:   item.ValorTotalEstimado,
			ValorTotalHomologado: item.ValorTotalHomologado,
			DataPublicacao:       storage.FormatCHTime(item.DataPublicacao),
			IngestedAt:           storage.FormatCHTime(item.IngestedAt),
		})

		orgaos = append(orgaos, storage.OrgaoRecord{
			CNPJ:          item.OrgaoCNPJ,
			RazaoSocial:   item.OrgaoRazaoSocial,
			UF:            item.UF,
			CodigoIBGE:    item.CodigoIBGE,
			MunicipioNome: item.MunicipioNome,
		})
		stats.Processed++
	}

	if len(chRows) > 0 {
		if err := c.ch.InsertContratacoesBatch(ctx, chRows); err != nil {
			return stats, fmt.Errorf("persist clickhouse batch: %w", err)
		}
	}
	if len(orgaos) > 0 {
		if err := c.pg.UpsertOrgaosBatch(ctx, orgaos); err != nil {
			return stats, fmt.Errorf("persist postgres orgaos: %w", err)
		}
	}
	if len(dlqRecords) > 0 {
		if err := c.kafka.ProduceSync(ctx, dlqRecords...).FirstErr(); err != nil {
			return stats, fmt.Errorf("produce dlq batch: %w", err)
		}
	}

	return stats, nil
}

// PollOnce consome um micro-batch, persiste e faz commit manual de offsets.
func (c *Consumer) PollOnce(ctx context.Context, maxRecords int) (ConsumerStats, error) {
	fetches := c.kafka.PollRecords(ctx, maxRecords)
	if errs := fetches.Errors(); len(errs) > 0 {
		return ConsumerStats{}, fmt.Errorf("poll redpanda errors: %v", errs)
	}

	recs := fetches.Records()
	if len(recs) == 0 {
		return ConsumerStats{}, nil
	}

	stats, err := c.ProcessBatch(ctx, recs)
	if err != nil {
		return stats, err
	}

	if err := c.kafka.CommitUncommittedOffsets(ctx); err != nil {
		return stats, fmt.Errorf("commit offsets: %w", err)
	}
	return stats, nil
}
