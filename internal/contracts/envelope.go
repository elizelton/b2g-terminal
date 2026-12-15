package contracts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const SchemaVersionV1 = "1.0"

// Topicos canonicos do backbone Redpanda (ADR-0002).
const (
	TopicRawPNCPContratacoes = "raw.pncp.contratacoes"
	TopicRawPNCPItens        = "raw.pncp.itens"
	TopicRawPNCPResultados   = "raw.pncp.resultados"
	TopicEnrichedOrgaos      = "enriched.orgaos.fiscal"
	TopicAlertsMatch         = "alerts.match"
)

// DLQTopic retorna o nome canonico do topico de dead-letter para o topico informado.
func DLQTopic(topic string) string {
	return topic + ".dlq"
}

// Envelope define o contrato canonico de todos os eventos publicados no Redpanda.
type Envelope struct {
	EventID        string          `json:"event_id"`
	SchemaVersion  string          `json:"schema_version"`
	Source         string          `json:"source"`
	IngestedAt     time.Time       `json:"ingested_at"`
	IdempotencyKey string          `json:"idempotency_key"`
	Payload        json.RawMessage `json:"payload"`
}

// NewEnvelope constroi e valida um envelope canonico v1.
func NewEnvelope(eventID, source, idempotencyKey string, payload any) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal payload: %w", err)
	}
	env := Envelope{
		EventID:        strings.TrimSpace(eventID),
		SchemaVersion:  SchemaVersionV1,
		Source:         strings.TrimSpace(source),
		IngestedAt:     time.Now().UTC(),
		IdempotencyKey: strings.TrimSpace(idempotencyKey),
		Payload:        raw,
	}
	if err := env.Validate(); err != nil {
		return Envelope{}, err
	}
	return env, nil
}

// Validate verifica se todos os campos obrigatorios do contrato estao preenchidos.
func (e Envelope) Validate() error {
	if strings.TrimSpace(e.EventID) == "" {
		return errors.New("event_id obrigatorio")
	}
	if strings.TrimSpace(e.SchemaVersion) == "" {
		return errors.New("schema_version obrigatorio")
	}
	if strings.TrimSpace(e.Source) == "" {
		return errors.New("source obrigatorio")
	}
	if e.IngestedAt.IsZero() {
		return errors.New("ingested_at obrigatorio")
	}
	if strings.TrimSpace(e.IdempotencyKey) == "" {
		return errors.New("idempotency_key obrigatorio")
	}
	if len(e.Payload) == 0 || !json.Valid(e.Payload) {
		return errors.New("payload deve ser JSON valido e nao vazio")
	}
	return nil
}
