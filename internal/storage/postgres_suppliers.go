package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SupplierProfileRecord representa o cache persistente de perfil cadastral e QSA no Postgres.
type SupplierProfileRecord struct {
	CNPJ                string    `json:"cnpj"`
	RazaoSocial         string    `json:"razao_social"`
	Porte               string    `json:"porte"`
	Municipio           string    `json:"municipio"`
	UF                  string    `json:"uf"`
	CapitalSocial       float64   `json:"capital_social"`
	DataInicioAtividade string    `json:"data_inicio_atividade"`
	CNAEPrincipal       string    `json:"cnae_principal"`
	SituacaoCadastral   string    `json:"situacao_cadastral"`
	SociosJSON          []byte    `json:"socios_json"`
	Source              string    `json:"source"`
	FetchedAt           time.Time `json:"fetched_at"`
}

// GetSupplierProfile busca um perfil de fornecedor no Postgres. Retorna (nil, nil) em pgx.ErrNoRows.
func (s *PostgresStore) GetSupplierProfile(ctx context.Context, cnpj string) (*SupplierProfileRecord, error) {
	cnpj = strings.TrimSpace(cnpj)
	if cnpj == "" {
		return nil, errors.New("cnpj obrigatorio")
	}

	var rec SupplierProfileRecord
	err := s.pool.QueryRow(ctx, `
		SELECT
			cnpj,
			razao_social,
			porte,
			municipio,
			uf,
			capital_social,
			data_inicio_atividade,
			cnae_principal,
			situacao_cadastral,
			socios_json,
			source,
			fetched_at
		FROM supplier_profiles
		WHERE cnpj = $1`,
		cnpj,
	).Scan(
		&rec.CNPJ,
		&rec.RazaoSocial,
		&rec.Porte,
		&rec.Municipio,
		&rec.UF,
		&rec.CapitalSocial,
		&rec.DataInicioAtividade,
		&rec.CNAEPrincipal,
		&rec.SituacaoCadastral,
		&rec.SociosJSON,
		&rec.Source,
		&rec.FetchedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get supplier profile: %w", err)
	}
	return &rec, nil
}

// UpsertSupplierProfile grava ou atualiza um perfil de fornecedor no Postgres.
func (s *PostgresStore) UpsertSupplierProfile(ctx context.Context, rec SupplierProfileRecord) error {
	rec.CNPJ = strings.TrimSpace(rec.CNPJ)
	if rec.CNPJ == "" {
		return errors.New("cnpj obrigatorio")
	}
	if strings.TrimSpace(rec.Source) == "" {
		rec.Source = "brasilapi"
	}
	sociosJSON := rec.SociosJSON
	if len(sociosJSON) == 0 {
		sociosJSON = []byte("[]")
	}
	fetchedAt := rec.FetchedAt
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO supplier_profiles (
			cnpj,
			razao_social,
			porte,
			municipio,
			uf,
			capital_social,
			data_inicio_atividade,
			cnae_principal,
			situacao_cadastral,
			socios_json,
			source,
			fetched_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, $12)
		ON CONFLICT (cnpj) DO UPDATE SET
			razao_social          = EXCLUDED.razao_social,
			porte                 = EXCLUDED.porte,
			municipio             = EXCLUDED.municipio,
			uf                    = EXCLUDED.uf,
			capital_social        = EXCLUDED.capital_social,
			data_inicio_atividade = EXCLUDED.data_inicio_atividade,
			cnae_principal        = EXCLUDED.cnae_principal,
			situacao_cadastral    = EXCLUDED.situacao_cadastral,
			socios_json           = EXCLUDED.socios_json,
			source                = EXCLUDED.source,
			fetched_at            = EXCLUDED.fetched_at`,
		rec.CNPJ,
		rec.RazaoSocial,
		rec.Porte,
		rec.Municipio,
		rec.UF,
		rec.CapitalSocial,
		rec.DataInicioAtividade,
		rec.CNAEPrincipal,
		rec.SituacaoCadastral,
		string(sociosJSON),
		rec.Source,
		fetchedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert supplier profile: %w", err)
	}
	return nil
}
