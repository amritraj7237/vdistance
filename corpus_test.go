package vdistance

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"testing"
)

// TestCorpus runs every distinct (ecosystem, installed, latest) pair from the
// bomhort-coverage research corpus (16 real SBOMs) through Distance. It checks
// that nothing panics and that every Unknown carries a reason, and logs the
// distribution (go test -run TestCorpus -v).
func TestCorpus(t *testing.T) {
	f, err := os.Open("testdata/corpus.csv")
	if err != nil {
		t.Skip("no corpus")
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]map[string]int{}
	for _, r := range recs[1:] {
		res := Distance(r[0], r[1], r[2])
		if res.Code == Unknown && res.Reason == "" {
			t.Errorf("Unknown without reason: %v", r)
		}
		key := res.Code.String()
		if res.Reason != "" {
			key += "/" + res.Reason
		}
		if count[r[0]] == nil {
			count[r[0]] = map[string]int{}
		}
		count[r[0]][key]++
	}
	for _, eco := range []string{"golang", "npm", "pypi", "maven"} {
		var keys []string
		total := 0
		for k, n := range count[eco] {
			keys = append(keys, k)
			total += n
		}
		sort.Strings(keys)
		line := fmt.Sprintf("%-6s %5d pairs:", eco, total)
		for _, k := range keys {
			line += fmt.Sprintf("  %s=%d", k, count[eco][k])
		}
		t.Log(line)
	}
}
