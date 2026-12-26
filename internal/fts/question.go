package fts

import (
	"slices"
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
		meg el be le fel össze vissza rám rá szerint esetén tehetek`) {
		words[w] = true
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

// SearchTerms returns the terms a query is searched with in the stemmed
// index: its meaningful words, the legal wording for everyday words, and for
// a short query the words as a phrase.
func SearchTerms(s *Stemmer, query string) []Term {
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
		kept = words
	}

	var terms []Term
	add := func(stems ...string) {
		if !slices.ContainsFunc(terms, func(t Term) bool { return slices.Equal(t.Stems, stems) }) {
			terms = append(terms, Term{Stems: stems})
		}
	}
	for _, w := range kept {
		// A single letter or digit matches list markers all over the corpus.
		if utf8.RuneCountInString(w) < 2 && len(kept) > 1 {
			continue
		}
		add(s.Word(w))
		for _, legal := range LegalTerms(w) {
			add(strings.Fields(s.Text(legal))...)
		}
	}
	if len(kept) > 1 && len(kept) <= maxPhraseWords {
		stems := make([]string, len(kept))
		for i, w := range kept {
			stems[i] = s.Word(w)
		}
		add(stems...)
	}
	return terms
}
