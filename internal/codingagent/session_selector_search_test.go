package codingagent

// pi: packages/coding-agent/src/modes/interactive/components/session-selector-search.ts

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

type sessionSearchCase struct {
	Name       string
	Query      string
	SortMode   sessionSortMode
	NameFilter sessionNameFilter
	Sessions   []SessionInfo
	Want       []string
}

func sessionSearchCases(t testing.TB) []sessionSearchCase {
	t.Helper()
	data, err := os.ReadFile("../../test/parity/scenarios/session/testdata/search-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []sessionSearchCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i := range cases {
		for j := range cases[i].Sessions {
			s := &cases[i].Sessions[j]
			if s.Path == "" {
				s.Path = "/tmp/" + s.ID + ".jsonl"
			}
			if s.Created.IsZero() {
				s.Created = time.UnixMilli(0)
			}
			if s.MessageCount == 0 {
				s.MessageCount = 1
			}
			if s.FirstMessage == "" {
				s.FirstMessage = "(no messages)"
			}
		}
	}
	return cases
}

func BenchmarkSessionSelectorSearch(b *testing.B) {
	for _, size := range []int{10, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			base := sessionSearchCases(b)[10].Sessions
			sessions := make([]SessionInfo, size)
			for i := range sessions {
				sessions[i] = base[i%len(base)]
			}
			loader := func() ([]SessionInfo, error) { return sessions, nil }
			sel := newLoadedSessionSelector(loader, loader, nil, nil, "", nil)
			sel.searchInput.SetText("delta")
			b.ReportAllocs()
			for b.Loop() {
				sel.refilter()
			}
		})
	}
}
