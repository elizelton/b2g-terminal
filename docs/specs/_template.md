# SPEC-XXXX — [Título da Feature / Componente]

- **Issue Linear:** `SPE-XX`
- **Milestone:** `M?`
- **Status:** Draft | Aprovada (Ready) | Implementada

---

## 1. Objetivo & Valor de Negócio
Descreva em 2–3 linhas qual pilar da Pirâmide de Minto esta spec atende e qual o resultado esperado.

## 2. Contratos & Interfaces
- **Tópicos Redpanda (entrada/saída):** `nome.do.topico` (chave de particionamento, formato JSON/Protobuf)
- **Tabelas / Schemas (ClickHouse / Postgres):** colunas, chaves de ordenação, estratégia de deduplicação (`ReplacingMergeTree`, `ON CONFLICT`, etc.)
- **Endpoints / CLI / Workflows Temporal:** assinaturas e payloads.

## 3. Regras de Resiliência & Limites
- **Idempotência:** como garantimos zero duplicação em reprocessamento?
- **Tratamento de erro / DLQ:** o que vai para retry vs. DLQ?
- **Budget de recursos:** limite esperado de RAM / tempo de execução / latência p99.

## 4. Critérios de Aceite Executáveis (Verificação por Máquina)
- [ ] Comando 1: `make ...` retorna exit code 0
- [ ] Teste de integração: ...
- [ ] Prova de idempotência: ...
