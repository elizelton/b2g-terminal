CREATE TABLE IF NOT EXISTS fiscal_indicadores_municipais (
    codigo_ibge FixedString(7),
    uf LowCardinality(String),
    municipio_nome String,
    exercicio UInt16,
    periodo UInt8,
    receita_corrente_liquida Float64,
    restos_a_pagar_processados Float64,
    disponibilidade_caixa_liquida Float64,
    despesa_pessoal_pct Float64,
    capag_nota LowCardinality(String),
    populacao UInt64,
    pib_per_capita Float64,
    ingested_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(ingested_at)
ORDER BY (uf, codigo_ibge, exercicio, periodo);

CREATE TABLE IF NOT EXISTS orgaos_score_fiscal (
    codigo_ibge FixedString(7),
    uf LowCardinality(String),
    municipio_nome String,
    exercicio UInt16,
    periodo UInt8,
    formula_version LowCardinality(String),
    score Float64,
    faixa_risco LowCardinality(String),
    capag_nota LowCardinality(String),
    rap_sobre_rcl_pct Float64,
    cobertura_caixa Float64,
    despesa_pessoal_pct Float64,
    populacao UInt64,
    pib_per_capita Float64,
    fatores_json String,
    calculated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(calculated_at)
ORDER BY (codigo_ibge, formula_version);
