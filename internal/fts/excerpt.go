package fts

import (
	"strings"
	"unicode"
)

const (
	// excerptWords is the length of an excerpt.
	excerptWords = 32
	// excerptLead is how many words of an excerpt precede its first match.
	excerptLead = 4

	markOpen  = ">>>"
	markClose = "<<<"
)

// Excerpt returns the part of text that matches the weighted stems best, with
// every match marked as >>>word<<<. Without a match it returns the beginning.
func Excerpt(s *Stemmer, text string, weights map[string]float64) string {
	type word struct {
		start, end int
		stem       string // "" when the word does not match
	}
	var words []word
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		w := word{start: start, end: end}
		if stem := s.Word(strings.ToLower(text[start:end])); weights[stem] > 0 {
			w.stem = stem
		}
		words = append(words, w)
		start = -1
	}
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(text))
	if len(words) == 0 {
		return strings.TrimSpace(text)
	}

	// Slide the window over the words, counting each distinct stem once.
	best, bestScore, score := 0, 0.0, 0.0
	inWindow := map[string]int{}
	for i, w := range words {
		if w.stem != "" {
			if inWindow[w.stem] == 0 {
				score += weights[w.stem]
			}
			inWindow[w.stem]++
		}
		if i >= excerptWords {
			if out := words[i-excerptWords].stem; out != "" {
				if inWindow[out]--; inWindow[out] == 0 {
					score -= weights[out]
				}
			}
		}
		if score > bestScore+1e-9 {
			best, bestScore = max(i-excerptWords+1, 0), score
		}
	}
	first := best
	for first < len(words) && words[first].stem == "" && bestScore > 0 {
		first++
	}
	from := max(best, first-excerptLead)
	to := min(from+excerptWords, len(words))

	var b strings.Builder
	pos := words[from].start
	if from == 0 {
		pos = 0
	} else {
		b.WriteString("...")
	}
	for _, w := range words[from:to] {
		b.WriteString(text[pos:w.start])
		if w.stem != "" {
			b.WriteString(markOpen + text[w.start:w.end] + markClose)
		} else {
			b.WriteString(text[w.start:w.end])
		}
		pos = w.end
	}
	if to < len(words) {
		b.WriteString("...")
	} else {
		b.WriteString(text[pos:])
	}
	return b.String()
}
