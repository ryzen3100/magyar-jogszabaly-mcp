# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]
### Added
- Articles A) to U) of the Fundamental Law, which the importer had left out. Their `provision_ref` is `sabetu` to `subetu`, and their `section` is `A)` to `U)`
- The Fundamental Law is found as `Alaptörvény` or `Magyarország Alaptörvénye`
- `validate_citation` and `format_citation` read a section after the title or a short name in parentheses (`2012. évi I. törvény (Mt.) 116. §`), after the database ID, without the dot, and Roman and lettered articles
- They also read annexes (`210/2009. (IX. 29.) Korm. rendelet 1. melléklet`), sections and annexes of resolutions and instructions (`23/2006. (MK 120.) GKM utasítás 1. §`), and a `provision_ref` after the database ID (`hu-law-2012-1-00-00 s11a`)
- `validate_citation` warns when a citation names several sections or annexes and only the first was checked

### Changed
- A law, decree, resolution or instruction that is not in the database is "not found" in every tool that takes a law. Before, the first document whose title mentions it was used. A number that several documents share is "not found" too
- `validate_citation` rejects a point or an article cited as `§`, such as `1. §` for point 1 of a resolution. The warning says how to cite it
- 5,004 points in 110 instructions have the title `13` instead of `13. §`. Their `provision_ref`, `section` and text are the same
- The Docker container reads the database in its image instead of copying it to `/data`. This saves 2.4 GB of disk for each container or volume and about 8 seconds at the first start and after an update. The container deletes the old copy in `/data` by itself; `HUNGARIAN_LAW_DB_PATH=/data/database.db` keeps working and means the database in the image

### Fixed
- The Docker container no longer overwrites an own database at `HUNGARIAN_LAW_DB_PATH`. It may not be `/data/database.db`, and no `.sha256` file may lie beside it
- A cited decree finds itself. `45/2014. (II. 26.) Korm. rendelet` found a resolution whose title mentions it
- `validate_citation` called an annex valid without checking it (`2012. évi I. törvény 99. melléklet`), and any text after a database ID (`hu-law-2012-1-00-00 s9999a`)
- `validate_citation` called a citation valid when it had not understood the section and had checked only the law. Such citations are now not valid, with a warning; ranges such as `116-118. §` are among them
- A title that names another law ("… a 2012. évi I. törvény 3. §-áról") now finds its own document instead of that law
- A single number no longer finds a range of sections, in any tool that looks up a section: `46. §` found `4–6. §`, whose `provision_ref` is `s46`. The range is still found by its `provision_ref`, and in `get_provision` as `4–6`
- `I) cikk` no longer finds article `I.`. For the same reason `V) cikk` no longer finds article `V.` of a treaty

## [2.0.0] - 2026-08-27
### Changed
- Complete TypeScript → Go rewrite; the server no longer requires Node.js
- Same 13 MCP tools, the same HTTP prompts/resources, and the same `/health` route as 1.x; the server version is part of the `/health` JSON payload (no separate version route)
- Same database artifact (`data/database.db`) and seed inputs — no data migration needed
- Dependencies: official Go MCP SDK (modelcontextprotocol/go-sdk v1.7.0), modernc.org/sqlite v1.57.0 (pure Go, `CGO_ENABLED=0`)

### Behavioral changes
- Missing-required-argument tool errors now return `Error: missing required argument "x"` instead of a leaked TypeError message
- Unknown tools/prompts/resources are rejected by the SDK as JSON-RPC errors instead of TS's in-band text envelopes
- HTTP idle sessions are closed by the SDK after 30 minutes (matching the TS server's TTL sweep); the TS 500-session hard cap with oldest-eviction has no SDK equivalent and was dropped
- Rebuilt databases iterate seed files in sorted order, so provision rowids differ from TS-built databases (content identical; logical parity verified 14/14 with `tools/parity/compare_db.py`)
- EU-reference inserts: the Go builder surfaces ~136 insert failures that the stock TS builder silently dropped to a driver statement-reset bug; the shipped database artifact contains 92 eu_references / 62 eu_documents
- `cmd/ingest` adds `-base-url` and `-data-dir` flags

## [1.0.0] - 2026-02-21
### Added
- Initial release of Hungarian Law MCP
- `search_legislation` tool for full-text search across Hungarian legislation
- `get_provision` tool for retrieving specific articles
- `validate_citation` tool for citation validation
- `check_currency` tool for checking if legislation is in force
- `get_eu_basis` tool for EU cross-references
- `get_hungarian_implementations` tool for finding national EU implementations
- `search_eu_implementations` tool for searching EU documents
- `validate_eu_compliance` tool for EU compliance checking
- `build_legal_stance` tool for comprehensive legal research
- `format_citation` tool for citation formatting
- `get_provision_eu_basis` tool for provision-level EU references
- `list_sources` tool for data provenance
- `about` tool for server metadata
- Contract tests with 12 golden test cases
- Health and version endpoints
- Vercel deployment (Strategy A, bundled DB)
- npm package with stdio transport

[1.0.0]: https://github.com/Ansvar-Systems/Hungarian-law-mcp/releases/tag/v1.0.0
[2.0.0]: https://github.com/ryzen3100/magyar-jogszabaly-mcp/releases/tag/v2.0.0
