package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// FornecedorRecord representa os dados cadastrais da Receita Federal enriquecidos.
type FornecedorRecord struct {
	CNPJ              string  `json:"cnpj"`
	RazaoSocial       string  `json:"razao_social"`
	Porte             string  `json:"porte"`
	CNAEPrincipal     string  `json:"cnae_principal"`
	UF                string  `json:"uf"`
	CodigoIBGE        string  `json:"codigo_ibge"`
	CapitalSocial     float64 `json:"capital_social"`
	SituacaoCadastral string  `json:"situacao_cadastral"`
}

// SancaoCEISRecord representa uma sancao ativa/historica no CEIS/CNEP (CGU).
type SancaoCEISRecord struct {
	CNPJ             string     `json:"cnpj"`
	TipoSancao       string     `json:"tipo_sancao"`
	OrgaoSancionador string     `json:"orgao_sancionador"`
	DataInicio       time.Time  `json:"data_inicio"`
	DataFim          *time.Time `json:"data_fim,omitempty"`
}

// FornecedorProfile agrega cadastro Receita Federal + lista de sancoes CEIS.
type FornecedorProfile struct {
	Found      bool               `json:"found"`
	Cadastro   *FornecedorRecord  `json:"cadastro,omitempty"`
	Sancoes    []SancaoCEISRecord `json:"sancoes_ceis"`
	TemSancao  bool               `json:"tem_sancao"`
}

func (s *PostgresStore) UpsertFornecedoresBatch(ctx context.Context, items []FornecedorRecord) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	const query = `
		INSERT INTO fornecedores (
			cnpj, razao_social, porte, cnae_principal, uf, codigo_ibge, capital_social, situacao_cadastral, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (cnpj) DO UPDATE SET
			razao_social = EXCLUDED.razao_social,
			porte = EXCLUDED.porte,
			cnae_principal = EXCLUDED.cnae_principal,
			uf = EXCLUDED.uf,
			codigo_ibge = EXCLUDED.codigo_ibge,
			capital_social = EXCLUDED.capital_social,
			situacao_cadastral = EXCLUDED.situacao_cadastral,
			updated_at = NOW()`

	for _, it := range items {
		batch.Queue(query, it.CNPJ, it.RazaoSocial, it.Porte, it.CNAEPrincipal, it.UF, it.CodigoIBGE, it.CapitalSocial, it.SituacaoCadastral)
	}

	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range items {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("upsert fornecedor: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) UpsertSancoesCEISBatch(ctx context.Context, items []SancaoCEISRecord) error {
	if len(items) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	const query = `
		INSERT INTO sancoes_ceis (cnpj, tipo_sancao, orgao_sancionador, data_inicio, data_fim, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (cnpj, tipo_sancao, data_inicio) DO UPDATE SET
			orgao_sancionador = EXCLUDED.orgao_sancionador,
			data_fim = EXCLUDED.data_fim,
			updated_at = NOW()`

	for _, it := range items {
		batch.Queue(query, it.CNPJ, it.TipoSancao, it.OrgaoSancionador, it.DataInicio, it.DataFim)
	}

	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range items {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("upsert sancao ceis: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) GetFornecedorProfile(ctx context.Context, cnpj string) (FornecedorProfile, error) {
	prof := FornecedorProfile{Sancoes: []SancaoCEISRecord{}}

	var rec FornecedorRecord
	err := s.pool.QueryRow(ctx, `
		SELECT cnpj, razao_social, porte, cnae_principal, uf, codigo_ibge, capital_social, situacao_cadastral
		FROM fornecedores WHERE cnpj = $1`, cnpj).Scan(
		&rec.CNPJ, &rec.RazaoSocial, &rec.Porte, &rec.CNAEPrincipal,
		&rec.UF, &rec.CodigoIBGE, &rec.CapitalSocial, &rec.SituacaoCadastral,
	)
	if err == nil {
		prof.Found = true
		prof.Cadastro = &rec
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return prof, fmt.Errorf("query fornecedor: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT cnpj, tipo_sancao, orgao_sancionador, data_inicio, data_fim
		FROM sancoes_ceis WHERE cnpj = $1 ORDER BY data_inicio DESC`, cnpj)
	if err != nil {
		return prof, fmt.Errorf("query sancoes_ceis: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var sc SancaoCEISRecord
		if err := rows.Scan(&sc.CNPJ, &sc.TipoSancao, &sc.OrgaoSancionador, &sc.DataInicio, &sc.DataFim); err != nil {
			return prof, fmt.Errorf("scan sancao: %w", err)
		}
		prof.Sancoes = append(prof.Sancoes, sc)
	}
	prof.TemSancao = len(prof.Sancoes) > 0
	return prof, rows.Err()
}
