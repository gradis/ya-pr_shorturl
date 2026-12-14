package main

import "fmt"

// Set by the linker using -ldflags "-X main.buildVersion=...".
var (
	buildVersion string
	buildDate    string
	buildCommit  string
)

func buildValue(value string) string {
	if value == "" {
		return "N/A"
	}
	return value
}

func printBuildInfo() {
	fmt.Printf("Build version: %s\nBuild date: %s\nBuild commit: %s\n",
		buildValue(buildVersion), buildValue(buildDate), buildValue(buildCommit))
}
