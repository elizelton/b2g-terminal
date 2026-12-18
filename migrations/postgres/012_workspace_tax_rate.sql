-- 012_workspace_tax_rate.sql
-- Adiciona aliquota padrao de imposto/Simples Nacional (%) no workspace do tenant para simulacao de margem.

ALTER TABLE tenant_workspaces
  ADD COLUMN IF NOT EXISTS tax_rate_pct DOUBLE PRECISION NOT NULL DEFAULT 6.0;
