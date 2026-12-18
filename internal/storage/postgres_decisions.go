package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Status validos na esteira de decisao da equipe.
const (
	DecisionStatusWatching  = "watching"
	DecisionStatusBidding   = "bidding"
	DecisionStatusWon       = "won"
	DecisionStatusDiscarded = "discarded"
)

// IsValidDecisionStatus valida se o status pertence ao enum canonico da esteira.
func IsValidDecisionStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case DecisionStatusWatching, DecisionStatusBidding, DecisionStatusWon, DecisionStatusDiscarded:
		return true
	default:
		return false
	}
}

// TenderDecisionRecord representa a decisao registrada por um tenant para um edital PNCP.
type TenderDecisionRecord struct {
	TenantID           string          `json:"tenant_id"`
	NumeroControlePNCP string          `json:"numero_controle_pncp"`
	Status             string          `json:"status"`
	TargetBidValue     float64         `json:"target_bid_value"`
	Notes              string          `json:"notes"`
	Simulation         json.RawMessage `json:"simulation,omitempty"`
	Checklist          json.RawMessage `json:"checklist,omitempty"`
	UpdatedBy          string          `json:"updated_by"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func normalizeDecisionJSON(raw []byte, emptyLiteral string) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" || string(trimmed) == emptyLiteral {
		return nil
	}
	return json.RawMessage(trimmed)
}

func nullableDecisionJSONParam(raw json.RawMessage) any {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	return trimmed
}

// ListTenderDecisions lista as decisoes do tenant ordenadas por atualizacao mais recente.
func (s *PostgresStore) ListTenderDecisions(ctx context.Context, tenantID, statusFilter string) ([]TenderDecisionRecord, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return nil, errors.New("tenant_id obrigatorio")
	}
	statusFilter = strings.ToLower(strings.TrimSpace(statusFilter))

	query := `
		SELECT tenant_id, numero_controle_pncp, status, target_bid_value, notes,
		       simulation_json, checklist_json, updated_by, updated_at
		FROM tenant_tender_decisions
		WHERE tenant_id = $1`
	args := []any{tenantID}
	if statusFilter != "" {
		query += " AND status = $2"
		args = append(args, statusFilter)
	}
	query += " ORDER BY updated_at DESC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tender decisions: %w", err)
	}
	defer rows.Close()

	out := []TenderDecisionRecord{}
	for rows.Next() {
		var rec TenderDecisionRecord
		var simRaw, chkRaw []byte
		if err := rows.Scan(
			&rec.TenantID, &rec.NumeroControlePNCP, &rec.Status,
			&rec.TargetBidValue, &rec.Notes, &simRaw, &chkRaw, &rec.UpdatedBy, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tender decision: %w", err)
		}
		rec.Simulation = normalizeDecisionJSON(simRaw, "{}")
		rec.Checklist = normalizeDecisionJSON(chkRaw, "[]")
		out = append(out, rec)
	}
	return out, rows.Err()
}

// UpsertTenderDecision cria ou atualiza a decisao da equipe sobre um edital.
func (s *PostgresStore) UpsertTenderDecision(ctx context.Context, rec TenderDecisionRecord) (TenderDecisionRecord, error) {
	rec.TenantID = strings.TrimSpace(rec.TenantID)
	rec.NumeroControlePNCP = strings.TrimSpace(rec.NumeroControlePNCP)
	rec.Status = strings.ToLower(strings.TrimSpace(rec.Status))
	rec.Notes = strings.TrimSpace(rec.Notes)
	rec.UpdatedBy = strings.TrimSpace(rec.UpdatedBy)

	if rec.TenantID == "" || rec.NumeroControlePNCP == "" {
		return TenderDecisionRecord{}, errors.New("tenant_id e numero_controle_pncp sao obrigatorios")
	}
	if !IsValidDecisionStatus(rec.Status) {
		return TenderDecisionRecord{}, fmt.Errorf("status invalido: %q", rec.Status)
	}
	if rec.TargetBidValue < 0 {
		rec.TargetBidValue = 0
	}

	if err := s.EnsureTenant(ctx, rec.TenantID, rec.TenantID); err != nil {
		return TenderDecisionRecord{}, err
	}

	var simRaw, chkRaw []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO tenant_tender_decisions (
			tenant_id, numero_controle_pncp, status, target_bid_value, notes, updated_by,
			simulation_json, checklist_json, updated_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6,
			COALESCE($7::jsonb, '{}'::jsonb),
			COALESCE($8::jsonb, '[]'::jsonb),
			NOW()
		)
		ON CONFLICT (tenant_id, numero_controle_pncp) DO UPDATE SET
			status           = EXCLUDED.status,
			target_bid_value = EXCLUDED.target_bid_value,
			notes            = EXCLUDED.notes,
			updated_by       = EXCLUDED.updated_by,
			simulation_json  = COALESCE($7::jsonb, tenant_tender_decisions.simulation_json),
			checklist_json   = COALESCE($8::jsonb, tenant_tender_decisions.checklist_json),
			updated_at       = NOW()
		RETURNING simulation_json, checklist_json, updated_at`,
		rec.TenantID, rec.NumeroControlePNCP, rec.Status, rec.TargetBidValue, rec.Notes, rec.UpdatedBy,
		nullableDecisionJSONParam(rec.Simulation),
		nullableDecisionJSONParam(rec.Checklist),
	).Scan(&simRaw, &chkRaw, &rec.UpdatedAt)
	if err != nil {
		return TenderDecisionRecord{}, fmt.Errorf("upsert tender decision: %w", err)
	}
	rec.Simulation = normalizeDecisionJSON(simRaw, "{}")
	rec.Checklist = normalizeDecisionJSON(chkRaw, "[]")
	return rec, nil
}
