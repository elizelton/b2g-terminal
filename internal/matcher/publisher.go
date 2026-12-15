package matcher

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// AlertPublisher publica alertas qualificados no topico alerts.match (key=tenant_id).
type AlertPublisher struct {
	client *kgo.Client
	topic  string
}

func NewAlertPublisher(client *kgo.Client) *AlertPublisher {
	return &AlertPublisher{
		client: client,
		topic:  contracts.TopicAlertsMatch,
	}
}

func (p *AlertPublisher) PublishAlerts(ctx context.Context, alerts []storage.OpportunityAlert) error {
	if len(alerts) == 0 {
		return nil
	}
	records := make([]*kgo.Record, 0, len(alerts))
	for _, a := range alerts {
		env, err := contracts.NewEnvelope(uuid.NewString(), "opportunity-matcher", "alert:"+a.AlertKey, a)
		if err != nil {
			return fmt.Errorf("create alert envelope: %w", err)
		}
		val, err := json.Marshal(env)
		if err != nil {
			return fmt.Errorf("marshal alert envelope: %w", err)
		}
		records = append(records, &kgo.Record{
			Topic: p.topic,
			Key:   []byte(a.TenantID),
			Value: val,
		})
	}
	if err := p.client.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return fmt.Errorf("produce alerts.match: %w", err)
	}
	return nil
}
