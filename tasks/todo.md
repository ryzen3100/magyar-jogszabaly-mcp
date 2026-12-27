# Tasks: Decree and annex citations

Plan: [`plan.md`](plan.md). Every task starts with a failing test and ends with `go build ./... && go vet ./... && go test ./...`, no database test skipped, and one commit.

- [x] **Task 0: Keep a build of the old server** (XS, depends on nothing)
  - Acceptance: a binary built before any change lies outside the repository
  - Verify: `compare.py` with this binary twice prints the state described in the plan
  - Files: none

- [x] **Task 1: A cited decree finds itself** (S, depends on 0) (D1, D2)
  - Acceptance: `45/2014. (II. 26.) Korm. rendelet` and `87/2007. (IV. 25.) Korm. rendelet` find themselves; `6/2017.` never finds `206/2017.`
  - Acceptance: with two titles of the same start, the exact title wins, otherwise nothing is found
  - Acceptance: all 67,579 identifiers find a document whose title starts with them, except the 3 shared ones; a lookup is not slower than before
  - Verify: `go test ./internal/statute ./internal/tools`; `compare.py`: no `decree-ref` or `title` wrong
  - Files: `internal/statute/statute.go`, `internal/statute/statute_test.go`

- [x] **Task 2: Annexes are read** (M, depends on 1) (D3)
  - Acceptance: every form in D3 is valid for an annex that exists, and not for one that does not, after a law, a title, a short name, a decree and an ID
  - Acceptance: `normalized` reads `… 1. melléklet (Annex 1)`, and `format_citation` writes `1. melléklet` without `§`
  - Verify: `go test ./internal/tools`; `compare.py`: all annex kinds right
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`, `internal/tools/format_citation_test.go`

- [x] **Task 2b: Resolutions and instructions are read like decrees** (S, depends on 2) (D7)
  - Acceptance: an existing section or annex after a `határozat` or `utasítás` is valid, an invented one is not; `23/2006. (MK 120.) GKM utasítás 1. melléklet` is valid
  - Acceptance: titles that mention a section or an annex give the same result as before
  - Verify: `go test ./internal/tools`; `compare.py`, extended with resolutions and instructions: all right, 0 answers got worse
  - Files: `internal/tools/validate_citation.go`, `internal/tools/annex_citation.go`, their tests, `tools/citation-eval/compare.py`

- [x] **Task 3: Nothing unread after a law is "valid"** (S, depends on 2b) (D4, D5, D8)
  - Acceptance: `hu-law-2012-1-00-00 s11a` and `hu-law-2009-210-20-22 s1mellklet` are valid; `hu-law-2012-1-00-00 s9999a` and `hu-law-2012-1-00-00 anything` are not
  - Acceptance: an annex that could not be read makes the citation not valid; the 322 titles with `melléklet` give the same result as before or find themselves
  - Acceptance: `1992. évi I. törvény` and `1992. évi I. törvény 1. §` are "not found"; `1959. évi IV. törvény` is still found
  - Acceptance: a decree, resolution or instruction that is only mentioned in another title is "not found", with and without a section, such as `143/1991. (XI. 8.) Korm. rendelet 1. §`
  - Verify: `go test ./internal/tools`; `compare.py`: 0 answers got worse
  - Files: `internal/statute/statute.go`, `internal/tools/validate_citation.go`, `internal/tools/annex_citation.go`, their tests

- [x] **Task 3b: `1. §` is valid only for a §** (S, depends on 3) (D9)
  - Acceptance: a point or an article cited as `§` is not valid, by reference, title and ID, and the warning names what is there; `hu-law-… s1` still finds it
  - Acceptance: every stored `§` cited as `§` is still valid
  - Verify: `go test ./internal/tools`; `compare.py`, extended with points and articles cited as `§`: 0 other answers got worse
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`, `tools/citation-eval/compare.py`

- [x] **Task 3c: Points are not stored as sections** (M, depends on 3b) (D10)
  - Acceptance: a numbered block whose text has no `§` gets the number as title; a real `§` keeps its title, also where the text starts unusually
  - Acceptance: in `data/seed` only titles change, and only of points; the text of every provision is the same as before
  - Acceptance: after the rebuild, points of instructions cited as `§` are not valid, and every real `§` is
  - Verify: `go test ./...`; `compare.py`: 0 answers got worse; `search-eval` before and after the rebuild
  - Files: `internal/ingest/parser.go`, its tests, `data/seed`

- [x] **Task 4: A warning when only the first section was checked** (S, depends on 3c) (D6)
  - Acceptance: `2012. évi I. törvény 3. § és 9999. §` is valid for `s3` with a warning that names what was checked
  - Acceptance: no warning for `116. § (2) bekezdés a) pont` and `1. melléklet 2. pont`
  - Verify: `go test ./internal/tools`
  - Files: `internal/tools/validate_citation.go`, `internal/tools/validate_citation_test.go`

- [x] **Task 4b: Review of tasks 1 to 4 as a whole** (M, depends on 4)
  - Acceptance: no citation takes longer than 1 second; today one of a missing decree with ten annexes takes 20 seconds, and one with twelve sections 5.5
  - Acceptance: each of D1 to D10 has a test that fails when its code is switched off
  - Acceptance: overlapping patterns, unneeded guards and code that the spec does not ask for are removed, without changing an answer
  - Acceptance: a `normalized` citation of a point is not one that D9 rejects (`hu-law-2025-207-30-76 1` gives `1. §` today)
  - Acceptance: `compare.py` takes about a minute again
  - Verify: `go test ./...`; `compare.py`: same table as before
  - Files: as in tasks 1 to 4, `tools/citation-eval/compare.py`

- [x] **Task 5: Documents and final check** (S, depends on 4b)
  - Acceptance: `TOOLS.md` and `CHANGELOG.md` describe the new forms and what is now rejected
  - Acceptance: the two tasks in `IMPROVEMENTS.md` (citations that find another document; annexes and references) are ticked and their sections deleted; the status of the spec is `implemented`
  - Verify: `compare.py --laws 2000` covers at least 500 documents with annexes, 0 answers got worse; every success criterion of the spec is ticked
  - Result: one criterion was left open, two articles were valid as `§`; task 6 closed it
  - Files: `TOOLS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`, `spec/SPEC-decree-annex-citations.md`

- [x] **Task 6: A single number does not find a range** (S, depends on 5) (D11)
  - Acceptance: `46. §` in `hu-law-2009-91-00-00` and `13. §` in `hu-law-2015-41-00-00` are not valid and say that the number is an article; no stored range is valid for a single number
  - Acceptance: ranges are still found by reference, and in `get_provision` as a range; every stored single `§` is still found
  - Acceptance: the open criterion of the spec is ticked, and `IMPROVEMENTS.md`, `CHANGELOG.md` and `TOOLS.md` say the same as the code
  - Verify: `go test ./...`; `compare.py`, extended with ranges cited by a single number: 0 answers got worse
  - Files: `internal/tools/provision_ref_query.go`, its test, `tools/citation-eval/compare.py`, the documents

## Done when

- [x] All tasks are ticked and committed
- [x] Asked before pushing and opening the pull request to `dev`
