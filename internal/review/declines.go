// Package review holds the rules of codex's story review that read the board's logs: what the
// review prompt says about the findings declined on a PR before. It also maps an agent's name, which
// herdr may hold cut, back to the slug it is for (names.go). It also holds the review agent's rules:
// the round a story's PR is on and the round a decline-only reply ended (rounds.go), and its pass,
// recheck and conductor rules as the port moves them here.
package review

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// findings.tsv's columns that Declines reads, by index, and how many a row is padded to, as
// codex_story_prompt's Python padded it, so a short row reads as empty cells.
const (
	colPR      = 2
	colText    = 3
	colOutcome = 4
	colReason  = 6
	colRound   = 7
	colBecause = 8
	rowCells   = 9
)

// declined is the outcome column's value on a row the builder declined.
const declined = "declined"

// What a declined row with an empty round or reason shows in its place.
const (
	noRound  = "unknown"
	noReason = "(no reason)"
)

// Declines is the declined-findings list of codex's story prompt: one line, ending in a newline, for
// each row of findings, findings.tsv's bytes, whose outcome is declined and whose PR has pr's key by
// report.PRKey (so o/r#12 is .../pull/12 and never .../pull/123), in the file's order:
//
//   - round <round>, declined as <reason>: <text> (because: <because>)
//
// An empty round shows as unknown and an empty reason as (no reason). The because part is there only
// when the row's because cell is set. Bad UTF-8 reads as pytext.DecodeReplace gives it, and rows split
// on \n alone, so a \r stays in its cell. With no such row it returns "".
func Declines(findings []byte, pr string) string {
	key := report.PRKey(pr)
	var b strings.Builder
	for _, row := range strings.Split(pytext.DecodeReplace(findings), "\n") {
		f := strings.Split(row, "\t")
		for len(f) < rowCells {
			f = append(f, "")
		}
		if f[colOutcome] != declined || report.PRKey(f[colPR]) != key { // outcome-scan: ok findings.tsv
			continue
		}
		b.WriteString("- round " + orElse(f[colRound], noRound) + ", declined as " + orElse(f[colReason], noReason) +
			": " + f[colText])
		if f[colBecause] != "" {
			b.WriteString(" (because: " + f[colBecause] + ")")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// orElse is s, or alt when s is empty.
func orElse(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}
