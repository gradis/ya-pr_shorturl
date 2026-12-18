package main

import "testing"

func Example_printBuildInfo() {
	printBuildInfo()
	// Output:
	// Build version: N/A
	// Build date: N/A
	// Build commit: N/A
}

func TestBuildValue(t *testing.T) {
	if got := buildValue("v1.0"); got != "v1.0" {
		t.Errorf("version = %q", got)
	}
}
