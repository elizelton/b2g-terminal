package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const ceisUpsertBatchSize = 500

// CEISSanctionRecord representa uma sancao do CEIS persistida na tabela sancoes_ceis.
type CEISSanctionRecord struct {
	CNPJ             string     `json:"cnpj"`
	TipoSancao       string     `json:"tipo_sancao"`
	OrgaoSancionador string     `json:"orgao_sancionador"`
	DataInicio       time.Time  `json:"data_inicio"`
	DataFim          *time.Time `json:"data_fim,omitempty"`
}

type ceisRecordKey struct {
	cnpj       string
	tipoSancao string
	dataInicio string
}

// UpsertCEISSanctionsBatch faz upsert idempotente de sancoes CEIS em lotes de 500 registros por transacao.
func (p *PostgresStore) UpsertCEISSanctionsBatch(ctx context.Context, records []CEISSanctionRecord) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}

	deduped := make([]CEISSanctionRecord, 0, len(records))
	seen := make(map[ceisRecordKey]struct{}, len(records))
	for _, rec := range records {
		cnpj := strings.TrimSpace(rec.CNPJ)
		if cnpj == "" {
			continue
		}
		rec.CNPJ = cnpj
		rec.TipoSancao = strings.TrimSpace(rec.TipoSancao)
		rec.OrgaoSancionador = strings.TrimSpace(rec.OrgaoSancionador)
		k := ceisRecordKey{
			cnpj:       rec.CNPJ,
			tipoSancao: rec.TipoSancao,
			dataInicio: rec.DataInicio.Format("2006-01-02"),
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		deduped = append(deduped, rec)
	}
	if len(deduped) == 0 {
		return 0, nil
	}

	const query = `
		INSERT INTO sancoes_ceis (cnpj, tipo_sancao, orgao_sancionador, data_inicio, data_fim, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (cnpj, tipo_sancao, data_inicio) DO UPDATE SET
			orgao_sancionador = EXCLUDED.orgao_sancionador,
			data_fim = EXCLUDED.data_fim,
			updated_at = NOW()`

	upserted := 0
	for start := 0; start < len(deduped); start += ceisUpsertBatchSize {
		end := min(start+ceisUpsertBatchSize, len(deduped))
		chunk := deduped[start:end]

		tx, err := p.pool.Begin(ctx)
		if err != nil {
			return upserted, fmt.Errorf("begin tx ceis batch: %w", err)
		}

		batch := &pgx.Batch{}
		for _, rec := range chunk {
			batch.Queue(query, rec.CNPJ, rec.TipoSancao, rec.OrgaoSancionador, rec.DataInicio, rec.DataFim)
		}

		br := tx.SendBatch(ctx, batch)
		for range chunk {
			ct, execErr := br.Exec()
			if execErr != nil {
				_ = br.Close()
				_ = tx.Rollback(ctx)
				return upserted, fmt.Errorf("upsert ceis batch: %w", execErr)
			}
			upserted += int(ct.RowsAffected())
		}
		if err := br.Close(); err != nil {
			_ = tx.Rollback(ctx)
			return upserted, fmt.Errorf("close ceis batch: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return upserted, fmt.Errorf("commit ceis batch: %w", err)
		}
	}

	return upserted, nil
}

// QueryActiveCEISByCNPJs consulta sancoes CEIS vigentes agrupadas por CNPJ (14 digitos).
func (p *PostgresStore) QueryActiveCEISByCNPJs(ctx context.Context, cnpjs []string) (map[string][]CEISSanctionRecord, error) {
	out := make(map[string][]CEISSanctionRecord)
	if len(cnpjs) == 0 {
		return out, nil
	}

	cleanCNPJs := make([]string, 0, len(cnpjs))
	seen := make(map[string]struct{}, len(cnpjs))
	for _, raw := range cnpjs {
		c := strings.TrimSpace(raw)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		cleanCNPJs = append(cleanCNPJs, c)
	}
	if len(cleanCNPJs) == 0 {
		return out, nil
	}

	rows, err := p.pool.Query(ctx, `
		SELECT TRIM(cnpj), tipo_sancao, orgao_sancionador, data_inicio, data_fim
		FROM sancoes_ceis
		WHERE cnpj = ANY($1) AND (data_fim IS NULL OR data_fim >= CURRENT_DATE)
		ORDER BY data_inicio DESC`, cleanCNPJs)
	if err != nil {
		return nil, fmt.Errorf("query active ceis by cnpjs: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var rec CEISSanctionRecord
		if err := rows.Scan(&rec.CNPJ, &rec.TipoSancao, &rec.OrgaoSancionador, &rec.DataInicio, &rec.DataFim); err != nil {
			return nil, fmt.Errorf("scan ceis record: %w", err)
		}
		rec.CNPJ = strings.TrimSpace(rec.CNPJ)
		out[rec.CNPJ] = append(out[rec.CNPJ], rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows ceis: %w", err)
	}
	return out, nil
}
