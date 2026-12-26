package ingest

import (
	"regexp"
	"strings"
)

// headingClassPattern reads the class of a heading block. njt.hu puts a comment
// before some of them, which blockClassPattern does not allow for.
var headingClassPattern = regexp.MustCompile(`(?i)^(?:<!--[^>]*-->\s*)*<(?:div|h1|h2)\b[^>]*class="([^"]*)"`)

// headingLevel is the level of a heading in the structure of a law, highest
// first: book, part, title, chapter, and the headings above single sections.
type headingLevel int

const (
	levelBook headingLevel = iota
	levelPart
	levelTitle
	levelChapter
	levelSection
)

// headingClasses maps the class of a block to its level. The number of a
// heading ("I. Fejezet") and its text can be blocks of their own.
var headingClasses = map[string]struct {
	level  headingLevel
	isText bool
}{
	"konyv":      {levelBook, false},
	"konyvcim":   {levelBook, true},
	"resz":       {levelPart, false},
	"reszcim":    {levelPart, true},
	"focim":      {levelTitle, false},
	"focimcim":   {levelTitle, true},
	"fejezet":    {levelChapter, false},
	"fejezetcim": {levelChapter, true},
	"alcim":      {levelSection, true},
	"tagolocim":  {levelSection, true},
}

// headingTracker follows the headings of a law in document order.
type headingTracker struct {
	number, text [levelSection + 1]string
	// used tells which headings have a section under them already.
	used [levelSection + 1]bool
}

// add takes up a block if it is a heading. A heading ends all lower ones.
func (h *headingTracker) add(block njtBlock) {
	m := headingClassPattern.FindStringSubmatch(block.blockHTML)
	if m == nil {
		return
	}
	class, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(m[1])), " ")
	kind, ok := headingClasses[class]
	if !ok {
		return
	}
	text := HTMLToText(block.blockHTML)
	// Amending laws quote the headings they insert elsewhere.
	if text == "" || strings.HasPrefix(text, "„") || strings.HasPrefix(text, `"`) {
		return
	}
	for level := kind.level + 1; level <= levelSection; level++ {
		h.number[level], h.text[level], h.used[level] = "", "", false
	}
	switch {
	case !kind.isText:
		h.number[kind.level], h.text[kind.level] = text, ""
	case h.used[kind.level]:
		h.number[kind.level], h.text[kind.level] = "", text
	case h.text[kind.level] == "":
		h.text[kind.level] = text
	default:
		// Two headings in a row: "II." and its text, or a wide and a narrow one.
		h.text[kind.level] += " " + text
	}
	h.used[kind.level] = false
}

// addSection marks the current headings as used.
func (h *headingTracker) addSection() {
	for level := range h.used {
		h.used[level] = true
	}
}

// chapter returns the chapter, or in a law or part without chapters the lowest
// higher heading.
func (h *headingTracker) chapter() string {
	for level := levelChapter; level >= levelBook; level-- {
		if heading := joinChapter(h.number[level], h.text[level]); heading != "" {
			return heading
		}
	}
	return ""
}

// bareNumberPattern matches a heading whose text was repealed.
var bareNumberPattern = regexp.MustCompile(`^[\dA-Z/. ]*$`)

// section returns the heading above the current section, or "".
func (h *headingTracker) section() string {
	if heading := h.text[levelSection]; !bareNumberPattern.MatchString(heading) {
		return heading
	}
	return ""
}

// sectionTitlePattern matches the title that some codes print after the number
// of a section: "7:58. § [Házastárs öröklése leszármazó mellett]".
var sectionTitlePattern = regexp.MustCompile(`^\S+ § \[([^\[\]]{3,300})\]`)

// joinHeading adds the title in the text of a section to the heading above it.
func joinHeading(heading, content string) string {
	m := sectionTitlePattern.FindStringSubmatch(content)
	switch {
	case m == nil:
		return heading
	case heading == "":
		return m[1]
	}
	return heading + " - " + m[1]
}
