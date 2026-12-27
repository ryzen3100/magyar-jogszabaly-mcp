package statute

import (
	"database/sql"
	"testing"

	// SQLite driver for the in-memory fixture DB.
	_ "modernc.org/sqlite"
)

// newTestDB opens an in-memory SQLite DB with the minimal schema used by
// resolveDocumentId, seeded to mirror tests/helpers/test-db.ts
// (doc-inforce/doc-amended/doc-repealed/doc-future, provisions p1(s1),
// p2(s2) under doc-inforce, p3(s3) under doc-amended). One extra doc
// ("hu-law-2012-1-00-00") exercises the Hungarian-formal conversion path;
// "doc-percent" (a % in its title) exercises LIKE-wildcard escaping. Two
// ministry rendeletek share the year/number pair 1/2017 to prove the decree
// shorthand refuses ambiguous input; the Korm. rendelet carries an annex
// provision stored under the parser's "4. melléklet" label.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// A single connection keeps every statement on the same :memory: database.
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	const schema = `
CREATE TABLE legal_documents (
	id TEXT PRIMARY KEY,
	title TEXT,
	short_name TEXT,
	title_en TEXT,
	status TEXT
);
CREATE TABLE legal_provisions (
	id INTEGER PRIMARY KEY,
	document_id TEXT,
	provision_ref TEXT,
	section TEXT,
	title TEXT,
	content TEXT
);`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("schema: %v", err)
	}

	const docs = `INSERT INTO legal_documents (id, title, short_name, title_en, status) VALUES
('doc-inforce', 'In Force Act', 'IFA', 'In Force Act EN', 'in_force'),
('doc-amended', 'Amended Act', 'AA', 'Amended Act EN', 'amended'),
('doc-repealed', 'Repealed Act', 'RA', 'Repealed Act EN', 'repealed'),
('doc-future', 'Future Act', 'FA', 'Future Act EN', 'not_yet_in_force'),
('hu-law-2012-1-00-00', '2012. évi I. törvény (canonical)', 'T2012', 'Act I of 2012 EN', 'in_force'),
('doc-percent', '100% Guarantee Act', '100P', '100 Percent Act EN', 'in_force'),
('hu-law-2009-210-20-22', '210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről', 'Kertv. r.', NULL, 'in_force'),
('hu-law-2017-1-20-22', '1/2017. (II. 6.) FM rendelet a növényvédő szerek engedélyezéséről', NULL, NULL, 'in_force'),
('hu-law-2017-1-20-23', '1/2017. (II. 7.) EMMI rendelet egyes egészségügyi kérdésekről', NULL, NULL, 'in_force'),
('hu-law-2017-457-20-22', '457/2017. (XI. 8.) Korm. rendelet a kereskedelmi tevékenységek végzésének feltételeiről szóló 210/2009. (IX. 29.) Korm. rendelet módosításáról', NULL, NULL, 'in_force'),
('hu-law-2016-73-20-22', '73/2016. (III. 31.) Korm. rendelet az egyházi jogi személyek vagyongazdálkodásának szabályairól', NULL, NULL, 'in_force');`
	if _, err := db.Exec(docs); err != nil {
		t.Fatalf("seed docs: %v", err)
	}

	const provisions = `INSERT INTO legal_provisions (id, document_id, provision_ref, section, title, content) VALUES
(1, 'doc-inforce', 's1', '1', '1. §', 'A személyes adat kezelése és elektronikus aláírás szabályai.'),
(2, 'doc-inforce', 's2', '2', '2. §', 'Kiberbiztonsági intézkedések és információs rendszer védelem.'),
(3, 'doc-amended', 's3', '3', '3. §', 'Üzleti titok és létfontosságú infrastruktúra védelme.'),
(4, 'hu-law-2009-210-20-22', 's4mellklet', '4. melléklet', '4. melléklet', 'Vendéglátóhely üzlettípusok: Étterem, Büfé, Cukrászda.');`
	if _, err := db.Exec(provisions); err != nil {
		t.Fatalf("seed provisions: %v", err)
	}

	return db
}

func TestRomanToArabic(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		roman string
		want  int
	}{
		{"single I", "I", 1},
		{"single V", "V", 5},
		{"subtractive IX", "IX", 9},
		{"subtractive XIV", "XIV", 14},
		{"infotörvény CXII", "CXII", 112},
		{"mixed MCMXCIV", "MCMXCIV", 1994},
		{"large MMXXV", "MMXXV", 2025},
		{"lowercase input", "xiv", 14},
		{"empty string", "", 0},
		{"all unknown characters", "ZZ", 0},
		{"unknown chars count 0, C still worth 100", "ABC", 100},
		{"unknown char counts 0 mid-numeral (TS quirk)", "IZ", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := RomanToArabic(tt.roman); got != tt.want {
				t.Errorf("RomanToArabic(%q) = %d, want %d", tt.roman, got, tt.want)
			}
		})
	}
}

func TestParseHungarianReference(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"canonical", "2012. évi I. törvény", "hu-law-2012-1-00-00"},
		{"cxii", "2011. évi CXII. törvény", "hu-law-2011-112-00-00"},
		{"no space after year dot", "2012.évi X. törvény", "hu-law-2012-10-00-00"},
		{"case-insensitive", "2012. ÉVI III. TÖRVÉNY", "hu-law-2012-3-00-00"},
		{"unanchored match inside longer text", "lásd a 2012. évi I. törvény 5. §-át", "hu-law-2012-1-00-00"},
		{"törvény word is required", "2012. évi I. tv", ""},
		{"no match", "Ptk.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ParseHungarianReference(tt.input); got != tt.want {
				t.Errorf("ParseHungarianReference(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestResolveDocumentID(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"whitespace only is null", "   ", ""},
		{"direct id", "doc-inforce", "doc-inforce"},
		{"title_en match", "In Force Act EN", "doc-inforce"},
		{"short_name match", "IFA", "doc-inforce"},
		{"fuzzy title substring", "Force Act", "doc-inforce"},
		{"hungarian formal reference converts to id", "2012. évi I. törvény", "hu-law-2012-1-00-00"},
		{"hungarian reference without space after year dot", "2012.évi I. törvény", "hu-law-2012-1-00-00"},
		{"hu-law prefix strips trailing garbage", "hu-law-2012-1-00-00 suffix junk", "hu-law-2012-1-00-00"},
		{"amended doc by id", "doc-amended", "doc-amended"},
		{"percent matches literal percent in title", "%", "doc-percent"},
		{"escaped percent matches its document", "100%", "doc-percent"},
		{"underscore stays literal, not a single-char wildcard", "In_Force", ""},
		// Decree identifier shorthand: corpus titles carry the promulgation
		// date between the year/number and the type, so the plain substring
		// pass misses and the decree pass resolves instead.
		{"decree shorthand without date", "210/2009. Korm. rendelet", "hu-law-2009-210-20-22"},
		{"decree shorthand with date", "210/2009. (IX. 29.) Korm. rendelet", "hu-law-2009-210-20-22"},
		{"ministry decree shorthand", "1/2017. FM rendelet", "hu-law-2017-1-20-22"},
		{"ministry decree shorthand with date", "1/2017. (II. 7.) EMMI rendelet", "hu-law-2017-1-20-23"},
		{"shared year/number without type is ambiguous", "1/2017. rendelet", ""},
		{"decree year/number not in corpus", "73/2016. (XII. 2.) Korm. rendelet", ""},
		// The year/number pair exists, but the typed promulgation date does
		// not match the title — the citation is factually wrong and must not
		// silently resolve to the same-number decree with another date.
		{"typed date mismatch does not resolve", "73/2016. (XII. 2.) Korm. rendelet", ""},
		{"decree shorthand mid-sentence does not resolve", "lásd a 210/2009. Korm. rendeletet", ""},
		// A decree that only CITES 210/2009 mid-title must not count as a
		// second hit: the identifier pass anchors at the title start.
		{"amendment decree citing the identifier is not a competing hit", "210/2009. Korm. rendelet", "hu-law-2009-210-20-22"},
		{"no match", "non-existent statute", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveDocumentID(t.Context(), db, tt.input)
			if err != nil {
				t.Fatalf("ResolveDocumentID(%q) error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("ResolveDocumentID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// Replicates the TS test: even with case_sensitive_like ON, the LOWER()
// fallback still folds ASCII case.
func TestResolveDocumentIDCaseInsensitiveTitleFallback(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)

	if _, err := db.Exec(`PRAGMA case_sensitive_like = ON`); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if _, err := db.Exec(`UPDATE legal_documents SET title = 'MIXEDCASE ACT' WHERE id = 'doc-inforce'`); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := ResolveDocumentID(t.Context(), db, "mixedcase act")
	if err != nil {
		t.Fatalf("ResolveDocumentID error: %v", err)
	}
	if got != "doc-inforce" {
		t.Errorf("ResolveDocumentID(%q) = %q, want %q", "mixedcase act", got, "doc-inforce")
	}
}

// The title of a decision can name a law; it is still the decision.
func TestResolveTitleNamingAnotherLaw(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	const title = "3/2021. (I. 7.) AB határozat a 2012. évi I. törvény 3. §-áról"
	if _, err := db.Exec(`INSERT INTO legal_documents (id, title) VALUES ('hu-law-2021-3-30-75', ?)`, title); err != nil {
		t.Fatal(err)
	}
	for input, want := range map[string]string{
		title:                         "hu-law-2021-3-30-75",
		"a 2012. évi I. törvény":      "hu-law-2012-1-00-00", // part of that title, but means the law
		"lásd: 2012. évi I. törvény.": "hu-law-2012-1-00-00",
	} {
		got, err := ResolveDocumentID(t.Context(), db, input)
		if err != nil || got != want {
			t.Errorf("ResolveDocumentID(%q) = %q, %v, want %q", input, got, err, want)
		}
	}
}

// A cited decree finds itself, not a document that mentions it.
func TestResolveIdentifier(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	const shared = "6/2017. (XII. 20.) KKB határozat"
	const amending = "1084/2014. (II. 26.) Korm. határozat a 45/2014. (II. 26.) Korm. rendelet végrehajtásáról"
	const joint = "9/2013. (III. 29.) BM–KIM együttes utasítás a 2012. évi I. törvény alkalmazásáról"
	// Rows come back in this order, so the wrong documents are first.
	for _, doc := range [][2]string{
		{"mentions-45", amending},
		{"rendelet-206", "206/2017. (VII. 1.) Korm. rendelet a vizekről"},
		{"rendelet-206-2009", "206/2009. (IX. 2.) Korm. rendelet a halakról"},
		{"rendelet-6", "6/2009. (IX. 1.) Korm. rendelet a méhekről"},
		{"rendelet-109", "109/2009. (IX. 3.) Korm. rendelet a madarakról"},
		{"rendelet-245", "245/2014. (II. 26.) Korm. rendelet az erdőkről"},
		{"rendelet-45", "45/2014. (II. 26.) Korm. rendelet a hulladékról"},
		{"kkb-206", shared + " az előterjesztés elfogadásáról"},
		{"kkb-6", shared + " Az előterjesztés elfogadásáról"},
		{"short-title", "10/2012. (III. 1.) KüM közlemény"},
		{"long-title", "10/2012. (III. 1.) KüM közlemény egy szerződésről"},
		{"mentions-notice", "11/2012. (III. 9.) KüM közlemény a 10/2012. KüM közlemény javításáról"},
		{"mentions-fm", "8/2015. (I. 5.) FM utasítás a 3/2010. Korm. rendelet végrehajtásáról"},
		{"fvm", "7/2009. (I. 9.) FVM rendelet a borokról"},
		{"no-dot", "1787/2016 (XII. 17.) Korm. határozat az átcsoportosításról"},
		{"joint", joint},
		{"statement", "1/1997. (VII. 17.) OGY politikai nyilatkozat az árvízről"},
	} {
		if _, err := db.Exec(`INSERT INTO legal_documents (id, title) VALUES (?, ?)`, doc[0], doc[1]); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name, input, want string
	}{
		{"decree mentioned by an earlier document", "45/2014. (II. 26.) Korm. rendelet", "rendelet-45"},
		{"its full title", "45/2014. (II. 26.) Korm. rendelet a hulladékról", "rendelet-45"},
		{"without the date", "45/2014. Korm. rendelet", "rendelet-45"},
		{"without the date, with the title", "45/2014. Korm. rendelet a hulladékról", "rendelet-45"},
		{"other case and spaces", "45/2014. (ii. 26.)  KORM. RENDELET", "rendelet-45"},
		{"trailing full stop", "45/2014. (II. 26.) Korm. rendelet.", "rendelet-45"},
		{"the mentioning document", amending, "mentions-45"},
		{"resolution without the date", "1084/2014. Korm. határozat", "mentions-45"},
		{"known decree, text that is not its title", "45/2014. (II. 26.) Korm. rendelet végrehajtásáról", ""},
		{"known notice, text of a title that mentions it", "10/2012. KüM közlemény javításáról", ""},
		{"known decree, unread annex", "45/2014. (II. 26.) Korm. rendelet 1. melléklet", ""},
		{"instruction", "9/2013. (III. 29.) BM–KIM együttes utasítás", "joint"},
		{"title start that names a law", joint[:len(joint)-len(" alkalmazásáról")], "joint"},
		{"statement", "1/1997. (VII. 17.) OGY politikai nyilatkozat", "statement"},
		{"title without a full stop after the year", "1787/2016. (XII. 17.) Korm. határozat", "no-dot"},

		{"longer number, bare", "5/2014.", ""},
		{"longer number with type", "6/2017. Korm. rendelet", ""},
		{"longer number with date", "6/2017. (VII. 1.) Korm. rendelet", ""},
		{"only mentioned", "3/2010. Korm. rendelet", ""},
		{"type found only later in the title", "8/2015. Korm. rendelet", ""},
		{"end of another ministry's name", "7/2009. VM rendelet", ""},

		{"shared identifier", shared, ""},
		{"shared identifier, exact title", shared + " Az előterjesztés elfogadásáról", "kkb-6"},
		{"shared identifier, other exact title", shared + " az előterjesztés elfogadásáról", "kkb-206"},
		{"one title is the start of the other", "10/2012. (III. 1.) KüM közlemény", "short-title"},
		{"the longer one", "10/2012. (III. 1.) KüM közlemény egy", "long-title"},
		{"bare number shared by two types", "1/2017.", ""},

		{"title cut inside the date", "6/2009. (IX.", "rendelet-6"},
		{"title cut inside the date, end of a longer number", "9/2009. (IX.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveDocumentID(t.Context(), db, tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("ResolveDocumentID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// A cited document that is not in the database is not found, even if a title
// mentions it. A part of a title that cites nothing still finds the title.
func TestResolveMissingDocument(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	const correction = "Helyesbítés: a vizekről szóló 162/1991. (XII. 20.) Korm. rendelet"
	const lawCorrection = "Helyesbítés: a bányászatról szóló 1960. évi XI. törvény végrehajtásáról"
	for _, doc := range [][2]string{
		{"hu-law-1960-11-00-00", "1960. évi XI. törvény a bányászatról"},
		{"hu-law-1993-142-40-00", lawCorrection},
		{"hu-law-2018-4-20-12", "4/2018. (V. 1.) EMMI rendelet a 2018/2019. tanév rendjéről szóló rendelet és a 7/2017. EMMI rendelet módosításáról"},
		{"hu-law-1992-2-00-00", "1992. évi II. törvény a köztisztviselőkről szóló 1992. évi I. törvény 1. § módosításáról"},
		{"hu-law-1959-4-00-00", "1959. IV. TÖRVÉNY a Polgári Törvénykönyvről"},
		{"hu-law-1990-17-30-75", "17/1990. (VII. 31.) AB határozat az 1975. évi II. tv. és az 1960. évi 11. törvényerejű rendelet 3. §-áról"},
		{"hu-law-1960-11-10-00", "1960. évi 11. törvényerejű rendelet a Polgári Törvénykönyv hatálybalépéséről"},
		{"hu-law-1991-136-40-00", "Helyesbítés: a 143/1991. (XI. 8.) Korm. rendelet 1. §-a és melléklete"},
		{"hu-law-1991-162-40-00", correction},
		{"hu-law-2020-1-20-22", "1/2020. (I. 5.) Korm. rendelet a 9/2019. (V. 1.) KE határozat, a 9/2019. (V. 2.) BM utasítás és a 2019/2020. tanév rendjéről"},
		{"hu-law-2019-9-20-0a", "9/2019. (VI. 1.) BM rendelet a 9/2019. (V. 2.) BM utasítás hatályáról"},
		{"hu-law-2020-2-20-22", "2/2020. (I. 6.) Korm. rendelet az 1907/2006/EK európai parlamenti és tanácsi rendelet végrehajtásáról"},
		{"hu-law-2020-3-20-22", "3/2020. (I. 7.) Korm. határozat A Kormány 1936/2020. (XII. 17.) Korm. határozata végrehajtásáról"},
		{"hu-law-2020-1936-30-22", "A Kormány 1936/2020. (XII. 17.) Korm. határozata a kompkapcsolatról"},
		{"hu-law-1991-8-30-76", "A Köztársaság Elnökének 8/1990. (I. 18.) KE határozata egyetemi tanárok felmentéséről"},
		{"hu-law-2000-28-30-15", "Az Ügynökség alapításáról szóló 28/2000. (HK 12.) HM határozat egységes szerkezetben"},
		{"hu-law-2010-50-30-27", "A 50/2010. (XII. 16.) KüM határozat a Kereskedelmi Irodáról"},
	} {
		if _, err := db.Exec(`INSERT INTO legal_documents (id, title) VALUES (?, ?)`, doc[0], doc[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct{ input, want string }{
		{"1992. évi I. törvény", ""},
		{"az 1992. évi I. törvény", ""},
		{"1992. évi I. törvény 1. §", ""},
		{"a köztisztviselőkről szóló 1992. évi I. törvény", ""},
		{"a köztisztviselőkről szóló 1992. évi I. törvény 1. §", ""},
		{"1975. évi II. tv.", ""},
		{"143/1991. (XI. 8.) Korm. rendelet", ""},
		{"143/1991. (XI. 8.) Korm. rendelet 1. §", ""},
		{"a 143/1991. (XI. 8.) Korm. rendelet", ""},
		{"143/1991. (XI. 8.)", ""},
		{"143/1991.", ""},
		{"a vizekről szóló 162/1991. (XII. 20.) Korm. rendelet", ""},
		{"9/2019. (V. 1.) KE határozat", ""},
		{"9/2019. (V. 2.) BM utasítás", ""}, // the title that mentions it has the same number
		{"1907/2006/EK európai parlamenti és tanácsi rendelet", ""},
		// The law in the title of a missing decree is not the cited document.
		{"73/2016. (XII. 2.) Korm. rendelet a 2012. évi I. törvény végrehajtásáról", ""},

		{"1959. évi IV. törvény", "hu-law-1959-4-00-00"},
		{"1960. évi 11. törvényerejű rendelet", "hu-law-1960-11-10-00"},
		{"1936/2020. (XII. 17.) Korm. határozat", "hu-law-2020-1936-30-22"},
		{"8/1990. (I. 18.) KE határozat", "hu-law-1991-8-30-76"},
		{"28/2000. (HK 12.) HM határozat", "hu-law-2000-28-30-15"},
		{"50/2010. (XII. 16.) KüM határozat", "hu-law-2010-50-30-27"},
		{"A 50/2010. (XII. 16.) KüM határozat a Kereskedelmi Irodáról", "hu-law-2010-50-30-27"},
		{"a 210/2009. (IX. 29.) Korm. rendelet", "hu-law-2009-210-20-22"},

		{correction, "hu-law-1991-162-40-00"},
		{"2019/2020. tanév rendjéről", "hu-law-2020-1-20-22"},
		{"2018/2019. tanév rendjéről szóló rendelet", "hu-law-2018-4-20-12"},
		{"tanév rendjéről szóló rendelet és a 7/2017.", "hu-law-2018-4-20-12"},
		{lawCorrection, "hu-law-1993-142-40-00"},
		{"szóló 1992. évi I. törvény 1. § módosításáról", "hu-law-1992-2-00-00"},
		{"Polgári Törvénykönyv hatálybalépéséről", "hu-law-1960-11-10-00"},
	} {
		got, err := ResolveDocumentID(t.Context(), db, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("ResolveDocumentID(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestResolveFundamentalLaw(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	const decree = "1311/2011. (IX. 12.) Korm. határozat Magyarország Alaptörvénye névre szóló díszkiadásával összefüggő feladatok ellátásáról"
	insert := func(id, title string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO legal_documents (id, title) VALUES (?, ?)`, id, title); err != nil {
			t.Fatal(err)
		}
	}
	check := func(input, want string) {
		t.Helper()
		got, err := ResolveDocumentID(t.Context(), db, input)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("ResolveDocumentID(%q) = %q, want %q", input, got, want)
		}
	}

	insert("hu-law-2011-1311-30-22", decree)
	check("Alaptörvény", "hu-law-2011-1311-30-22") // without the law itself: as for any title

	insert(FundamentalLawID, "Magyarország Alaptörvénye (2011. április 25.)")
	for _, name := range []string{
		"Alaptörvény", "alaptörvény", "ALAPTÖRVÉNY", "Az Alaptörvény", "az  Alaptörvény",
		"Magyarország Alaptörvénye", "Magyarország Alaptörvénye (2011. április 25.)", "Alaptörvény (2011. április 25.)",
	} {
		check(name, FundamentalLawID)
	}
	check(decree, "hu-law-2011-1311-30-22")
	check("Magyarország Alaptörvénye névre szóló", "hu-law-2011-1311-30-22")
}

func TestSectionRefCandidates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  []string
	}{
		{"3", []string{"3", "s3"}},
		{"3. §", []string{"3", "s3"}},
		{"3.§", []string{"3", "s3"}},
		{"  3.  § ", []string{"3", "s3"}},
		{"§ 3", []string{"3", "s3"}},
		{"3. § (2)", []string{"3", "s3"}},
		{"s13", []string{"13", "s13"}},
		{"116/A. §", []string{"116/A", "s116a"}},
		{"6:272. §", []string{"6:272", "s6272", "6272", "272", "s272"}},
		{"3:99/A. §", []string{"3:99/A", "s399a", "399/A", "99/A", "s99a"}},
		{"1-290", []string{"1–290", "s1290"}},
		{"1–290. §", []string{"1–290", "s1290"}},
		{"Ptk4. §", []string{"Ptk4", "sptk4"}},
		{"Ptk. 4:1. §", []string{"Ptk4:1", "sptk41", "Ptk41"}},
		// Grammar miss: typed provision_ref kept as exact candidates.
		{"s13a", []string{"13a", "s13a"}},
		{"zzz", []string{"zzz", "szzz"}},
		// Annex refs: the section label the parser stores plus the ref form
		// (lowercased ASCII alnum after the "s" marker).
		{"4. melléklet", []string{"4. melléklet", "s4mellklet"}},
		{"4 melléklet", []string{"4. melléklet", "s4mellklet"}},
		{"4.melléklet", []string{"4. melléklet", "s4mellklet"}},
		{"3/A. melléklet", []string{"3/A. melléklet", "s3amellklet"}},
		{"3A. melléklet", []string{"3A. melléklet", "s3amellklet"}},
		{"15. MELLÉKLET", []string{"15. melléklet", "s15mellklet"}},
		// Articles of treaties and of the Fundamental Law.
		{"3. cikk", []string{"3. cikk", "s3cikk"}},
		{"3. Cikk (2)", []string{"3. cikk", "s3cikk"}},
		{"12/A. cikk", []string{"12/A. cikk", "s12acikk"}},
		{"s3cikk", []string{"3. cikk", "s3cikk"}},
		{"XX. cikk", []string{"XX. cikk", "sxxcikk"}},
		{"I. cikk", []string{"I. cikk", "sicikk"}},
		{"B. cikk", []string{"B. cikk", "sbcikk"}},
		{"II) cikk", []string{"II. cikk", "siicikk"}},
		{"3) cikk", []string{"3. cikk", "s3cikk"}},
		// Lettered articles of the Fundamental Law: the parenthesis is part of
		// the name, "I)" is not "I.".
		{"S) cikk", []string{"S)", "ssbetu"}},
		{"I) cikk", []string{"I)", "sibetu"}},
		{"i) cikk (2)", []string{"I)", "sibetu"}},
		{"I) cikke", []string{"I)", "sibetu"}},
		{"I)", []string{"I)", "sibetu"}},
		{"sibetu", []string{"ibetu", "sibetu"}},
		// No usable reference at all.
		{"", nil},
		{"§", nil},
		{"   ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			got := SectionRefCandidates(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("SectionRefCandidates(%q) = %q, want %q", tt.input, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("SectionRefCandidates(%q) = %q, want %q", tt.input, got, tt.want)
				}
			}
		})
	}
}
