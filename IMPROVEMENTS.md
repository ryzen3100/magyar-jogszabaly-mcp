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

## Laws stored twice

A few laws are in the database under two IDs, for example the information rights act as `act-cxii-2011-info-self-determination` and `hu-law-2011-112-00-00`. Their sections compete in the results. The `act-…` and `criminal-code-cybercrime` copies come from the original project; removing them would break clients that use those IDs.

## Search ideas that did not help

Tried on 2026-12-26 on `questions.json` and `tuning.json` (231 questions), after the word forms and the longer word list were in:

- Raising sections that hold the query words close together: +2 of 200, not worth reading 100 provisions for each search.
- Splitting rare compound words ("illetékkedvezmény"): no gain.
- Scoring a law by how many of the query words it covers: worse.
- More weight for the ranking prior, a larger candidate pool: no gain.

What helps is reaching the wording of the law. Questions the search still misses mostly lack a word that leads there, so extend `legal_terms.txt` first.
