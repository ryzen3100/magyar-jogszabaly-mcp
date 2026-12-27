# Tasks: Database tests before a release

Plan: [`plan.md`](plan.md). Every task ends with `go build ./... && go vet ./... && go test ./...`, no database test skipped, and one commit. Tasks 1 and 2 start with a failing test or check.

- [x] **Task 1: One helper opens the real database** (S, depends on nothing) (R2, R3, R4)
  - Acceptance: a missing file, an unreadable file and a database without `legal_documents` each skip without `HU_REQUIRE_DB=1` and fail with it; the message gives path and reason
  - Acceptance: `TestRealDatabase` uses the helper, and the skip notice still appears
  - Verify: `go test ./internal/store/...`, with and without `HU_REQUIRE_DB=1`
  - Files: `internal/store/storetest/storetest.go`, `internal/store/storetest/storetest_test.go`, `internal/store/store_test.go`

- [x] **Task 2: All other tests on the real database use it** (M, depends on 1) (R2, R4)
  - Acceptance: the five tests and the benchmark in `internal/tools` use the helper; `RealDBAvailable` and the old counters are gone
  - Acceptance: without a database, `HU_REQUIRE_DB=1` makes all six tests and the benchmark fail; without the variable all of them skip
  - Acceptance: the checks inside the tests are unchanged
  - Verify: `go test ./internal/tools` with the database; both cases in a checkout without one
  - Files: in `internal/tools`: `get_provision_test.go`, `search_legislation_test.go`, `provision_ref_query_test.go`, `search_ranking_test.go`, `main_test.go`; `internal/store/storetest/storetest.go`

### Checkpoint: after tasks 1 and 2

- [x] The same tests run as before, now 6 tests and 1 benchmark through one helper
- [x] No test calls `RealDBPath` to open the database itself

- [x] **Task 3: Decree and annex citations are tested on real laws** (XS, depends on 2) (R6)
  - Acceptance: each of the 7 rows of "Current behaviour" in `SPEC-decree-annex-citations.md` has a case that checks validity, document and reference, and the warning where the spec asks for one
  - Acceptance: a real section and a real annex are valid
  - Acceptance: the test was seen to fail with a wrong expected value
  - Verify: `go test ./internal/tools -run RealDb`
  - Files: `internal/tools/validate_citation_test.go`

- [ ] **Task 4: The release runs the tests** (XS, depends on 2) (R1, R5, R7)
  - Acceptance: between building the database and building the image, one step runs all tests with `HU_REQUIRE_DB=1` and `-count=1`, and one runs the benchmark once
  - Acceptance: no step ignores a failure, and the smoke test and the image scan are unchanged
  - Acceptance: the exact commands pass here with the database and fail in a checkout without one
  - Verify: `actionlint .github/workflows/docker-publish.yml`; both commands in both checkouts
  - Files: `.github/workflows/docker-publish.yml`

- [ ] **Task 5: Documents and final check** (S, depends on 3 and 4)
  - Acceptance: `AGENTS.md` describes `HU_REQUIRE_DB`, the helper and the new release steps
  - Acceptance: the task in `IMPROVEMENTS.md` is ticked and its section deleted; `capability-map.md` and the spec have the new status
  - Acceptance: `data/database.db` has the same checksum before and after all tests
  - Verify: every success criterion of the spec is ticked, except the time on GitHub
  - Files: `AGENTS.md`, `IMPROVEMENTS.md`, `spec/capability-map.md`, `spec/SPEC-release-db-tests.md`

## Done when

- [ ] All tasks are ticked and committed
- [ ] Asked before pushing and opening the pull request to `dev`

## After the next release

- [ ] Read the log of the first run, write the added time into the spec and tick its last criterion
