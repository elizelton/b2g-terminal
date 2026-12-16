-- 006_tender_decisions.sql
-- Esteira de decisao operacional da equipe por tenant (watching, bidding, won, discarded) + lance alvo e notas.

CREATE TABLE IF NOT EXISTS tenant_tender_decisions (
    tenant_id            TEXT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    numero_controle_pncp TEXT NOT NULL,
    status               TEXT NOT NULL CHECK (status IN ('watching', 'bidding', 'won', 'discarded')),
    target_bid_value     DOUBLE PRECISION NOT NULL DEFAULT 0,
    notes                TEXT NOT NULL DEFAULT '',
    updated_by           TEXT NOT NULL DEFAULT '',
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tenant_id, numero_controle_pncp)
);

CREATE INDEX IF NOT EXISTS idx_tender_decisions_tenant_status
    ON tenant_tender_decisions (tenant_id, status, updated_at DESC);
