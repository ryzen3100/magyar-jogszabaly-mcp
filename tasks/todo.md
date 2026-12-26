# Tasks: Decree and annex citations

Plan: [`plan.md`](plan.md). Every task starts with a failing test and ends with `go build ./... && go vet ./... && go test ./...`, no database test skipped, and one commit.

- [ ] **Task 0: Keep a build of the old server** (XS, depends on nothing)
  - Acceptance: a binary built before any change lies outside the repository
  - Verify: `compare.py` with this binary twice prints the state described in the plan
  - Files: none

- [ ] **Task 1: A cited decree finds itself** (S, depends on 0) (D1, D2)
  - Acceptance: `45/2014. (II. 26.) Korm. rendelet` and `87/2007. (IV. 25.) Korm. rendelet` find themselves; `6/2017.` never finds `206/2017.`
  - Acceptance: with two titles of the same start, the exact title wins, otherwise nothing is found
  - Acceptance: all 67,579 identifiers find a document whose title starts with them, except the 3 shared ones; a lookup is not slower than before
  - Verify: `go test ./internal/statute ./internal/tools`; `compare.py`: no `decree-ref` or `title` wrong
  - Files: `internal/statute/statute.go`, `internal/statute/statute_test.go`

- [ ] **Task 2: Annexes are read** (M, depends on 1) (D3)
  - Acceptance: every form in D3 is valid for an annex that exists, and not for one that does not, after a law, a title, a short name, a decree and an ID
  - Acceptance: `normalized` reads `… 1. melléklet (Annex 1)`, and `format_citation` writes `1. melléklet` without `§`
  - Verify: `go test ./internal/tools`; `compare.py`: all annex kinds right
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`, `internal/tools/format_citation_test.go`

- [ ] **Task 3: Nothing unread after a law is "valid"** (S, depends on 2) (D4, D5)
  - Acceptance: `hu-law-2012-1-00-00 s11a` and `hu-law-2009-210-20-22 s1mellklet` are valid; `hu-law-2012-1-00-00 s9999a` and `hu-law-2012-1-00-00 anything` are not
  - Acceptance: an annex that could not be read makes the citation not valid; the 322 titles with `melléklet` give the same result as before or find themselves
  - Verify: `go test ./internal/tools`; `compare.py`: 0 answers got worse
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`

- [ ] **Task 4: A warning when only the first section was checked** (S, depends on 3) (D6)
  - Acceptance: `2012. évi I. törvény 3. § és 9999. §` is valid for `s3` with a warning that names what was checked
  - Acceptance: no warning for `116. § (2) bekezdés a) pont` and `1. melléklet 2. pont`
  - Verify: `go test ./internal/tools`
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`

- [ ] **Task 5: Documents and final check** (S, depends on 4)
  - Acceptance: `TOOLS.md` and `CHANGELOG.md` describe the new forms and what is now rejected
  - Acceptance: the two tasks in `IMPROVEMENTS.md` (citations that find another document; annexes and references) are ticked and their sections deleted; the status of the spec is `implemented`
  - Verify: `compare.py --laws 2000` covers at least 500 documents with annexes, 0 answers got worse; every success criterion of the spec is ticked
  - Files: `TOOLS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`, `spec/SPEC-decree-annex-citations.md`

## Done when

- [ ] All tasks are ticked and committed
- [ ] Asked before pushing and opening the pull request to `dev`
