package ingest

import (
	"fmt"
	"strings"
	"testing"
)

func TestSectionHeadings(t *testing.T) {
	t.Parallel()
	var page strings.Builder
	id := 0
	heading := func(class, text string) {
		id++
		fmt.Fprintf(&page, "<!--i-->\n<span class=\"jhId\" id=\"%d\"></span><div class=\"%s\"><p>%s</p></div>", id, class, text)
	}
	section := func(number, text string) {
		fmt.Fprintf(&page, `<span class="jhId" id="SZ%s"></span><div class="szakasz"><p><span class="szakasz-jel">%s. §</span> %s</p></div>`,
			number, number, text)
	}
	section("1", "Bevezetés.")
	heading("konyv", "ELSŐ KÖNYV")
	heading("fejezet", "I. Fejezet")
	heading("fejezetCim", "A munkaviszony")
	heading("alcim", "1. A felmondás")
	section("2", "Szöveg.")
	section("3", "[A felmondási idő] Szöveg.")
	heading("alcim", "2. A végkielégítés<sup class=\"fnSup\">50</sup>")
	section("4", "Szöveg.")
	heading("tagoloCim UJ", "Közös szabályok")
	heading("alcim", "3. Határidők")
	section("5", "Szöveg.")
	heading("fejezet", "II. Fejezet A szabadság")
	section("6", "Szöveg.")
	heading("alcim idezet", "„7. Idézett alcím")
	section("7", "Szöveg.")
	heading("alcim", "8.")
	section("7/A", "Szöveg.")
	heading("konyv", "MÁSODIK KÖNYV")
	heading("konyvCim", "ÖRÖKLÉS")
	section("8", "[Az öröklés] Szöveg.")
	heading("mellekletCimke", "1. melléklet a törvényhez")

	doc := ParseHungarianHTML(page.String(), ActIndexEntry{ID: "x"})
	want := []string{
		"1||",
		"2|I. Fejezet - A munkaviszony|1. A felmondás",
		"3|I. Fejezet - A munkaviszony|1. A felmondás - A felmondási idő",
		"4|I. Fejezet - A munkaviszony|2. A végkielégítés",
		"5|I. Fejezet - A munkaviszony|Közös szabályok 3. Határidők",
		"6|II. Fejezet A szabadság|",
		"7|II. Fejezet A szabadság|",
		"7/A|II. Fejezet A szabadság|",
		"8|MÁSODIK KÖNYV - ÖRÖKLÉS|Az öröklés",
		"1. melléklet||",
	}
	var got []string
	for _, p := range doc.Provisions {
		got = append(got, p.Section+"|"+p.Chapter+"|"+p.Heading)
	}
	if g, w := strings.Join(got, "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("sections:\n%s\nwant:\n%s", g, w)
	}
}
