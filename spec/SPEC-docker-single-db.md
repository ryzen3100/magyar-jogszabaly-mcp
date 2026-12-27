# Spec: One database per image (V1)

Status: implemented (2026-12-27)
Module: `docker-single-db` in [`capability-map.md`](capability-map.md)

## Objective

A container reads the database inside its image instead of copying it to `/data` first. This saves 2.4 GB of disk for each container or volume and about 8 seconds at the first start and after every data update.

The users are everyone who runs the image. They update with `docker compose pull && docker compose up -d` as today and change nothing in their own files.

### Current behaviour

Read from `docker-entrypoint.sh` and measured on 2026-12-27 with a local image:

| What | Today | Tried with a changed entrypoint |
|---|---|---|
| First start until `/health` answers | 9.1 s | 0.55 s |
| Database copy in `/data` | 2.42 GB | none |
| Old volume and `HUNGARIAN_LAW_DB_PATH=/data/database.db`, as in every existing `docker-compose.yml` | Copied again when the image has another database | Works, old copy removed |
| Query log in `/data/query-log` | Works | Works |
| Read-only container, user `mcp`, without the entrypoint | Not tried | Works with the bundled file |
| Own database file at `HUNGARIAN_LAW_DB_PATH` | Overwritten by the bundled one, unless its checksum file matches | Not tried |

Measured with the finished image on 2026-12-27. "Today" is a local image with the entrypoint of `dev`, "old settings" is the `docker-compose.yml` of `dev` with the query log on:

| What | Result |
|---|---|
| First start until `/health` answers | 1.2 s and 0.5 s (two new containers) |
| Container size, `/data` | 0 bytes, empty |
| Image size | 3,314,753,628 bytes; before 3,314,757,241 |
| Volume filled by today's image, then the new image with the old settings | Healthy after 2.9 s, bundled database in use, 2.42 GB copy gone, a file of the user unchanged, query log continued, smoke test passed |
| Today's image again on the same volume | Copied its database again, healthy after 11.9 s, smoke test passed |
| Own database (2.42 GB, owned by root) at `/data/own.db` | Used by the server; same checksum and owner afterwards |
| `scripts/entrypoint-test.sh` | 15 of 15 cases pass; with today's entrypoint 14 of 15 fail. The other one checks that a link in `/data` is harmless, which was so before |
| Changed step of `docker-publish.yml`, run locally | Passes; stops at the container size with today's image |

The server opens the database read-only, and the file is not in WAL mode, so it needs no writable folder.

## Requirements

**R1. The bundled database is used in place.** Without `HUNGARIAN_LAW_DB_PATH` the server reads `/app/dist/data/database.db`. Nothing copies it or changes its owner, so the container has no second copy.

**R2. Old settings keep working.** `HUNGARIAN_LAW_DB_PATH=/data/database.db` always means the bundled database. After an update, no container goes on with the old laws in its volume.

**R3. The old copy is removed.** At start, `/data/database.db` is deleted if `/data/database.db.sha256` lies beside it. Only earlier versions of the entrypoint wrote that file. Its checksum file, `-wal` and `-shm` go with it. Unfinished copies (`database.db.tmp.*`, `database.db.sha256.tmp.*`) are always deleted: only the entrypoint uses these names, and an interrupted first start leaves no checksum file. The log says so in one line. Without the checksum file, the database stays and the log says that it is not used. If deleting fails, for example on a read-only volume, the server still starts.

**R4. An own database is respected.** If `HUNGARIAN_LAW_DB_PATH` names any other existing file, the server uses it as it is: not overwritten, not deleted, owner unchanged. There are two exceptions, both with a line in the log, and both use the bundled database:

- the file has a `.sha256` file beside it, so an earlier entrypoint put it there and it would never be updated again;
- the file does not exist. Today the entrypoint would install the bundled database there.

**R5. `/data` stays writable** for the user `mcp`, for the query log. As today, files in it that belong to somebody else are given to `mcp`, except an own database (R4). The volume stays in `docker-compose.yml`.

**R6. The entrypoint is tested on the image.** A script checks R1 to R5 on a built image. The release runs it before publishing, and it can be run locally.

**R7. The release checks the file that is served.** The database check in `docker-publish.yml` reads the bundled file, no longer `/data/database.db`.

## Tech stack

POSIX `sh` in Alpine, Docker, GitHub Actions, as today. No new dependency or action. No change to the Go code.

## Commands

```sh
docker build -t magyar-jogszabaly-mcp:test .
scripts/entrypoint-test.sh magyar-jogszabaly-mcp:test
python3 scripts/http-smoke.py http://127.0.0.1:<port>

go build ./... && go vet ./... && go test ./...
actionlint .github/workflows/docker-publish.yml
```

## Project structure

| Path | Change |
|---|---|
| `docker-entrypoint.sh` | R1 to R5; the copying goes away |
| `Dockerfile` | No default for `HUNGARIAN_LAW_DB_PATH`, no checksum file |
| `docker-compose.yml` | The variable goes away, the volume stays for the query log |
| `scripts/entrypoint-test.sh` (new) | R6 |
| `.github/workflows/docker-publish.yml` | R6, R7 |
| `README.md`, `AGENTS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`, `spec/capability-map.md` | New behaviour, status |

## Code style

Plain `sh` with `set -eu`, quoted variables, messages to stderr, as in today's entrypoint. Comments say why:

```sh
# Earlier images copied the database here; the checksum file proves it.
if [ -e "$OLD_DB.sha256" ]; then
```

## Testing strategy

- **`scripts/entrypoint-test.sh`** starts the image with a short command instead of the server, so each case takes about a second. Small files stand in for old copies and own databases. The cases:
  - no variable; the old variable;
  - an old copy with a checksum file, one without, and unfinished copies;
  - an own database; one with a checksum file; a missing one;
  - a read-only volume; a start as `--user mcp`;
  - `/data` writable for `mcp`.
- It only touches containers and volumes that it created, under names of its own, and removes them at the end.
- The script is written first and seen to fail on today's image.
- **Upgrade, once by hand:** a volume filled by the published image, then the new image with today's `docker-compose.yml` settings, the query log on, and the HTTP smoke test.

## Success criteria

- [x] A new container has no copy of the database: its own size stays under 1 MB, and `/data` is empty.
- [x] `/health` answers within 2 s of the first start on the development machine (today 9 s).
- [x] An existing volume with today's settings: the server reads the bundled database, the old copy is gone, the other files in `/data` are unchanged.
- [x] An own database has the same checksum and owner after the start, and the server reads it.
- [x] Every case in the testing strategy passes on the new image, and the script fails on today's.
- [x] The query log is written to `/data/query-log`.
- [x] Going back to the previous image works: it copies its database to `/data` again.
- [x] The release checks the bundled file and runs the script before it pushes; the image is not larger than today.
- [x] Build, vet and tests pass; `actionlint` reports nothing for `docker-publish.yml`.

## Boundaries

In addition to `AGENTS.md`:

- **Always:** keep running as the user `mcp`, and keep the existing smoke test and image scan.
- **Ask first:** touching the running container `magyar-jogszabaly-local` or any volume that the tests did not create; starting `docker-publish.yml` by hand.
- **Never:** delete a file in `/data` other than those named in R3.

## Out of scope (deferred)

- **A smaller image or database:** compressed text, smaller indexes, an image without repealed laws. They stay in `IMPROVEMENTS.md`.
- **A read-only container as the default** (`read_only: true` in `docker-compose.yml`): it appears to work now, but it is a separate hardening step.
- **Removing the volume from `docker-compose.yml`:** the query log needs it.

## Decisions

1. The container deletes the old copy by itself (2026-12-27). It is 2.4 GB that nothing reads any more, most users would never notice it, and an older image makes it again.
