# Spec Delta: Decree and annex citations

Status: implemented on `fix/decree-and-annex-citations` (2026-12-27), one criterion open
Module: `decree-annex-citations` in [`capability-map.md`](capability-map.md)
Builds on: [`SPEC-fundamental-law-articles.md`](SPEC-fundamental-law-articles.md), R5 to R7. Everything not named here is inherited.

## Objective

A cited decree, instruction or resolution finds itself, not a document that mentions it. A cited annex is checked like a section. This closes the known cases where `validate_citation` says "valid" without having checked what was cited.

## Current behaviour

Measured on 2026-12-26 on the database of #47 (74,496 documents):

| Citation | Today | Problem |
|---|---|---|
| `45/2014. (II. 26.) Korm. rendelet 1. §` | valid, for `1084/2014. (II. 26.) Korm. határozat` | **Wrong document** |
| `87/2007. (IV. 25.) Korm. rendelet 1. §` | not valid, looked up in `212/2007.` | **Wrong document** |
| `2012. évi I. törvény 99. melléklet` | valid | **False "valid"**: there is no such annex |
| `hu-law-2012-1-00-00 s9999a` | valid | The same |
| `210/2009. (IX. 29.) Korm. rendelet 1. melléklet` | "Document not found" | Decree and annex both exist |
| `hu-law-2009-210-20-22 1. melléklet` | valid, without the annex | The annex is not checked |
| `2012. évi I. törvény 3. § és 9999. §` | valid, for `3. §` only | The second section is dropped without a word |

- **Decrees:** `ResolveDocumentID` takes the first title that contains the text. For 410 of 67,579 identifiers (286 decrees, 101 instructions, 23 resolutions) that is another document. This affects every tool that takes a law, not only citations.
- **Annexes:** 54,968 provisions in 20,762 documents are annexes. `get_provision` finds them; citations do not.

## New behaviour

**D1. The document that carries the identifier wins.** A text that starts with an identifier (`45/2014. (II. 26.) Korm. rendelet`) finds the document whose title starts with it. Only if there is none does the search inside titles apply, as today. If the document exists but the typed text goes on differently from its title (`45/2014. (II. 26.) Korm. rendelet végrehajtásáról`), the answer is "not found", as today.

**D2. Never guess between two.** If several titles start with the same identifier (3 cases with a full date, more without one), the document whose title is exactly the typed text wins. Otherwise the answer is "not found".

**D3. Annexes are read** wherever R5 to R7 read a section: after a law, its title or short name, a decree, or a database ID. Accepted: `1. melléklet`, `1. számú melléklet`, `3/A. melléklet`, and the inflected `melléklete`. Text after the annex, such as `2. pont`, is ignored.

`normalized` reads `… 1. melléklet (Annex 1)`.

**D4. Stored references after a database ID are read:** `hu-law-2012-1-00-00 s11a`, `hu-law-2009-210-20-22 s1mellklet`. They are what the tools themselves return as `provision_ref`.

**D5. An annex that was not read is never "valid".** The rule R6 covers `melléklet` too. After a database ID, any text that was not understood makes the citation not valid. A plain title stays valid (322 titles contain `melléklet`).

**D6. More than one section: a warning.** `2012. évi I. törvény 3. § és 9999. §` still reports on `3. §`, and a warning says that only this one was checked.

**D7. Resolutions and instructions are read like decrees.** Sections and annexes are read after a `határozat` or `utasítás`: `23/2006. (MK 120.) GKM utasítás 1. melléklet`, `… 1. §`. D2 to D6 apply to them too.

**D8. A document that is not in the database is "not found".** This holds for a cited law, decree, resolution or instruction. `1992. évi I. törvény 1. §` is not valid for `1992. évi II. törvény`, whose title only mentions the cited law. `143/1991. (XI. 8.) Korm. rendelet 1. §` is not valid for the document that mentions this decree. The same holds for a document cited without a section, and narrows the last step of D1. A law whose title writes its number differently (`1959. IV. TÖRVÉNY`) is still found, and so is a resolution whose title starts with the issuer.

**D9. `1. §` is valid only for a §.** About 34,000 resolutions have only numbered points, stored with the title `1` instead of `1. §`; treaties have articles (`1. Cikk`). Cited as `1. §`, they are not valid, and the warning says what the document has under that number. This holds for every kind of document and for `§` after a database ID. References without `§` (`hu-law-… s1`, D4) still find points and articles.

**D10. Points are not stored as sections.** About 5,000 points of instructions have the title `13. §`, although their text starts with `13.`. The parser gives them the title `13`, like the points of resolutions; reference, section and text stay the same. The seed files are corrected from the cached pages, without fetching anything, and the database is rebuilt.

**D11. A single number does not find a range.** `4–6. §` is stored with the reference `s46`, so `46. §` found it. About 9,000 ranges in 3,687 documents are stored this way. A typed number finds only the section with that number, in every tool that looks up a section. The range is still found by its reference (`hu-law-… s46`), and in `get_provision` when it is typed as a range (`4–6`).

## Success criteria

- [x] All 67,652 identifiers find a document whose title starts with them; the 3 shared ones find none. Counted are the different title starts up to the first `rendelet`, `határozat`, `utasítás` or `közlemény`, with or without a date; the 67,579 above are an earlier count.
- [x] Every row of "Current behaviour" gives the right document and an honest result.
- [x] In a sample of at least 500 documents with annexes, an existing annex is valid and an invented one is not, by reference and by database ID.
- [x] `tools/citation-eval/compare.py`, the comparison of old and new server used for #47, shows no correct citation that became wrong.
- [x] In a sample of resolutions and instructions, an existing section or annex is valid and an invented one is not.
- [x] No citation of a law, decree, resolution or instruction that is missing from the database is valid.
- [ ] No point or article cited as `§` is valid, and no existing `§` became not valid. **Open for two articles:** `46. §` in `hu-law-2009-91-00-00` and `13. §` in `hu-law-2015-41-00-00` are valid, because `4–6. §` and `1–3. §` have the same reference. In the samples all else is right. Moved to `IMPROVEMENTS.md`.
- [x] A lookup by identifier is not slower than today.
- [x] `go test ./...` passes with no database test skipped. Only D10 changes stored data; after its rebuild the search scores are not worse.

## Boundaries

- **Ask first:** a new column or index in the database, if the lookup turns out too slow without one.
- **Never:** answer with the "closest" decree or annex.

## Files

`internal/statute/statute.go`, `internal/tools/validate_citation.go`, `internal/tools/format_citation.go`, `internal/ingest/parser.go`, their tests, `data/seed`, `TOOLS.md`, `CHANGELOG.md`, `IMPROVEMENTS.md`.

## Out of scope (deferred)

- **Checking every section of a list or range:** needs a result with several provisions. D6 only makes the gap visible.
- **Well-known short names** (`Mt.`, `Ptk.`, `Infotörvény`) without the law: they need a checked list of names.
- **Points of a resolution** (`1. pont`): not stored as provisions of their own in every document.
- **The ranking of the Fundamental Law in the search:** stays in `IMPROVEMENTS.md`.

## Decisions

1. D6 warns; it does not make the citation not valid (2026-12-26).
2. Added while building: the last sentence of D1, and D7 to D11 (2026-12-26 and 27). D10 changes data, which was first ruled out.
