# Spec: Database tests before a release (V1)

Status: done (2026-12-27, #50)
Module: `release-db-tests` in [`capability-map.md`](capability-map.md)

## Objective

No Docker image is published if the tests on real laws fail on the database inside it, or did not run.

The users are the maintainer, who learns of a wrong section or ranking before the release, and everyone who pulls `latest`.

### Current behaviour

Measured on 2026-12-27, on `dev` at `06443aa5b` and in the last four successful release runs:

| What | Today |
|---|---|
| Tests on the real database | 6 tests and 1 benchmark, in `internal/store` and `internal/tools` |
| Where they run | Only on a developer's machine. `ci.yml` and `publish.yml` have no database, and `docker-publish.yml` builds one but runs no tests |
| Missing or unreadable database | The tests skip and `go test` reports success |
| Citations of decrees and annexes (#48) | No test on the real database |
| Search time limit (2 s for one search) | In the benchmark, which no workflow runs |
| Release run | 9 to 11 minutes of the 30 allowed, 198 to 265 s of it for building the database |
| All tests with the database | 25 s on the development machine, not measured on GitHub |

## Requirements

**R1. The release runs the tests.** `docker-publish.yml` runs all tests right after building the database and before building the image. If one fails, the job stops: no image is built or pushed, and `latest` stays as it was. This covers pushes to `main`, version tags and manual runs.

**R2. In a release, a missing database is a failure.** With `HU_REQUIRE_DB=1`, every test and benchmark that needs the real database fails instead of skipping, and the message gives the path and the reason (missing, cannot be opened, or no `legal_documents` table). The workflow sets the variable.

**R3. Without the variable, nothing changes.** The tests skip without a database, so `go test ./...` still works in a fresh clone. Tests that are switched on by their own variable (`HU_LIVE_PROBE`, `HU_REPARSE` and the like) keep skipping in the release too.

**R4. One way to open the real database.** All these tests use one helper in `internal/store/storetest`, which decides between skip and failure. A new test cannot forget R2 if it uses the helper.

**R5. Always a real run.** The release does not accept a cached test result (`-count=1`). Go's test cache does not see that SQLite read the database.

**R6. Citations are tested on real laws.** A new test checks each row of "Current behaviour" in [`SPEC-decree-annex-citations.md`](SPEC-decree-annex-citations.md) against the result that spec requires, together with a real annex and a real section that must be valid.

**R7. The search time limit is checked too.** After the tests, the release runs the existing benchmark once, by itself. A search over 2 s stops the release. The limit does not change.

## Tech stack

Go's standard `testing` and GitHub Actions, as today. No new dependency, action or workflow.

## Commands

```sh
# As in the release, with a fresh data/database.db
HU_REQUIRE_DB=1 go test -count=1 ./...
HU_REQUIRE_DB=1 go test ./internal/tools -run '^$' -bench BenchmarkSearchRankingAcceptanceRealDb -benchtime 1x

go build ./... && go vet ./... && go test ./...
actionlint .github/workflows/docker-publish.yml
```

## Project structure

| Path | Change |
|---|---|
| `internal/store/storetest/storetest.go` and its test | R2, R3, R4 |
| `internal/store/store_test.go`; in `internal/tools`: `get_provision_test.go`, `search_legislation_test.go`, `provision_ref_query_test.go`, `search_ranking_test.go`, `main_test.go` | Use the helper |
| `internal/tools/validate_citation_test.go` | R6 |
| `.github/workflows/docker-publish.yml` | R1, R5, R7 |
| `AGENTS.md`, `IMPROVEMENTS.md`, `spec/capability-map.md` | Variable and new step documented, task ticked, status updated |

## Code style

A test on the real database starts with one line instead of today's block of ten:

```go
func TestFundamentalLawArticlesRealDb(t *testing.T) {
	db := storetest.OpenRealDB(t) // skips, or fails with HU_REQUIRE_DB=1
```

Names of such tests keep the ending `RealDb`.

## Testing strategy

- **The helper:** missing file, unreadable file and missing table, each with and without the variable. The tests use temporary files, never `data/database.db`.
- **The failure path:** in a checkout without a database, `HU_REQUIRE_DB=1 go test ./...` fails and names each of the tests, while plain `go test ./...` passes.
- **The new citation test:** shown to fail once with a wrong expected value, because the code it tests is already correct.
- **The workflow:** `actionlint` before the merge. The first real run is the next release, because a manual run would publish an image.

## Success criteria

- [x] With a fresh database, both release commands pass, and no test that needs the database is skipped.
- [x] Without a database, or with an unusable one, each of these tests and the benchmark fails with `HU_REQUIRE_DB=1` and skips without it.
- [x] No test opens the real database without the helper.
- [x] Every row of R6 has a case in the new test.
- [x] In `docker-publish.yml`, the tests and the benchmark come before the image is built, and no step ignores their failure.
- [x] The tests leave `data/database.db` unchanged (same checksum before and after), so the tested file is the published one.
- [x] Build, vet and tests pass, and `actionlint` reports nothing for `docker-publish.yml`. (It already reports one style note in `check-updates.yml`, which this module leaves alone.)
- [x] After the next release: the added time is written here. It is at most 5 minutes, and the whole run stays under 20 of the 30 minutes.
  - Measured in the release of #51 (2026-12-27): 18 s added, 17 s for the tests and 1 s for the benchmark, whose six searches took 0.7 s together. The whole run took 10 min 42 s.

## Boundaries

In addition to `AGENTS.md`:

- **Always:** keep the existing smoke test and image scan.
- **Ask first:** starting `docker-publish.yml` by hand; changing the time limit of the job or the 2 s for a search; changing another workflow.
- **Never:** remove or loosen a test to get a release through; let the release continue after a failed test.

## Out of scope (deferred)

- **Database tests on pull requests:** see decision 1.
- **`search-eval` and `citation-eval` in the release:** they compare two versions and need a stored baseline. They stay manual.
- **Sharing the built database between workflows:** only useful once more than one workflow tests it.
- **The copy of the database in `/data`:** belongs to `docker-single-db`.

## Decisions

1. Only releases run these tests, not pull requests (2026-12-27).
   - Building the database would add about 4 minutes to a check that takes 1.5 minutes today.
   - Accepted: a fault shows up only after the merge to `main`. No image is published, but the fix needs another round through `dev`.
   - If that happens often, the next step is to run them on pull requests from `dev` to `main`. The last six were open for 7 to 13 minutes, and the check would take about 7.
2. A slow search stops the release (2026-12-27). All six searches together take 2.4 s on the development machine, and the fault this limit guards against took 19 to 25 s. If a busy GitHub machine causes a false alarm, the job is run again.
