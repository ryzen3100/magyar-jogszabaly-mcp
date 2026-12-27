# Implementation Plan: Decree and annex citations

Source spec: spec/SPEC-decree-annex-citations.md

Status: ready to build (spec approved 2026-12-26). Tasks: [`todo.md`](todo.md). Branch: `fix/decree-and-annex-citations`.
The plan of the previous module is in the history of these files (#47).

## Overview

First find the right document, then read annexes and stored references, and only then reject what was not read. The other way round, correct citations would be rejected for a while.

```
0 old build
1 right document (D1, D2) ─→ 2 annexes (D3) ─→ 2b resolutions, instructions (D7) ─→ 3 references, strict IDs, missing documents (D4, D5, D8) ─→ 3b § or point (D9) ─→ 3c points in the data (D10) ─→ 4 several sections (D6) ─→ 4b review ─→ 5 documents ─→ 6 ranges (D11)
```

## Where things are

- `ResolveDocumentID` (`internal/statute/statute.go`): exact ID, then a search inside all titles, then `resolveDecreeRef`. That last one is already anchored at the start of the title and refuses to guess between two, but it knows only `rendelet`.
- `parseLawSection` and the patterns from `lawRefRe` on (`internal/tools/validate_citation.go`): the forms added in #47. The check for unread sections is in `ValidateCitation`, `sectionMarkRe`.
- `annexRefRe` in `internal/statute` already reads annexes for `get_provision`. `sectionLabel` writes a section the way it is cited and needs the annex form.

## Decisions

- **Move the anchored search before the search inside titles** and extend it to `határozat`, `utasítás` and `közlemény`. `6/2017.` is also part of `206/2017.`, so the start of the title matters.
- **Two hits: an exact title wins, otherwise "not found".** No fallback to the search inside titles then, because it would pick one of them.
- **A pattern with a wildcard at the end only** (`LIKE 'x%'`) still reads all titles, as today. Measure before thinking of an index; an index needs approval (spec, Boundaries).
- **D6 looks at the text after the section that was read.** `(2) bekezdés`, `a) pont` and `2. pont` are not further sections; another `§`, `cikk` or `melléklet` is.

## Checks

- `python3 tools/citation-eval/compare.py <old> <new>` cites laws, decrees and annexes from the database, about 30 s. State before the change: every annex kind wrong (1 exception: invented annexes of decrees), 2 of 150 decrees wrong, 1 title wrong, all else right.
- All 67,579 identifiers once, at the end of task 1. Do it in Go with several workers in one process, not through the server. Keep the check out of the normal tests, or behind an environment variable like `HU_STRIP_VERIFY`.
- The tests on the real database read `data/database.db`, which already holds the data of #47. Only task 3c rebuilds it.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| A short form that worked by luck is now "not found", because two documents share it | Medium | Intended (D2); list the changed cases in task 1 and look at them |
| `melléklet` in a title is taken for a cited annex | Medium | A plain title is recognized first; 322 such titles checked in task 3 |
| D5 rejects a database ID followed by harmless text | Low | Intended; the warning says what was not read |
| `LOWER()` in SQLite does not fold `Á`, `Ő` | Low | Existing limit; do not widen it here |

## Open questions

None.
