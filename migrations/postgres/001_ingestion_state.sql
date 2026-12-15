CREATE TABLE IF NOT EXISTS orgaos (
    cnpj CHAR(14) PRIMARY KEY,
    razao_social TEXT NOT NULL,
    uf CHAR(2) NOT NULL,
    codigo_ibge CHAR(7) NOT NULL,
    municipio_nome TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ingestion_checkpoints (
    source TEXT NOT NULL,
    scope_key TEXT NOT NULL,
    last_window_end TEXT NOT NULL,
    records_ingested BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (source, scope_key)
);
