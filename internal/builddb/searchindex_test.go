package builddb

import (
	"maps"
	"slices"
	"testing"
)

func TestCollectCitations(t *testing.T) {
	t.Parallel()
	text := "A munka törvénykönyvéről szóló 2012. évi I. törvény 45. §-a, a 2013. évi V. tv., " +
		"valamint a 210/2009. (IX. 29.) Korm. rendelet és a 210/2009. (IX. 29.) Korm. rendelet 6. §-a, " +
		"a 12. évi terv és az 5. (2) bekezdés."
	keys := map[string]bool{}
	collectCitations(text, keys)
	got := slices.Sorted(maps.Keys(keys))
	want := []string{"2012 I", "2013 V", "210/2009 Korm"}
	if !slices.Equal(got, want) {
		t.Errorf("collectCitations = %v, want %v", got, want)
	}
	if got := lawKey("210/2009. (IX. 29.) Korm. rendelet a kereskedelmi tevékenységekről"); got != want[2] {
		t.Errorf("lawKey(title) = %q, want %q", got, want[2])
	}
}

func TestLawPrior(t *testing.T) {
	t.Parallel()
	act := lawPrior("2012. évi I. törvény a munka törvénykönyvéről", "in_force", 0)
	for name, lower := range map[string]float64{
		"decree":           lawPrior("210/2009. (IX. 29.) Korm. rendelet a kereskedelemről", "in_force", 0),
		"decision":         lawPrior("5/1995. (I. 5.) KE határozat bíró felmentéséről", "in_force", 0),
		"act not in force": lawPrior("2030. évi I. törvény a jövőről", "not_yet_in_force", 0),
	} {
		if lower >= act {
			t.Errorf("prior of %s = %v, want less than an act's %v", name, lower, act)
		}
	}
	if cited := lawPrior("2012. évi I. törvény a munka törvénykönyvéről", "amended", 100); cited <= act {
		t.Errorf("prior of a cited act = %v, want more than %v", cited, act)
	}
}
