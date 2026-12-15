# ADR-0002 — Contratos Redpanda, Chaves Canônicas e Budget da VPS

- **Status:** Aceito
- **Data:** 2026-12-15
- **Issues Linear:** `SPE-14`, `SPE-15`

## Contexto
O ambiente alvo de staging/produção inicial foi provisionado na VPS `85.31.62.89` (Debian 13 Trixie, **1 vCPU**, **3.8 GiB RAM**, **4.0 GiB Swap** com `vm.swappiness=10`, **50 GB SSD**). Precisamos travar os contratos de eventos do Redpanda e calibrar rigidamente o consumo de memória e CPU de cada serviço para operar sem OOM-kill e sem saturação de CPU.

## Decisão

### 1. Chaves Canônicas (validadas em `internal/contracts`)
- `codigo_ibge`: exatamente 7 dígitos numéricos (município IBGE).
- `cnpj`: exatamente 14 dígitos numéricos (sem máscara).
- `catmat` / `catser` (+ `ncm` de 8 dígitos quando aplicável).
- `funcao_orcamentaria`: código numérico oficial de 2 dígitos (ex: `10` Saúde, `12` Educação).

### 2. Topologia de Tópicos Redpanda
Convenção: `<camada>.<fonte>.<entidade>` com DLQ obrigatória `<topico>.dlq`.

| Tópico | Partições | Chave de Partição | Retenção |
| :--- | :---: | :--- | :--- |
| `raw.pncp.contratacoes` | 6 | `uf` | 14 dias |
| `raw.pncp.itens` | 6 | `uf` | 14 dias |
| `raw.pncp.resultados` | 6 | `uf` | 14 dias |
| `enriched.orgaos.fiscal` | 3 | `codigo_ibge` | Compacted |
| `alerts.match` | 3 | `tenant_id` | 30 dias |

### 3. Envelope Canônico de Evento (JSON v1)
Todos os produtores publicam `contracts.Envelope` contendo `event_id`, `schema_version` (`"1.0"`), `source`, `ingested_at` (UTC RFC3339), `idempotency_key` e `payload` (`json.RawMessage`).

### 4. Budget Rígido de Hardware (VPS 1 vCPU / 3.8 GiB RAM)
- **Profile `ci` (GitHub Actions — teto 1.6 GiB):**
  - `redpanda`: `512M` (`--memory 384M --smp 1 --overprovisioned`)
  - `clickhouse`: `768M` (logs internos com TTL de 3 dias)
  - `postgres`: `256M` (`shared_buffers=128MB`)
- **Profile `dev` / `prod` (teto rígido 2.5 GiB | idle real ~1.5–1.8 GiB):**
  - Serviços do `ci` + `redpanda-console` (`96M`), `temporal` (`384M`), `temporal-ui` (`96M`), `prometheus` (`192M`) e `grafana` (`192M`).
- **Segurança de rede:** todas as portas internas bindadas exclusivamente em `127.0.0.1` (acesso via túnel SSH).
- **Margem operacional:** > 1.5 GiB livres para workers Go e DuckDB em modo *out-of-core* (`PRAGMA memory_limit='1200MB'`).

## Consequências
- `make verify-budget` falha automaticamente se o consumo real dos containers ultrapassar `MAX_IDLE_RAM_MB` (`2560` MiB).
- A flag `--overprovisioned` no Redpanda evita busy-polling de 100% em 1 vCPU.
