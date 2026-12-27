# Possible improvements

What is open and what is done, as of 2026-12-27. Open tasks have a section below with what is known about them. When one is done, tick it, add the pull request, and delete its section.

## Open

Most useful first:

- [ ] [Semantic search](#semantic-search): planned for its own session
- [ ] [Fundamental Law in the search results](#fundamental-law-in-the-search-results): short articles are not in the top 50
- [ ] [Tests that need the database](#tests-that-need-the-database): run them in CI, so that a wrong section or ranking is caught before a release
- [ ] [Conversations with 25 search rounds](#conversations-with-25-search-rounds): waits for a query log from daily use
- [ ] [Searches in repealed laws](#searches-in-repealed-laws): still use the older search
- [ ] [Sections that share a reference](#sections-that-share-a-reference): `46. §` finds `4–6. §`, a false "valid"; 7 pairs left
- [ ] [Citations that are not read](#citations-that-are-not-read): lists like `3. és 5. §`, sections of law-decrees
- [ ] [Size of the Docker image](#size-of-the-docker-image): the second copy of the database first (2.4 GB for little work)
- [ ] [Speed](#speed): load the ranking table at startup, fewer index queries
- [ ] [Headings of older laws](#headings-of-older-laws)
- [ ] [Provisions missing from the seed](#provisions-missing-from-the-seed): 5 in three laws
- [ ] [Rest of the Fundamental Law](#rest-of-the-fundamental-law): preamble, closing provisions, chapter titles
- [ ] [Laws stored twice](#laws-stored-twice): needs a decision about the old IDs

## Done

- [x] Search with word stems and an everyday → legal word list (#31)
- [x] Treaty articles no longer replace sections with the same number: 6,903 provisions restored (#34)
- [x] Opt-in query log, `query-report` and `answer-eval` (#34)
- [x] 200 tuning questions and a checker for question files (#36)
- [x] Other verb forms, missing accents and a much longer word list in the search (#37)
- [x] 675 hidden control questions on 20 topics (#38, #40)
- [x] Clients are told to search inside a law when the law is right but the section is not (#40)
- [x] Right chapters, and the headings above the sections (#41)
- [x] `get_provision` and `validate_citation` no longer confuse sections of the Civil Code: 699 of 1,602 were affected (#42)
- [x] Articles A) to U) of the Fundamental Law; a citation is no longer valid when its section was not read ([spec](spec/SPEC-fundamental-law-articles.md), #47)
- [x] A cited decree finds itself and not a document that mentions it ([spec](spec/SPEC-decree-annex-citations.md), pull request not opened yet)
- [x] Annexes and references in citations are read and checked (same spec)
- [x] Better section ranking with keywords: tried, see [Search ideas that did not help](#search-ideas-that-did-not-help)

## Semantic search

The next big step. Keyword search is close to its limit (see [Search ideas that did not help](#search-ideas-that-did-not-help)).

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
- The score to beat, keyword search on the full database on 2026-12-26 (expected section in top 3 / 10 / 50, then expected law):

  | Set | Section | Law |
  |---|---|---|
  | `hidden.json` (675) | 230 / 335 / 480 | 472 / 528 / 604 |
  | `questions.json` + `tuning.json` (231) | 108 / 147 / 188 | 171 / 200 / 219 |

- Where it could help in `hidden.json`: 145 sections are ranked 11 to 50, where a re-ranker is enough. 195 are not in the top 50, so only a better first search finds them; for 71 of these the right law is missing as well.
- How to go about it:
  1. Tune on `questions.json` and `tuning.json`; use `hidden.json` and `unseen.json` for totals only.
  2. Try re-ranking the 50 to 100 best keyword results with a model first. It needs no vectors for 589,000 provisions, and shows how much a model gains.
  3. Then try vectors for the whole text, with `chapter` and `heading` put before the text of a section, alone and combined with the keyword result.
  4. Measure the time and memory of one question on the server hardware, and the size the vectors add to the 2.4 GB database.
  5. Compare whole answers with `tools/answer-eval` before and after. AI clients already search with legal wording (2 searches per question with Haiku), so better ranking may change little for them.

## Fundamental Law in the search results

`Magyarország hivatalos pénzneme a forint` is article K) nearly word for word, but K) is not in the top 50. It is first when the search is limited to the Fundamental Law, and 9th for `hivatalos pénznem`. `Magyarország címere` does not find article I) either. The reason has not been investigated. The scores of the question sets did not change with the 21 new articles.

## Rest of the Fundamental Law

The preamble (Nemzeti hitvallás) and the closing provisions are not stored as provisions of their own. The title of the next chapter stands at the end of the article before it: XXXI ends with "AZ ÁLLAM Az Országgyűlés", U) with "SZABADSÁG ÉS FELELŐSSÉG".

## Sections that share a reference

Seven pairs of sections still collide on `provision_ref`, for example in `hu-law-2007-323-20-22` (`s35`), and only the longer one is stored. Treaty articles, the other 6,903 cases, are kept apart by `separateArticles` in `internal/builddb`.

A range of sections shares its reference with a single number: `4–6. §` is stored as `s46`. So `46. §` finds `4–6. §` in `hu-law-2009-91-00-00`, and `13. §` finds `1–3. §` in `hu-law-2015-41-00-00`. **This is a false "valid"**, and in these two laws the number is really that of an article. 8,999 ranges in 3,687 documents are stored this way. Of the 8,875 whose reference has digits only, 8,874 are valid when cited by that number; 2,945 of the numbers are below 100.

## Citations that are not read

These are not valid, or "not found", even if the document exists:

- A decree after its subject: `a felsőoktatási felvételi eljárásról szóló 423/2012. (XII. 29.) Korm. rendelet`.
- Some lists and ranges: `3-5. §`, `3. és 5. §`, `1-2. melléklet`, and a reference followed by a section (`hu-law-… s3cikk és 5. §`).
- Sections after a law-decree, with or without its title: `1950. évi 16. törvényerejű rendelet 1. §`. They work after the database ID. 318 titles are law-decrees.
- Sections after the full title of the three laws that have a full stop after `törvénycikk` (`1930. évi XXXVII. törvénycikk. a Genfben …`). They work without the title and after the database ID.
- The points of a resolution have no citation form of their own. They are cited by reference (`hu-law-2015-1001-30-22 s1`).

## Headings of older laws

The importer stores the headings above a section (`heading`) from the classes `alcim` and `tagoloCim`. Many older laws and most treaties have centred paragraphs instead (`AC mhk-…`, `AL`), which also hold signatures, forms and quoted text. Those are not stored. How many sections it concerns has not been counted.

## Provisions missing from the seed

The present parser finds more provisions on the cached page than the seed file has in three laws: `hu-law-2001-108-00-00` (72, seed 70), `hu-law-2011-112-00-00` (146, seed 144) and `hu-law-2018-54-00-00` (47, seed 46).

In `hu-law-2024-2-b0-7z` two different points are printed with the number 87. They are stored as one provision, with the text of both.

## Laws stored twice

A few laws are in the database under two IDs, for example the information rights act as `act-cxii-2011-info-self-determination` and `hu-law-2011-112-00-00`. Their sections compete in the results. The `act-…` and `criminal-code-cybercrime` copies come from the original project; removing them would break clients that use those IDs.

## Search ideas that did not help

Tried on 2026-12-26 on `questions.json` and `tuning.json` (231 questions), after the word forms and the longer word list were in:

- Raising sections that hold the query words close together: +2 of 200, not worth reading 100 provisions for each search.
- Splitting rare compound words ("illetékkedvezmény"): no gain.
- Scoring a law by how many of the query words it covers: worse.
- Lowering each further section of the same law: finds more laws (top 10: 167 to 177 of 200), but no more sections.
- More weight for the headings: weight 4 instead of 1 lifts the tuning sets a little and lowers the top 3 of `hidden.json` from 230 to 219.
- More weight for the ranking prior, a larger candidate pool: no gain.

When the search is limited to the right law, the section is in the top 10 for 165 of the 200 tuning questions, against 119 without. The tool description therefore tells clients to search again with `document_id`.

What helps is reaching the wording of the law. Questions the search still misses mostly lack a word that leads there, so extend `legal_terms.txt` first.

## Conversations with 25 search rounds

The user reported AI clients that searched up to 25 times for one answer. This was never reproduced: Haiku needed 2 searches on average and 4 at most on 20 questions. Turn on `HUNGARIAN_LAW_QUERY_LOG_DIR` in daily use, and look at the longest runs with `go run ./tools/query-report <dir>` before changing anything for it.

## Speed

- A search takes about 0.45 s alone on the development machine, up from 0.2 s before the word forms and the longer word list. Most of it is one index query for each term (`scoreTerms`), up to 70,000 rows. `maxMatchedRows = 40_000` saves a fifth and costs a few hits.
- The first search after a start also loads the ranking table and takes 1 to 2 s longer. The server could load it at startup.

## Size of the Docker image

Measured on 2026-12-26. Docker lists the image with 3.31 GB: 2.45 GB unpacked, of which the database is 2.42 GB, and 0.86 GB for the compressed download it keeps beside it. The server itself is 13 MB and Alpine 19 MB, so only the database matters.

1. **No second copy of the database: saves 2.42 GB on disk for each container.** On its first start `docker-entrypoint.sh` copies the bundled database to `/data`, although the server only reads it. A container started with `--user mcp` and `HUNGARIAN_LAW_DB_PATH=/app/dist/data/database.db` passed the smoke test and used 0 B of its own. Setting only the path is not enough: `chown -R` in the entrypoint makes Docker copy the file anyway. To do: use the bundled file by default, `chown` only what has another owner, and keep `/data` for the query log. Existing `law-data` volumes keep their old copy until they are removed. The image itself does not get smaller.
2. **Compressed law text: the database shrinks from 2.42 GB to an estimated 1.4 GB.** The text takes 1.35 GB. In a sample of 12,000 provisions, zstd with a shared dictionary cut it to 24 % (level 12), and to 35 % without a dictionary. To do: compress `content` when building, unpack it when reading, and change what reads the column inside SQLite: `snippet()` of the exact index, the `LIKE` fallback and the excerpts. The download shrinks little, because it is compressed already. Speed has not been measured.
3. **An image without repealed laws: 34,000 of 74,000 laws, 0.79 GB of the text** and their share of the exact index. They could no longer be looked up or validated, so this can only be a second, smaller image.
4. **Smaller indexes.** The exact index (`provisions_fts`) takes 0.40 GB and serves only quoted, boolean and repealed searches and fallbacks; the stemmed one takes 0.24 GB. `idx_provisions_chapter` (46 MB) looks unused.

## Searches in repealed laws

`status: "repealed"`, quoted and boolean queries use the older exact index. It knows neither the word list nor other verb forms nor missing accents, and none of the question sets cover it.

## Tests that need the database

CI has no database, so it skips the tests on real laws, among them the ranking checks. Run `go test ./...` locally with a fresh database before a release. `docker-publish.yml` builds a database and could run them.
