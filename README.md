# B2G Intelligence Terminal

Terminal B2B de Inteligência, Precificação e Risco Fiscal para vendas ao governo brasileiro (**B2G — Business-to-Government**), construído sob arquitetura orientada a eventos (**Go + Redpanda + Temporal + ClickHouse + PostgreSQL + DuckDB**) operando com alta vazão em **1 VPS enxuta de 1 vCPU / 3.8 GiB RAM**.

---

## Arquitetura & Pilares de Produto (Pirâmide de Minto)
- **Pilar A — Demanda Qualificada & Pré-Edital:** ingestão contínua do PNCP, normalização de catálogo/SKUs, radar de contratos vencendo (60–120d) com detecção de **Contratos Órfãos (CEIS)** e emissão de alertas em `alerts.match`.
- **Pilar B — Inteligência de Preço & Concorrência:** histórico real de preços homologados (`p25 / mediana / p75` no ClickHouse), enriquecimento de fornecedores da Receita Federal (porte **ME/EPP** via DuckDB out-of-core) e alertas de sanção **CEIS/CNEP**.
- **Pilar C — Score Determinístico de Liquidez Municipal:** auditoria contábil automatizada (SICONFI/CAPAG/IBGE) com nota versionada `v1.0` (0–100), 4 fatores explicáveis e eventos em `enriched.orgaos.fiscal`.
- **Vertical Cunha (Saúde/Hospitalar):** comparativo automático contra teto legal **CMED (PMVG ANVISA)** e capacidade instalada **CNES (leitos SUS / UBS)**.

---

## Benchmarks Reais em Hardware Enxuto (VPS Debian 13 · 1 vCPU · 3.8 GiB RAM)

| Métrica | Resultado Real Medido | Meta |
| :--- | :--- | :--- |
| **Stack completa (9 containers em produção/dev)** | **`1.06 GiB` RAM** (`2.6 GiB` livres) | `< 2.5 GiB` |
| **Serviço `b2g-api` (API híbrida + UI embutida)** | **`4.9 MiB` RAM** (`0.00% CPU` idle) | `< 64 MiB` |
| **Curva de Preço OLAP (`p25/p50/p75`, ClickHouse)** | **`2.7 – 9.1 ms`** | `< 50 ms` |
| **Raio-X Híbrido (ClickHouse + Postgres + CEIS)** | **`4.8 – 18.7 ms`** | `< 50 ms` |
| **Score Fiscal Auditável (`v1.0`, SICONFI/CAPAG)** | **`3.7 – 5.5 ms`** | `< 50 ms` |
| **Radar Pré-Edital (Contrato Órfão CEIS) & CMED/CNES** | **`7.2 – 7.8 ms`** | `< 50 ms` |
| **Idempotência E2E (reprocessamento 2x + DLQ)** | **Zero duplicação (`ReplacingMergeTree` + `ON CONFLICT`)** | `100%` |

---

## Endpoints da API (`cmd/b2g-api`)
- `GET /` — Interface Web autoexplicativa do **B2G Intelligence Terminal** (embutida via `//go:embed`).
- `GET /healthz` — Healthcheck do serviço.
- `GET /api/v1/prices/curve?catmat=267203&uf=SP` — Curva de preço homologado (`min / p25 / mediana / p75 / max`).
- `GET /api/v1/competitors/{cnpj}` — Raio-X híbrido PNCP + Receita Federal (ME/EPP) + sanções CEIS.
- `GET /api/v1/organs/{codigo_ibge}/fiscal` — Score determinístico de liquidez municipal + 4 fatores auditáveis.
- `POST /api/v1/tenants/{tenant_id}/catalog` & `GET /api/v1/tenants/{tenant_id}/alerts` — Catálogo de SKUs e alertas qualificados (3 pilares).
- `GET /api/v1/pre-edital/expiring?uf=SP&days=120` — Contratos vencendo com detecção de **Contrato Órfão CEIS**.
- `GET /api/v1/saude/intelligence?catmat=267203&codigo_ibge=3550308` — Teto CMED (PMVG) + infraestrutura CNES.

---

## Comandos do Harness Determinístico (`Makefile`)
```bash
make help              # Lista todos os alvos disponíveis
make up                # Sobe stack completa (Redpanda, ClickHouse, Postgres, Temporal, Prometheus, Grafana)
make up-ci             # Sobe stack enxuta de integração (profile ci)
make verify            # Gate obrigatório (guardrails + lint + unit tests -race)
make test-integration  # Suíte E2E real (sem mocks) + Carga (5k eventos) & Caos (DLQ/duplicatas)
make verify-budget     # Falha se consumo real de RAM ultrapassar MAX_IDLE_RAM_MB (2560 MiB)
make smoke-live        # Smoke test contra APIs públicas reais (PNCP)
```

## Painéis ao Vivo (via Túnel SSH Seguro)
- **Terminal B2G:** `http://127.0.0.1:18090`
- **Redpanda Console:** `http://127.0.0.1:18080`
- **Temporal Web UI:** `http://127.0.0.1:18233`
- **Grafana (Dashboard pré-provisionado `B2G System Design`):** `http://127.0.0.1:13000` (`admin` / `admin`)
- **Prometheus:** `http://127.0.0.1:19090`

## Governança & Documentação
- **Constituição para Agentes Autônomos:** [AGENTS.md](./AGENTS.md)
- **ADRs:** [docs/adr/0001-arquitetura-base.md](./docs/adr/0001-arquitetura-base.md) · [docs/adr/0002-contratos-redpanda-e-budget-vps.md](./docs/adr/0002-contratos-redpanda-e-budget-vps.md)
