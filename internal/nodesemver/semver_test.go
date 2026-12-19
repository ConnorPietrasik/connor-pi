package nodesemver

import (
	"testing"
)

// Pi package-manager.ts:59-65,1473-1478 keeps an installed package when validRange rejects the selector. node-semver 7.8.5 rejects Go-constraint syntax (!= and comma conjunctions) and ANDs space-separated comparators; these results were read from it.
func TestValidRangeRejectsNonNpmConstraintSyntax(t *testing.T) {
	for _, tc := range []struct {
		selector, want string
		valid          bool
	}{
		{"!=1.0.0", "", false},
		{">=1.0.0,<2.0.0", "", false},
		{">=1.0.0, <2.0.0", "", false},
		{"1.0.0 +b - 2.0.0", "", false},
		{"latest", "", false},
		{">=1.0.0 <2.0.0", ">=1.0.0 <2.0.0", true},
		{">=1.0.0\t<2.0.0", ">=1.0.0 <2.0.0", true},
		{">1.2", ">=1.3.0", true},
		{"<=1.2", "<1.3.0-0", true},
		{"1.2.3 +build <2", "1.2.3 <2.0.0-0", true},
		{"1.x || >=2.5.0 || 5.0.0 - 7.2.3", ">=1.0.0 <2.0.0-0||>=2.5.0||>=5.0.0 <=7.2.3", true},
		{"*", "*", true},
	} {
		got, valid := ValidRange(tc.selector)
		if got != tc.want || valid != tc.valid {
			t.Errorf("ValidRange(%q) = %q, %v; want %q, %v", tc.selector, got, valid, tc.want, tc.valid)
		}
	}
	for _, tc := range []struct {
		version, selector string
		want              bool
	}{
		{"1.0.0", ">=1.0.0 <2.0.0", true},
		{"2.0.0", ">=1.0.0 <2.0.0", false},
		{"1.2.5", ">=1.3.0", false},
		{"1.2.9", "<1.3.0-0", true},
		{"1.2.4-alpha", ">=1.2.3-beta.1", false},
		{"1.0.0-beta", "*", false},
	} {
		if got := Satisfies(tc.version, tc.selector); got != tc.want {
			t.Errorf("Satisfies(%q, %q) = %v, want %v", tc.version, tc.selector, got, tc.want)
		}
	}
}

type oracleRange struct {
	Valid     *string `json:"valid"`
	Satisfies []bool  `json:"satisfies"`
	Direct    []bool  `json:"direct"`
	Max       *string `json:"max"`
}

type oracleResult struct {
	Semver  string        `json:"semver"`
	Valid   []*string     `json:"valid"`
	Compare [][]string    `json:"compare"`
	Ranges  []oracleRange `json:"ranges"`
}

func BenchmarkSatisfiesComparatorSet(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if !Satisfies("1.2.3", ">=1.0.0 <2.0.0-0") {
			b.Fatal("1.2.3 must satisfy the comparator set")
		}
	}
}
