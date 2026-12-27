# Tools — Hungarian Law MCP

13 tools for searching and retrieving Hungarian legislation.

Tools that take a law by title or number (`document_id`, `citation`) look it up in the same way.
A law, decree, resolution or instruction that is not in the database is "not found", even if the title
of another document mentions it. The same holds for a number that several documents share, such as
`4/2017. (XII. 20.) KKB határozat`: use the database ID there.

---

## 1. search_legislation

Full-text search across all Hungarian statutes and regulations.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `query` | string | Yes | Search query |
| `document_id` | string | No | Optional: filter results to a specific statute by its document ID |
| `limit` | number | No | Max results (default 10, max 50) |
| `status` | string | No | Filter: `in_force` (includes `amended`), `amended`, `repealed` |

**Query guidance** (also applies to `build_legal_stance`):

- The statute corpus is **Hungarian**; search in Hungarian.
- Inflected forms match each other (*felmondásról* finds *felmondási*), so base
  forms are not needed. Question words (*hány*, *milyen*, *kell*) are ignored.
- The wording of the law works best (*rendkívüli munkaidő*). Common everyday
  words (*túlóra*, *webshop*) also search for their legal terms, from
  `internal/fts/legal_terms.txt`.
- Results are ranked by how well the provision and its heading match, how well its law
  matches elsewhere, and how often other laws cite that law.
- When you know the law, pass `document_id`. Do the same when a result is from the right
  law but the wrong section.
- Only laws that are not repealed are searched. Repealed laws are searched with
  `status: "repealed"`, with the `document_id` of a repealed law, or when
  nothing else matches.
- Queries with quotes, boolean operators (`AND`, `OR`, `NOT`) or a trailing `*`
  search the exact words, without stemming or legal terms. A quoted phrase that
  does not occur widens to its single words.
- Reverse case: `search_eu_implementations` searches **English** EU document titles.

**Returns:** Matching provisions with document context (including `chapter` and `heading`,
the small headings right above the section, when the law has them), the status of the law, the best
matching part of the text with `>>> <<<` around matched words, and a relevance score
(lower is better). `amended` marks a law that is in force and has a recorded change.

---

## 2. get_provision

Retrieve the full text of a specific provision from a statute.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `document_id` | string | Yes | Statute identifier or title |
| `section` | string | No | Section/article number; citation-style input is normalized (`"3"`, `"3. §"`, `"116/A"`, `"6:272. §"`, `"s13"`). Name a treaty article as `"3. cikk"`: the law promulgating it can have its own `3. §`. The Fundamental Law (`"Alaptörvény"`) has lettered articles, `"B) cikk"`; its `"I) cikk"` and `"I. cikk"` are different articles. A range stored as one provision is found by its `provision_ref` (`"s46"`) or, if it ends in a number, as `"4–6"`, but not as `"46"`. Omit to get all provisions. |
| `provision_ref` | string | No | Direct provision reference (e.g., `"s13"`); alternative to `section`, normalized the same way |

**Returns:** Full provision text with its `chapter` and `heading`, and document metadata.

---

## 3. list_sources

List all data sources with provenance metadata and database statistics.

**Returns:** Source authority, coverage scope, document/provision counts, and build date.

---

## 4. validate_citation

Validate a legal citation against the database (zero-hallucination check).

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `citation` | string | Yes | Citation string to validate, e.g. `"2012. évi I. törvény 116. §"` `"2005. évi CXXXIV. törvény 3. cikk"` or `"Alaptörvény B) cikk"`. The title, or a short name in parentheses, can stand between the law and the section. |

**Citations it reads:**

| Cited | Examples |
|-------|----------|
| Law | `2012. évi I. törvény 116. §` |
| Decree, resolution or instruction, with or without the date | `210/2009. (IX. 29.) Korm. rendelet 1. §`, `210/2009. Korm. rendelet 1. §`, `23/2006. (MK 120.) GKM utasítás 1. §` |
| Annex, after any of these or a database ID | `210/2009. (IX. 29.) Korm. rendelet 1. melléklet`, `… 1. számú melléklet`, `… 3/A. melléklet`, `… 1. melléklete`. Text after it, such as `2. pont`, is ignored. |
| Database ID with a `provision_ref`, as the tools return them | `hu-law-2012-1-00-00 s11a`, `hu-law-2009-210-20-22 s1mellklet` |
| Several sections or annexes | `2012. évi I. törvény 3. § és 5. §`: only the first one is checked, and a warning says so. Validate the others one by one. |

**Returns:** Whether the cited document and provision exist, with warnings.

**Not valid:**

- A document that is not in the database, with or without a section.
- A section or annex that the document does not have. A range stored as one provision (`4–6. §`) is valid only by its `provision_ref`, such as `hu-law-2009-91-00-00 s46`.
- A section or annex that cannot be read, such as a range (`116-118. §`), and any other unread text after a database ID.
- A point or an article cited as `§`. Most resolutions have numbered points, and treaties have articles. The warning says how to cite it: `hu-law-2015-1001-30-22 s1`, `hu-law-2015-41-00-00 1. cikk`.
- Text after a decree, resolution or instruction that is not in its title: `45/2014. (II. 26.) Korm. rendelet végrehajtásáról`.

---

## 5. build_legal_stance

Build a comprehensive set of citations for a legal question.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `query` | string | Yes | Legal question or topic |
| `document_id` | string | No | Optional: limit search to one statute by document ID |
| `limit` | number | No | Max results per category (default 5) |

**Returns:** Aggregated relevant provisions from multiple statutes.

---

## 6. format_citation

Format a legal citation per standard conventions.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `citation` | string | Yes | Citation to format |
| `format` | string | No | `full` or `pinpoint` |

Reads the same citations as `validate_citation` and writes an annex as `1. melléklet`, without `§`.
It does not check that the section exists, and returns a citation it cannot read as it is. If several
sections are cited, it can leave out all but the first, without a warning.

**Returns:** Formatted citation string.

---

## 7. check_currency

Check whether a statute is currently in force.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `document_id` | string | Yes | Statute identifier or title |

**Returns:** Status (in_force/amended/repealed), dates, and warnings.

---

## 8. about

Server metadata, dataset statistics, and data freshness.

**Returns:** Document/provision counts, build date, source authority, and database version.

---

## 9. get_eu_basis

Get EU legal basis (directives/regulations) for a statute.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `document_id` | string | Yes | Statute identifier |
| `include_articles` | boolean | No | Include EU article references |
| `reference_types` | string[] | No | Filter by reference type (e.g., "implements", "transposes") |

**Returns:** EU instruments that the statute implements or references.

---

## 10. get_hungarian_implementations

Find statutes that implement a specific EU directive or regulation.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `eu_document_id` | string | Yes | EU document ID (e.g., "regulation:2016/679") |
| `primary_only` | boolean | No | Return only primary referencing statutes (default false) |
| `in_force_only` | boolean | No | Return only currently in-force statutes (default false) |

**Returns:** Implementing statutes with status.

---

## 11. search_eu_implementations

Search for EU documents with national implementation records.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `query` | string | No | Keyword search |
| `type` | string | No | `directive` or `regulation` |
| `year_from` | number | No | Filter by year (from) |
| `year_to` | number | No | Filter by year (to) |
| `has_hungarian_implementation` | boolean | No | If true, only EU documents referenced by Hungarian legislation |
| `limit` | number | No | Max results (default 20, max 100) |

**Returns:** EU documents with implementation counts.

---

## 12. get_provision_eu_basis

Get EU legal basis for a specific provision (article-level precision).

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `document_id` | string | Yes | Statute identifier |
| `provision_ref` | string | Yes | Provision reference; citation-style input is normalized (`"3"`, `"3. §"`, `"116/A"`, `"s13"`) |

**Returns:** EU references at the provision level.

---

## 13. validate_eu_compliance

Check EU compliance status for a statute or provision.

**Parameters:**

| Name | Type | Required | Description |
|------|------|----------|-------------|
| `document_id` | string | Yes | Statute identifier |
| `eu_document_id` | string | No | Specific EU document to check |

**Returns:** Compliance status with warnings and recommendations.
