# Tasks: One database per image

Plan: [`plan.md`](plan.md). Every task ends with `go build ./... && go vet ./... && HU_REQUIRE_DB=1 go test ./...` and one commit. Task 1 starts with a failing test.

- [x] **Task 1: The entrypoint uses the bundled database** (S, depends on nothing) (R1 to R6)
  - Acceptance: `scripts/entrypoint-test.sh <image>` has every case of the spec's testing strategy, names each failed case, exits with 1 on a failure, and removes its containers and volumes
  - Acceptance: it fails on an image with today's entrypoint and passes with the new one
  - Acceptance: other files in `/data` and an own database keep content and owner; only the files named in R3 are deleted
  - Verify: the script on both small images; `shellcheck docker-entrypoint.sh scripts/entrypoint-test.sh`
  - Files: `docker-entrypoint.sh`, `scripts/entrypoint-test.sh`

- [ ] **Task 2: The image and `docker-compose.yml` without the copy** (S, depends on 1) (R1, R5)
  - Acceptance: no default for `HUNGARIAN_LAW_DB_PATH` and no checksum file in the image; `docker-compose.yml` keeps the volume for the query log
  - Acceptance: with the real database, `/health` answers within 2 s, `/data` is empty, and the container's own size is under 1 MB
  - Acceptance: the image is not larger than today's
  - Verify: `docker build`, the entrypoint test and `scripts/http-smoke.py` on the real image; `docker compose config`
  - Files: `Dockerfile`, `docker-compose.yml`

### Checkpoint: after tasks 1 and 2

- [ ] The real image passes the entrypoint test and the smoke test
- [ ] No container, volume or image of the tests is left except the real test image

- [ ] **Task 3: The release checks the new behaviour** (XS, depends on 2) (R6, R7)
  - Acceptance: the database check reads `/app/dist/data/database.db`, the entrypoint test runs before the push, and a container of 1 MB or more stops the release
  - Acceptance: smoke test, image scan and database tests are otherwise unchanged
  - Verify: `actionlint .github/workflows/docker-publish.yml`; the commands of the changed steps on the real image
  - Files: `.github/workflows/docker-publish.yml`

- [ ] **Task 4: Upgrade and way back, by hand** (S, depends on 2) (R2, R3, R5)
  - Acceptance: a volume filled by today's image, then the new image with today's `docker-compose.yml` settings and the query log on: bundled database in use, old copy gone, log written, smoke test passes
  - Acceptance: today's image on the same volume afterwards copies its database again and answers
  - Verify: the results are written into the table of the spec
  - Files: `spec/SPEC-docker-single-db.md`

- [ ] **Task 5: Documents and final check** (S, depends on 3 and 4)
  - Acceptance: `README.md` (Hungarian) describes the update, the deleted old copy and how to use an own database; `AGENTS.md` and `CHANGELOG.md` describe the new behaviour
  - Acceptance: point 1 under "Size of the Docker image" in `IMPROVEMENTS.md` is removed and listed as done; `capability-map.md` and the spec have the new status
  - Verify: every success criterion of the spec is ticked; no document still says that the database is copied to `/data`
  - Files: `README.md`, `AGENTS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`, `spec/capability-map.md`

## Done when

- [ ] All tasks are ticked and committed, and the test images are removed
- [ ] Asked before pushing and opening the pull request to `dev`
