# Implementation Plan: Database tests before a release

Source spec: spec/SPEC-release-db-tests.md

Status: built, not merged (spec and plan approved 2026-12-27). Tasks: [`todo.md`](todo.md). Branch: `ci/release-db-tests` from `dev`.
The plan of the previous module is in the history of these files (#48).

## Overview

First one helper that decides between skip and failure, then every test on the real database moves to it, then the release runs them.

```
1 helper, internal/store ─→ 2 internal/tools ─┬→ 3 citation test ─┬→ 5 documents, final check
                                              └→ 4 workflow ──────┘
```

## Where things are

- `RealDBPath`, `RealDBAvailable` in `internal/store/storetest/storetest.go`. The second returns only yes or no, so the reason is lost.
- Six tests and one benchmark repeat the same block: ask `RealDBAvailable`, count the skip, open, close. One is in `internal/store`, the rest are in `internal/tools`.
- `internal/store/store_test.go` and `internal/tools/main_test.go` each have a `TestMain` that prints how many tests were skipped, each with its own counter.
- `docker-publish.yml`: the new steps go between "Build database from seed data" and "Set up Docker Buildx".

## Decisions

- **A check that returns an error, and a thin helper on top.** `checkRealDB(path) error` says why a database is unusable and is tested with temporary files. `OpenRealDB(tb testing.TB) *sql.DB` skips or fails, and closes the database with `tb.Cleanup`.
- **`tb.Cleanup` instead of `defer`:** it waits for parallel subtests, so the comment in `search_ranking_test.go` about not using `t.Parallel` loses its reason. The test stays sequential anyway; its order is not part of this module.
- **The skip notice moves into `storetest`,** with one counter that is safe for parallel tests. Both `TestMain` functions call it. The text stays the same.
- **`RealDBAvailable` goes away** once nothing uses it. Otherwise a new test could still skip silently.
- **Two steps in the workflow:** tests, then the benchmark alone. The benchmark is measured without other load, and by then the database is in the file cache.

## Checks

- **Without a database:** a second checkout (`git worktree`) in the scratchpad or `~/.cache`; it has no `data/database.db`. The real database is never moved or renamed.
- **With a database:** `data/database.db` on this machine is current. This module changes no data, so nothing is rebuilt (13.5 minutes saved).
- **R6 was tried in advance** (2026-12-27): every row already gives the required answer, all of them together in 0.25 s.
- All tests with the database take 25 s here. `internal/ingest` and `internal/tools` are the slow ones and already run at the same time.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| The failure path is written but never works in the release | High | Task 4 runs the exact workflow commands in a checkout without a database |
| The first real run is the release itself | Medium | A failure publishes nothing; `latest` stays. Read the log of that run and note the time in the spec |
| A busy GitHub machine makes a search slower than 2 s | Low | Accepted (spec, decision 2): run the job again. If it happens more than once, ask before changing anything |
| A data update changes a law used in R6 | Low | The test checks validity, document and reference, not the text of the law |

## Open questions

None.
