CREATE TABLE IF NOT EXISTS fornecedores (
    cnpj CHAR(14) PRIMARY KEY,
    razao_social TEXT NOT NULL,
    porte TEXT NOT NULL DEFAULT 'DEMAIS',
    cnae_principal TEXT NOT NULL DEFAULT '',
    uf CHAR(2) NOT NULL DEFAULT 'BR',
    codigo_ibge CHAR(7) NOT NULL DEFAULT '0000000',
    capital_social DOUBLE PRECISION NOT NULL DEFAULT 0,
    situacao_cadastral TEXT NOT NULL DEFAULT 'ATIVA',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sancoes_ceis (
    cnpj CHAR(14) NOT NULL,
    tipo_sancao TEXT NOT NULL,
    orgao_sancionador TEXT NOT NULL,
    data_inicio DATE NOT NULL,
    data_fim DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (cnpj, tipo_sancao, data_inicio)
);

CREATE INDEX IF NOT EXISTS idx_sancoes_ceis_cnpj ON sancoes_ceis (cnpj);
