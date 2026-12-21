#!/usr/bin/env bash
# Запускать на нужной версии кода. Каждый запуск получает отдельную пустую БД.
set -euo pipefail
cd "$(dirname "$0")/../../soldout"
stage=${1:?Укажите baseline, index, layout или final}
case "$stage" in baseline|index|layout|final) ;; *) exit 2 ;; esac
export COMPOSE_PROJECT_NAME="hw1v3${stage}$$" SEED_SEATS_PER_EVENT=4000
export LOG_FORMAT=json OTEL_NOISY_SAMPLER_ARG=1 MAILGW_FAIL_RATE=0
export COMPOSE_OVERLAYS="-f compose/lesson-02.yml -f compose/lesson-04.yml -f compose/lite.yml"
dc=(docker compose -f docker-compose.yml -f compose/lesson-02.yml -f compose/lesson-04.yml -f compose/lite.yml)
out="../hw/hw1/results/$stage"
mkdir -p "$out" k6/results
echo "Проект $COMPOSE_PROJECT_NAME"
make up-lite
trap '"${dc[@]}" stop' EXIT
psql_v3() { "${dc[@]}" exec -T postgres psql -X -v ON_ERROR_STOP=1 -U soldout -d soldout "$@"; }
test "$(psql_v3 -Atc 'SELECT count(*) FROM holds')" = 0
test "$(psql_v3 -Atc 'SELECT count(*) FROM seats')" = 12000
wait_queue() {
  for n in {1..60}; do
    if curl -fsS localhost:8080/metrics | grep '^eventbus_queue_depth 0$' >/dev/null; then return; fi
    sleep 1
  done
  return 1
}
make pg-reset
start=$(date +%s)
"${dc[@]}" --profile load run --rm --no-deps -e EVENT_NO=3 \
  -e EVENT_ID=10000000-0000-4000-8000-000000000003 k6 run --quiet \
  --summary-export="/results/v3-$stage.json" /scripts/v3.js &
load=$!
sleep 4
make pprof-top STEP="$stage" PROFILES=
rc=0
wait "$load" || rc=$?
cp "k6/results/v3-$stage.json" "$out/k6.json"
cp "k6/results/pprof-top-$stage.txt" "$out/pprof.txt"
make pg-top > "$out/pg-top.txt"
psql_v3 -c "SELECT calls, round(total_exec_time::numeric,2) AS total_ms, rows, left(regexp_replace(query, '\s+', ' ', 'g'),100) AS query FROM pg_stat_statements WHERE query ~ 'booking[.](group_|sector_|insert_group|get_group)|catalog[.]seats_by_sector' ORDER BY total_exec_time DESC" > "$out/queries.txt"
psql_v3 > "$out/explain.txt" <<'SQL'
SELECT id AS gid FROM hold_groups ORDER BY created_at LIMIT 1 \gset
EXPLAIN (ANALYZE, BUFFERS) SELECT id FROM holds WHERE group_id = ANY(ARRAY[:'gid'::uuid]) ORDER BY id;
EXPLAIN (ANALYZE, BUFFERS) SELECT id, row_no, seat_no FROM seats WHERE sector_id='30000000-0000-4000-8000-000000000bb9';
SQL
sleep 5
wait_queue
make invariants > "$out/invariants.txt"
"${dc[@]}" logs --since "$start" --no-log-prefix soldout | python3 ../hw/hw1/slow.py "$out"
# Профиль lite не поднимает Prometheus. Фиксируем темп шторма и пишем итоговый JSON локально.
make storm STEP="$stage" K6_RUN="${dc[*]} --profile load run --rm --no-deps -e STORM_RATE=200 -e STORM_VUS=100 -e STORM_DURATION=15s k6 run --quiet"
cp "k6/results/storm-$stage.json" "$out/storm.json"
sleep 3
wait_queue
make invariants > "$out/invariants-storm.txt"
if [[ "$stage" == final ]]; then python3 ../hw/hw1/review.py > "$out/review-after.txt"; fi
exit "$rc"
