-- 007_edital_audits.sql
-- Cache persistente de auditoria de editais (extracao de Trava-Negocios de PDF/ZIP do PNCP).

CREATE TABLE IF NOT EXISTS edital_audits (
    numero_controle_pncp TEXT PRIMARY KEY,
    source_doc_type TEXT NOT NULL DEFAULT '',
    source_doc_title TEXT NOT NULL DEFAULT '',
    source_url TEXT NOT NULL DEFAULT '',
    container_type TEXT NOT NULL DEFAULT 'pdf',
    total_pages INT NOT NULL DEFAULT 0,
    has_tr_content BOOLEAN NOT NULL DEFAULT FALSE,
    found_count INT NOT NULL DEFAULT 0,
    notice TEXT NOT NULL DEFAULT '',
    findings_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    audited_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
