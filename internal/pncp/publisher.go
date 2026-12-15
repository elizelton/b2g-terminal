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

// DLQMessage encapsula payloads invalidos com metadata de erro para auditoria.
type DLQMessage struct {
	FailedAt  time.Time       `json:"failed_at"`
	Source    string          `json:"source"`
	Error     string          `json:"error"`
	RawRecord json.RawMessage `json:"raw_record"`
}

// Publisher publica contratacoes normalizadas no Redpanda e roteia erros para a DLQ.
type Publisher struct {
	client *kgo.Client
	topic  string
	dlq    string
}

func NewPublisher(client *kgo.Client) *Publisher {
	return &Publisher{
		client: client,
		topic:  contracts.TopicRawPNCPContratacoes,
		dlq:    contracts.DLQTopic(contracts.TopicRawPNCPContratacoes),
	}
}

// PublishResult reporta quantos registros foram publicados no topico principal e na DLQ.
type PublishResult struct {
	Published int
	SentToDLQ int
}

// PublishBatch normaliza e publica um lote de contratacoes no Redpanda.
func (p *Publisher) PublishBatch(ctx context.Context, items []ContratacaoRaw) (PublishResult, error) {
	var res PublishResult
	if len(items) == 0 {
		return res, nil
	}

	records := make([]*kgo.Record, 0, len(items))
	now := time.Now().UTC()

	for _, item := range items {
		norm, err := item.Normalize(now)
		if err != nil {
			rawBytes, _ := json.Marshal(item)
			dlqPayload, _ := json.Marshal(DLQMessage{
				FailedAt:  now,
				Source:    "pncp",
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

		idempKey := "pncp:" + norm.NumeroControlePNCP
		env, err := contracts.NewEnvelope(uuid.NewString(), "pncp", idempKey, norm)
		if err != nil {
			return res, fmt.Errorf("create envelope: %w", err)
		}
		val, err := json.Marshal(env)
		if err != nil {
			return res, fmt.Errorf("marshal envelope: %w", err)
		}

		records = append(records, &kgo.Record{
			Topic: p.topic,
			Key:   []byte(norm.UF),
			Value: val,
		})
		res.Published++
	}

	if err := p.client.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return res, fmt.Errorf("redpanda produce batch: %w", err)
	}
	return res, nil
}
