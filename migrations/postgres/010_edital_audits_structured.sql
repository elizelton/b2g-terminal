-- 010_edital_audits_structured.sql
-- Adiciona metadados de engine de extracao, modelo LLM e resumo estruturado na auditoria de editais.

ALTER TABLE edital_audits
    ADD COLUMN IF NOT EXISTS extraction_engine TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS llm_model TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS structured_json JSONB;
