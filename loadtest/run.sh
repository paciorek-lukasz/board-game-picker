#!/usr/bin/env bash
# Load test of the whole system with ghz: five scenarios run at the same time against the
# catalog and users services started by `make start` (reflection is on, so no .proto is needed).
#
#   make loadtest                      # 60 s
#   DURATION=10s make loadtest         # shorter
#
# AddToShelf also exercises the users -> catalog call (timeout, retry, circuit breaker).
# Results (JSON + a summary table) go to loadtest/results/ (not committed).
set -euo pipefail
cd "$(dirname "$0")"

DURATION="${DURATION:-60s}"
CATALOG="${CATALOG_ADDR:-localhost:50051}"
USERS="${USERS_ADDR:-localhost:50052}"
RESULTS="results"
mkdir -p "$RESULTS"
rm -f "$RESULTS"/*.json

# games 1-371 exist without gaps in the sample catalog
GAME_ID='{{randomInt 1 371}}'

run_scenario() { # name address call concurrency connections data
  local name="$1" address="$2" call="$3" concurrency="$4" connections="$5" data="$6"
  ghz --insecure --call "$call" --data "$data" \
      --concurrency "$concurrency" --connections "$connections" \
      --duration "$DURATION" --duration-stop wait --timeout 5s \
      --format json --output "$RESULTS/$name.json" "$address" >/dev/null 2>&1 &
}

echo "Load test for $DURATION: 5 scenarios at once (catalog $CATALOG, users $USERS)"
run_scenario catalog_GetGame     "$CATALOG" catalog.CatalogService/GetGame   50 4 "{\"id\": \"$GAME_ID\"}"
run_scenario catalog_GetGames    "$CATALOG" catalog.CatalogService/GetGames  20 2 '{"min_players":2,"playing_time_max":90,"sort_by":"SORT_BY_BAYES_AVERAGE","sort_order":"SORT_ORDER_DESC","limit":20}'
run_scenario users_GetUser       "$USERS"   users.UsersService/GetUser       30 2 '{"username":"bigshelf.gamer","include_shelf":true,"shelf_limit":20}'
run_scenario users_GetUsers      "$USERS"   users.UsersService/GetUsers      20 2 '{"limit":20,"sort_by":"USER_SORT_BY_USERNAME"}'
run_scenario users_AddToShelf    "$USERS"   users.UsersService/AddToShelf    20 2 "{\"username\":\"bigshelf.gamer\",\"section\":\"SHELF_SECTION_OWNED\",\"item\":{\"game_id\": \"$GAME_ID\",\"rating\":\"{{randomInt 1 10}}\"}}"
wait

python3 - "$RESULTS" <<'PY'
import json, sys, glob, os
rows = []
for path in sorted(glob.glob(os.path.join(sys.argv[1], "*.json"))):
    r = json.load(open(path))
    lat = {p["percentage"]: p["latency"] for p in r.get("latencyDistribution") or []}
    ms = lambda ns: f"{ns/1e6:.1f}"
    ok = r["statusCodeDistribution"].get("OK", 0) if "statusCodeDistribution" in r else 0
    rows.append((os.path.basename(path)[:-5], r["count"], r["rps"], ms(lat.get(50, 0)), ms(lat.get(95, 0)), ms(lat.get(99, 0)), ms(r["slowest"]), r["count"] - ok))
head = ("scenario", "requests", "req/s", "p50 ms", "p95 ms", "p99 ms", "max ms", "errors")
widths = [max(len(str(x)) for x in col) for col in zip(head, *[tuple(f"{v:.0f}" if isinstance(v, float) and i == 2 else v for i, v in enumerate(r)) for r in rows])]
fmt = lambda row: "  ".join(str(v).ljust(w) if i == 0 else str(v).rjust(w) for i, (v, w) in enumerate(zip(row, widths)))
lines = [fmt(head), fmt(["-" * w for w in widths])]
lines += [fmt(tuple(f"{v:.0f}" if isinstance(v, float) and i == 2 else v for i, v in enumerate(r))) for r in rows]
lines.append(fmt(("TOTAL", sum(r[1] for r in rows), f"{sum(r[2] for r in rows):.0f}", "", "", "", "", sum(r[7] for r in rows))))
out = "\n".join(lines)
print(out)
open(os.path.join(sys.argv[1], "summary.txt"), "w").write(out + "\n")
PY
