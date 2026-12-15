# AGENTS.md — Constituição da Fábrica Autônoma (B2G Intelligence Terminal)

Este repositório é construído sob o modelo **Control Plane (Humano + Arquiteto)** × **Execution Plane (Agentes Autônomos)**.
Qualquer agente que opere neste repositório **DEVE** seguir estas regras sem exceção.

---

## 1. Stack Travada (Não desviar sem novo ADR aprovado)
- **Linguagem principal:** Go (coletores, workers, consumidores, API).
- **Backbone EDA:** Redpanda (Kafka API, single-node).
- **Orquestração Long-Running:** Temporal (backfills, ETLs mensais, sagas duráveis).
- **Storage Analítico (OLAP):** ClickHouse.
- **Storage Transacional (OLTP):** PostgreSQL.
- **ETL Batch Pesado:** DuckDB (dumps Receita Federal / SICONFI em Parquet).
- **Observabilidade:** OpenTelemetry + Prometheus + Grafana.
- **Target de Hardware:** 1 servidor bare-metal (32–64 GB RAM + NVMe). Ambiente local dev deve rodar com **< 6 GB RAM em idle**.

---

## 2. Chaves Canônicas de Domínio (Imutáveis)
Todas as junções entre bases públicas devem respeitar exatamente estas chaves:
1. `codigo_ibge`: string de 7 dígitos (município).
2. `cnpj`: string numérica de 14 dígitos (sem máscara).
3. `catmat` / `catser` (+ `ncm` quando disponível): taxonomia de itens.
4. `funcao_orcamentaria`: código numérico oficial (ex: `10` Saúde, `12` Educação).

---

## 3. Fluxo Obrigatório de Execução de uma Issue
1. **Nunca codifique sem Spec aprovada** (verifique a issue no Linear e `/docs/specs/`).
2. **Crie/use a branch da issue** (ex: `elizeltonls/spe-XX-...`). Nunca commite direto na `main` em tarefas de feature/infra.
3. **Implemente em loop fechado:** código → `make lint` → `make test-unit` → `make test-integration` → `make verify`.
4. **Atualize o Linear:** poste um comentário estruturado na issue contendo:
   - Arquivos alterados (resumo objetivo)
   - Saída do `make verify`
   - Evidência de idempotência / consumo de recursos (quando aplicável)
   - Mova a issue para `In Review`.

---

## 4. Regras de Ouro de Engenharia (Proibições)
- **NUNCA mocke Redpanda, ClickHouse ou Postgres em testes de integração.** Testes em `test-integration` devem validar o comportamento real.
- **Idempotência obrigatória:** todo consumidor de evento e todo workflow Temporal deve produzir o mesmo estado final se executado 2x ou 3x com a mesma entrada.
- **Dead-Letter Queue (DLQ):** payloads malformados de APIs governamentais nunca devem travar uma partição — devem ser roteados para `<topico>.dlq` com metadata de erro.
- **Sem logs ruidosos ou segredos:** use logs estruturados em JSON (`slog`) com `trace_id`, `codigo_ibge` ou `numero_controle_pncp`. Nunca commite credenciais ou `.env`.
- **Gate obrigatório:** nenhuma issue pode ser marcada como pronta para review se `make verify` retornar código diferente de `0`.

---

## 5. Protocolo de Verificação Adversarial (QA)
Antes de enviar para `In Review`, valide sempre:
- [ ] Reprocessar o mesmo lote de eventos 2x gera **zero duplicação** no ClickHouse/Postgres?
- [ ] Matar/reiniciar o worker no meio de um backfill retoma do último checkpoint sem perda?
- [ ] O consumo de RAM/CPU respeita o budget definido no ADR?
- [ ] Todos os critérios de pronto listados na issue do Linear estão comprovados por comando executável?
