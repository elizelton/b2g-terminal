-- 008_supplier_profiles.sql
-- Cache persistente de perfis de fornecedores consultados via BrasilAPI / Minha Receita (QSA e porte).

CREATE TABLE IF NOT EXISTS supplier_profiles (
    cnpj TEXT PRIMARY KEY,
    razao_social TEXT NOT NULL DEFAULT '',
    porte TEXT NOT NULL DEFAULT '',
    municipio TEXT NOT NULL DEFAULT '',
    uf TEXT NOT NULL DEFAULT '',
    capital_social DOUBLE PRECISION NOT NULL DEFAULT 0,
    data_inicio_atividade TEXT NOT NULL DEFAULT '',
    cnae_principal TEXT NOT NULL DEFAULT '',
    situacao_cadastral TEXT NOT NULL DEFAULT '',
    socios_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    source TEXT NOT NULL DEFAULT 'brasilapi',
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
