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
	exact  map[string][]string
	prefix map[string][]string
}

var loadLegalTerms = sync.OnceValue(func() legalTerms {
	return parseLegalTerms(legalTermsText)
})

func parseLegalTerms(text string) legalTerms {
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
			} else {
				list.prefix[key] = append(list.prefix[key], terms...)
			}
		}
	}
	return list
}

// lookup returns the legal terms for a lowercase word: its exact entry, or
// the entry with the longest matching beginning.
func (l legalTerms) lookup(word string) []string {
	if terms, ok := l.exact[word]; ok {
		return terms
	}
	for end := len(word); end > 0; end-- {
		if terms, ok := l.prefix[word[:end]]; ok {
			return terms
		}
	}
	return nil
}

// LegalTerms returns the legal wording for an everyday word, or nil.
func LegalTerms(word string) []string {
	return loadLegalTerms().lookup(strings.ToLower(word))
}
