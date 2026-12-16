ALTER TABLE pncp_edital_itens ADD COLUMN IF NOT EXISTS tipo_beneficio_nome LowCardinality(String) DEFAULT '';
ALTER TABLE pncp_edital_itens ADD COLUMN IF NOT EXISTS is_me_epp_exclusivo UInt8 DEFAULT 0;
ALTER TABLE pncp_edital_itens ADD COLUMN IF NOT EXISTS is_cota_reservada UInt8 DEFAULT 0;
ALTER TABLE pncp_edital_itens ADD COLUMN IF NOT EXISTS orcamento_sigiloso UInt8 DEFAULT 0;
