package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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
	TenantID           string    `json:"tenant_id"`
	NumeroControlePNCP string    `json:"numero_controle_pncp"`
	Status             string    `json:"status"`
	TargetBidValue     float64   `json:"target_bid_value"`
	Notes              string    `json:"notes"`
	UpdatedBy          string    `json:"updated_by"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// ListTenderDecisions lista as decisoes do tenant ordenadas por atualizacao mais recente.
func (s *PostgresStore) ListTenderDecisions(ctx context.Context, tenantID, statusFilter string) ([]TenderDecisionRecord, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return nil, errors.New("tenant_id obrigatorio")
	}
	statusFilter = strings.ToLower(strings.TrimSpace(statusFilter))

	var (
		rows pgx.Rows
		err  error
	)
	if statusFilter == "" {
		rows, err = s.pool.Query(ctx, `
			SELECT tenant_id, numero_controle_pncp, status, target_bid_value, notes, updated_by, updated_at
			FROM tenant_tender_decisions
			WHERE tenant_id = $1
			ORDER BY updated_at DESC`, tenantID)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT tenant_id, numero_controle_pncp, status, target_bid_value, notes, updated_by, updated_at
			FROM tenant_tender_decisions
			WHERE tenant_id = $1 AND status = $2
			ORDER BY updated_at DESC`, tenantID, statusFilter)
	}
	if err != nil {
		return nil, fmt.Errorf("list tender decisions: %w", err)
	}
	defer rows.Close()

	out := []TenderDecisionRecord{}
	for rows.Next() {
		var rec TenderDecisionRecord
		if err := rows.Scan(
			&rec.TenantID, &rec.NumeroControlePNCP, &rec.Status,
			&rec.TargetBidValue, &rec.Notes, &rec.UpdatedBy, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tender decision: %w", err)
		}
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

	err := s.pool.QueryRow(ctx, `
		INSERT INTO tenant_tender_decisions (
			tenant_id, numero_controle_pncp, status, target_bid_value, notes, updated_by, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (tenant_id, numero_controle_pncp) DO UPDATE SET
			status           = EXCLUDED.status,
			target_bid_value = EXCLUDED.target_bid_value,
			notes            = EXCLUDED.notes,
			updated_by       = EXCLUDED.updated_by,
			updated_at       = NOW()
		RETURNING updated_at`,
		rec.TenantID, rec.NumeroControlePNCP, rec.Status, rec.TargetBidValue, rec.Notes, rec.UpdatedBy,
	).Scan(&rec.UpdatedAt)
	if err != nil {
		return TenderDecisionRecord{}, fmt.Errorf("upsert tender decision: %w", err)
	}
	return rec, nil
}
