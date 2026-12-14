#!/usr/bin/env bash
# Memory of one service at growing concurrency: for every level a fresh container, ghz for
# 10 s, the highest memory seen and the number of out-of-memory kills. Used to pick the
# limits of requests in flight. ghz repeats at once when a call is rejected, so levels above
# the limit are a flood. Needs `make start`.
#
#   loadtest/limits.sh <compose service> <port> <method> <json data> <levels...>
#   loadtest/limits.sh catalog 50051 catalog.CatalogService/GetGames '{"limit":500}' 100 500
#
# The measured numbers belong to the machine: note the CPU and memory given to Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

service="$1" port="$2" method="$3" data="$4"
shift 4
container="board-game-picker-$service-1"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

sample_memory() {
  while true; do
    docker stats --no-stream --format '{{.MemUsage}}' "$container" >>"$work/memory.txt" 2>/dev/null || true
  done
}

for level in "$@"; do
  docker compose up -d --force-recreate --no-deps --wait "$service" >/dev/null 2>&1
  sleep 1
  since="$(date +%s)"
  : >"$work/memory.txt"
  sample_memory &
  sampler=$!
  ghz --insecure --call "$method" --data "$data" --concurrency "$level" --connections "$((level < 4 ? level : 4))" \
    --duration 10s --duration-stop wait --timeout 10s --format json --output "$work/ghz.json" "localhost:$port" >/dev/null 2>&1 || true
  kill "$sampler" 2>/dev/null || true
  wait "$sampler" 2>/dev/null || true
  kills="$(docker events --since "$since" --until "$(date +%s)" --filter "container=$container" --filter event=oom --format '{{.Action}}' | wc -l | tr -d ' ')"
  python3 - "$work" "$level" "$kills" <<'PY'
import json, sys
work, level, kills = sys.argv[1:]
result = json.load(open(work + "/ghz.json"))
latency = {p["percentage"]: p["latency"] / 1e6 for p in result.get("latencyDistribution") or []}
used = [line.split()[0] for line in open(work + "/memory.txt") if line.split()]
peak = max((float(value[:-3]) for value in used if value.endswith("MiB")), default=0)
print(f"  c={level:>4}: {result['count']:>7} req, {result['rps']:>7.0f} req/s, p95 {latency.get(95, 0):>6.0f} ms, "
      f"peak {peak:5.1f} MiB, OOM kills {kills}, statuses {result.get('statusCodeDistribution')}")
PY
done
