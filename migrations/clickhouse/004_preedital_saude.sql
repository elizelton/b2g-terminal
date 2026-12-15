CREATE TABLE IF NOT EXISTS pncp_contratos (
    numero_controle_contrato String,
    orgao_cnpj FixedString(14),
    orgao_razao_social String,
    uf LowCardinality(String),
    codigo_ibge FixedString(7),
    cnpj_fornecedor FixedString(14),
    razao_social_fornecedor String,
    objeto String,
    valor_global Float64,
    data_vigencia_inicio Date,
    data_vigencia_fim Date,
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (uf, codigo_ibge, data_vigencia_fim, numero_controle_contrato);

CREATE TABLE IF NOT EXISTS pca_demandas (
    pca_key String,
    orgao_cnpj FixedString(14),
    uf LowCardinality(String),
    codigo_ibge FixedString(7),
    ano_pca UInt16,
    codigo_catmat LowCardinality(String),
    descricao String,
    valor_estimado Float64,
    data_desejada Date,
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (uf, ano_pca, codigo_catmat, pca_key);

CREATE TABLE IF NOT EXISTS cmed_precos_teto (
    codigo_catmat LowCardinality(String),
    principio_ativo String,
    apresentacao String,
    pmvg_teto Float64,
    icms_aliquota Float64,
    vigencia_mes LowCardinality(String),
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (codigo_catmat, icms_aliquota);

CREATE TABLE IF NOT EXISTS cnes_infraestrutura (
    codigo_ibge FixedString(7),
    uf LowCardinality(String),
    municipio_nome String,
    total_estabelecimentos UInt32,
    total_leitos_sus UInt32,
    total_ubs UInt32,
    equipamentos_diagnostico UInt32,
    competencia LowCardinality(String),
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (codigo_ibge, competencia);
