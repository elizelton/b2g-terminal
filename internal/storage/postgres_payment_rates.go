package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PaymentRateRecord representa o cache persistente da taxa de pagamento SICONFI RREO no Postgres.
type PaymentRateRecord struct {
	CodigoIBGE            string    `json:"codigo_ibge"`
	Ano                   int       `json:"ano"`
	Bimestre              int       `json:"bimestre"`
	DespesasEmpenhadas    float64   `json:"despesas_empenhadas"`
	DespesasLiquidadas    float64   `json:"despesas_liquidadas"`
	DespesasPagas         float64   `json:"despesas_pagas"`
	PctPagoSobreLiquidado float64   `json:"pct_pago_sobre_liquidado"`
	FetchedAt             time.Time `json:"fetched_at"`
}

// GetPaymentRate busca a taxa de pagamento SICONFI de um municipio no Postgres. Retorna (nil, nil) em pgx.ErrNoRows.
func (s *PostgresStore) GetPaymentRate(ctx context.Context, codigoIBGE string) (*PaymentRateRecord, error) {
	ibge := strings.TrimSpace(codigoIBGE)
	if ibge == "" {
		return nil, errors.New("codigo_ibge obrigatorio")
	}

	var rec PaymentRateRecord
	err := s.pool.QueryRow(ctx, `
		SELECT
			TRIM(codigo_ibge),
			ano,
			bimestre,
			despesas_empenhadas,
			despesas_liquidadas,
			despesas_pagas,
			pct_pago_sobre_liquidado,
			fetched_at
		FROM siconfi_payment_rates
		WHERE codigo_ibge = $1`,
		ibge,
	).Scan(
		&rec.CodigoIBGE,
		&rec.Ano,
		&rec.Bimestre,
		&rec.DespesasEmpenhadas,
		&rec.DespesasLiquidadas,
		&rec.DespesasPagas,
		&rec.PctPagoSobreLiquidado,
		&rec.FetchedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get payment rate: %w", err)
	}
	rec.CodigoIBGE = strings.TrimSpace(rec.CodigoIBGE)
	return &rec, nil
}

// UpsertPaymentRate grava ou atualiza a taxa de pagamento SICONFI de um municipio no Postgres.
func (s *PostgresStore) UpsertPaymentRate(ctx context.Context, rec PaymentRateRecord) error {
	rec.CodigoIBGE = strings.TrimSpace(rec.CodigoIBGE)
	if rec.CodigoIBGE == "" {
		return errors.New("codigo_ibge obrigatorio")
	}
	fetchedAt := rec.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO siconfi_payment_rates (
			codigo_ibge,
			ano,
			bimestre,
			despesas_empenhadas,
			despesas_liquidadas,
			despesas_pagas,
			pct_pago_sobre_liquidado,
			fetched_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (codigo_ibge) DO UPDATE SET
			ano                      = EXCLUDED.ano,
			bimestre                 = EXCLUDED.bimestre,
			despesas_empenhadas      = EXCLUDED.despesas_empenhadas,
			despesas_liquidadas      = EXCLUDED.despesas_liquidadas,
			despesas_pagas           = EXCLUDED.despesas_pagas,
			pct_pago_sobre_liquidado = EXCLUDED.pct_pago_sobre_liquidado,
			fetched_at               = EXCLUDED.fetched_at`,
		rec.CodigoIBGE,
		rec.Ano,
		rec.Bimestre,
		rec.DespesasEmpenhadas,
		rec.DespesasLiquidadas,
		rec.DespesasPagas,
		rec.PctPagoSobreLiquidado,
		fetchedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert payment rate: %w", err)
	}
	return nil
}
