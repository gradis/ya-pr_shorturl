package main

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/staticcheck"
)

func TestAnalyzers(t *testing.T) {
	checks := analyzers()
	if err := analysis.Validate(checks); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, check := range checks {
		if seen[check.Name] {
			t.Fatalf("duplicate analyzer: %s", check.Name)
		}
		seen[check.Name] = true
	}
	for _, check := range staticcheck.Analyzers {
		if !seen[check.Analyzer.Name] {
			t.Errorf("missing SA analyzer: %s", check.Analyzer.Name)
		}
	}
	for _, name := range []string{"printf", "copylocks", "lostcancel", "structtag", "unreachable", "S1002", "ST1005", "QF1001", "errcheck", "ineffassign", "noexit"} {
		if !seen[name] {
			t.Errorf("missing analyzer: %s", name)
		}
	}
}
