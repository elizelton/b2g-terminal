-- 005_tenant_workspaces.sql
-- Configuracao de macrorregiao (UF + municipios IBGE) e nichos B2B habilitados por tenant.

CREATE TABLE IF NOT EXISTS tenant_workspaces (
    tenant_id      TEXT PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    region_name    TEXT NOT NULL DEFAULT 'Campos Gerais · PR',
    uf             TEXT NOT NULL DEFAULT 'PR',
    ibge_codes     TEXT[] NOT NULL DEFAULT '{}',
    enabled_niches TEXT[] NOT NULL DEFAULT '{}',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
