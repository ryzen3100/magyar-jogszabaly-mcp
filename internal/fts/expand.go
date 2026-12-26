package fts

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// CountFunc returns how many provisions hold a stem, 0 when none does.
type CountFunc func(stem string) (int, error)

// Family returns the stems of the other forms of a verb or of its noun, as far
// as the corpus has them: "visszautasíthatja" gives those of "visszautasít" and
// "visszautasítás", which the stemmer keeps apart.
func (s *Stemmer) Family(word string, count CountFunc) ([]string, error) {
	for _, root := range verbRoots(word) {
		// Only a verb has the noun; "pénz" must not become one.
		noun, n := "", 0
		for _, ending := range nounEndings(root) {
			var err error
			if n, err = count(s.Word(root + ending)); err != nil {
				return nil, err
			}
			if n >= minVerbCount {
				noun = root + ending
				break
			}
		}
		if noun == "" {
			continue
		}
		seen := map[string]bool{Fold(s.Word(word)): true}
		var stems []string
		for _, form := range verbForms(root, noun) {
			stem := s.Word(form)
			if seen[Fold(stem)] {
				continue
			}
			seen[Fold(stem)] = true
			n, err := count(stem)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				stems = append(stems, stem)
			}
		}
		return stems, nil
	}
	return nil, nil
}

// minVerbCount is how many provisions must hold the noun of a verb.
const minVerbCount = 10

// nounEndings returns the endings that can make a noun of a verb root. Its
// last vowel decides, except for i and í: "tanít" gives "tanítás" and "segít"
// gives "segítés".
func nounEndings(root string) []string {
	i := strings.LastIndexAny(root, "aáeéiíoóöőuúüű")
	if i < 0 {
		return nil
	}
	switch vowel, _ := utf8.DecodeRuneInString(root[i:]); vowel {
	case 'i', 'í':
		return []string{"ás", "és"}
	case 'a', 'á', 'o', 'ó', 'u', 'ú':
		return []string{"ás"}
	}
	return []string{"és"}
}

// verbForms returns the forms of a verb a statute uses. The noun shows which
// vowels their endings have.
func verbForms(root, noun string) []string {
	endings := "ni eni ő i het hető ett ött t ik endő nek"
	if strings.HasSuffix(noun, "ás") {
		endings = "ni ani ó ja i hat ható ott t ik andó nak"
	}
	forms := []string{noun, root}
	for ending := range strings.FieldsSeq(endings) {
		forms = append(forms, root+ending)
	}
	return forms
}

// verbEndings are the endings of verb forms and verbal nouns in questions,
// longest first.
var verbEndings = func() []string {
	var endings []string
	add := func(stems, suffixes string) {
		for stem := range strings.FieldsSeq(stems) {
			endings = append(endings, stem)
			for suffix := range strings.FieldsSeq(suffixes) {
				endings = append(endings, stem+suffix)
			}
		}
	}
	add("hat", "om sz unk tok nak ja ják juk játok ó ná nám nánk nák nék nál")
	add("het", "em sz ünk tek nek i ik jük itek ő né ném nénk nék nél")
	add("ni ani eni", "")
	add("nom nem nöm nod ned nöd nia nie nunk nünk niuk niük", "")
	add("anom enem anod ened ania enie anunk enünk aniuk eniük", "")
	add("ás", "a át om omat t sa ból ban nál hoz ra ról tól ért i")
	add("és", "e ét em emet t se ből ben nél hez re ről től ért i")
	add("ott", "a am ad uk ák ak")
	add("ett", "e em ed ük ék ek")
	add("ött", "")
	add("t", "a e am em ad ed uk ük ák ék ak ek")
	add("ok ek ök om em öm ünk unk nak nek ja ják juk jük ik i sz", "")
	slices.SortStableFunc(endings, func(a, b string) int {
		return utf8.RuneCountInString(b) - utf8.RuneCountInString(a)
	})
	return slices.Compact(endings)
}()

// minRootRunes keeps very short roots out: too many words share them.
const minRootRunes = 3

// verbRoots returns the possible roots of a verb form, shortest first.
func verbRoots(word string) []string {
	var roots []string
	for _, ending := range verbEndings {
		root, ok := strings.CutSuffix(word, ending)
		if ok && utf8.RuneCountInString(root) >= minRootRunes && !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return append(roots, word)
}

// HasAccents reports whether text holds an accented Hungarian letter.
func HasAccents(text string) bool {
	return strings.ContainsAny(text, "áéíóöőúüűÁÉÍÓÖŐÚÜŰ")
}

var accentedForms = map[rune][]rune{
	'a': []rune("aá"), 'e': []rune("eé"), 'i': []rune("ií"), 'o': []rune("oóöő"), 'u': []rune("uúüű"),
}

// maxAccentForms bounds the spellings tried for one word.
const maxAccentForms = 1024

// RestoreAccents returns the spelling of a word typed without accents whose
// stem is the most frequent in the corpus. The index ignores accents, but the
// stemmer needs them: it cuts "lakást" and leaves "lakast".
func (s *Stemmer) RestoreAccents(word string, count CountFunc) (string, error) {
	forms := []string{""}
	for _, r := range word {
		options := accentedForms[r]
		if options == nil || len(forms)*len(options) > maxAccentForms {
			options = []rune{r}
		}
		next := make([]string, 0, len(forms)*len(options))
		for _, form := range forms {
			for _, option := range options {
				next = append(next, form+string(option))
			}
		}
		forms = next
	}
	best, most := word, -1
	bestStem, bestIsLegal := "", false
	tried := map[string]bool{}
	for _, form := range forms {
		stem := Fold(s.Word(form))
		if tried[stem] {
			// Of the spellings with one stem, the word list knows the right one.
			if stem == bestStem && !bestIsLegal && s.LegalTerms(form) != nil {
				best, bestIsLegal = form, true
			}
			continue
		}
		tried[stem] = true
		n, err := count(stem)
		if err != nil {
			return "", err
		}
		if n > most {
			best, most, bestStem, bestIsLegal = form, n, stem, s.LegalTerms(form) != nil
		}
	}
	return best, nil
}
