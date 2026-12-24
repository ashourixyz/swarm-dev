package leadagents

// settle.go says which CONFLICTING heads are not settled yet: a conflict the run's last good heads
// pass was the first to read, which a later pass may read MERGEABLE once GitHub has worked it out.
// StuckLines runs it over the pr-heads it wrote, and Queue hands the set to the PR lines.

// stuckUnsettled gives the PR URL of each open CONFLICTING PR whose conflict was first seen at or
// after prsAt (LEAD_PRS_AT), the start of the run's last heads pass whose open-PR read succeeded, so
// no earlier pass read it CONFLICTING. heads is StuckLines' PRHeads records, `<slug> <head> <first
// seen> <conflict first seen, or ->`, and rows story_pr_rows' lines, `<slug> <PR URL> <head>
// <mergeable> ...`, as StuckDeps.Rows gives them. A conflict first seen before prsAt is settled, one an
// earlier run first saw included. A MERGEABLE or UNKNOWN row, a `<slug> -` row and a PR no row names
// are never in the set. With prsAt 0, no good open-PR read yet this run, it gives nothing.
func stuckUnsettled(heads, rows []string, prsAt int64) []string {
	if prsAt <= 0 {
		return nil
	}
	var out []string
	for _, row := range rows {
		f := append(stuckFields(row), "", "", "", "")
		slug, url, head, mg := f[0], f[1], f[2], f[3]
		if url == stuckNoPR || mg != stuckConflicting {
			continue
		}
		o := append(stuckOld(heads, slug), "", "", "")
		if o[0] != head || o[2] == "" || o[2] == stuckNoPR {
			continue
		}
		if stuckNum(o[2]) >= prsAt {
			out = append(out, url)
		}
	}
	return out
}
