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
- **Frontend (UX Terminal):** Next.js (App Router + TypeScript strict) com `output: 'export'` (Static Export servido pelo `b2g-api` Go — zero runtime Node.js na VPS), Tailwind CSS v4, `shadcn/ui`, TanStack Table/Query e Recharts. Toda alteração de UI **DEVE** seguir o styleguide `Precision Terminal` em `DESIGN.md`.
- **Target de Hardware:** 1 servidor bare-metal (32–64 GB RAM + NVMe). Ambiente VPS atual (`1 vCPU / 3.8 GiB RAM`) deve permanecer abaixo de **2560 MiB RAM** em operação.

---

## 2. Chaves Canônicas de Domínio (Imutáveis)
Todas as junções entre bases públicas devem respeitar exatamente estas chaves:
1. `codigo_ibge`: string de 7 dígitos (município).
2. `cnpj`: string numérica de 14 dígitos (sem máscara).
3. `catmat` / `catser` (+ `ncm` quando disponível): taxonomia de itens.
4. `funcao_orcamentaria`: código numérico oficial (ex: `10` Saúde, `12` Educação).

---

## 3. Fluxo Obrigatório de Execução de uma Issue (Paridade Local ↔ CI)
1. **Nunca codifique sem Spec aprovada** (verifique a issue no Linear e `/docs/specs/`).
2. **Crie/use a branch da issue** (ex: `elizeltonls/spe-XX-...`). **Nunca faça push direto na `main`** em tarefas de feature/infra.
3. **Implemente em loop fechado local:** código → `make verify` (guardrails + lint + unit) → `make test-integration` (quando aplicável).
4. **Abra Pull Request com referência à issue:** `gh pr create` com `SPE-XX` no título (exigido pelo `ci-fast.yml`).
5. **Autocorreção via CI:** monitore `gh pr checks`. Se `ci-fast` ou `ci-integration` falhar, leia o log com `gh run view --log-failed`, corrija e dê push até ficar 100% verde — sem escalar erro de CI para o humano.
6. **Atualize o Linear:** com o CI 100% verde, poste um comentário estruturado na issue contendo:
   - Link do PR e resumo objetivo dos arquivos alterados
   - Evidência do `make verify` + CI verde
   - Evidência de idempotência / consumo de recursos (quando aplicável)
   - Mova a issue para `In Review` (o merge na `main` é o gate humano).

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
