package tools

import (
	"strings"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/store/storetest"
)

func TestFormatCitationStyles(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	tests := []struct {
		name      string
		rawArgs   string
		formatted string
		format    string
		original  string
	}{
		{
			name:      "section first full",
			rawArgs:   `{"citation": "Section 3, In Force Act"}`,
			formatted: "In Force Act 3. §",
			format:    "full",
			original:  "Section 3, In Force Act",
		},
		{
			name:      "explicit full",
			rawArgs:   `{"citation": "In Force Act s 3", "format": "full"}`,
			formatted: "In Force Act 3. §",
			format:    "full",
			original:  "In Force Act s 3",
		},
		{
			name:      "pinpoint",
			rawArgs:   `{"citation": "In Force Act Section 3", "format": "pinpoint"}`,
			formatted: "3. §",
			format:    "pinpoint",
			original:  "In Force Act Section 3",
		},
		{
			name:      "no section",
			rawArgs:   `{"citation": "In Force Act"}`,
			formatted: "In Force Act",
			format:    "full",
			original:  "In Force Act",
		},
		{
			name:      "no section full",
			rawArgs:   `{"citation": "In Force Act", "format": "full"}`,
			formatted: "In Force Act",
			format:    "full",
			original:  "In Force Act",
		},
		{
			name:      "no section pinpoint",
			rawArgs:   `{"citation": "In Force Act", "format": "pinpoint"}`,
			formatted: "In Force Act",
			format:    "pinpoint",
			original:  "In Force Act",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runHandlerJSON(t, FormatCitation, db, tc.rawArgs)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				`"formatted":` + quoteJSON(tc.formatted),
				`"format":"` + tc.format + `"`,
				`"original":` + quoteJSON(tc.original),
			} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %s in %s", want, out)
				}
			}
		})
	}
}

func TestFormatCitationOriginalEchoesUntrimmed(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	out, err := runHandlerJSON(t, FormatCitation, db, `{"citation": "  In Force Act s 3  "}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"original":"  In Force Act s 3  "`) {
		t.Errorf("original must echo the untrimmed input: %s", out)
	}
	if !strings.Contains(out, `"formatted":"In Force Act 3. §"`) {
		t.Errorf("formatted must use the trimmed parse: %s", out)
	}
}

func TestFormatCitationStructuredResolvesDBTitle(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	if _, err := db.Exec(`INSERT INTO legal_documents (id, type, title, status)
		VALUES ('hu-law-2012-1-00-00', 'statute', 'Full Title Act', 'in_force')`); err != nil {
		t.Fatal(err)
	}

	out, err := runHandlerJSON(t, FormatCitation, db, `{"citation": "hu-law-2012-1-00-00 s3"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"formatted":"Full Title Act 3. §"`) {
		t.Errorf("structured reference should resolve DB title: %s", out)
	}
}

func TestFormatCitationMissingRequiredArg(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)

	_, _, err := FormatCitation(t.Context(), db, testArgs(t, `{}`))
	if err == nil || err.Error() != `missing required argument "citation"` {
		t.Errorf("err = %v, want missing required argument", err)
	}
}

func TestFormatCitationNamedLawAndLetteredArticle(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	citationFixtures(t, db)
	for _, tt := range []struct{ citation, format, want string }{
		{"Alaptörvény B) cikk", "full", "Magyarország Alaptörvénye (2011. április 25.) B) cikk"},
		{"Alaptörvény B) cikk", "pinpoint", "B) cikk"},
		{"2012. évi I. törvény (Mt.) 116 §", "full", "2012. évi I. törvény a munka törvénykönyvéről 116. §"},
		{"2099. évi I. törvény (X.) 5. §", "full", "2099. évi I. törvény (X.) 5. §"}, // unknown law
		// Not a section of the first law: echoed as typed.
		{"2012. évi I. törvény és a 2013. évi V. törvény 6:22. §", "full", "2012. évi I. törvény és a 2013. évi V. törvény 6:22. §"},
	} {
		got, _, err := FormatCitation(t.Context(), db, map[string]any{"citation": tt.citation, "format": tt.format})
		if err != nil {
			t.Fatal(err)
		}
		if r := got.(FormatCitationResult); r.Formatted != tt.want {
			t.Errorf("%q (%s) = %q, want %q", tt.citation, tt.format, r.Formatted, tt.want)
		}
	}
}

func TestFormatCitationAnnex(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	annexFixtures(t, db)
	const amending = "2020. évi IX. törvény a 2012. évi I. törvény 1. melléklete (díjak) módosításáról"
	for _, tt := range []struct{ citation, format, want string }{
		{"2012. évi I. törvény 1. számú melléklete", "full", "2012. évi I. törvény a munka törvénykönyvéről 1. melléklet"},
		{"2012. évi I. törvény 3/A. melléklet 2. pont", "pinpoint", "3/A. melléklet"},
		{"7/1995. FM rendelet 1. melléklet", "full", "7/1995. (II. 1.) FM rendelet a borokról 1. melléklet"},
		{amending, "full", amending},
		{amending, "pinpoint", amending},
		{"2099. évi I. törvény (X.) 1. számú melléklet", "full", "2099. évi I. törvény (X.) 1. melléklet"}, // unknown law
		{"73/2016. Korm. rendelet 1. melléklet", "pinpoint", "1. melléklet"},                               // unknown decree
	} {
		got, _, err := FormatCitation(t.Context(), db, map[string]any{"citation": tt.citation, "format": tt.format})
		if err != nil {
			t.Fatal(err)
		}
		if r := got.(FormatCitationResult); r.Formatted != tt.want {
			t.Errorf("%q (%s) = %q, want %q", tt.citation, tt.format, r.Formatted, tt.want)
		}
	}
}

func TestFormatCitationInstruction(t *testing.T) {
	t.Parallel()
	db := storetest.NewTestDb(t)
	mustInsert(t, db, `INSERT INTO legal_documents (id, type, title, status) VALUES
		('hu-law-2006-23-b0-0l', 'statute', '23/2006. (MK 120.) GKM utasítás a Szabályzatról', 'in_force')`)
	for citation, want := range map[string]string{
		"23/2006. GKM utasítás 1. §":         "23/2006. (MK 120.) GKM utasítás a Szabályzatról 1. §",
		"23/2006. GKM utasítás 1. melléklet": "23/2006. (MK 120.) GKM utasítás a Szabályzatról 1. melléklet",
	} {
		got, _, err := FormatCitation(t.Context(), db, map[string]any{"citation": citation, "format": "full"})
		if err != nil {
			t.Fatal(err)
		}
		if r := got.(FormatCitationResult); r.Formatted != want {
			t.Errorf("%q = %q, want %q", citation, r.Formatted, want)
		}
	}
}
