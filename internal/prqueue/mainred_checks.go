package prqueue

// mainred_checks.go gives MainRedLines' caller the checks it will ask CIData of, before it runs, so
// cmd/swarm/lead_lines.go (the _main-red-lines entry, which runs MainRedLines for the lead
// queue's main-red: lines) reads them all through ci_data in one bash start.

// MainRedChecks is the <checks> of each line MainRedLines(reds, pick) prints, in its order: what it
// asks CIData of, one call a line. It reads LEAD_BASES as MainRedLines does, and no story.
func (r MainRedReads) MainRedChecks(reds string) []string {
	var out []string
	for _, row := range mainredRows(reds, mainredRead(r, r.BasesFile)) {
		if _, _, base, checks := mainredSplit(row); base != "" {
			out = append(out, checks)
		}
	}
	return out
}
