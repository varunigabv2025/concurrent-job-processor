#!/usr/bin/env bash
set -euo pipefail
dir=$(mktemp -d)
go build -o "$dir/gotask" .
url=http://127.0.0.1:18081
"$dir/gotask" -addr 127.0.0.1:18081 -delay 10ms >"$dir/log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true' EXIT
curl -fsS --retry 5 --retry-connrefused "$url/health"
kill -0 "$pid"
curl -fsS "$url/" | grep -q 'GoTask'
curl -fsS "$url/web/app.js" | grep -q 'refresh()'
curl -fsS "$url/web/style.css" | grep -q 'grid'
curl -fsS "$url/jobs" -H 'Content-Type: application/json' -d '{"type":"reverse","payload":"abc","fail_first":1}' >"$dir/accepted"
cat "$dir/accepted"
grep -q '"status":"Pending"' "$dir/accepted"
for i in {1..50}; do
  curl -fsS "$url/jobs/J000001" >"$dir/result"
  if grep -q '"status":"Completed"' "$dir/result"; then break; fi
  sleep .1
done
cat "$dir/result"
grep -q '"result":"cba"' "$dir/result"
grep -q '"retries":1' "$dir/result"
curl -fsS "$url/jobs"
curl -fsS "$url/stats"
curl -fsS "$url/workers"
kill -TERM "$pid"
wait "$pid"
trap - EXIT
echo 'Smoke checks passed'
