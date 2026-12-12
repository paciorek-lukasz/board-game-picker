#!/usr/bin/env bash
# Load test of recommendgame.GetBasedOnRatings (the heaviest call: it reads almost the whole
# catalog, ~9000 games) at growing concurrency, with the memory and CPU of recommendgame and
# the catalog sampled from `docker stats` while it runs. Used to pick the container limits.
# Needs `make start` (reflection is on, so no .proto is needed).
#
#   make loadtest-recommendgame               # 3 levels x 20 s
#   DURATION=10s LEVELS="1 5" make loadtest-recommendgame
#
# The measured numbers belong to the machine: note the CPU and memory given to Docker.
set -euo pipefail
cd "$(dirname "$0")"

DURATION="${DURATION:-20s}"
LEVELS="${LEVELS:-1 5 20}"
TARGET="${RECOMMEND_ADDR:-localhost:50053}"
USER_ID="${USER_ID:-13}" # 22 liked games: the worst case in the sample data
RESULTS="results"
mkdir -p "$RESULTS"

containers=(board-game-picker-recommendgame-1 board-game-picker-catalog-1 board-game-picker-users-1)

sample_peaks() { # file: keeps the highest memory (MiB) and CPU (%) of every container
  local file="$1"
  : >"$file"
  while true; do
    docker stats --no-stream --format '{{.Name}} {{.MemUsage}} {{.CPUPerc}}' "${containers[@]}" >>"$file" 2>/dev/null || true
  done
}

report_peaks() { # file
  python3 - "$1" <<'PY'
import sys, collections
peak = collections.defaultdict(lambda: [0.0, 0.0])
for line in open(sys.argv[1]):
    parts = line.split()
    if len(parts) < 4:
        continue
    name, used, cpu = parts[0], parts[1], parts[-1]
    mib = float(used.rstrip("MiBGi")) * (1024 if used.endswith("GiB") else 1)
    cpu = float(cpu.rstrip("%"))
    peak[name][0] = max(peak[name][0], mib)
    peak[name][1] = max(peak[name][1], cpu)
for name, (mib, cpu) in sorted(peak.items()):
    print(f"    {name.replace('board-game-picker-', '').replace('-1', ''):15s} peak memory {mib:6.1f} MiB   peak CPU {cpu:6.1f} %")
PY
}

echo "GetBasedOnRatings for user $USER_ID, $DURATION per level, levels: $LEVELS"
echo "Docker: $(docker info --format '{{.NCPU}} CPUs, {{.MemTotal}} bytes of memory')"
for concurrency in $LEVELS; do
  peaks="$RESULTS/recommendgame_peaks_$concurrency.txt"
  sample_peaks "$peaks" &
  sampler=$!
  ghz --insecure --call recommendgame.RecommendGameService/GetBasedOnRatings \
      --data "{\"user_id\": $USER_ID}" --concurrency "$concurrency" --connections 1 \
      --duration "$DURATION" --duration-stop wait --timeout 10s \
      --format json --output "$RESULTS/recommendgame_$concurrency.json" "$TARGET" >/dev/null 2>&1 || true
  kill "$sampler" 2>/dev/null || true
  wait "$sampler" 2>/dev/null || true
  python3 - "$RESULTS/recommendgame_$concurrency.json" "$concurrency" <<'PY'
import json, sys
r = json.load(open(sys.argv[1]))
lat = {p["percentage"]: p["latency"] / 1e6 for p in r.get("latencyDistribution") or []}
codes = r.get("statusCodeDistribution", {})
print(f"  concurrency {sys.argv[2]:>2}: {r['count']} requests, {r['rps']:.1f} req/s, p50 {lat.get(50,0):.0f} ms, p95 {lat.get(95,0):.0f} ms, p99 {lat.get(99,0):.0f} ms, statuses {codes}")
PY
  report_peaks "$peaks"
done
for name in "${containers[@]}"; do
  echo "  $name: OOMKilled=$(docker inspect -f '{{.State.OOMKilled}}' "$name") restarts=$(docker inspect -f '{{.RestartCount}}' "$name")"
done
