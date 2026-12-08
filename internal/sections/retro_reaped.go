package sections

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// reapedName is the retro section's name, and its marker bin/sections/retro/reaped.
const reapedName = "reaped"

func init() {
	Register(RetroRunner, reapedName, Section{Run: reaped})
}

// The parts of a reap line the section reads.
const (
	reapedMinColumns = 5 // a shorter row is no reap line
	reapedKind       = "reap"
	reapedSep        = "  " // between a row's parts
)

// reapedFields are the outcome's tail fields a row shows, in this order, when it has them.
var reapedFields = []string{"slug", "role"}

// reapedFallback is the section's last line, always printed.
const reapedFallback = "a fallback reviewer killed on its timeout writes no reap line, so this list is not every kill"

// reapedRow is one reap line on or after the window's day: its local day, its target and its row.
type reapedRow struct {
	day, target string
	row         []string
}

// reaped is retro's reaped section, which retro_reaped.py was: what swarm-dev killed for running too
// long since the window's day, from events.tsv's reap lines.
//   - It reads events.tsv as csv.reader reads it with a tab and QUOTE_NONE over
//     open(path, encoding="utf-8", errors="replace", newline=""): bad UTF-8 as U+FFFD, then \r\n, \r
//     and \n each end a row, and a row is its line split at each tab.
//   - A row of 5 fields or more whose kind is reap counts, when its time reads through
//     report.MergeTime (so a naive time does not) and its local day is the window's day or later.
//   - Each such row prints, in log order, as `<local day>  <target>  <outcome>`, then its slug= and
//     role= fields, in that order, when it has them. Then a blank line and `<n>  <target>` per target,
//     most first, then by target.
//   - A path that is no regular file prints `no reap lines: <path> does not exist`, and a file with no
//     such row `no reap lines since <day> in <path>`. Either way, and after the counts, the last line
//     is reapedFallback. A file it cannot read prints the path and the error on stderr and exits 1.
func reaped(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, reapedName+": "+err.Error())
		return 2
	}
	path := r.Value("events")
	since, err := time.Parse(time.DateOnly, r.Value("day"))
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, reapedName+": the window's day: "+err.Error())
		return 1
	}
	if !in.Store.IsFile(path) {
		return reapedWrite(in.Stdout, "no reap lines: "+path+" does not exist\n")
	}
	data, err := in.Store.ReadFile(path)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, incidentsReadError(reapedName, path, err))
		return 1
	}
	rows := reapedRows(reapedSplit(pytext.DecodeReplace(data)), since)
	var b strings.Builder
	if len(rows) == 0 {
		b.WriteString("no reap lines since " + since.Format(time.DateOnly) + " in " + path + "\n")
	}
	counts := map[string]int{}
	for _, row := range rows {
		parts := []string{row.day, row.target, eventsoutcome.Outcome(row.row)}
		tail := eventsoutcome.Fields(row.row)
		var extra []string
		for _, k := range reapedFields {
			if v, ok := tail[k]; ok {
				extra = append(extra, k+"="+v)
			}
		}
		if len(extra) > 0 {
			parts = append(parts, strings.Join(extra, " "))
		}
		b.WriteString(strings.Join(parts, reapedSep) + "\n")
		counts[row.target]++
	}
	if len(rows) > 0 {
		b.WriteString("\n")
		targets := slices.SortedFunc(maps.Keys(counts), func(a, c string) int {
			return cmp.Or(cmp.Compare(counts[c], counts[a]), cmp.Compare(a, c))
		})
		for _, t := range targets {
			b.WriteString(strconv.Itoa(counts[t]) + reapedSep + t + "\n")
		}
	}
	return reapedWrite(in.Stdout, b.String())
}

// reapedWrite writes text, then reapedFallback's line, to w: 0, or 1 when the write fails.
func reapedWrite(w io.Writer, text string) int {
	if _, err := io.WriteString(w, text+reapedFallback+"\n"); err != nil {
		return 1
	}
	return 0
}

// reapedRows are the reap lines among rows whose local day is since or later, in log order.
func reapedRows(rows [][]string, since time.Time) []reapedRow {
	var out []reapedRow
	for _, row := range rows {
		if len(row) < reapedMinColumns || row[1] != reapedKind {
			continue
		}
		t, ok := report.MergeTime(row[0])
		if !ok {
			continue
		}
		if day := report.LocalDay(t); !day.Before(since) {
			out = append(out, reapedRow{day: day.Format(time.DateOnly), target: row[2], row: row})
		}
	}
	return out
}

// reapedSplit is text as csv.reader reads it with a tab delimiter and QUOTE_NONE over a file opened
// with newline="": a line ends at \r\n, \r or \n, and each line is its fields split at every tab. An
// empty line is a row of no fields, as csv gives one.
func reapedSplit(text string) [][]string {
	var rows [][]string
	for text != "" {
		i := strings.IndexAny(text, "\r\n")
		line, rest := text, ""
		if i >= 0 {
			line, rest = text[:i], text[i+1:]
			if text[i] == '\r' && strings.HasPrefix(rest, "\n") {
				rest = rest[1:]
			}
		}
		text = rest
		if line == "" {
			rows = append(rows, nil)
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}
