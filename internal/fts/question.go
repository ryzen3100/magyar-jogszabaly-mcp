package fts

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Term is one search term for the stemmed index: a stem, or several stems
// that must stand next to each other.
type Term struct {
	Stems []string
}

// Match returns the term as an FTS5 string. Stems hold only letters and
// digits, so quoting needs no escaping.
func (t Term) Match() string {
	return `"` + strings.Join(t.Stems, " ") + `"`
}

// questionWords carry no meaning for a search. They are dropped unless the
// query has nothing else.
var questionWords = func() map[string]bool {
	words := map[string]bool{}
	for w := range strings.FieldsSeq(`a az egy és s is ha hogy hogyha nem ne sem van vannak volt lesz
		kell kellene lehet lehetne hány hányadik mennyi mennyit mennyivel mekkora milyen melyik
		mi mit miért mikor meddig ki kit kinek hol hova hogyan én te ő mi ti ők engem nekem neked neki
		mégis azért ahhoz ehhez ez azt ezt azok ezek akkor aki ami amely jár vagy vagyok de már még csak
		meg el be le fel össze vissza rám rá szerint esetén tehetek
		mert mint így úgy olyan ilyen valami valamit valamennyi valaki amit amíg amikor mielőtt miután
		után utána nincs lenne legyen azt azzal arra arról erről ennek annak ettől attól tőle tőlem
		róla rólam hozzá hozzám velem nálam rajta rajtam most itt ott mennyire kérhetek kérhetem
		szeretném tudok tudom akarom akarok akar kapok kaptam sem se pedig ezért tehát egyáltalán
		rögtön azonnal inkább mekkorát kié enyém magam magát mások más másik mindenki minden akár
		mégsem mégis különben illetve muszáj szabad tilos`) {
		words[w] = true
		// People also type without accents.
		words[Fold(w)] = true
	}
	return words
}()

// verbPrefixes are the verb prefixes that move behind the verb: "évül el" is
// the "elévül" of the statutes.
var verbPrefixes = map[string]bool{
	"meg": true, "el": true, "ki": true, "be": true, "le": true, "fel": true, "vissza": true,
}

// isAmount reports whether word i belongs to an amount like "20 000". Amounts
// describe the case of the person asking, and would find laws that happen to
// name the same amount.
func isAmount(words []string, i int) bool {
	return words[i] == "000" || i+1 < len(words) && words[i+1] == "000" && unicode.IsDigit([]rune(words[i])[0])
}

// maxPhraseWords is the longest query that is also tried as one phrase.
const maxPhraseWords = 4

// Group holds the search terms for one word of a query. A provision scores the
// word once, however many of the terms it holds.
type Group struct {
	// Forms are the stems of the word and of its other forms.
	Forms []Term
	// Legal is the legal wording for an everyday word.
	Legal []Term
}

// Query is a question prepared for the stemmed index.
type Query struct {
	Groups []Group
	// Phrase holds the words of a short query next to each other, or nothing.
	Phrase Term
}

// ParseQuery returns the terms a query is searched with in the stemmed index:
// its meaningful words with their other forms, the legal wording for everyday
// words, and for a short query the words as a phrase. Terms that no provision
// holds are left in when they are phrases or the word itself.
func ParseQuery(s *Stemmer, query string, count CountFunc) (Query, error) {
	kept := meaningfulWords(query)
	if !HasAccents(query) {
		for i, w := range kept {
			restored, err := s.RestoreAccents(w, count)
			if err != nil {
				return Query{}, err
			}
			kept[i] = restored
		}
	}

	var q Query
	var phrase []string
	seen := map[string]bool{}
	add := func(terms *[]Term, stems ...string) {
		if key := strings.Join(stems, " "); key != "" && !seen[key] {
			seen[key] = true
			*terms = append(*terms, Term{Stems: stems})
		}
	}
	for _, w := range kept {
		phrase = append(phrase, s.Word(w))
		// A single letter or digit matches list markers all over the corpus.
		if utf8.RuneCountInString(w) < 2 && len(kept) > 1 {
			continue
		}
		var g Group
		add(&g.Forms, s.Word(w))
		family, err := s.Family(w, count)
		if err != nil {
			return Query{}, err
		}
		for _, stem := range family {
			add(&g.Forms, stem)
		}
		for _, legal := range s.LegalTerms(w) {
			add(&g.Legal, strings.Fields(s.Text(legal))...)
		}
		if len(g.Forms)+len(g.Legal) > 0 {
			q.Groups = append(q.Groups, g)
		}
	}
	if len(phrase) > 1 && len(phrase) <= maxPhraseWords {
		q.Phrase = Term{Stems: phrase}
	}
	return q, nil
}

// meaningfulWords returns the lowercase words of a query without question
// words and amounts, or all its words when nothing else is left.
func meaningfulWords(query string) []string {
	words := Words(query)
	kept := make([]string, 0, len(words))
	for i, w := range words {
		if questionWords[w] || isAmount(words, i) {
			continue
		}
		if i+1 < len(words) && verbPrefixes[words[i+1]] && !unicode.IsDigit([]rune(w)[0]) {
			w = words[i+1] + w
		}
		kept = append(kept, w)
	}
	if len(kept) == 0 {
		return words
	}
	return kept
}
