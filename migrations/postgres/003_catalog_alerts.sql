CREATE TABLE IF NOT EXISTS tenant_catalog_skus (
    tenant_id TEXT NOT NULL,
    sku_code TEXT NOT NULL,
    codigo_catmat TEXT NOT NULL DEFAULT '',
    ncm CHAR(8) NOT NULL DEFAULT '00000000',
    descricao_norm TEXT NOT NULL,
    custo_unitario DOUBLE PRECISION NOT NULL,
    margem_minima_pct DOUBLE PRECISION NOT NULL DEFAULT 15.0,
    min_score_fiscal DOUBLE PRECISION NOT NULL DEFAULT 50.0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, sku_code)
);

CREATE INDEX IF NOT EXISTS idx_tenant_catalog_catmat ON tenant_catalog_skus (codigo_catmat);

CREATE TABLE IF NOT EXISTS opportunity_alerts (
    alert_key TEXT PRIMARY KEY,
    tenant_id TEXT NOT NULL,
    sku_code TEXT NOT NULL,
    numero_controle_pncp TEXT NOT NULL,
    numero_item INT NOT NULL,
    uf CHAR(2) NOT NULL,
    codigo_ibge CHAR(7) NOT NULL,
    descricao_item TEXT NOT NULL,
    preco_referencia DOUBLE PRECISION NOT NULL,
    custo_unitario DOUBLE PRECISION NOT NULL,
    margem_estimada_pct DOUBLE PRECISION NOT NULL,
    score_fiscal DOUBLE PRECISION NOT NULL,
    faixa_risco TEXT NOT NULL,
    motivo_match TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_opportunity_alerts_tenant ON opportunity_alerts (tenant_id, created_at DESC);
