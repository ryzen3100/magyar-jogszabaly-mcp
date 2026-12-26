# Tasks: Fundamental Law articles

Plan: [`plan.md`](plan.md). Every task starts with a failing test and ends with `go build ./... && go vet ./...` and the tests of the packages it touched.

## Phase 1: strict lookup

- [x] **Task 0: Record the starting point** (XS, depends on nothing)
  - Acceptance: branch created; `search-eval` totals of the current code and database noted here, without `-v`
  - Verify: totals match the baseline in `IMPROVEMENTS.md`, or the difference is explained
  - Files: `tasks/todo.md`
  - Result (section @3/@10/@50, law @3/@10/@50), same as the baseline: hidden 230/335/480, 472/528/604; questions 23/27/31, 28/30/31; tuning 85/120/157, 143/170/188; unseen 24/34/36, 32/36/37

- [x] **Task 1: `I)` and `I.` are different references** (S, depends on nothing) (R3)
  - Acceptance: `I) cikk`, `i) cikk`, `I)` and `sibetu` find only the lettered article; `I. cikk`, `I` and `si` only the Roman one
  - Acceptance: `B. cikk` and `B` do not find `B)`; `3) cikk` and `II) cikk` work as before
  - Verify: `go test ./internal/statute ./internal/tools`
  - Files: `internal/statute/statute.go`, `internal/statute/statute_test.go`, `internal/tools/article_ref_test.go`; `internal/tools/provision_ref_query.go` if needed

- [x] **Task 2: `Alaptörvény` means the Fundamental Law** (S, depends on nothing) (R4)
  - Acceptance: every name in R4 resolves to `hu-law-2011-4301-02-00`, in any letter case
  - Acceptance: the full title of `1311/2011. (IX. 12.) Korm. határozat` still finds that resolution; a database without the Fundamental Law behaves as before
  - Verify: `go test ./internal/statute ./internal/tools`
  - Files: `internal/statute/statute.go`, `internal/statute/statute_test.go`

### Checkpoint A

- [x] All tests pass with the current database, none skipped
- [x] `get_provision` `I) cikk` answers "not found" instead of the wrong article

## Phase 2: honest citations

- [x] **Task 3: Read the usual citation forms** (M, depends on 1 and 2) (R5, R7)
  - Acceptance: a test first records what today's supported forms return; those results do not change
  - Acceptance: every form in R5 and R7 is valid for a section that exists, and not for one that does not
  - Acceptance: `normalized` reads as in R5 for lettered articles
  - Verify: `go test ./internal/tools`; short run of `FuzzParseCitation`
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`; `internal/tools/format_citation_test.go`, because `format_citation` uses the same parser

- [x] **Task 4: An unread section is never "valid"** (S, depends on 3) (R6)
  - Acceptance: `2012. évi I. törvény 116-118. §` gives `valid: false` and a warning that the section could not be read
  - Acceptance: a citation that is only a title stays valid, also when the title contains `§` or `cikk`
  - Verify: `go test ./internal/tools`
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`

### Checkpoint B

- [x] All tests pass, none skipped
- [x] On the real database: a sample of sections from many laws, cited by formal reference and by full title, is valid; the same laws with an invented section are not
- [x] On the real database: the 1,402 titles with `§` or `cikk` give the same result as before
- Result: 657 laws by formal reference, title, short name and ID: every existing section valid, every invented one not. Of the titles, 756 that were "valid" for another law now find themselves; 53 are longer than the 512 characters allowed, as before.

## Phase 3: the articles

- [x] **Task 5: The parser recognizes lettered articles** (S, depends on nothing) (R1, R2)
  - Acceptance: an excerpt of the page gives `I)` / `sibetu` / `I) Cikk` and, separately, `I` / `si` / `I. Cikk`
  - Acceptance: a block starting with `B) cikk` without the class `cikkBetu` starts no article
  - Acceptance: old and new parser differ in one of the 74,486 pages only
  - Verify: `go test ./internal/ingest`; corpus comparison
  - Files: `internal/ingest/parser.go`, `internal/ingest/parser_test.go`

- [x] **Task 6: Add the 21 articles to the data** (S, depends on 1, 4 and 5)
  - Acceptance: the seed file holds 108 provisions, the 87 old ones unchanged; no other seed file changed
  - Acceptance: a test on the real database finds and validates A) to U) by name, and `I) cikk` is the coat of arms
  - Verify: read the seed diff; `go run ./cmd/build-db`; `go test ./...`, none skipped
  - Files: `data/seed/hu-law-2011-4301-02-00.json`, `internal/tools/provision_ref_query_test.go`

- [x] **Task 7: Search scores and documents** (M, depends on 6)
  - Acceptance: the query about the forint puts `K)` in the top 10, and in the top 3 with `document_id`; no total drops by more than 1 question
  - Acceptance: tool descriptions and `TOOLS.md` name the form `B) cikk`; the changelog lists the citations that are now rejected; the task in `IMPROVEMENTS.md` is ticked, its section deleted and the baseline replaced
  - Verify: `go run ./tools/search-eval tools/search-eval/*.json`; `go test ./...`
  - Result: scores unchanged; `K)` is first with `document_id`, but not in the top 50 without. Open, see `IMPROVEMENTS.md`
  - Files: `internal/tools/schemas.go`, `TOOLS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`

### Checkpoint C: done

- [ ] Every success criterion in the spec is ticked (one is half met, see task 7)
- [x] `govulncheck ./...`: only GO-2026-7052 in the local Go 1.27.4; nothing from this change
- [ ] Pull request to `dev`, after your go-ahead
