#!/usr/bin/env bash
set -euo pipefail

name=memi-test-pg
if docker container inspect "$name" >/dev/null 2>&1; then
  was_running=$(docker container inspect "$name" --format '{{.State.Running}}')
  docker start "$name" >/dev/null
else
  was_running=false
  docker run -d --name "$name" -p 127.0.0.1:55432:5432 \
    -e POSTGRES_USER=memi -e POSTGRES_PASSWORD=memi -e POSTGRES_DB=memi \
    postgres:19-alpine >/dev/null
fi

for ((attempt=0; attempt<60; attempt++)); do
  if docker exec "$name" pg_isready -h 127.0.0.1 -U memi -d memi >/dev/null 2>&1; then
    version=$(docker exec "$name" psql -U memi -d memi -Atqc 'SHOW server_version_num')
    if (( version / 10000 != 19 )); then
      if [ "$was_running" = false ]; then docker stop "$name" >/dev/null; fi
      echo "Test database uses PostgreSQL $((version / 10000)); PostgreSQL 19 is required." >&2
      echo "Its data was retained. If disposable, explicitly run: docker rm -fv $name; make test-db" >&2
      exit 1
    fi
    exit 0
  fi
  sleep 1
done
echo "Test database did not become ready within 60 seconds." >&2
docker logs --tail 50 "$name" >&2
exit 1
