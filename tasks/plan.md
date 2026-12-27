# Implementation Plan: One database per image

Source spec: spec/SPEC-docker-single-db.md

Status: approved (2026-12-27). Tasks: [`todo.md`](todo.md). Branch: `fix/docker-single-db` from `docs/release-db-tests-time`, which holds one unpushed commit that goes along; pull request to `dev`.
The plan of the previous module is in the history of these files (#50).

## Overview

First the entrypoint with its test, on a small image with a stand-in database. Then the real image, the release and the upgrade.

```
1 entrypoint and its test ─→ 2 image and compose ─┬→ 3 release workflow ──┬→ 5 documents, final check
                                                  └→ 4 upgrade by hand ───┘
```

## Where things are

- `docker-entrypoint.sh` runs twice: as root (prepares `/data`), then again as `mcp` through `su-exec`. With `--user mcp` only the second run happens.
- `Dockerfile` sets `HUNGARIAN_LAW_DB_PATH=/data/database.db` and computes the checksum file. Both go away.
- `docker-publish.yml`, step "Start and verify container": `docker cp …:/data/database.db` is the line that would fail.
- `README.md`, section on Docker Compose (Hungarian): says that the volume is updated automatically.

## Decisions

- **The entrypoint always exports a path,** `/app/dist/data/database.db` or the own database. One place decides, and the test reads the result with a one-line command instead of starting the server.
- **Delete as root, before `chown`.** The database goes first and its checksum file last, so an interrupted deletion is finished at the next start.
- **Failures in `/data` do not stop the start** (read-only volume). They are the only errors that are tolerated; `set -eu` stays.
- **`chown` through `find`,** leaving out the own database. The bundled file is outside `/data` and is never touched, or Docker would copy it.
- **The size check belongs in the workflow,** beside the smoke test, because it needs the running server: `docker inspect -s`, `SizeRw` under 1 MB.

## Checks

- **Small image for task 1:** a build context in `~/.cache` with the real `Dockerfile`, code and entrypoint, but a tiny `data/database.db`. It builds in seconds; the real context is 2.4 GB. Built once with today's entrypoint too, to see the script fail.
- **Real image from task 2 on.** Today's image is `magyar-jogszabaly-mcp:local`; compare its entrypoint with the one in `dev` before using it as "old".
- **Named volumes, no mounted files:** SELinux blocks files mounted from the home folder. Copy files in with `docker cp`.
- **Port 3000 is taken** by the running container `magyar-jogszabaly-local`. Tests use `127.0.0.1:18080` and up.
- **Disk:** 34 GB free; an image takes 3.3 GB, an old volume 2.4 GB. Remove what the tests created after each task.
- **Go tests:** no Go code changes. They run once before each commit (24 s).

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| The entrypoint deletes something of the user's | High | Fixed names only, never a pattern from a variable; the test puts other files in `/data` and checks that they are still there, unchanged |
| A container goes on with old laws without anybody noticing | High | Cases for the old variable and for a copy with a checksum file elsewhere; the log names the database in use |
| An own database belongs to root and `mcp` cannot read it (today `chown` hides that) | Low | The server stops with an error; `README.md` says that the file must be readable |
| The first real run is the release | Medium | Run the commands of the changed steps locally on the real image |

## Open questions

None.
