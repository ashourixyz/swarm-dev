package optimise

import "strconv"

// KindNotes is the lead-notes finding's kind.
const KindNotes = "lead notes"

// Notes is what swarm.sh _scar-review finds in the lead's memory notes and CLAUDE.md lines that name
// swarm-dev, judged against the installed version's docs alone: how many are unclear and still needed.
// Only a release note makes one covered, and optimise has none, so it counts no covered ones.
// cmd/swarm reads them on this machine and passes only the counts.
type Notes struct {
	Unclear, StillNeeded int
}

// notesFindings is the lead-notes finding: one line with the counts, when any note or line names
// swarm-dev, whose fix is the review itself. It costs no minutes the records measure, so it ranks
// below every measured finding.
func notesFindings(n Notes) []Finding {
	all := n.Unclear + n.StillNeeded
	if all == 0 {
		return nil
	}
	return []Finding{{Kind: KindNotes,
		What: "of the " + count(all, "memory note or CLAUDE.md line", "memory notes and CLAUDE.md lines") + " that name swarm-dev, " +
			strconv.Itoa(n.Unclear) + " share a PR, issue or command with this version's docs (unclear) and " +
			strconv.Itoa(n.StillNeeded) + " are still needed (read on this machine only; only the release notes swarm.sh upgrade reads can show one covered)",
		Fix: "swarm.sh _scar-review lists each one; delete a covered one with swarm.sh _scar-review delete <id>, " +
			"and draft an issue for a still-needed one with swarm.sh _scar-review issue <id>",
		Title: "Review the lead's notes that work around swarm-dev"}}
}
