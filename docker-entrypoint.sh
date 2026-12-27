#!/bin/sh
# Decides which database the server opens and keeps /data usable for it.
set -eu

BUNDLED_DB="/app/dist/data/database.db"
OLD_DB="/data/database.db"

log() {
  echo "$*" >&2
}

# Earlier images copied the bundled database to /data. Only the names that they
# used are deleted here. Errors do not stop the start: /data may be read-only.
remove_old_copy() {
  found=""
  failed=""

  # Earlier images copied the database here; the checksum file proves it. It goes
  # last, so that an interrupted deletion is finished at the next start.
  if [ -e "$OLD_DB.sha256" ]; then
    found=1
    { rm -f "$OLD_DB" "$OLD_DB-wal" "$OLD_DB-shm" && rm -f "$OLD_DB.sha256"; } || failed=1
  elif [ -e "$OLD_DB" ]; then
    log "$OLD_DB is not used and stays: it has no checksum file, so no earlier image put it there"
  fi

  # An interrupted copy leaves no checksum file.
  for file in "$OLD_DB".tmp.* "$OLD_DB".sha256.tmp.*; do
    if [ -e "$file" ]; then
      found=1
      rm -f "$file" || failed=1
    fi
  done

  if [ -n "$failed" ]; then
    log "Could not remove the old database copy in /data; it is not used"
  elif [ -n "$found" ]; then
    log "Removed the old database copy in /data; the database in the image is used"
  fi
}

# choose_db <path>: prints the database to open. $OLD_DB is the path in every
# earlier docker-compose.yml and always means the bundled database.
choose_db() {
  if [ -z "$1" ] || [ "$1" = "$OLD_DB" ] || [ "$(readlink -f "$1")" = "$OLD_DB" ]; then
    echo "$BUNDLED_DB"
  elif [ ! -f "$1" ]; then
    log "$1 does not exist; using the database in the image"
    echo "$BUNDLED_DB"
  elif [ -e "$1.sha256" ]; then
    # It would never be updated again.
    log "$1 is a copy by an earlier image, because $1.sha256 exists; using the database in the image"
    echo "$BUNDLED_DB"
  else
    echo "$1"
  fi
}

HUNGARIAN_LAW_DB_PATH="$(choose_db "${HUNGARIAN_LAW_DB_PATH:-}")"
export HUNGARIAN_LAW_DB_PATH
remove_old_copy
log "Using the database $HUNGARIAN_LAW_DB_PATH"

if [ "$(id -u)" != "0" ]; then
  exec "$@"
fi

# /data holds the query log, so mcp must be able to write there. An own database
# keeps its owner. -h: a link must not change the owner of a file elsewhere.
# shellcheck disable=SC2016 # expanded by the inner shell
find /data ! -user mcp -exec sh -c '
  for file; do
    [ "$file" -ef "$HUNGARIAN_LAW_DB_PATH" ] || chown -h mcp:mcp "$file" || exit 1
  done' sh {} + || log "Could not give all files in /data to the user mcp"

exec su-exec mcp "$@"
