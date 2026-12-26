# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]
### Added
- Articles A) to U) of the Fundamental Law, which the importer had left out. Their `provision_ref` is `sabetu` to `subetu`, and their `section` is `A)` to `U)`
- The Fundamental Law is found as `Alaptörvény` or `Magyarország Alaptörvénye`
- `validate_citation` and `format_citation` read a section after the title or a short name in parentheses (`2012. évi I. törvény (Mt.) 116. §`), after the database ID, without the dot, and Roman and lettered articles

### Fixed
- `validate_citation` called a citation valid when it had not understood the section and had checked only the law. Such citations are now not valid, with a warning; ranges such as `116-118. §` are among them
- A title that names another law ("… a 2012. évi I. törvény 3. §-áról") now finds its own document instead of that law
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
