CREATE TABLE IF NOT EXISTS pncp_contratacoes (
    numero_controle_pncp String,
    orgao_cnpj FixedString(14),
    orgao_razao_social String,
    uf LowCardinality(String),
    codigo_ibge FixedString(7),
    municipio_nome String,
    ano_compra UInt16,
    modalidade_id UInt16,
    modalidade_nome LowCardinality(String),
    situacao_nome LowCardinality(String),
    objeto_compra String,
    valor_total_estimado Float64,
    valor_total_homologado Float64,
    data_publicacao DateTime64(3, 'UTC'),
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
PARTITION BY toYYYYMM(data_publicacao)
ORDER BY (uf, codigo_ibge, data_publicacao, numero_controle_pncp);
