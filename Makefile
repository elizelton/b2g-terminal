.PHONY: help up down lint test-unit test-integration verify smoke-live

SHELL := /bin/bash

help: ## Mostra os comandos disponíveis
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

up: ## Sobe a stack local (Redpanda, ClickHouse, Postgres, Temporal, OTel/Grafana)
	@if [ -f infra/docker-compose.yml ]; then \
		docker compose -f infra/docker-compose.yml up -d; \
	else \
		echo "infra/docker-compose.yml ainda nao provisionado (ver SPE-15)"; \
		exit 1; \
	fi

down: ## Derruba a stack local
	@if [ -f infra/docker-compose.yml ]; then \
		docker compose -f infra/docker-compose.yml down; \
	else \
		echo "infra/docker-compose.yml ainda nao provisionado"; \
	fi

lint: ## Roda checagens estáticas (go vet / golangci-lint)
	@if [ -f go.mod ]; then \
		go vet ./...; \
	else \
		echo "Modulo Go ainda nao inicializado — lint skipped"; \
	fi

test-unit: ## Roda testes unitários rápidos (sem dependências externas)
	@if [ -f go.mod ]; then \
		go test -race -count=1 ./internal/...; \
	else \
		echo "Modulo Go ainda nao inicializado — test-unit skipped"; \
	fi

test-integration: ## Roda testes de integração reais (build tag: integration)
	@if [ -f go.mod ]; then \
		go test -race -tags=integration -count=1 ./...; \
	else \
		echo "Modulo Go ainda nao inicializado — test-integration skipped"; \
	fi

verify: lint test-unit ## Gate determinístico obrigatório antes de PR/Review
	@echo "[OK] make verify concluido com sucesso"

smoke-live: ## Smoke test isolado contra APIs públicas reais (PNCP/SICONFI)
	@if [ -f go.mod ]; then \
		go test -tags=smoke -v ./internal/...; \
	else \
		echo "Modulo Go ainda nao inicializado — smoke-live skipped"; \
	fi
