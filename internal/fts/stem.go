package fts

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"

	"github.com/blevesearch/snowballstem"
	"github.com/blevesearch/snowballstem/hungarian"
)

// stemExceptionsText corrects the stemmer; the file documents its format.
//
//go:embed stem_exceptions.txt
var stemExceptionsText string

// stemExceptions holds the words to keep whole, and the stems to replace.
type stemExceptions struct {
	whole   map[string]bool
	replace map[string]string
}

var loadStemExceptions = sync.OnceValue(func() stemExceptions {
	exceptions := stemExceptions{whole: map[string]bool{}, replace: map[string]string{}}
	for line := range strings.Lines(stemExceptionsText) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		exceptions.whole[fields[0]] = true
		if len(fields) > 1 {
			exceptions.replace[fields[1]] = fields[0]
		}
	}
	return exceptions
})

// Stemmer reduces Hungarian words to their Snowball stem. The search index is
// built from stemmed text and queries are stemmed the same way, so any
// inflected form finds any other ("felmondásról" and "felmondási"). It
// remembers the stems it has computed and is not safe for concurrent use.
type Stemmer struct {
	env        *snowballstem.Env
	stems      map[string]string
	exceptions stemExceptions
}

// maxCachedStems bounds the stem cache of a long database build.
const maxCachedStems = 200_000

// NewStemmer returns a ready Stemmer.
func NewStemmer() *Stemmer {
	return &Stemmer{env: snowballstem.NewEnv(""), stems: map[string]string{}, exceptions: loadStemExceptions()}
}

// Words splits text into lowercase words: runs of letters and digits.
func Words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Word returns the stem of a lowercase word.
func (s *Stemmer) Word(word string) string {
	if stem, ok := s.stems[word]; ok {
		return stem
	}
	if s.exceptions.whole[word] {
		return word
	}
	s.env.SetCurrent(word)
	hungarian.Stem(s.env)
	stem := s.env.Current()
	if whole, ok := s.exceptions.replace[stem]; ok {
		stem = whole
	}
	if len(s.stems) >= maxCachedStems {
		clear(s.stems)
	}
	s.stems[strings.Clone(word)] = stem
	return stem
}

// Text returns the stems of all words of text, separated by spaces.
func (s *Stemmer) Text(text string) string {
	words := Words(text)
	for i, w := range words {
		words[i] = s.Word(w)
	}
	return strings.Join(words, " ")
}

// Fold strips the Hungarian accents from lowercase text, as the index
// tokenizer does.
func Fold(text string) string { return accents.Replace(text) }

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ö", "o", "ő", "o", "ú", "u", "ü", "u", "ű", "u")
