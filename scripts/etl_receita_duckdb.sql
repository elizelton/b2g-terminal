-- ETL Out-of-Core da Receita Federal (~60M CNPJs) calibrado para VPS 1 vCPU / 3.8 GiB RAM.
-- Execucao: duckdb < scripts/etl_receita_duckdb.sql
-- Filtra apenas empresas ativas e exporta CSV/Parquet compactado para carga incremental no Postgres.

PRAGMA memory_limit='1200MB';
PRAGMA threads=1;
PRAGMA temp_directory='/tmp/duckdb';

-- Exemplo de transformacao streaming sobre dumps extraidos da Receita Federal (Empresas + Estabelecimentos):
-- COPY (
--   SELECT
--     LPAD(e.cnpj_basico, 8, '0') || LPAD(est.cnpj_ordem, 4, '0') || LPAD(est.cnpj_dv, 2, '0') AS cnpj,
--     TRIM(e.razao_social) AS razao_social,
--     CASE e.porte_empresa WHEN '01' THEN 'ME' WHEN '03' THEN 'EPP' ELSE 'DEMAIS' END AS porte,
--     TRIM(est.cnae_fiscal_principal) AS cnae_principal,
--     UPPER(TRIM(est.uf)) AS uf,
--     LPAD(TRIM(est.municipio_ibge), 7, '0') AS codigo_ibge,
--     TRY_CAST(REPLACE(e.capital_social, ',', '.') AS DOUBLE) AS capital_social,
--     CASE est.situacao_cadastral WHEN '02' THEN 'ATIVA' ELSE 'INATIVA' END AS situacao_cadastral
--   FROM read_csv_auto('/tmp/receita/EMPRECSV*.csv', delim=';', header=false) e
--   JOIN read_csv_auto('/tmp/receita/ESTABELE*.csv', delim=';', header=false) est
--     ON e.cnpj_basico = est.cnpj_basico
--   WHERE est.situacao_cadastral = '02'
-- ) TO '/tmp/receita/fornecedores_ativos.csv' (HEADER, DELIMITER ',');
