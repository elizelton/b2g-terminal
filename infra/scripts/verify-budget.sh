#!/usr/bin/env bash
set -euo pipefail

MAX_RAM_MIB="${1:-2560}"

if ! command -v docker >/dev/null 2>&1; then
  echo "[INFO] Docker nao disponivel — pulando verify-budget"
  exit 0
fi

CONTAINERS=$(docker ps --filter "label=com.docker.compose.project=b2g-terminal" -q)
if [ -z "$CONTAINERS" ]; then
  echo "[INFO] Nenhum container b2g-terminal ativo — pulando verify-budget"
  exit 0
fi

echo "=== Consumo atual de RAM/CPU (limite total: ${MAX_RAM_MIB} MiB) ==="
docker stats --no-stream --format "table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}" $CONTAINERS

TOTAL_MIB=$(docker stats --no-stream --format "{{.MemUsage}}" $CONTAINERS | awk -F'/' '
{
  val = $1
  gsub(/ /, "", val)
  if (val ~ /GiB$/) { sub(/GiB$/, "", val); sum += val * 1024 }
  else if (val ~ /MiB$/) { sub(/MiB$/, "", val); sum += val }
  else if (val ~ /KiB$/) { sub(/KiB$/, "", val); sum += val / 1024 }
  else if (val ~ /GB$/) { sub(/GB$/, "", val); sum += val * 953.67 }
  else if (val ~ /MB$/) { sub(/MB$/, "", val); sum += val * 0.95367 }
}
END { printf "%.0f", sum }')

echo "Total de RAM em uso: ${TOTAL_MIB} MiB / ${MAX_RAM_MIB} MiB"
if [ "$TOTAL_MIB" -gt "$MAX_RAM_MIB" ]; then
  echo "[ERRO] Budget de RAM estourado (${TOTAL_MIB} MiB > ${MAX_RAM_MIB} MiB)"
  exit 1
fi
echo "[OK] Budget de RAM dentro do limite"
