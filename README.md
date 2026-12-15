# B2G Intelligence Terminal

Terminal de Inteligência e Precificação B2G orientado a eventos (Go + Redpanda + Temporal + ClickHouse + Postgres + DuckDB), projetado para cruzar dados públicos brasileiros (PNCP, SICONFI, Receita Federal, IBGE e bases setoriais) com alta vazão em hardware enxuto.

## Navegação Rápida
- **Constituição para Agentes:** [AGENTS.md](./AGENTS.md)
- **ADRs (Decisões Arquiteturais):** [docs/adr/](./docs/adr/)
- **Specs Executáveis:** [docs/specs/](./docs/specs/)
- **Linear:** Projeto `B2G Intelligence Terminal` (`P-SPE-2`)

## Comandos Principais
```bash
make help              # Lista todos os alvos disponíveis
make up                # Sobe infra local (Redpanda, ClickHouse, Postgres, Temporal, Grafana)
make test-unit         # Roda testes unitários rápidos
make test-integration  # Roda testes de integração reais (sem mocks de infra)
make verify            # Gate completo obrigatório (lint + unit + integration)
```

## Painéis para Assistir ao Vivo (quando a infra estiver no ar)
- **Redpanda Console:** `http://localhost:8080`
- **Temporal Web UI:** `http://localhost:8233`
- **Grafana (Observabilidade):** `http://localhost:3000`
