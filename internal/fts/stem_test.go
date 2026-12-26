package fts

import (
	"slices"
	"strings"
	"testing"
)

func TestStemmerMeetsInOneStem(t *testing.T) {
	t.Parallel()
	s := NewStemmer()
	for _, forms := range [][]string{
		{"felmondás", "felmondást", "felmondásról", "felmondásának"},
		{"munkavállaló", "munkavállalónak", "munkavállalót"},
		// Base forms the plain stemmer cuts (stem_exceptions.txt).
		{"adat", "adatot", "adatnak"},
		{"munka", "munkát", "munkának"},
		{"vagyon", "vagyont", "vagyonnak"},
	} {
		for _, form := range forms[1:] {
			if got, want := s.Word(form), s.Word(forms[0]); got != want {
				t.Errorf("Word(%q) = %q, want %q like %q", form, got, want, forms[0])
			}
		}
	}
}

func matches(terms []Term) []string {
	var out []string
	for _, term := range terms {
		out = append(out, term.Match())
	}
	return out
}

// corpus counts stems like an index of these words.
func corpus(s *Stemmer, text string) CountFunc {
	counts := map[string]int{}
	for _, w := range Words(text) {
		counts[Fold(s.Word(w))] = 100
	}
	return func(stem string) (int, error) { return counts[Fold(stem)], nil }
}

func queryTerms(t *testing.T, query string) []Term {
	t.Helper()
	s := NewStemmer()
	q, err := ParseQuery(s, query, corpus(s, "visszautasítás visszautasít érvényes lakás pénz"))
	if err != nil {
		t.Fatal(err)
	}
	var terms []Term
	for _, g := range q.Groups {
		terms = append(append(terms, g.Forms...), g.Legal...)
	}
	if len(q.Phrase.Stems) > 0 {
		terms = append(terms, q.Phrase)
	}
	return terms
}

func TestParseQuery(t *testing.T) {
	t.Parallel()
	s := NewStemmer()
	tests := []struct {
		name, query string
		want        []string // must be among the terms
		not         []string // must not be
	}{
		{"legal wording is added to the everyday word", "Hány óra túlóra lehet?",
			[]string{`"` + s.Word("túlóra") + `"`, `"` + s.Text("rendkívüli munkaidő") + `"`}, []string{`"hány"`, `"lehet"`}},
		{"separated verb prefix", "Mikor évül el a követelés?",
			[]string{`"` + s.Word("elévül") + `"`}, []string{`"` + s.Word("évül") + `"`, `"el"`}},
		{"amounts are ignored", "Bevonták a 20 000 forintos bankjegyet?",
			[]string{`"` + s.Word("bankjegy") + `"`}, []string{`"20"`, `"000"`}},
		{"short query is also a phrase", "késedelmi kamat",
			[]string{`"` + s.Text("késedelmi kamat") + `"`}, nil},
		{"other forms of a verb", "Visszautasíthatom a műtétet?",
			[]string{`"` + s.Word("visszautasítás") + `"`, `"` + s.Word("visszautasít") + `"`}, nil},
		{"a noun has no verb forms", "pénz kérdése", []string{`"pénz"`}, []string{`"` + s.Word("pénzés") + `"`}},
		{"accents are restored", "meddig ervenyes a lakast",
			[]string{`"lakás"`, `"lakástulaj"`}, []string{`"meddig"`, `"lakast"`}},
		{"only question words are searched as typed", "hogy kell", []string{`"` + s.Word("hogy") + `"`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matches(queryTerms(t, tt.query))
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("ParseQuery(%q) = %v, missing %s", tt.query, got, w)
				}
			}
			for _, w := range tt.not {
				if slices.Contains(got, w) {
					t.Errorf("ParseQuery(%q) = %v, must not hold %s", tt.query, got, w)
				}
			}
		})
	}
	if got := queryTerms(t, ` ?!"' `); len(got) != 0 {
		t.Errorf("ParseQuery(punctuation) = %v, want none", got)
	}
}

func TestLegalTermsLookup(t *testing.T) {
	t.Parallel()
	s := NewStemmer()
	list := parseLegalTerms("# note\n\n=kata, túlór = a b; c\ntúlórapénz = d\n=apa = e\napának = f\n=gaz = g\n")
	for word, want := range map[string]string{
		"kata": "a b|c", "katasztrófa": "", "túlórát": "a b|c", "túlórapénzt": "d", "óra": "",
		"apát": "e", "apának": "f", "gazt": "g", "gazdaság": "",
	} {
		if got := strings.Join(list.lookup(word, s.Word(word)), "|"); got != want {
			t.Errorf("lookup(%q) = %q, want %q", word, got, want)
		}
	}
}

// Every line of the embedded list must parse, and no beginning may be listed
// twice: the later line would silently extend the earlier one.
func TestLegalTermsFile(t *testing.T) {
	t.Parallel()
	seen := map[string]int{}
	n := 0
	for line := range strings.Lines(legalTermsText) {
		n++
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		keys, values, ok := strings.Cut(line, " = ")
		if !ok || strings.TrimSpace(values) == "" {
			t.Errorf("line %d has no legal terms: %q", n, line)
		}
		for key := range strings.SplitSeq(keys, ",") {
			key = strings.TrimSpace(key)
			if key == "" || key != strings.ToLower(key) || strings.Contains(key, " ") {
				t.Errorf("line %d: %q cannot match a word", n, key)
			}
			if first, dup := seen[key]; dup {
				t.Errorf("line %d: %q is already on line %d", n, key, first)
			}
			seen[key] = n
		}
		for value := range strings.SplitSeq(values, ";") {
			if len(Words(value)) == 0 {
				t.Errorf("line %d has an empty legal term", n)
			}
		}
	}
}

func TestExcerpt(t *testing.T) {
	t.Parallel()
	s := NewStemmer()
	filler := strings.Repeat("bevezető szöveg ", 60)
	text := filler + "A felmondási idő harminc nap." + strings.Repeat(" további rész", 60)
	weights := map[string]float64{s.Word("felmondás"): 5, s.Word("felmondási"): 5, "harminc": 2}
	got := Excerpt(s, text, weights)
	if !strings.Contains(got, ">>>felmondási<<< idő >>>harminc<<< nap.") {
		t.Errorf("Excerpt = %q, want the matching sentence with markers", got)
	}
	if !strings.HasPrefix(got, "...") || !strings.HasSuffix(got, "...") {
		t.Errorf("Excerpt = %q, want ... at both cut ends", got)
	}
	if n := len(Words(got)); n != excerptWords {
		t.Errorf("Excerpt has %d words, want %d", n, excerptWords)
	}
	if got := Excerpt(s, "(1) Rövid szöveg.", nil); got != "(1) Rövid szöveg." {
		t.Errorf("Excerpt without a match = %q, want the text", got)
	}
	if got := Excerpt(s, "", nil); got != "" {
		t.Errorf("Excerpt of nothing = %q", got)
	}
}
