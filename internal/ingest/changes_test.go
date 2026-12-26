package ingest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// liItem mirrors one entry of the listing markup served since autumn 2026:
// <li> wrappers, and time-state links whose class tells each version's state.
func liItem(href, class, title string, versions ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<li aria-label="%s" class="resultItemWrapper"><div class="resultItem">
<h3 class="resultItem__title"><a id="firstResult" class="%s text-medium font-bold no-underline"
 href="jogszabaly/%s">%s</a></h3>
<span class="resultDate text-xsmall">2026. 07. 19. – </span><p class="text-small">a tesztről</p>
<a class="document_justification_icon" href="jogszabaly/2026-1-K0-00"><i class="indokolas"></i></a>`, title, class, href, title)
	id, _, _ := strings.Cut(href, ".")
	for i, state := range versions {
		fmt.Fprintf(&b, `<a class="text-xsmall no-underline version orig %s" href="jogszabaly/%s.%d">2026. 10. 01.</a>`, state, id, i)
	}
	b.WriteString(`</div></li>`)
	return b.String()
}

func listing(items ...string) string {
	return `<section class="result_list" id="result_list"><ul id="results">` + strings.Join(items, "") + `</ul></section>`
}

func TestParseSearchResultPageListItemLayout(t *testing.T) {
	tests := []struct {
		name, item, wantID, wantStatus string
	}{
		{"plain link uses the link state", liItem("2026-17-04-00", "now", "T", "past"), "2026-17-04-00", "in_force"},
		{"old version of a law in force", liItem("2026-44-00-00.1", "past", "T", "future", "now", "past"), "2026-44-00-00", "in_force"},
		{"last version of a repealed law", liItem("2026-44-00-00.1", "past", "T", "past", "past"), "2026-44-00-00", "repealed"},
		{"future only", liItem("2027-1-00-00.0", "future", "T", "future"), "2027-1-00-00", "not_yet_in_force"},
		{"changed and in force stays amended", liItem("2018-125-00-00.60", "change", "T", "now", "past"), "2018-125-00-00", "amended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			laws := ParseSearchResultPage(listing(tt.item), "https://njt.jog.gov.hu")
			if len(laws) != 1 {
				t.Fatalf("got %d laws, want 1", len(laws))
			}
			got := laws[0]
			if got.DocumentID != tt.wantID || got.Status != tt.wantStatus {
				t.Errorf("got %s/%s, want %s/%s", got.DocumentID, got.Status, tt.wantID, tt.wantStatus)
			}
			if got.Title != "T a tesztről" || got.InForceDate != "2026-07-19" ||
				got.URL != "https://njt.jog.gov.hu/jogszabaly/"+tt.wantID {
				t.Errorf("law = %+v", got)
			}
		})
	}
}

// TestDiscoverLawsRefusesIncompleteListings pins that a listing that is
// truncated or unreadable fails the run and never writes a cache.
func TestDiscoverLawsRefusesIncompleteListings(t *testing.T) {
	tests := []struct{ name, page, wantErr string }{
		{"truncated at 1000", `<span> Összesen több, mint 1000 találat </span>` + listing(liItem("2026-1-00-00", "now", "T")), "-since"},
		{"unknown layout", `<article class="resultItemCard">x</article>`, "layout changed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					w.Write([]byte(`{"success":true,"url":"tok"}`))
					return
				}
				w.Write([]byte(tt.page))
			}))
			defer ts.Close()
			p := newFastPipeline(t.TempDir(), t.TempDir())
			p.BaseURL = ts.URL
			if _, err := p.discoverLaws(t.Context(), false, []string{"0000"}); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want %q", err, tt.wantErr)
			}
			if files, _ := os.ReadDir(p.SourceDir); len(files) != 0 {
				t.Errorf("cache written for an incomplete listing: %v", files)
			}
		})
	}
}

func TestDiscoverChanges(t *testing.T) {
	pages := map[string]string{
		"/search_cif/20261001":     listing(liItem("2018-125-00-00.60", "now", "Amended", "now", "past"), liItem("2026-9-20-22.0", "now", "New", "now")),
		"/search_expired/20261001": listing(liItem("2020-5-20-22.3", "past", "Gone", "past")),
		"/search_cif/20261002":     listing(),
		"/search_expired/20261002": listing(),
		"/search_cif/20261003":     listing(liItem("2026-10-20-22.0", "future", "Future", "future")),
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(page))
	}))
	defer ts.Close()
	p := newFastPipeline(t.TempDir(), t.TempDir())
	p.BaseURL = ts.URL

	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	laws, err := p.DiscoverChanges(t.Context(), day(1), day(3), day(2))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range laws {
		got = append(got, l.DocumentID+"="+l.Status)
	}
	want := "2018-125-00-00=in_force 2020-5-20-22=repealed 2026-10-20-22=not_yet_in_force 2026-9-20-22=in_force"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}

	// An error page must not read as a day without changes.
	pages["/search_cif/20261002"] = "<html>maintenance</html>"
	if _, err := p.DiscoverChanges(t.Context(), day(1), day(3), day(2)); err == nil || !strings.Contains(err.Error(), "not a result listing") {
		t.Errorf("err = %v", err)
	}
}

func TestChangedActsResume(t *testing.T) {
	p := newFastPipeline(t.TempDir(), t.TempDir())
	if _, err := p.changedActs(t.Context(), "2026-10-01", true); err == nil {
		t.Error("resume without a recorded list must fail")
	}
	list := filepath.Join(p.SourceDir, "law-changes-since-2026-10-01.json")
	if err := writeJSONFile(list, changeList{Laws: []DiscoveredLaw{
		{DocumentID: "2026-1-20-22"}, {DocumentID: "2026-2-20-22"}, {DocumentID: "2026-3-20-22"},
	}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	// 1: refreshed after the list; 2: stale seed; 3: no seed.
	for id, mtime := range map[string]time.Time{"1": now.Add(time.Hour), "2": now.Add(-time.Hour)} {
		f := filepath.Join(p.SeedDir, "hu-law-2026-"+id+"-20-22.json")
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(f, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	acts, err := p.changedActs(t.Context(), "2026-10-01", true)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, a := range acts {
		ids[a.ID] = true
	}
	if ids["hu-law-2026-1-20-22"] || !ids["hu-law-2026-2-20-22"] || !ids["hu-law-2026-3-20-22"] {
		t.Errorf("resumed acts = %v", ids)
	}

	for _, since := range []string{"yesterday", "2999-01-01"} {
		if _, err := p.changedActs(t.Context(), since, false); err == nil {
			t.Errorf("since %q must be rejected", since)
		}
	}
}
