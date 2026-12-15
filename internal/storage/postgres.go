package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OrgaoRecord representa o cadastro minimo de um orgao publico no Postgres.
type OrgaoRecord struct {
	CNPJ          string
	RazaoSocial   string
	UF            string
	CodigoIBGE    string
	MunicipioNome string
}

// PostgresStore gerencia estado transacional, catalogo de orgaos e checkpoints.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool new: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) Close() {
	s.pool.Close()
}

func (s *PostgresStore) Exec(ctx context.Context, sql string) error {
	_, err := s.pool.Exec(ctx, sql)
	return err
}

// UpsertOrgaosBatch faz upsert idempotente de orgaos em batch (ON CONFLICT DO UPDATE).
func (s *PostgresStore) UpsertOrgaosBatch(ctx context.Context, items []OrgaoRecord) error {
	if len(items) == 0 {
		return nil
	}

	// Deduplica por CNPJ dentro do mesmo batch para evitar conflitos redundantes.
	unique := make(map[string]OrgaoRecord, len(items))
	for _, it := range items {
		unique[it.CNPJ] = it
	}

	batch := &pgx.Batch{}
	const query = `
		INSERT INTO orgaos (cnpj, razao_social, uf, codigo_ibge, municipio_nome, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (cnpj) DO UPDATE SET
			razao_social = EXCLUDED.razao_social,
			uf = EXCLUDED.uf,
			codigo_ibge = EXCLUDED.codigo_ibge,
			municipio_nome = EXCLUDED.municipio_nome,
			updated_at = NOW()`

	for _, it := range unique {
		batch.Queue(query, it.CNPJ, it.RazaoSocial, it.UF, it.CodigoIBGE, it.MunicipioNome)
	}

	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()

	for range unique {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("upsert orgao batch: %w", err)
		}
	}
	return nil
}

// CountOrgaos retorna a contagem atual de orgaos unicos cadastrados.
func (s *PostgresStore) CountOrgaos(ctx context.Context) (int, error) {
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orgaos`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}
