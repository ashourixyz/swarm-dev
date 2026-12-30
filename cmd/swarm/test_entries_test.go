package main

// The entries below are no command a user types or anything shipped runs: their code runs in-process
// from merge, review and wait --lead. These tests reach it by name through the entry table, so they
// register it here, for the test binary only (a fixture entry is left out of _commands).
func init() {
	register("_lead-pr", entry{needsFrame: true, fixture: true, run: leadPR})
	register(leadHeadsEventsName, entry{needsFrame: true, fixture: true, run: leadHeadsEvents})
	register(leadHeadsPRThreadsName, entry{needsFrame: true, fixture: true, run: leadHeadsPRThreads})
	register("_base-merges-only", entry{needsFrame: true, fixture: true, run: func(c *call) int { return mergesOnlyEntry(c, prFetchRepo, prFetchHost) }})
}
