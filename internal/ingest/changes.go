package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// changeHorizon is how far past today a -since run looks for laws that are
// published but not yet in force. Later ones are picked up by a later run.
const changeHorizon = 365 * 24 * time.Hour

// changeList is the on-disk record of one -since discovery, kept so an
// interrupted run can continue with -resume.
type changeList struct {
	Since string          `json:"since"`
	Until string          `json:"until"`
	Laws  []DiscoveredLaw `json:"laws"`
}

// DiscoverChanges returns every law with a time-state that entered into force
// or expired between from and to (inclusive calendar days): new laws, amended
// laws and repealed ones. It walks njt.hu's per-day listings, which are
// complete, unlike the search listing that stops at 1000 results. Days after
// today only list laws entering into force.
func (p *Pipeline) DiscoverChanges(ctx context.Context, from, to, today time.Time) ([]DiscoveredLaw, error) {
	changed := map[string]DiscoveredLaw{}
	days := 0
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		listings := []string{"search_cif"}
		if !day.After(today) {
			listings = append(listings, "search_expired")
		}
		for _, listing := range listings {
			url := fmt.Sprintf("%s/%s/%s", p.BaseURL, listing, day.Format("20060102"))
			resp, err := p.Fetcher.Fetch(ctx, url, nil)
			if err != nil {
				return nil, err
			}
			if resp.Status != 200 {
				return nil, fmt.Errorf("%s failed (HTTP %d)", url, resp.Status)
			}
			if !strings.Contains(resp.Body, `id="result_list"`) {
				return nil, fmt.Errorf("%s is not a result listing: njt.hu layout changed?", url)
			}
			laws, err := parseResultPage(resp.Body, p.BaseURL)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", url, err)
			}
			for _, law := range laws {
				changed[law.DocumentID] = law
			}
		}
		if days++; days%10 == 0 {
			p.printf("  Change discovery: %s (%d laws)\n", day.Format(time.DateOnly), len(changed))
		}
	}
	return slices.SortedFunc(maps.Values(changed), func(a, b DiscoveredLaw) int {
		return strings.Compare(a.DocumentID, b.DocumentID)
	}), nil
}

// changedActs resolves the acts a -since run must fetch. With resume it
// reuses the recorded change list and drops acts whose seed was already
// rewritten after that list was made.
func (p *Pipeline) changedActs(ctx context.Context, since string, resume bool) ([]ActIndexEntry, error) {
	from, err := time.Parse(time.DateOnly, since)
	if err != nil {
		return nil, fmt.Errorf("invalid since date: %w", err)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if from.After(today) {
		return nil, fmt.Errorf("since date %s is in the future", since)
	}
	listPath := filepath.Join(p.SourceDir, "law-changes-since-"+since+".json")

	if resume {
		data, err := os.ReadFile(listPath)
		if err != nil {
			return nil, fmt.Errorf("nothing to resume: %w", err)
		}
		var list changeList
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("%s: %w", listPath, err)
		}
		info, err := os.Stat(listPath)
		if err != nil {
			return nil, err
		}
		acts := BuildFullCorpusActList(list.Laws)
		total := len(acts)
		acts = slices.DeleteFunc(acts, func(act ActIndexEntry) bool {
			seedInfo, err := os.Stat(filepath.Join(p.SeedDir, act.ID+".json"))
			return err == nil && seedInfo.ModTime().After(info.ModTime())
		})
		p.printf("  Resuming: %d of %d changed acts left\n", len(acts), total)
		return acts, nil
	}

	if err := os.MkdirAll(p.SourceDir, 0o755); err != nil {
		return nil, err
	}
	until := today.Add(changeHorizon)
	laws, err := p.DiscoverChanges(ctx, from, until, today)
	if err != nil {
		return nil, err
	}
	if err := writeJSONFile(listPath, changeList{
		Since: since, Until: until.Format(time.DateOnly), Laws: laws,
	}); err != nil {
		return nil, err
	}
	p.printf("  Changed laws since %s: %d (%s)\n", since, len(laws), listPath)
	return BuildFullCorpusActList(laws), nil
}
