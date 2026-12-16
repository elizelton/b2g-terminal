CREATE TABLE IF NOT EXISTS pncp_edital_itens (
    item_key String,
    numero_controle_pncp String,
    numero_item UInt32,
    descricao String,
    material_ou_servico LowCardinality(String),
    codigo_catmat LowCardinality(String),
    unidade_medida LowCardinality(String),
    quantidade Float64,
    valor_unitario_estimado Float64,
    valor_total_estimado Float64,
    criterio_julgamento LowCardinality(String),
    uf LowCardinality(String),
    codigo_ibge FixedString(7),
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (numero_controle_pncp, numero_item, item_key);
