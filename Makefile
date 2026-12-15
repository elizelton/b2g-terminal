.PHONY: help up up-ci down lint test-unit test-integration verify-budget ci-guardrails verify verify-web smoke-live

SHELL := /bin/bash
MAX_IDLE_RAM_MB ?= 2560

help: ## Mostra os comandos disponíveis
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

up: ## Sobe a stack completa (profile dev: Redpanda, ClickHouse, Postgres, Temporal, Prometheus, Grafana)
	docker compose -f infra/docker-compose.yml --profile dev up -d --wait

up-ci: ## Sobe a stack enxuta de integração (profile ci: Redpanda, ClickHouse, Postgres)
	docker compose -f infra/docker-compose.yml --profile ci up -d --wait

down: ## Derruba a stack local
	docker compose -f infra/docker-compose.yml --profile dev --profile ci down

ci-guardrails: ## Valida regras do Harness (sem segredos ou dumps pesados no git)
	@FORBIDDEN=$$(git ls-files | grep -E '(^\.env$$|^\.env\.[^e]|\.parquet$$|\.duckdb$$|\.zip$$)' || true); \
	if [ -n "$$FORBIDDEN" ]; then \
		echo "[ERRO] Arquivos proibidos rastreados no git:"; \
		echo "$$FORBIDDEN"; \
		exit 1; \
	fi
	@echo "[OK] Guardrails do Harness validados"

lint: ## Roda checagens estáticas (go vet / golangci-lint)
	@if [ -f go.mod ]; then \
		go vet ./...; \
		if command -v golangci-lint >/dev/null 2>&1; then \
			golangci-lint run ./...; \
		fi; \
	else \
		echo "Modulo Go ainda nao inicializado — lint skipped"; \
	fi

test-unit: ## Roda testes unitários rápidos (sem dependências externas)
	@if [ -f go.mod ]; then \
		go test -race -count=1 ./internal/...; \
	else \
		echo "Modulo Go ainda nao inicializado — test-unit skipped"; \
	fi

test-integration: ## Roda testes de integração reais (build tag: integration, sem mocks)
	@if [ -f go.mod ]; then \
		go test -p 1 -race -tags=integration -v -count=1 ./internal/...; \
	else \
		echo "Modulo Go ainda nao inicializado — test-integration skipped"; \
	fi

verify-budget: ## Valida se containers ativos respeitam o limite de RAM (MAX_IDLE_RAM_MB)
	@bash infra/scripts/verify-budget.sh $(MAX_IDLE_RAM_MB)

verify: ci-guardrails lint test-unit ## Gate determinístico obrigatório antes de PR/Review
	@echo "[OK] make verify concluido com sucesso"

verify-web: ## Valida TypeScript, ESLint e Static Export (web/out) do frontend Next.js
	@cd web && npm run typecheck && npm run lint && npm run build
	@test -f web/out/index.html
	@echo "[OK] make verify-web concluido com sucesso"

smoke-live: ## Smoke test isolado contra APIs públicas reais (PNCP/SICONFI)
	@if [ -f go.mod ]; then \
		go test -tags=smoke -v ./internal/...; \
	else \
		echo "Modulo Go ainda nao inicializado — smoke-live skipped"; \
	fi
