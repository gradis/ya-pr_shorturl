package noexit_test

import (
	"testing"

	"github.com/gradis/ya-pr_shorturl/cmd/staticlint/noexit"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), noexit.Analyzer, "direct", "alias", "dotimport", "ordinary", "allowed", "generated")
}
