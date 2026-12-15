# ADR-0001 — Arquitetura Base e Princípios de System Design

- **Status:** Aceito
- **Data:** 2026-12-15
- **Projeto Linear:** `P-SPE-2` (B2G Intelligence Terminal)

## Contexto
Precisamos construir um SaaS B2B de inteligência e precificação B2G que cruze dados públicos brasileiros de alta volumetria e atualização contínua (PNCP, SICONFI, Receita Federal/CNPJ, CEIS/CNEP, IBGE e bases setoriais de Saúde), operando com alta confiabilidade em **hardware enxuto** (1 servidor bare-metal de 32–64 GB RAM + SSD NVMe) e permitindo **execução autônoma por agentes de IA**.

## Decisão
Adotamos uma arquitetura orientada a eventos (EDA) com separação estrita entre ingestão durável, armazenamento analítico (OLAP), estado transacional (OLTP) e ETL batch:

1. **Runtime:** **Go** para coletores, workers, consumidores e API HTTP (compilação rápida, baixo footprint de RAM, excelente ecossistema para Kafka/Temporal/ClickHouse e ótima ergonomia para agentes autônomos).
2. **Backbone EDA:** **Redpanda** (Kafka-compatible, C++, sem JVM) com tópicos particionados por domínio/UF e DLQs dedicadas.
3. **Orquestração de Long-Running Tasks:** **Temporal** para backfills históricos, diffs mensais da Receita Federal (~60M CNPJs) e jobs com rate-limit/checkpointing.
4. **Armazenamento Híbrido:**
   - **ClickHouse:** séries temporais de preços homologados, itens licitados e dados fiscais.
   - **PostgreSQL:** estado transacional (tenants, catálogos, regras de alerta, checkpoints).
   - **DuckDB:** motor de ETL embutido para pré-processamento de dumps CSV/ZIP/Parquet antes da carga.
5. **Observabilidade:** OpenTelemetry + Prometheus + Grafana.

## Consequências
- **Positivas:** Custo de infraestrutura mínimo (~US$ 50–80/mês em bare-metal), queries analíticas em milissegundos, tolerância real a falhas de APIs governamentais e portfólio sólido de System Design.
- **Trade-offs:** Exige disciplina rígida em idempotência, contratos de schema e limites de memória por container no ambiente local (< 6 GB RAM em idle).
