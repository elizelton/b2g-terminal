package pncp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// ResultadosPublisher publica resultados homologados no topico raw.pncp.resultados + DLQ.
type ResultadosPublisher struct {
	client *kgo.Client
	topic  string
	dlq    string
}

func NewResultadosPublisher(client *kgo.Client) *ResultadosPublisher {
	return &ResultadosPublisher{
		client: client,
		topic:  contracts.TopicRawPNCPResultados,
		dlq:    contracts.DLQTopic(contracts.TopicRawPNCPResultados),
	}
}

// ItemResultadoPair agrupa um item e seu resultado homologado para publicacao.
type ItemResultadoPair struct {
	Item      ItemRaw
	Resultado ResultadoRaw
}

func (p *ResultadosPublisher) PublishBatch(ctx context.Context, itemCtx ItemContext, pairs []ItemResultadoPair) (PublishResult, error) {
	var res PublishResult
	if len(pairs) == 0 {
		return res, nil
	}

	records := make([]*kgo.Record, 0, len(pairs))
	now := time.Now().UTC()

	for _, pair := range pairs {
		norm, err := NormalizeItemResultado(itemCtx, pair.Item, pair.Resultado, now)
		if err != nil {
			rawBytes, _ := json.Marshal(pair)
			dlqPayload, _ := json.Marshal(DLQMessage{
				FailedAt:  now,
				Source:    "pncp-resultados",
				Error:     err.Error(),
				RawRecord: rawBytes,
			})
			records = append(records, &kgo.Record{
				Topic: p.dlq,
				Key:   []byte("invalid"),
				Value: dlqPayload,
			})
			res.SentToDLQ++
			continue
		}

		env, err := contracts.NewEnvelope(uuid.NewString(), "pncp-resultados", "pncp-res:"+norm.ItemKey, norm)
		if err != nil {
			return res, fmt.Errorf("create resultado envelope: %w", err)
		}
		val, err := json.Marshal(env)
		if err != nil {
			return res, fmt.Errorf("marshal resultado envelope: %w", err)
		}

		records = append(records, &kgo.Record{
			Topic: p.topic,
			Key:   []byte(norm.UF),
			Value: val,
		})
		res.Published++
	}

	if err := p.client.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return res, fmt.Errorf("redpanda produce resultados: %w", err)
	}
	return res, nil
}
