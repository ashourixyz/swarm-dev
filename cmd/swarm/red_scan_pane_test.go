package main

import "github.com/redscaresu/swarm-dev/internal/paneagent"

// The steps of review_pane as red_scan_test.go names them, each paneagent's own over the pane
// redScanReviewPane builds.

func redScanPaneName(c *call, pane string) string {
	name := func(s string) string { n, _ := redScanAgentName(c, s); return n }
	return redScanPane(c, pane, name).Recorded(paneagent.Review)
}

func redScanRole(c *call, name string) string {
	return paneagent.Role(c.store, c.frame.agentsLog, name)
}

func redScanInPane(list []byte, pane, name string) bool { return paneagent.Holds(list, pane, name) }
