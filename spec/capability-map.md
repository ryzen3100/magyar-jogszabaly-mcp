# Capability Map: Next improvements

Status: approved (2026-12-26)

Source: the open tasks in [`IMPROVEMENTS.md`](../IMPROVEMENTS.md), reordered. `IMPROVEMENTS.md` stays the backlog; this map covers only the modules picked from it. Commands, code style and boundaries come from [`AGENTS.md`](../AGENTS.md) and are not repeated here.

| Module id | Responsibility | Depends on |
|---|---|---|
| `fundamental-law-articles` | Articles A) to U) of the Fundamental Law can be found, looked up and validated, and are never confused with I. to XXXI. | none |
| `decree-annex-citations` | A cited decree finds itself, and a cited annex is checked (added 2026-12-26) | `fundamental-law-articles` |
| `release-db-tests` | The tests on real laws run against the freshly built database before an image is published | `decree-annex-citations` |
| `docker-single-db` | A container reads the bundled database instead of copying it to `/data` | `release-db-tests` |
| `semantic-rerank` | An experiment: how much does a model gain by re-ranking the keyword results? Ends in a go/no-go decision, not a feature | `fundamental-law-articles` |

Build order: `fundamental-law-articles` (done, #47) → `decree-annex-citations` (done, pull request not opened yet) → `release-db-tests` → `docker-single-db` → `semantic-rerank`

One branch from `dev` and one pull request for each module.

## Why these dependencies

- **`decree-annex-citations` before the rest:** the same kind of false "valid" as in the first module, found while building it.
- **`release-db-tests` after the two citation modules:** they get tests on the real database, which the release then runs. This is a preferred order; the module would work without it.
- **`docker-single-db` after `release-db-tests`:** both edit `docker-publish.yml`. The smoke test there copies `/data/database.db` out of the container, a file this module removes.
- **`semantic-rerank` after `fundamental-law-articles`:** new provisions change the database, so the baseline scores have to be measured again first. It does not need the modules in between, so it can move forward if wanted.

## What each spec has to settle

### `fundamental-law-articles`

- `articleTextPattern` in `internal/ingest/parser.go` accepts `I. cikk`, not `A) cikk`. All 21 articles are in the cached page.
- `I) cikk` and `I. cikk` are different articles, but both would become `si`. `articleRefRe` in `internal/statute` also reads `)` and `.` as the same. Decide the stored reference of a lettered article. The references of existing articles must not change.
- `validate_citation` reads only numbered articles in a full citation, and only of laws and decrees. Decide which ways of citing the Fundamental Law it has to accept.
- Of 74,489 cached pages, 4 have a block that starts with a lettered article. In the other three (`2012-25-30-75`, `2012-32-30-75`, `2024-25-30-75`) it is a single block each, apparently a quotation. Those must not become articles.

### `release-db-tests`

- `docker-publish.yml` already builds the database but does not run the tests on it. It has a 30-minute limit; the added time has not been measured.
- The tests skip silently without a database. In this workflow a skip has to count as a failure.
- Decide whether pull requests to `dev` need these tests too, or only releases.

### `docker-single-db`

- Existing `docker-compose.yml` files set `HUNGARIAN_LAW_DB_PATH=/data/database.db`. Decide what happens to them after an update.
- `chown -R` in the entrypoint must not touch the bundled file, or Docker copies it anyway.
- `/data` stays writable for the query log.

### `semantic-rerank`

- Set the gain that counts as "go" before measuring, on `hidden.json` totals.
- Search stays offline and without a model by default; a model can only be an optional extra.
- Choose the model and where it runs, and the time and memory allowed for one question.

## Outside this map

- **Query log:** turning on `HUNGARIAN_LAW_QUERY_LOG_DIR` in daily use is a setting, not a module. Worth doing now, because both the 25-round problem and `semantic-rerank` benefit from real questions.
- **Vectors for the whole text:** only after a "go" from `semantic-rerank`, with its own spec.
- **All other open tasks:** stay in `IMPROVEMENTS.md`.
