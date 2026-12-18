package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// EditalAuditBrief resume campos estruturados chave da auditoria de um edital para listagem em lote.
type EditalAuditBrief struct {
	PrazoEntregaDias *int   `json:"prazo_entrega_dias,omitempty"`
	AmostraExigida   *bool  `json:"amostra_exigida,omitempty"`
	DisputaTipo      string `json:"disputa_tipo,omitempty"`
}

// GetEditalAuditBriefs busca os resumos estruturados leves de uma lista de editais no Postgres.
func (s *PostgresStore) GetEditalAuditBriefs(ctx context.Context, ids []string) (map[string]EditalAuditBrief, error) {
	result := make(map[string]EditalAuditBrief)
	if s == nil || s.pool == nil {
		return result, nil
	}

	seen := make(map[string]struct{}, len(ids))
	clean := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return result, nil
	}

	rows, err := s.pool.Query(ctx,
		`SELECT numero_controle_pncp, structured_json FROM edital_audits WHERE numero_controle_pncp = ANY($1)`,
		clean,
	)
	if err != nil {
		return nil, fmt.Errorf("get edital audit briefs: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var nc string
		var raw []byte
		if err := rows.Scan(&nc, &raw); err != nil {
			return nil, fmt.Errorf("scan edital audit brief: %w", err)
		}
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" {
			continue
		}
		var brief EditalAuditBrief
		if err := json.Unmarshal(raw, &brief); err != nil {
			continue
		}
		brief.DisputaTipo = strings.TrimSpace(brief.DisputaTipo)
		result[nc] = brief
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate edital audit briefs: %w", err)
	}
	return result, nil
}

// EditalAuditRecord representa o cache persistente da auditoria de um edital no Postgres.
type EditalAuditRecord struct {
	NumeroControlePNCP string    `json:"numero_controle_pncp"`
	SourceDocType      string    `json:"source_doc_type"`
	SourceDocTitle     string    `json:"source_doc_title"`
	SourceURL          string    `json:"source_url"`
	ContainerType      string    `json:"container_type"`
	TotalPages         int       `json:"total_pages"`
	HasTRContent       bool      `json:"has_tr_content"`
	FoundCount         int       `json:"found_count"`
	Notice             string    `json:"notice"`
	FindingsJSON       []byte    `json:"findings_json"`
	ExtractionEngine   string    `json:"extraction_engine"`
	LLMModel           string    `json:"llm_model"`
	StructuredJSON     []byte    `json:"structured_json,omitempty"`
	AuditedAt          time.Time `json:"audited_at"`
}

// GetEditalAudit busca uma auditoria em cache no Postgres. Retorna (nil, nil) quando nao encontrada.
func (s *PostgresStore) GetEditalAudit(ctx context.Context, numeroControle string) (*EditalAuditRecord, error) {
	numeroControle = strings.TrimSpace(numeroControle)
	if numeroControle == "" {
		return nil, errors.New("numero_controle_pncp obrigatorio")
	}

	var rec EditalAuditRecord
	err := s.pool.QueryRow(ctx, `
		SELECT
			numero_controle_pncp,
			source_doc_type,
			source_doc_title,
			source_url,
			container_type,
			total_pages,
			has_tr_content,
			found_count,
			notice,
			findings_json,
			extraction_engine,
			llm_model,
			COALESCE(structured_json, 'null'::jsonb),
			audited_at
		FROM edital_audits
		WHERE numero_controle_pncp = $1`,
		numeroControle,
	).Scan(
		&rec.NumeroControlePNCP,
		&rec.SourceDocType,
		&rec.SourceDocTitle,
		&rec.SourceURL,
		&rec.ContainerType,
		&rec.TotalPages,
		&rec.HasTRContent,
		&rec.FoundCount,
		&rec.Notice,
		&rec.FindingsJSON,
		&rec.ExtractionEngine,
		&rec.LLMModel,
		&rec.StructuredJSON,
		&rec.AuditedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get edital audit: %w", err)
	}
	return &rec, nil
}

// UpsertEditalAudit grava ou atualiza a auditoria de um edital no Postgres.
func (s *PostgresStore) UpsertEditalAudit(ctx context.Context, rec EditalAuditRecord) error {
	rec.NumeroControlePNCP = strings.TrimSpace(rec.NumeroControlePNCP)
	if rec.NumeroControlePNCP == "" {
		return errors.New("numero_controle_pncp obrigatorio")
	}
	if strings.TrimSpace(rec.ContainerType) == "" {
		rec.ContainerType = "pdf"
	}
	findingsJSON := rec.FindingsJSON
	if len(findingsJSON) == 0 {
		findingsJSON = []byte("[]")
	}

	var structuredParam *string
	if trimmed := strings.TrimSpace(string(rec.StructuredJSON)); trimmed != "" && trimmed != "null" {
		structuredParam = &trimmed
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO edital_audits (
			numero_controle_pncp,
			source_doc_type,
			source_doc_title,
			source_url,
			container_type,
			total_pages,
			has_tr_content,
			found_count,
			notice,
			findings_json,
			extraction_engine,
			llm_model,
			structured_json,
			audited_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12, $13::jsonb, NOW())
		ON CONFLICT (numero_controle_pncp) DO UPDATE SET
			source_doc_type   = EXCLUDED.source_doc_type,
			source_doc_title  = EXCLUDED.source_doc_title,
			source_url        = EXCLUDED.source_url,
			container_type    = EXCLUDED.container_type,
			total_pages       = EXCLUDED.total_pages,
			has_tr_content    = EXCLUDED.has_tr_content,
			found_count       = EXCLUDED.found_count,
			notice            = EXCLUDED.notice,
			findings_json     = EXCLUDED.findings_json,
			extraction_engine = EXCLUDED.extraction_engine,
			llm_model         = EXCLUDED.llm_model,
			structured_json   = EXCLUDED.structured_json,
			audited_at        = NOW()`,
		rec.NumeroControlePNCP,
		rec.SourceDocType,
		rec.SourceDocTitle,
		rec.SourceURL,
		rec.ContainerType,
		rec.TotalPages,
		rec.HasTRContent,
		rec.FoundCount,
		rec.Notice,
		string(findingsJSON),
		rec.ExtractionEngine,
		rec.LLMModel,
		structuredParam,
	)
	if err != nil {
		return fmt.Errorf("upsert edital audit: %w", err)
	}
	return nil
}
