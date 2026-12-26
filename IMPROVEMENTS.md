# Possible improvements

Ideas that were looked at and put off, with what is known about them. Remove an entry once it is done.

## Semantic search

**Status:** put off on 2026-12-26, to be revisited.

Search matches word stems plus a hand-written list of everyday → legal terms. It misses a question whose words are neither in the law nor on the list. Embeddings would match by meaning.

Tested on a sample of 8,610 provisions and 31 questions. The sample is easier than the full database, so do not compare these numbers with `tools/search-eval`:

| Search | Section in top 10 | Law in top 10 | Runs a model for each question |
|---|---|---|---|
| Keywords, stemmed | 6 | 19 | no |
| Static word vectors (potion-multilingual-128M) + keywords | 8 | 24 | no |
| EmbeddingGemma 2 270M | 12 | 25 | yes |
| BGE-M3 | 25 | 31 | yes |
| BGE-M3 + keywords, equal weight | 18 | 28 | yes |

The keyword row predates the current ranking and word list.

- The vectors of the laws can be built ahead of time, but every question has to go through the same model. That breaks the rule that search works offline, in little memory and without a model, so it can only be an optional extra, for example for users who run Ollama.
- A model inside the server (Hugot with multilingual-e5-small) took about 0.25 s per question on 2 old cores and peaked at about 1.6 GB of memory. Its accuracy was not tested.
- `modernc.org/sqlite` v1.57 already includes sqlite-vec.
- Before starting: repeat the comparison on the full database against the current search, with the larger question set.

## Missing articles of the Fundamental Law

Articles A) to U) of the Fundamental Law (`hu-law-2011-4301-02-00`) are not in the seed file, which starts at article I. The importer probably does not recognize lettered articles; this has not been investigated.

## Sections that share a reference

Seven pairs of sections still collide on `provision_ref`, for example in `hu-law-2007-323-20-22` (`s35`), and only the longer one is stored. Treaty articles, the other 6,903 cases, are kept apart by `separateArticles` in `internal/builddb`.

## Headings of sections, and wrong chapters

**Status:** measured on 2026-12-26, not implemented.

- The importer (`accumulateSections`) stores only `fejezet`/`fejezetCim`. It drops the headings right above the sections (`alcim`, `tagoloCim`), for example "39. A felmondási idő" above § 69 of the Labour Code. About 83,000 sections of laws that are not repealed have one.
- It also keeps the last chapter when a new book, part or title (`konyvcim`, `reszcim`, `cim`) starts without a chapter: Ptk. 7:58 (inheritance) is stored under "Felelősség az állatok károkozásáért". A comparison found up to 4,100 such sections in 110 laws; some of those differ only in format.
- Effect on the search, with the headings as a fourth index column of weight 4 and the chapters corrected (section in top 3 / top 10): `tuning.json` 79/119 to 88/120 of 200, `hidden.json` 224/330 to 225/343 of 675.
- The original pages are cached in `data/source`, so no download is needed. It changes the parser, up to 11,000 seed files, the schema and the index, and needs a database rebuild.

## Laws stored twice

A few laws are in the database under two IDs, for example the information rights act as `act-cxii-2011-info-self-determination` and `hu-law-2011-112-00-00`. Their sections compete in the results. The `act-…` and `criminal-code-cybercrime` copies come from the original project; removing them would break clients that use those IDs.

## Search ideas that did not help

Tried on 2026-12-26 on `questions.json` and `tuning.json` (231 questions), after the word forms and the longer word list were in:

- Raising sections that hold the query words close together: +2 of 200, not worth reading 100 provisions for each search.
- Splitting rare compound words ("illetékkedvezmény"): no gain.
- Scoring a law by how many of the query words it covers: worse.
- Lowering each further section of the same law: finds more laws (top 10: 167 to 177 of 200), but no more sections.
- More weight for the ranking prior, a larger candidate pool: no gain.

When the search is limited to the right law, the section is in the top 10 for 165 of the 200 tuning questions, against 119 without. The tool description therefore tells clients to search again with `document_id`.

What helps is reaching the wording of the law. Questions the search still misses mostly lack a word that leads there, so extend `legal_terms.txt` first.
