#!/usr/bin/env bash
# Throughput, latency and memory of the gateway under HTTP load, at growing concurrency. For every
# level: a fresh gateway container, ApacheBench (`ab`) for DURATION, the highest memory seen in the
# gateway and the services behind it, and the number of out-of-memory kills. Needs `make start`.
#
#   make loadtest-gateway
#   DURATION=20s SCENARIOS="browse shelf" LEVELS="1 100" make loadtest-gateway
#   MAX_IN_FLIGHT=100 SCENARIOS=shelf LEVELS=400 make loadtest-gateway   # another limit of requests in flight
#
# Scenarios:
#   browse          GET /v1/games?limit=20             (public, one call of the catalog)
#   shelf           GET /v1/me/shelf?limit=20          (token; users, then the catalog for the games)
#   recommendations GET /v1/me/recommendations         (token; recommendgame reads the catalog)
#   limited         browse again with the default rate limits ON, from one address: nearly all answers
#                   are 429, which shows what a flood costs when the limits do their job
# In the other scenarios the limits per address are raised, so that the gateway itself is measured.
# The limit of requests in flight (GATEWAY_MAX_IN_FLIGHT, 100 by default) stays: a level above it ends in 503s.
#
# The numbers belong to the machine: `ab` runs on the host next to Docker, so note the CPU and memory
# given to Docker. `ab` is one thread; at the highest levels it may be the bottleneck.
set -euo pipefail
cd "$(dirname "$0")/.."

DURATION="${DURATION:-10}"
DURATION="${DURATION%s}"
LEVELS="${LEVELS:-1 20 100 400}"
SCENARIOS="${SCENARIOS:-browse shelf recommendations limited}"
BASE=http://127.0.0.1:8080
containers="board-game-picker-gateway-1 board-game-picker-catalog-1 board-game-picker-users-1 board-game-picker-recommendgame-1"
work="$(mktemp -d)"
sampler=""
# on any exit: stop the sampler (it would run forever), clean up and put the gateway back as it was
trap '[ -n "$sampler" ] && kill "$sampler" 2>/dev/null; rm -rf "$work"; docker compose up -d --force-recreate --no-deps --wait gateway >/dev/null 2>&1 || true' EXIT
ulimit -n 4096 2>/dev/null || true

# the same gateway as in docker-compose.yml, with the per-address limits out of the way (and the limit of
# requests in flight changed, when MAX_IN_FLIGHT is set)
cat >"$work/no-limits.yml" <<YAML
services:
  gateway:
    environment:
      GATEWAY_LOGIN_RATE_PER_MINUTE: "1000000000"
      GATEWAY_REQUEST_RATE_PER_MINUTE: "1000000000"
      GATEWAY_ACCOUNT_RATE_PER_MINUTE: "1000000000"
${MAX_IN_FLIGHT:+      GATEWAY_MAX_IN_FLIGHT: "$MAX_IN_FLIGHT"}
YAML

fresh_gateway() { # $1: "limits" for the default limits, anything else for none
  if [ "$1" = limits ]; then
    docker compose up -d --force-recreate --no-deps --wait gateway >/dev/null 2>&1
  else
    docker compose -f docker-compose.yml -f "$work/no-limits.yml" up -d --force-recreate --no-deps --wait gateway >/dev/null 2>&1
  fi
  sleep 2
}

sample_memory() {
  while true; do
    docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' $containers >>"$work/memory.txt" 2>/dev/null || true
  done
}

# the demo password is read from the local file and not printed; the token lives 15 minutes
. .local/seed.env
fresh_gateway limits
token="$(curl -s -H 'Content-Type: application/json' \
  -d "{\"username\":\"demo.collector\",\"password\":\"$AUTH_SEED_DEMO_PASSWORD\"}" $BASE/v1/auth/login |
  python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')"

echo "Docker: $(docker info --format '{{.NCPU}} CPUs, {{.MemTotal}} bytes of memory'); duration ${DURATION}s per level"
for scenario in $SCENARIOS; do
  case "$scenario" in
    browse|limited) path="/v1/games?limit=20&sort_by=rank"; headers=() ;;
    shelf)           path="/v1/me/shelf?limit=20";            headers=(-H "Authorization: Bearer $token") ;;
    recommendations) path="/v1/me/recommendations?players_count=3"; headers=(-H "Authorization: Bearer $token") ;;
    *) echo "unknown scenario $scenario" >&2; exit 1 ;;
  esac
  mode=none; [ "$scenario" = limited ] && mode=limits
  levels="$LEVELS"; [ "$scenario" = limited ] && levels="100"
  echo "== $scenario: GET $path"
  for level in $levels; do
    fresh_gateway "$mode"
    since="$(date +%s)"
    : >"$work/memory.txt"
    sample_memory &
    sampler=$!
    # `ab` on macOS now and then gives up at once at a high level ("Operation already in progress"
    # while opening the sockets): that is the tool, not the gateway, so the level is repeated
    for attempt in 1 2 3; do
      ab -k -r -c "$level" -t "$DURATION" -n 100000000 ${headers[@]+"${headers[@]}"} "$BASE$path" >"$work/ab.txt" 2>&1 || true
      grep -q "Complete requests" "$work/ab.txt" && break
      echo "  (ab failed at c=$level, attempt $attempt)"
      sleep 2
    done
    kill "$sampler" 2>/dev/null || true
    wait "$sampler" 2>/dev/null || true
    sampler=""
    kills="$(docker events --since "$since" --until "$(date +%s)" --filter event=oom --format '{{.Actor.Attributes.name}}' | sort | uniq -c | tr '\n' ' ')"
    python3 - "$work" "$level" "${kills:-none}" <<'PY'
import re, sys
work, level, kills = sys.argv[1:]
out = open(work + "/ab.txt").read()
def number(pattern):
    match = re.search(pattern, out)
    return float(match.group(1)) if match else 0.0
percent = {int(p): int(ms) for p, ms in re.findall(r"^\s+(\d+)%\s+(\d+)", out, re.M)}
peaks = {}
for line in open(work + "/memory.txt"):
    parts = line.split()
    if len(parts) >= 2 and parts[1].endswith("MiB"):
        name = parts[0].replace("board-game-picker-", "").replace("-1", "")
        peaks[name] = max(peaks.get(name, 0), float(parts[1][:-3]))
done, other = int(number(r"Complete requests:\s+(\d+)")), int(number(r"Non-2xx responses:\s+(\d+)"))
if done == 0:  # ab gave up: say why, instead of a row of zeros
    print("  c=" + level + ": ab failed: " + " | ".join(line.strip() for line in out.splitlines() if line.strip())[-300:])
    sys.exit(0)
rate = number(r"Requests per second:\s+([\d.]+)")
print(f"  c={level:>4}: {done:>7} req, {rate:>7.0f} req/s, "
      f"p50 {percent.get(50, 0):>5} ms, p95 {percent.get(95, 0):>5} ms, p99 {percent.get(99, 0):>5} ms, "
      f"not 2xx {other}, peak MiB " + " ".join(f"{n} {v:.0f}" for n, v in sorted(peaks.items())) + f", OOM kills {kills}")
PY
  done
done
