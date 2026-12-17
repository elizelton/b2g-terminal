#!/usr/bin/env bash
set -euo pipefail

APP_DIR="${APP_DIR:-/opt/b2g-terminal}"
INFRA_DIR="${APP_DIR}/infra"
COMPOSE_FILES=(-f "${INFRA_DIR}/docker-compose.yml" -f "${INFRA_DIR}/docker-compose.vps.yml")
IMAGE_REF="${IMAGE_REF:-}"
POSTGRES_CONTAINER="${POSTGRES_CONTAINER:-b2g-terminal-postgres-1}"
CLICKHOUSE_CONTAINER="${CLICKHOUSE_CONTAINER:-b2g-terminal-clickhouse-1}"
API_CONTAINER="${API_CONTAINER:-b2g-terminal-b2g-api-1}"

echo "==> [1/5] Atualizando codigo em ${APP_DIR}..."
cd "$APP_DIR"
git fetch origin main
git checkout main
git pull --ff-only origin main

echo "==> [2/5] Aplicando migrations idempotentes (Postgres & ClickHouse)..."
for f in "${APP_DIR}"/migrations/postgres/*.sql; do
  [ -e "$f" ] || continue
  echo "  -> postgres: $(basename "$f")"
  docker exec -i "$POSTGRES_CONTAINER" psql -v ON_ERROR_STOP=1 -U b2g -d b2g < "$f" > /dev/null
done

for f in "${APP_DIR}"/migrations/clickhouse/*.sql; do
  [ -e "$f" ] || continue
  echo "  -> clickhouse: $(basename "$f")"
  docker exec -i "$CLICKHOUSE_CONTAINER" clickhouse-client --database b2g --multiquery < "$f" > /dev/null
done

echo "==> [3/5] Atualizando container b2g-api..."
cd "$INFRA_DIR"
if [[ -n "$IMAGE_REF" ]]; then
  echo "  -> puxando imagem pronta do registry: ${IMAGE_REF}"
  docker pull "$IMAGE_REF"
  docker tag "$IMAGE_REF" b2g-api:local
  docker compose "${COMPOSE_FILES[@]}" --profile dev up -d --no-build --force-recreate b2g-api
else
  echo "  -> build local do b2g-api na VPS..."
  docker compose "${COMPOSE_FILES[@]}" --profile dev up -d --build b2g-api
fi

echo "==> [4/5] Validando /healthz..."
healthy=0
for i in $(seq 1 15); do
  if curl -fsS http://127.0.0.1:8090/healthz > /dev/null 2>&1; then
    healthy=1
    break
  fi
  sleep 2
done

if [[ "$healthy" -ne 1 ]]; then
  echo "[ERRO] b2g-api nao respondeu /healthz apos 30s. Ultimos logs:" >&2
  docker compose "${COMPOSE_FILES[@]}" --profile dev logs --tail=40 b2g-api >&2
  exit 1
fi
echo "  -> /healthz OK: $(curl -fsS http://127.0.0.1:8090/healthz)"

echo "==> [5/5] Limpeza de imagens antigas & status de memoria..."
docker image prune -f > /dev/null || true
docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.MemPerc}}' "$API_CONTAINER"
echo "[OK] Deploy concluido com sucesso (HEAD: $(git -C "$APP_DIR" rev-parse --short HEAD))."
