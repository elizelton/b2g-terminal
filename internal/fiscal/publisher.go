package fiscal

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// ScorePublisher publica eventos de score fiscal recalculado em enriched.orgaos.fiscal.
type ScorePublisher struct {
	client *kgo.Client
	topic  string
}

func NewScorePublisher(client *kgo.Client) *ScorePublisher {
	return &ScorePublisher{
		client: client,
		topic:  contracts.TopicEnrichedOrgaos,
	}
}

func (p *ScorePublisher) PublishScores(ctx context.Context, scores []LiquidityScore) error {
	if len(scores) == 0 {
		return nil
	}
	records := make([]*kgo.Record, 0, len(scores))
	for _, sc := range scores {
		idempKey := fmt.Sprintf("fiscal:%s:%d:%d:%s", sc.CodigoIBGE, sc.Exercicio, sc.Periodo, sc.FormulaVersion)
		env, err := contracts.NewEnvelope(uuid.NewString(), "siconfi-scorer", idempKey, sc)
		if err != nil {
			return fmt.Errorf("create fiscal envelope: %w", err)
		}
		val, err := json.Marshal(env)
		if err != nil {
			return fmt.Errorf("marshal fiscal envelope: %w", err)
		}
		records = append(records, &kgo.Record{
			Topic: p.topic,
			Key:   []byte(sc.CodigoIBGE),
			Value: val,
		})
	}
	if err := p.client.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return fmt.Errorf("produce enriched.orgaos.fiscal: %w", err)
	}
	return nil
}
