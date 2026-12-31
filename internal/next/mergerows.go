package next

// mergerows.go is status's awaiting-your-merge rows: bin/lib/board.sh's protected_holds,
// dropped_lines_what and merge_rows, which _reader's protected-holds form and next's rows read run
// (cmd/swarm/next_reads_rows.go). merge_rows printed a row for every PR of an item in review; MergeRows
// leaves out the PRs the swarm merges itself.

import (
	"errors"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The words protected_holds and merge_rows read and print.
const (
	mergeRowsStateDir      = "/.swarm/board-state/" // the board-state folder, under the project
	mergeRowsItemExt       = ".md"
	mergeRowsKey           = "protected:" // the state line that holds an item's holds
	mergeRowsSep           = " | "        // between its entries
	mergeRowsURL           = "https://"   // the start of an entry's PR URL
	mergeRowsSpaces        = " \t\n"      // the whitespace awk's default split and bash's words split on
	mergeRowsDropped       = "dropped base lines"
	mergeRowsRow           = "  awaiting your merge"
	mergeRowsProtectedTag  = " (protected path)"
	mergeRowsReviewTag     = " (review required)"
	mergeRowsEntryFields   = 4 // <PR URL> <head> <epoch seconds> <what>
	mergeRowsDroppedPrefix = mergeRowsDropped + ": "
	mergeRowsUncheckedPfx  = mergeRowsDropped + " unchecked: "
)

// mergeRowsNum is the number at the start of a string, as awk reads one with +0.
var mergeRowsNum = regexp.MustCompile(`^[ \t\n]*[-+]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][-+]?[0-9]+)?`)

// ProtectedHoldsDeps is what ProtectedHolds reads: the store, the board and project folders, and Held,
// the lead's held file (LEAD_HELD), "<PR URL> <head> <epoch seconds>" per PR the last heads pass read.
type ProtectedHoldsDeps struct {
	Store                   iface.Store
	Board, ProjectDir, Held string
}

// ProtectedHolds is protected_holds [urls]: `<PR URL> <what>` a line for each PR swarm.sh merge holds
// for the user, from the protected: line of each story's and epic's board-state file, its entries
// `<PR URL> <head> <epoch seconds> <what>` joined by " | ". An entry with under four words, or whose
// first is no https:// URL, is skipped. An entry is stale, and left out, when Held read its PR at
// another head after the hold began. With urls, each entry's PR URL alone, stale or not, and Held is
// not read. A state file gone since the board was listed holds nothing; one that cannot be read ends
// the read with its error, after the lines before it.
func ProtectedHolds(d ProtectedHoldsDeps, urls bool) (string, error) {
	files, err := d.stateFiles()
	if err != nil || len(files) == 0 {
		return "", err
	}
	seen, read := map[string]string{}, map[string]float64{}
	if !urls && d.Store.IsFile(d.Held) {
		b, err := d.Store.ReadFile(d.Held)
		if err != nil {
			return "", err
		}
		for _, l := range strings.Split(string(b), "\n") {
			w := mergeRowsWords(l)
			if len(w) > 0 {
				seen[w[0]], read[w[0]] = mergeRowsField(w, 1), mergeRowsAwkNum(mergeRowsField(w, 2))
			}
		}
	}
	var out strings.Builder
	for _, f := range files {
		b, err := d.Store.ReadFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out.String(), err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, mergeRowsKey); ok {
				mergeRowsEntries(&out, strings.TrimLeft(v, " "), urls, seen, read)
			}
		}
	}
	return out.String(), nil
}

// stateFiles is the board-state file of each story, then each epic, on the board, that is there.
func (d ProtectedHoldsDeps) stateFiles() ([]string, error) {
	var out []string
	for _, dir := range []string{readyStories, readyEpics} {
		items, err := graph.BoardFiles(d.Store, d.Board, dir)
		if err != nil {
			return nil, err
		}
		for _, f := range items {
			slug := strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], mergeRowsItemExt)
			s := d.ProjectDir + mergeRowsStateDir + dir + "/" + slug
			if d.Store.IsFile(f) && d.Store.IsFile(s) {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// mergeRowsEntries writes the lines of one protected: value's entries, as ProtectedHolds gives them.
func mergeRowsEntries(out *strings.Builder, v string, urls bool, seen map[string]string, read map[string]float64) {
	for _, e := range strings.Split(v, mergeRowsSep) {
		w := mergeRowsWords(e)
		if len(w) < mergeRowsEntryFields || !strings.HasPrefix(w[0], mergeRowsURL) {
			continue
		}
		if urls {
			out.WriteString(w[0] + "\n")
			continue
		}
		if h, ok := seen[w[0]]; ok && h != w[1] && read[w[0]] > mergeRowsAwkNum(w[2]) {
			continue
		}
		// awk's substr past the URL, head and time with one space after each.
		what := ""
		if at := len(w[0]) + len(w[1]) + len(w[2]) + 3; at < len(e) {
			what = e[at:]
		}
		out.WriteString(w[0] + " " + what + "\n")
	}
}

// DroppedLinesWhat is dropped_lines_what: true when a protected: entry's <what> is the one swarm.sh
// merge records for a PR whose own merge of the base dropped base lines, `dropped base lines: <n>,
// first <file>: <text>`, or `dropped base lines unchecked: <why>` when the check could not run.
func DroppedLinesWhat(what string) bool {
	return strings.HasPrefix(what, mergeRowsDroppedPrefix) || strings.HasPrefix(what, mergeRowsUncheckedPfx)
}

// MergeRows is merge_rows for an item in review: prs its prs: value, name its slug or `epic <slug>`,
// holds ProtectedHolds' text and tag its costs tag (" (costs money)" or ""). The PRs holds names go on
// rows of their own, tagged " (protected path)", or " (dropped base lines)" for an entry
// DroppedLinesWhat names, or " (review required)" for one whose what is merge.DirectReviewWhat, then
// the others on the untagged row; with no PR held, the one row lists prs
// as it is. tag goes on each. self says the swarm merges the item's PRs (a one-PR story whose review
// agent merges it under merge = agent or an agreed HLD's merge grant): then only a held row, or a row whose tag says it costs money, is the
// user's, and the untagged row is left out. merge_rows printed it, so status called a merge the
// user's that was not.
func MergeRows(prs, name, holds, tag string, self bool) []string {
	var held, dropped, review, rest string
	if holds != "" {
		h := "\n" + holds + "\n"
		for _, u := range mergeRowsWords(prs) {
			switch {
			case strings.Contains(h, "\n"+u+" "+mergeRowsDroppedPrefix), strings.Contains(h, "\n"+u+" "+mergeRowsUncheckedPfx):
				dropped += " " + u
			case strings.Contains(h, "\n"+u+" "+merge.DirectReviewWhat+"\n"):
				review += " " + u
			case strings.Contains(h, "\n"+u+" "):
				held += " " + u
			default:
				rest += " " + u
			}
		}
	}
	mine := !self || tag != ""
	if held == "" && dropped == "" && review == "" {
		if !mine {
			return nil
		}
		return []string{mergeRowsRow + tag + ": " + name + " " + prs}
	}
	var rows []string
	if held != "" {
		rows = append(rows, mergeRowsRow+tag+mergeRowsProtectedTag+": "+name+held)
	}
	if dropped != "" {
		rows = append(rows, mergeRowsRow+tag+" ("+mergeRowsDropped+"): "+name+dropped)
	}
	if review != "" {
		rows = append(rows, mergeRowsRow+tag+mergeRowsReviewTag+": "+name+review)
	}
	if rest != "" && mine {
		rows = append(rows, mergeRowsRow+tag+": "+name+rest)
	}
	return rows
}

// mergeRowsWords is s split at spaces, tabs and newlines, as awk's default split and bash's words do.
func mergeRowsWords(s string) []string {
	return strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune(mergeRowsSpaces, c) })
}

// mergeRowsField is w's i-th word, "" past its end, as awk's $n.
func mergeRowsField(w []string, i int) string {
	if i < len(w) {
		return w[i]
	}
	return ""
}

// mergeRowsAwkNum is s+0 in awk: the number s starts with, 0 for none.
func mergeRowsAwkNum(s string) float64 {
	n, _ := strconv.ParseFloat(strings.TrimLeft(mergeRowsNum.FindString(s), mergeRowsSpaces), 64)
	return n
}
