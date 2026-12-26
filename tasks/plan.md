# Implementation Plan: Fundamental Law articles

Source spec: [`spec/SPEC-fundamental-law-articles.md`](../spec/SPEC-fundamental-law-articles.md)
Status: approved (2026-12-26). Tasks: [`todo.md`](todo.md)

## Overview

First make lookup and citations strict, then add the 21 articles. In this order no step can return `I.` for `I)`, and the wrong answers of today are fixed before the data changes.

```
0 baseline
1 references (R3) ──┐
2 name of the law (R4) ──┴─→ 3 read citations (R5, R7) ─→ 4 reject unread ones (R6)
5 parser (R1, R2)
1, 4, 5 ─→ 6 seed file and database ─→ 7 search scores and documents
```

Branch: `fix/fundamental-law-articles` from `dev`, one commit for each task, one pull request to `dev`.

## Decisions

- **Task 3 before task 4.** Rejecting unread sections before the usual forms are read would reject correct citations.
- **Lettered articles get their own pattern in `internal/statute`,** checked before `articleRefRe`. That pattern stays as it is for numbers and longer Roman numerals.
- **The names of the Fundamental Law are a fixed list** that leads to its ID if the database holds it. Sorting title matches differently would change the result for other laws.
- **R6 compares with the title.** If the typed law reference is part of the title, it is a title and stays valid. If not, and it contains `§` or `cikk`, a section was left unread.
- **New citation forms are tried after the existing patterns,** so that citations read today keep their result.
- **The seed file is written by the existing re-parse test** (`HU_REPARSE=1`) on a separate folder holding only this law, then copied. Run on the whole corpus, it could rewrite other files.

## Slow steps

| Step | How it is kept short |
|---|---|
| Comparing old and new parser on 74,489 pages | One worker per core; memory use watched, as about 5 GB is free |
| `build-db` | Once, after task 5; 24 GB of disk is free, the file takes 2.4 GB |
| `search-eval` | Question sets run at the same time; twice in total (tasks 0 and 7) |
| Tests | The package in question during a task, everything at checkpoints |

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| R6 or R7 changes the result of a citation that is right today | High | Table of today's forms as a test before the change; checked against the real database at checkpoint B |
| An amending law has `3. §` in its title, and it is taken for the cited section | High | The last `§` or `cikk` counts, and a plain title is recognized first; tests with real titles |
| `V) cikk` for a treaty article `V.` is no longer found | Low | Intended: the parenthesis decides (R3). Mentioned in the changelog |
| The parser changes another law | Medium | Class `cikkBetu` only; comparison of the whole corpus |
| 21 new provisions shift search scores | Low | Scores before and after; limit in the spec |

## Open questions

None. R7 was approved on 2026-12-26.
