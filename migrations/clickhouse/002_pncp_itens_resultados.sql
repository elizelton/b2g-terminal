CREATE TABLE IF NOT EXISTS pncp_itens_resultados (
    item_key String,
    numero_controle_pncp String,
    orgao_cnpj FixedString(14),
    uf LowCardinality(String),
    codigo_ibge FixedString(7),
    numero_item UInt32,
    codigo_catmat LowCardinality(String),
    descricao String,
    unidade_medida LowCardinality(String),
    cnpj_vencedor FixedString(14),
    razao_social_vencedor String,
    porte_vencedor LowCardinality(String),
    is_me_epp UInt8,
    quantidade_homologada Float64,
    valor_unitario_estimado Float64,
    valor_unitario_homologado Float64,
    valor_total_homologado Float64,
    data_resultado DateTime64(3, 'UTC'),
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
PARTITION BY toYYYYMM(data_resultado)
ORDER BY (uf, codigo_catmat, cnpj_vencedor, data_resultado, item_key);
