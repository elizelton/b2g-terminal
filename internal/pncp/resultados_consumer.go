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

// ResultadosConsumer consome raw.pncp.resultados em micro-batches e persiste no ClickHouse.
type ResultadosConsumer struct {
	kafka *kgo.Client
	ch    *storage.ClickHouseStore
	dlq   string
}

func NewResultadosConsumer(kafka *kgo.Client, ch *storage.ClickHouseStore) *ResultadosConsumer {
	return &ResultadosConsumer{
		kafka: kafka,
		ch:    ch,
		dlq:   contracts.DLQTopic(contracts.TopicRawPNCPResultados),
	}
}

func (c *ResultadosConsumer) ProcessBatch(ctx context.Context, records []*kgo.Record) (ConsumerStats, error) {
	var stats ConsumerStats
	if len(records) == 0 {
		return stats, nil
	}

	rows := make([]storage.ItemResultadoRow, 0, len(records))
	dlqRecords := make([]*kgo.Record, 0)

	sendDLQ := func(raw []byte, reason string) {
		rawField := json.RawMessage(raw)
		if !json.Valid(raw) {
			quoted, _ := json.Marshal(string(raw))
			rawField = quoted
		}
		payload, _ := json.Marshal(DLQMessage{
			FailedAt:  time.Now().UTC(),
			Source:    "pncp-resultados-consumer",
			Error:     reason,
			RawRecord: rawField,
		})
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

		var item ItemResultadoNormalized
		if err := json.Unmarshal(env.Payload, &item); err != nil {
			sendDLQ(rec.Value, fmt.Sprintf("invalid resultado payload: %v", err))
			continue
		}
		if item.ItemKey == "" || len(item.CNPJVencedor) != 14 || item.ValorUnitarioHomologado <= 0 {
			sendDLQ(rec.Value, "payload faltando item_key, cnpj_vencedor ou valor_unitario_homologado valido")
			continue
		}

		rows = append(rows, storage.ItemResultadoRow{
			ItemKey:                 item.ItemKey,
			NumeroControlePNCP:      item.NumeroControlePNCP,
			OrgaoCNPJ:               item.OrgaoCNPJ,
			UF:                      item.UF,
			CodigoIBGE:              item.CodigoIBGE,
			NumeroItem:              item.NumeroItem,
			CodigoCATMAT:            item.CodigoCATMAT,
			Descricao:               item.Descricao,
			UnidadeMedida:           item.UnidadeMedida,
			CNPJVencedor:            item.CNPJVencedor,
			RazaoSocialVencedor:     item.RazaoSocialVencedor,
			PorteVencedor:           item.PorteVencedor,
			IsMEEPP:                 item.IsMEEPP,
			QuantidadeHomologada:    item.QuantidadeHomologada,
			ValorUnitarioEstimado:   item.ValorUnitarioEstimado,
			ValorUnitarioHomologado: item.ValorUnitarioHomologado,
			ValorTotalHomologado:    item.ValorTotalHomologado,
			DataResultado:           storage.FormatCHTime(item.DataResultado),
			IngestedAt:              storage.FormatCHTime(item.IngestedAt),
		})
		stats.Processed++
	}

	if len(rows) > 0 {
		if err := c.ch.InsertResultadosBatch(ctx, rows); err != nil {
			return stats, fmt.Errorf("persist clickhouse resultados: %w", err)
		}
	}
	if len(dlqRecords) > 0 {
		if err := c.kafka.ProduceSync(ctx, dlqRecords...).FirstErr(); err != nil {
			return stats, fmt.Errorf("produce resultados dlq: %w", err)
		}
	}
	return stats, nil
}

func (c *ResultadosConsumer) PollOnce(ctx context.Context, maxRecords int) (ConsumerStats, error) {
	fetches := c.kafka.PollRecords(ctx, maxRecords)
	if errs := fetches.Errors(); len(errs) > 0 {
		return ConsumerStats{}, fmt.Errorf("poll resultados errors: %v", errs)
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
		return stats, fmt.Errorf("commit resultados offsets: %w", err)
	}
	return stats, nil
}
