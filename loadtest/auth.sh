#!/usr/bin/env bash
# Memory and throughput of auth.Login (every call hashes a password, the only memory-heavy work
# of auth) at growing concurrency: for every level a fresh container, ghz for DURATION, the
# highest memory seen and the number of out-of-memory kills. Needs `make start`. Every call
# starts a session, so the run leaves sessions behind (cleaned up after 7 days).
#
#   make loadtest-auth
#   DURATION=20s LEVELS="100 500" AUTH_MAX_CONCURRENT_HASHING=2 make loadtest-auth
#
# The measured numbers belong to the machine: note the CPU and memory given to Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

DURATION="${DURATION:-10s}"
LEVELS="${LEVELS:-1 20 100 300}"
container=board-game-picker-auth-1
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# the demo password is read from the local file and not printed
. .local/seed.env
data="{\"username\":\"demo.collector\",\"password\":\"$AUTH_SEED_DEMO_PASSWORD\"}"

sample_memory() {
  while true; do
    docker stats --no-stream --format '{{.MemUsage}}' "$container" >>"$work/memory.txt" 2>/dev/null || true
  done
}

echo "Docker: $(docker info --format '{{.NCPU}} CPUs, {{.MemTotal}} bytes of memory')"
for level in $LEVELS; do
  docker compose up -d --force-recreate --no-deps --wait auth >/dev/null 2>&1
  sleep 1
  since="$(date +%s)"
  : >"$work/memory.txt"
  sample_memory &
  sampler=$!
  ghz --insecure --call auth.AuthService/Login --data "$data" --concurrency "$level" \
    --connections "$((level < 4 ? level : 4))" --duration "$DURATION" --duration-stop wait --timeout 10s \
    --format json --output "$work/ghz.json" localhost:50054 >/dev/null 2>&1 || true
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
print(f"  c={level:>4}: {result['count']:>7} req, {result['rps']:>7.0f} req/s, p50 {latency.get(50, 0):>6.0f} ms, "
      f"p95 {latency.get(95, 0):>6.0f} ms, peak {peak:5.1f} MiB, OOM kills {kills}, statuses {result.get('statusCodeDistribution')}")
PY
done
