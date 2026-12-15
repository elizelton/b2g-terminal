package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// CatalogSKU representa um produto do cliente (tenant) com custo, margem minima e filtro fiscal.
type CatalogSKU struct {
	TenantID        string  `json:"tenant_id"`
	SKUCode         string  `json:"sku_code"`
	CodigoCATMAT    string  `json:"codigo_catmat"`
	NCM             string  `json:"ncm"`
	DescricaoNorm   string  `json:"descricao_norm"`
	CustoUnitario   float64 `json:"custo_unitario"`
	MargemMinimaPct float64 `json:"margem_minima_pct"`
	MinScoreFiscal  float64 `json:"min_score_fiscal"`
}

// OpportunityAlert representa um alerta qualificado (Edital x Margem x Score Fiscal).
type OpportunityAlert struct {
	AlertKey           string    `json:"alert_key"`
	TenantID           string    `json:"tenant_id"`
	SKUCode            string    `json:"sku_code"`
	NumeroControlePNCP string    `json:"numero_controle_pncp"`
	NumeroItem         int       `json:"numero_item"`
	UF                 string    `json:"uf"`
	CodigoIBGE         string    `json:"codigo_ibge"`
	DescricaoItem      string    `json:"descricao_item"`
	PrecoReferencia    float64   `json:"preco_referencia"`
	CustoUnitario      float64   `json:"custo_unitario"`
	MargemEstimadaPct  float64   `json:"margem_estimada_pct"`
	ScoreFiscal        float64   `json:"score_fiscal"`
	FaixaRisco         string    `json:"faixa_risco"`
	MotivoMatch        string    `json:"motivo_match"`
	CreatedAt          time.Time `json:"created_at"`
}

func (s *PostgresStore) UpsertCatalogSKUsBatch(ctx context.Context, items []CatalogSKU) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	const query = `
		INSERT INTO tenant_catalog_skus (
			tenant_id, sku_code, codigo_catmat, ncm, descricao_norm,
			custo_unitario, margem_minima_pct, min_score_fiscal, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (tenant_id, sku_code) DO UPDATE SET
			codigo_catmat = EXCLUDED.codigo_catmat,
			ncm = EXCLUDED.ncm,
			descricao_norm = EXCLUDED.descricao_norm,
			custo_unitario = EXCLUDED.custo_unitario,
			margem_minima_pct = EXCLUDED.margem_minima_pct,
			min_score_fiscal = EXCLUDED.min_score_fiscal,
			updated_at = NOW()`

	for _, it := range items {
		ncm := it.NCM
		if len(ncm) != 8 {
			ncm = "00000000"
		}
		batch.Queue(query, it.TenantID, it.SKUCode, it.CodigoCATMAT, ncm, it.DescricaoNorm, it.CustoUnitario, it.MargemMinimaPct, it.MinScoreFiscal)
	}

	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range items {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("upsert catalog sku: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) ListCatalogSKUs(ctx context.Context, tenantID string) ([]CatalogSKU, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT tenant_id, sku_code, codigo_catmat, ncm, descricao_norm,
		       custo_unitario, margem_minima_pct, min_score_fiscal
		FROM tenant_catalog_skus
		WHERE ($1 = '' OR tenant_id = $1)
		ORDER BY tenant_id, sku_code`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list catalog skus: %w", err)
	}
	defer rows.Close()

	var out []CatalogSKU
	for rows.Next() {
		var sku CatalogSKU
		if err := rows.Scan(
			&sku.TenantID, &sku.SKUCode, &sku.CodigoCATMAT, &sku.NCM, &sku.DescricaoNorm,
			&sku.CustoUnitario, &sku.MargemMinimaPct, &sku.MinScoreFiscal,
		); err != nil {
			return nil, err
		}
		out = append(out, sku)
	}
	return out, rows.Err()
}

// InsertOpportunityAlertsBatch persiste alertas qualificados de forma idempotente (ON CONFLICT DO NOTHING).
func (s *PostgresStore) InsertOpportunityAlertsBatch(ctx context.Context, alerts []OpportunityAlert) (int, error) {
	if len(alerts) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	const query = `
		INSERT INTO opportunity_alerts (
			alert_key, tenant_id, sku_code, numero_controle_pncp, numero_item,
			uf, codigo_ibge, descricao_item, preco_referencia, custo_unitario,
			margem_estimada_pct, score_fiscal, faixa_risco, motivo_match, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
		ON CONFLICT (alert_key) DO NOTHING`

	for _, a := range alerts {
		batch.Queue(query,
			a.AlertKey, a.TenantID, a.SKUCode, a.NumeroControlePNCP, a.NumeroItem,
			a.UF, a.CodigoIBGE, a.DescricaoItem, a.PrecoReferencia, a.CustoUnitario,
			a.MargemEstimadaPct, a.ScoreFiscal, a.FaixaRisco, a.MotivoMatch,
		)
	}

	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()

	inserted := 0
	for range alerts {
		ct, err := br.Exec()
		if err != nil {
			return inserted, fmt.Errorf("insert opportunity alert: %w", err)
		}
		inserted += int(ct.RowsAffected())
	}
	return inserted, nil
}

func (s *PostgresStore) ListOpportunityAlerts(ctx context.Context, tenantID string, limit int) ([]OpportunityAlert, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT alert_key, tenant_id, sku_code, numero_controle_pncp, numero_item,
		       uf, codigo_ibge, descricao_item, preco_referencia, custo_unitario,
		       margem_estimada_pct, score_fiscal, faixa_risco, motivo_match, created_at
		FROM opportunity_alerts
		WHERE tenant_id = $1
		ORDER BY margem_estimada_pct DESC, score_fiscal DESC, created_at DESC
		LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("list opportunity alerts: %w", err)
	}
	defer rows.Close()

	out := []OpportunityAlert{}
	for rows.Next() {
		var a OpportunityAlert
		if err := rows.Scan(
			&a.AlertKey, &a.TenantID, &a.SKUCode, &a.NumeroControlePNCP, &a.NumeroItem,
			&a.UF, &a.CodigoIBGE, &a.DescricaoItem, &a.PrecoReferencia, &a.CustoUnitario,
			&a.MargemEstimadaPct, &a.ScoreFiscal, &a.FaixaRisco, &a.MotivoMatch, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
