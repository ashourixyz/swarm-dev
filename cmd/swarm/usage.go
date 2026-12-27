package main

import (
	_ "embed"
	"io"
)

// usageText is swarm.sh's usage: its first line, then a line for each command form.
//
//go:embed usage.txt
var usageText string

// usagePrint answers a name with no entry, and no name: the usage on stdout and exitUsage. It writes no
// die file, so nothing is logged.
func usagePrint(c *call) int {
	// A stdout that fails to take the text cannot change what the run is: one that did nothing.
	_, _ = io.WriteString(c.stdout, usageText)
	return exitUsage
}
