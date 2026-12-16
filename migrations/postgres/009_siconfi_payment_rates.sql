-- 009_siconfi_payment_rates.sql
-- Cache persistente da taxa real de pagamento sobre despesas liquidadas (SICONFI RREO Anexo 01).

CREATE TABLE IF NOT EXISTS siconfi_payment_rates (
    codigo_ibge CHAR(7) PRIMARY KEY,
    ano INT NOT NULL,
    bimestre INT NOT NULL,
    despesas_empenhadas DOUBLE PRECISION NOT NULL DEFAULT 0,
    despesas_liquidadas DOUBLE PRECISION NOT NULL DEFAULT 0,
    despesas_pagas DOUBLE PRECISION NOT NULL DEFAULT 0,
    pct_pago_sobre_liquidado DOUBLE PRECISION NOT NULL DEFAULT 0,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
