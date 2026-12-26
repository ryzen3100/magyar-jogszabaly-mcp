package ingest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/seed"
)

// longActPage has a deferred part (with the whitespace njt.hu emits since
// 2026) that ends in an annex table, and trailing editorial footnotes.
const longActPage = `<div id="jogszab"><h1 class="jogszabalyMainTitle mainTitle">2013. évi V. törvény</h1>
<span class="jhId" id="SZ1"></span><div id="a1" class="szakasz"><p><span class="szakasz-jel">1. §</span> Az első szabály.</p></div>
<div id="a8" class="pH borderStart"
 data-show-order="60" data-last-show-order="62" data-b-n="1"><div id="a9" class="pH" data-b-n="1"></div></div>
<div class="footnote" id="fnr_1"><sup>1</sup><p>A 2023. évi XCVI. törvény iktatta be.</p></div></div><div class="clbo"></div>`

const deferredAnnex = `
<span class="jhId" id="ME1"></span><!--i-->
<div id="a2" class="mellekletCimke"><p><i>1. melléklet a 2013. évi V. törvényhez</i></p></div>
<span class="jhId" id="2798"></span><div id="a3" class="tablazat pslice"><div class="TABLE needHide"><table><tr><td>Igazgatási díj</td><td>4500 Ft</td></tr></table></div></div>`

func TestIngestLongAct(t *testing.T) {
	blockRequests := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == ajaxBlockPath {
			blockRequests++
			w.Write([]byte(`<div id="a8" class="alcim"></div><span class="jhId" id="SZ2"></span><div id="a9" class="szakasz"><p><span class="szakasz-jel">2. §</span> A második szabály.</p></div>` + deferredAnnex))
			return
		}
		w.Write([]byte(longActPage))
	}))
	defer ts.Close()
	p := newFastPipeline(t.TempDir(), t.TempDir())
	p.BaseURL = ts.URL
	acts := []ActIndexEntry{{ID: "hu-law-2013-5-00-00", URL: ts.URL + "/jogszabaly/2013-5-00-00"}}

	// The second pass reads the cached page, which must already be complete.
	for _, skipFetch := range []bool{false, true} {
		if err := p.FetchAndParseActs(t.Context(), acts, skipFetch, false); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(p.SeedDir, "hu-law-2013-5-00-00.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc seed.DocumentSeed
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, prov := range doc.Provisions {
			got = append(got, prov.Section+": "+prov.Content)
		}
		want := []string{
			"1: 1. § Az első szabály.",
			"2: 2. § A második szabály.",
			"1. melléklet: 1. melléklet a 2013. évi V. törvényhez Igazgatási díj 4500 Ft",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("skipFetch=%v provisions:\n%s\nwant:\n%s", skipFetch, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	if blockRequests != 1 {
		t.Errorf("deferred blocks requested %d times, want 1", blockRequests)
	}
}

func TestHydrateRejectsUnreadableMarkers(t *testing.T) {
	p := newFastPipeline(t.TempDir(), t.TempDir())
	html := `<div class="pH borderStart" data-order="60"></div>`
	act := ActIndexEntry{ID: "x", URL: p.BaseURL + "/jogszabaly/2013-5-00-00"}
	if _, err := p.HydrateDeferredBlocks(t.Context(), html, act, false); err == nil || !strings.Contains(err.Error(), "layout changed") {
		t.Errorf("err = %v", err)
	}
}

func TestHydrateRejectsMissingBlocks(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<div id="a1" class="szakasz">8:2. §</div>`))
	}))
	defer ts.Close()
	p := newFastPipeline(t.TempDir(), t.TempDir())
	p.BaseURL = ts.URL
	html := `<div id="a1" class="pH borderStart" data-show-order="60"><div id="a2" class="pH" data-b-n="1"></div></div>`
	act := ActIndexEntry{ID: "x", URL: ts.URL + "/jogszabaly/2013-5-00-00"}
	if _, err := p.HydrateDeferredBlocks(t.Context(), html, act, false); err == nil || !strings.Contains(err.Error(), "1 of 1 deferred blocks missing") {
		t.Errorf("err = %v", err)
	}
}

func TestHydrateSplitsOversizedRequests(t *testing.T) {
	var sizes []int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req blockRequestBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		sizes = append(sizes, len(req.Data))
		if len(req.Data) > 1 {
			w.Write(make([]byte, maxBodyBytes+1))
			return
		}
		fmt.Fprintf(w, "[%d]", req.Data[0].Start)
	}))
	defer ts.Close()
	p := newFastPipeline(t.TempDir(), t.TempDir())
	p.BaseURL = ts.URL
	html := `<div class="pH borderStart" data-show-order="60"><div class="pH borderStart" data-show-order="120">`
	got, err := p.HydrateDeferredBlocks(t.Context(), html, ActIndexEntry{ID: "x", URL: ts.URL + "/jogszabaly/2010-11-20-2X"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, "[60]\n[120]") || len(sizes) != 3 {
		t.Errorf("tail = %q, request sizes = %v", got[len(got)-20:], sizes)
	}
}
