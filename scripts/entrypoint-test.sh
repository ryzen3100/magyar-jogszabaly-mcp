#!/bin/sh
# Checks what docker-entrypoint.sh does with the database and with /data.
#
# Usage: scripts/entrypoint-test.sh <image>
#
# Every case fills a new volume, starts the image with a short command instead
# of the server, and compares the database path and the volume afterwards. Small
# text files stand in for databases. The cases run at the same time. Only
# containers and volumes created here are touched; they are removed at the end.

# The commands in single quotes are for the shell in the container.
# shellcheck disable=SC2016
set -eu

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <image>" >&2
  exit 2
fi

IMAGE="$1"
NAME="entrypoint-test-$$"
BUNDLED="/app/dist/data/database.db"
TMP="$(mktemp -d)"
OLD="HUNGARIAN_LAW_DB_PATH=/data/database.db"
pids=""

docker image inspect "$IMAGE" >/dev/null

cleanup() {
  # shellcheck disable=SC2086 # a list of numbers
  [ -z "$pids" ] || kill $pids 2>/dev/null || true
  docker ps --all --quiet --filter "label=$NAME" | xargs -r docker rm --force >/dev/null
  docker volume ls --quiet --filter "label=$NAME" | xargs -r docker volume rm >/dev/null
  rm -rf "$TMP"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

# begin <case> <command that fills /data as root>
begin() {
  case_name="$1"
  docker volume create --label "$NAME" "$volume" >/dev/null
  in_volume "$2"
  echo "- $case_name"
}

# in_volume <command>: runs as root, without the entrypoint
in_volume() {
  docker run --rm --label "$NAME" --volume "$volume:/data" --entrypoint sh "$IMAGE" -euc "$1"
}

# start <command> [docker option...]: runs through the entrypoint
start() {
  command="$1"
  shift
  docker run --rm --label "$NAME" --volume "$volume:/data" "$@" "$IMAGE" sh -euc "$command" 2>"$LOG" ||
    echo "exit code $?"
}

# database [docker option...]: the database that the server would open, and its user
database() {
  start 'test -r "$HUNGARIAN_LAW_DB_PATH"; echo "$(id -un) $HUNGARIAN_LAW_DB_PATH"' "$@"
}

# files: every file in the volume with its owner and content
files() {
  in_volume 'cd /data; find . -type f | sort | while read -r f; do
    echo "$f $(stat -c %U "$f") $(cat "$f")"; done'
}

check() {
  if [ "$2" != "$3" ]; then
    failures=$((failures + 1))
    printf 'FAILED: %s: %s\n  expected: %s\n  got:      %s\n' "$case_name" "$1" "$2" "$3" >&2
    sed 's/^/  log: /' "$LOG" >&2
  fi
}

check_log() {
  if ! grep -qF -- "$1" "$LOG"; then
    check "log" "a line with: $1" "no such line"
  fi
}


case_1() {
begin "no variable: bundled database, nothing in /data" ':'
check "database" "mcp $BUNDLED" "$(database)"
check "/data" "" "$(files)"
}

case_2() {
begin "old variable: bundled database, nothing in /data" ':'
check "database" "mcp $BUNDLED" "$(database --env "$OLD")"
check "/data" "" "$(files)"
}

case_3() {
begin "old variable, written in another way" 'echo old >/data/database.db'
check "database" "mcp $BUNDLED" "$(database --env HUNGARIAN_LAW_DB_PATH=/data/../data//database.db)"
}

case_4() {
begin "empty variable: bundled database" ':'
check "database" "mcp $BUNDLED" "$(database --env HUNGARIAN_LAW_DB_PATH=)"
}

case_5() {
begin "old copy with checksum file: removed, other files kept" '
  for f in database.db database.db.sha256 database.db-wal database.db-shm \
    database.db.backup other.db other.db.sha256 other.db.tmp.7; do echo "$f" >"/data/$f"; done
  mkdir /data/query-log
  echo question >/data/query-log/2026-12-01.jsonl
  chown -R mcp:mcp /data'
check "database" "mcp $BUNDLED" "$(database --env "$OLD")"
check_log "Removed the old database copy"
check "/data" "./database.db.backup mcp database.db.backup
./other.db mcp other.db
./other.db.sha256 mcp other.db.sha256
./other.db.tmp.7 mcp other.db.tmp.7
./query-log/2026-12-01.jsonl mcp question" "$(files)"
}

case_6() {
begin "only the checksum file is left of an old copy: removed" 'echo sum >/data/database.db.sha256'
check "database" "mcp $BUNDLED" "$(database)"
check "/data" "" "$(files)"
}

case_7() {
begin "database without checksum file: kept, not used" 'echo mine >/data/database.db; chown mcp /data/database.db'
check "database" "mcp $BUNDLED" "$(database --env "$OLD")"
check_log "/data/database.db is not used"
check "/data" "./database.db mcp mine" "$(files)"
}

case_8() {
begin "unfinished copies: removed" '
  for f in database.db.tmp.7 database.db.tmp.12 database.db.sha256.tmp.7; do echo x >"/data/$f"; done'
check "database" "mcp $BUNDLED" "$(database)"
check_log "Removed the old database copy"
check "/data" "" "$(files)"
}

case_9() {
begin "own database: used, content and owner unchanged" 'echo "my laws" >"/data/my [1].db"; echo x >/data/other'
check "database" "mcp /data/my [1].db" "$(database --env 'HUNGARIAN_LAW_DB_PATH=/data/my [1].db')"
check "/data" "./my [1].db root my laws
./other mcp x" "$(files)"
}

case_10() {
begin "own database with checksum file: bundled database, file kept" '
  mkdir /data/db; echo old >/data/db/laws.db; echo sum >/data/db/laws.db.sha256; chown -R mcp /data/db'
check "database" "mcp $BUNDLED" "$(database --env HUNGARIAN_LAW_DB_PATH=/data/db/laws.db)"
check_log "/data/db/laws.db.sha256"
check "/data" "./db/laws.db mcp old
./db/laws.db.sha256 mcp sum" "$(files)"
}

case_11() {
begin "own database is missing: bundled database, nothing written" ':'
check "database" "mcp $BUNDLED" "$(database --env HUNGARIAN_LAW_DB_PATH=/data/none.db)"
check_log "/data/none.db does not exist"
check "/data" "" "$(files)"
}

case_12() {
begin "read-only volume with an old copy: the server still starts" '
  echo old >/data/database.db; echo sum >/data/database.db.sha256'
check "database" "mcp $BUNDLED" "$(docker run --rm --label "$NAME" --volume "$volume:/data:ro" --env "$OLD" \
  "$IMAGE" sh -euc 'echo "$(id -un) $HUNGARIAN_LAW_DB_PATH"' 2>"$LOG" || echo "exit code $?")"
check_log "Could not remove"
check "/data" "./database.db root old
./database.db.sha256 root sum" "$(files)"
}

case_13() {
begin "start as user mcp: bundled database, old copy removed" '
  echo old >/data/database.db; echo sum >/data/database.db.sha256; chown -R mcp:mcp /data'
check "database" "mcp $BUNDLED" "$(database --env "$OLD" --user mcp)"
check "/data" "" "$(files)"
}

case_14() {
begin "/data belongs to root: writable for mcp" '
  mkdir /data/query-log; echo a >/data/query-log/old; chown -R root:root /data; chmod 755 /data'
check "output" "written" \
  "$(start 'echo b >>/data/query-log/old; echo c >/data/new; echo written')"
check "/data" "./new mcp c
./query-log/old mcp a
b" "$(files)"
}

case_15() {
begin "a link in /data: the file behind it keeps its owner" 'ln -s /etc/passwd /data/link'
check "owner" "root" "$(start 'stat -c %U /etc/passwd')"
}

cases=15
n=0
while [ "$n" -lt "$cases" ]; do
  n=$((n + 1))
  (
    trap - EXIT
    volume="$NAME-$n"
    LOG="$TMP/$n.log"
    failures=0
    "case_$n"
    [ "$failures" -eq 0 ]
  ) >"$TMP/$n.out" 2>&1 &
  pids="$pids $!"
done

# The exit status also catches a case that stopped early.
failed=0
n=0
for pid in $pids; do
  n=$((n + 1))
  status=0
  wait "$pid" || status=$?
  cat "$TMP/$n.out"
  if [ "$status" -ne 0 ]; then
    failed=$((failed + 1))
    echo "FAILED: case $n" >&2
  fi
done
pids=""

if [ "$failed" -gt 0 ]; then
  echo "$failed of $cases cases failed" >&2
  exit 1
fi
echo "All $cases cases passed"
