package fts

import (
	_ "embed"
	"strings"
	"sync"
)

// legalTermsText maps everyday words to legal wording; the file documents its
// own format.
//
//go:embed legal_terms.txt
var legalTermsText string

// legalTerms is the parsed word list.
type legalTerms struct {
	exact  map[string][]string // by word and by stem
	prefix map[string][]string
}

var loadLegalTerms = sync.OnceValue(func() legalTerms {
	return parseLegalTerms(legalTermsText)
})

func parseLegalTerms(text string) legalTerms {
	stemmer := NewStemmer()
	list := legalTerms{exact: map[string][]string{}, prefix: map[string][]string{}}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		keys, values, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		var terms []string
		for term := range strings.SplitSeq(values, ";") {
			terms = append(terms, strings.TrimSpace(term))
		}
		for key := range strings.SplitSeq(keys, ",") {
			key = strings.TrimSpace(key)
			if word, isExact := strings.CutPrefix(key, "="); isExact {
				list.exact[word] = append(list.exact[word], terms...)
				if stem := stemmer.Word(word); stem != word {
					list.exact[stem] = append(list.exact[stem], terms...)
				}
			} else {
				list.prefix[key] = append(list.prefix[key], terms...)
			}
		}
	}
	return list
}

// lookup returns the legal terms for a lowercase word with the given stem: its
// exact entry, the entry with the longest matching beginning, or the exact
// entry of its stem when that says more of the word.
func (l legalTerms) lookup(word, stem string) []string {
	if terms, ok := l.exact[word]; ok {
		return terms
	}
	byStem, hasStem := l.exact[stem]
	for end := len(word); end > 0; end-- {
		if terms, ok := l.prefix[word[:end]]; ok {
			if hasStem && len(stem) > end {
				return byStem
			}
			return terms
		}
	}
	return byStem
}

// LegalTerms returns the legal wording for an everyday word, or nil.
func (s *Stemmer) LegalTerms(word string) []string {
	word = strings.ToLower(word)
	return loadLegalTerms().lookup(word, s.Word(word))
}
