#!/usr/bin/env bash
# Rehearse only against uniquely named disposable resources; never a live stack.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
root=$PWD
work=$(mktemp -d)
project="memi-upgrade-$(date +%s)-$$"
network="$project-net"
source_db="$project-source"
source_app="$project-old-app"
target_db="$project-restore"
test_db="$project-test-db"
legacy_volume="${project}_memi-db"
target_volume="${project}_memi-db-pg19"
export POSTGRES_PASSWORD=upgrade-disposable MEMI_IMAGE="$project:app"
compose=(docker compose -p "$project" -f "$root/docker-compose.yml" -f "$work/override.yml")

cleanup() {
  local status=$?
  trap - EXIT
  if (( status != 0 )); then
    "${compose[@]}" logs --tail 50 >&2 || true
    docker logs --tail 50 "$source_db" >&2 || true
    docker logs --tail 50 "$target_db" >&2 || true
  fi
  "${compose[@]}" down --remove-orphans >/dev/null 2>&1 || true
  docker compose -p "$project" -f "$root/docker-compose.yml" down --remove-orphans >/dev/null 2>&1 || true
  docker rm -fv "$source_app" "$source_db" "$target_db" "$test_db" >/dev/null 2>&1 || true
  docker volume rm "$legacy_volume" "$target_volume" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  docker image rm "$project:app" "$project:baseline" >/dev/null 2>&1 || true
  rm -rf "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

cat > "$work/override.yml" <<EOF
services:
  db:
    restart: "no"
    healthcheck:
      interval: 1s
      retries: 60
  memi:
    ports: ["127.0.0.1::8080"]
    healthcheck:
      interval: 1s
      start_period: 1s
      timeout: 3s
      retries: 3
networks:
  default:
    external: true
    name: $network
EOF

wait_db() {
  for ((i=0; i<60; i++)); do
    # The initialization server also accepts local sockets; require TCP readiness.
    if docker exec "$1" pg_isready -h 127.0.0.1 -U memi -d memi >/dev/null 2>&1; then return; fi
    sleep 1
  done
  echo "Database $1 did not become ready" >&2
  return 1
}
wait_health() {
  for ((i=0; i<60; i++)); do
    if curl --max-time 3 -fsS "$1/healthz" >/dev/null 2>&1; then return; fi
    sleep 1
  done
  echo "App $1 did not become healthy" >&2
  return 1
}
app_url() {
  local binding
  binding=$(docker port "$1" 8080/tcp | head -n 1)
  echo "http://$binding"
}
snapshot() {
  docker exec -i "$1" psql -XAtq -v ON_ERROR_STOP=1 -U memi -d memi < scripts/postgres-snapshot.sql
}
smoke() { python3 scripts/upgrade-smoke.py "$1" "$2" "$work/state.json"; }

echo 'Checking production and local Compose boundaries'
docker compose -p "$project" -f docker-compose.yml config --format json > "$work/production.json"
docker compose -p "$project" config --format json > "$work/local.json"
python3 - "$work" <<'PY'
import json, sys
from pathlib import Path
p = Path(sys.argv[1])
prod = json.loads((p / 'production.json').read_text())
assert all(not service.get('ports') for service in prod['services'].values())
local = json.loads((p / 'local.json').read_text())
assert local['services']['memi']['ports'][0]['host_ip'] == '127.0.0.1'
assert local['services']['memi']['ports'][0]['published'] == '8080'
PY
docker network create "$network" >/dev/null
docker build -t "$MEMI_IMAGE" .
# The tracked baseline app is retained separately for the rollback proof.
git archive HEAD | docker build -t "$project:baseline" -

echo 'Checking fresh PostgreSQL 19 stack, non-root image and embedded assets'
"${compose[@]}" up -d --wait --wait-timeout 120
app=$("${compose[@]}" ps -q memi)
db=$("${compose[@]}" ps -q db)
test "$(docker exec "$db" psql -U memi -Atqc 'SHOW server_version_num')" -ge 190000
test "$(docker image inspect "$MEMI_IMAGE" --format '{{.Config.User}}')" = nonroot:nonroot
base=$(app_url "$app")
curl -fsS "$base/static/app.css" > /dev/null
smoke seed "$base"
"${compose[@]}" up -d --force-recreate --wait --wait-timeout 120
app=$("${compose[@]}" ps -q memi)
db=$("${compose[@]}" ps -q db)
base=$(app_url "$app")
smoke check "$base"
"${compose[@]}" stop db
test "$(curl --max-time 10 -s -o /dev/null -w '%{http_code}' "$base/healthz")" = 503
for ((i=0; i<30; i++)); do
  if [ "$(docker inspect "$app" --format '{{.State.Health.Status}}')" = unhealthy ]; then break; fi
  sleep 1
done
test "$(docker inspect "$app" --format '{{.State.Health.Status}}')" = unhealthy
"${compose[@]}" start db
wait_health "$base"
"${compose[@]}" down
# Only this script's fresh, disposable destination is removed here.
docker volume rm "$target_volume" >/dev/null

echo 'Seeding every table on PostgreSQL 17 using the baseline app'
docker run -d --name "$source_db" --network "$network" --network-alias old-db \
  -e POSTGRES_USER=memi -e POSTGRES_DB=memi -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  -v "$legacy_volume:/var/lib/postgresql/data" postgres:17-alpine >/dev/null
wait_db "$source_db"
docker run -d --name "$source_app" --network "$network" -p 127.0.0.1::8080 \
  -e "DATABASE_URL=postgres://memi:$POSTGRES_PASSWORD@old-db:5432/memi?sslmode=disable" \
  "$project:baseline" >/dev/null
old_base=$(app_url "$source_app")
wait_health "$old_base"
smoke seed "$old_base"
docker stop "$source_app" >/dev/null
# The object deletion queue only fills when S3 storage is configured; seed
# one row so the dump/restore proof covers it like every other table.
docker exec "$source_db" psql -Xq -v ON_ERROR_STOP=1 -U memi -d memi \
  -c "INSERT INTO attachment_object_deletions (storage_key) VALUES ('attachments/upgrade-fixture')"
# Fail if the fixture accidentally leaves a table empty.
docker exec -i "$source_db" psql -Xq -v ON_ERROR_STOP=1 -U memi -d memi <<'SQL'
DO $$ DECLARE t text; n bigint; BEGIN
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname='public' LOOP
    EXECUTE format('SELECT count(*) FROM %I', t) INTO n;
    IF n = 0 THEN RAISE EXCEPTION 'Fixture table % is empty', t; END IF;
  END LOOP;
END $$;
SQL
snapshot "$source_db" > "$work/before.jsonl"
docker exec "$source_db" pg_dump -U memi -d memi -Fc > "$work/memi.dump"
docker stop "$source_db" >/dev/null

echo 'Checking legacy startup refusal'
if "${compose[@]}" run --rm --no-deps db > "$work/guard.log" 2>&1; then
  echo 'Legacy cluster unexpectedly bypassed the migration guard' >&2
  exit 1
fi
grep -q 'docs/postgres-upgrade.md' "$work/guard.log"

echo 'Restoring into an isolated PostgreSQL 19 cluster'
docker run -d --name "$target_db" --network "$network" \
  -e POSTGRES_USER=memi -e POSTGRES_DB=memi -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  -v "$target_volume:/var/lib/postgresql" postgres:19-alpine >/dev/null
wait_db "$target_db"
docker exec "$target_db" createdb -U memi failed_restore
python3 - "$work/memi.dump" "$work/truncated.dump" <<'PY'
from pathlib import Path
import sys
b = Path(sys.argv[1]).read_bytes()
Path(sys.argv[2]).write_bytes(b[:len(b)//2])
PY
if docker exec -i "$target_db" pg_restore -U memi -d failed_restore --exit-on-error \
    --single-transaction --no-owner --no-acl < "$work/truncated.dump" > "$work/failed-restore.log" 2>&1; then
  echo 'Truncated restore unexpectedly succeeded' >&2
  exit 1
fi
test "$(docker exec "$target_db" psql -U memi -d failed_restore -Atqc "SELECT count(*) FROM pg_tables WHERE schemaname='public'")" = 0
docker exec "$target_db" test ! -f /var/lib/postgresql/.memi-pg17-restore-verified
docker exec "$target_db" dropdb -U memi failed_restore
docker exec -i "$target_db" pg_restore -U memi -d memi --exit-on-error \
  --single-transaction --no-owner --no-acl < "$work/memi.dump"
snapshot "$target_db" > "$work/after.jsonl"
# cmp reports only differences, not credentials or attachment contents.
cmp "$work/before.jsonl" "$work/after.jsonl"
echo 'All table rows, generated search vectors, attachment digests and migration history match'

echo 'Proving preservation checks detect changed data'
docker exec "$target_db" psql -U memi -d memi -c "UPDATE entry_annotations SET body = body || ' corrupt'" > /dev/null
snapshot "$target_db" > "$work/corrupt.jsonl"
if cmp -s "$work/before.jsonl" "$work/corrupt.jsonl"; then exit 1; fi
docker exec "$target_db" psql -U memi -d memi -c "UPDATE entry_annotations SET body = 'Preserved annotation'" > /dev/null
snapshot "$target_db" > "$work/after.jsonl"
cmp "$work/before.jsonl" "$work/after.jsonl"

echo 'Checking restored application access before acknowledgement'
docker rm "$source_app" >/dev/null
docker run -d --name "$source_app" --network "$network" -p 127.0.0.1::8080 \
  -e "DATABASE_URL=postgres://memi:$POSTGRES_PASSWORD@$target_db:5432/memi?sslmode=disable" \
  "$MEMI_IMAGE" >/dev/null
base=$(app_url "$source_app")
wait_health "$base"
smoke check "$base"
docker stop "$source_app" >/dev/null
docker exec "$target_db" touch /var/lib/postgresql/.memi-pg17-restore-verified
docker stop "$target_db" >/dev/null

echo 'Starting verified normal stack and recreating both containers'
"${compose[@]}" up -d --wait --wait-timeout 120
"${compose[@]}" up -d --force-recreate --wait --wait-timeout 120
app=$("${compose[@]}" ps -q memi)
smoke check "$(app_url "$app")"
"${compose[@]}" down

echo 'Checking production-only service routing without published host ports'
production=(docker compose -p "$project" -f "$root/docker-compose.yml")
"${production[@]}" up -d --wait --wait-timeout 120
for service in db memi; do
  container=$("${production[@]}" ps -q "$service")
  test -z "$(docker port "$container")"
done
# Reach the same service name/port a deployment proxy uses, from its network.
"${production[@]}" exec -T db wget -qO- http://memi:8080/healthz > /dev/null
"${production[@]}" down

echo 'Proving rollback from the untouched PostgreSQL 17 volume'
docker start "$source_db" >/dev/null
wait_db "$source_db"
snapshot "$source_db" > "$work/rollback.jsonl"
cmp "$work/before.jsonl" "$work/rollback.jsonl"
docker rm "$source_app" >/dev/null
docker run -d --name "$source_app" --network "$network" -p 127.0.0.1::8080 \
  -e "DATABASE_URL=postgres://memi:$POSTGRES_PASSWORD@old-db:5432/memi?sslmode=disable" \
  "$project:baseline" >/dev/null
base=$(app_url "$source_app")
wait_health "$base"
smoke check "$base"

echo 'Checking contributor database creation, reuse and version refusal in isolation'
# Map the fixed contributor container/port to disposable resources without
# adding configuration to the real helper or touching a developer's database.
mkdir "$work/bin"
cat > "$work/bin/docker" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
args=()
for arg in "$@"; do
  case "$arg" in
    memi-test-pg) arg=$TEST_DB_CONTAINER ;;
    127.0.0.1:55432:5432) arg=127.0.0.1::5432 ;;
  esac
  args+=("$arg")
done
exec "$REAL_DOCKER" "${args[@]}"
SH
chmod +x "$work/bin/docker"
real_docker=$(command -v docker)
test_db_helper() {
  PATH="$work/bin:$PATH" REAL_DOCKER="$real_docker" TEST_DB_CONTAINER="$test_db" ./scripts/test-db.sh
}
test_db_helper
docker exec "$test_db" psql -U memi -d memi -c 'CREATE TABLE retained (id int); INSERT INTO retained VALUES (42)' >/dev/null
test_db_helper
docker stop "$test_db" >/dev/null
test_db_helper
test "$(docker exec "$test_db" psql -U memi -Atqc 'SELECT id FROM retained')" = 42
docker rm -fv "$test_db" >/dev/null
docker run -d --name "$test_db" -e POSTGRES_USER=memi -e POSTGRES_DB=memi \
  -e POSTGRES_PASSWORD=disposable postgres:17-alpine >/dev/null
wait_db "$test_db"
docker exec "$test_db" psql -U memi -d memi -c 'CREATE TABLE retained (id int); INSERT INTO retained VALUES (17)' >/dev/null
docker stop "$test_db" >/dev/null
if test_db_helper > "$work/test-db-refusal.log" 2>&1; then exit 1; fi
grep -q 'PostgreSQL 19 is required' "$work/test-db-refusal.log"
test "$(docker inspect "$test_db" --format '{{.State.Running}}')" = false
docker start "$test_db" >/dev/null
wait_db "$test_db"
test "$(docker exec "$test_db" psql -U memi -Atqc 'SELECT id FROM retained')" = 17
echo 'PASS: PostgreSQL 17 → 19 restore, guard, persistence, health recovery, rollback and contributor setup'
