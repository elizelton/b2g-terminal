-- 011_tender_decisions_simulation_checklist.sql
-- Adiciona persistencia opcional de simulacao financeira e checklist de habilitacao por decisao.

ALTER TABLE tenant_tender_decisions
  ADD COLUMN IF NOT EXISTS simulation_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS checklist_json JSONB NOT NULL DEFAULT '[]'::jsonb;
