// Package reviewers holds the rules of flow's reviewers section, which counts what each reviewer
// raised and what came of it. It is a port of bin/lib/flow_reviewers.py, since deleted, and the
// line numbers below are that file's. internal/sections/flow_reviewers.go runs it.
//
// splits.go is the split block (flow_reviewers.py:38-102): per split, a large epic's board PR, the
// split critic's fixed and declined findings beside the split-gaps it missed. It reads the
// .swarm/<epic>/split-pr records through the Store, a split's branch through the CodeHost and a
// child epic's parent through the board's files and its git history through the Repo.
//
// Where the Python raises, SplitBlock returns an error the section prints. A git or gh answer that
// is not UTF-8 gives Python's UnicodeDecodeError text. A board epic file that is there and cannot be
// read gives Go's os error text, where Python prints its OSError as [Errno 13] Permission denied.
//
// Three inputs the Go reads differently, none of which swarm.sh gives: a git that runs past
// report.FetchSeconds is read as a git that failed, where Python waits for it; two split-pr records
// for one PR keep the one whose folder sorts last, where Python keeps the one its unsorted glob
// lists last; and a findings path with a leading // or a relative one is cleaned as path.Clean
// does, where Python's abspath keeps the // and joins a relative path to the working folder.
package reviewers

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

const (
	splitRecordGlob   = "*/split-pr"   // each epic's split-pr record, under findings.tsv's folder
	splitCritic       = "split-critic" // the reviewer whose findings count for a split
	splitGapKind      = "split-gap"    // the kind an escaped finding a split missed has
	splitFixed        = "fixed"        // a finding the split critic raised and the lead fixed
	splitDeclined     = "declined"     // one the lead declined
	splitEscaped      = "escaped"      // one a later plan or build found
	splitScopePrefix  = "board/scope-" // a split board PR's branch: board/scope-<epic>
	splitHeadName     = "head/"        // a PR's branch's record in the gh cache: head/<n>
	splitEpicsDir     = "epics"        // the board's folder of epics
	splitEpicSuffix   = ".md"          // an epic's file is <slug>.md
	splitFrontMark    = "---"          // front matter starts the file with it
	splitFrontEnd     = "\n---"        // and ends at the first line that starts with it
	splitParentKey    = "parent:"      // the front matter key naming a child epic's parent
	splitHeader       = "\nsplit\tcritic_fixed\tcritic_declined\tescaped_split_gaps\n"
	splitUnknownStart = "\nsplit: gh could not name the epic of "
	splitUnknownEnd   = " split board PR(s) with no .swarm/<epic>/split-pr, so --epic may leave splits out.\n"
)

// splitOutcomes are the findings rows the block reads: the critic's fixed and declined ones, and
// the escaped split-gaps.
var splitOutcomes = []string{splitFixed, splitDeclined, splitEscaped}

// splitWidth is the columns a findings row is read to: day, kind, PR, text, outcome and reviewer.
const splitWidth = 6

// splitFields is the fields a split-pr record needs: its day and its board PR's URL.
const splitFields = 2

// SplitInput is what the split block reads: the section's window and --epic, the files and the
// programs it reads them through.
type SplitInput struct {
	Store iface.Store    // findings.tsv, the split-pr records, the board's epics and the gh cache
	Repo  iface.Repo     // the board's git history
	Host  iface.CodeHost // gh, for the branch of a split's board PR
	// Findings is findings.tsv's path; its folder (<project>/.swarm) holds each <epic>/split-pr.
	Findings string
	// Board is the board's folder, as flow hands it to the section ("" when it hands none), where
	// git runs for a deleted epic's history.
	Board string
	// Epic is --epic's slug, or "" for every epic.
	Epic string
	// Since and Until are the window's first and last days, as YYYY-MM-DD.
	Since, Until string
}

// splitRow is one split, as the Python's splits dict holds it: its board PR as first written, its
// day, its epic (known is false where the Python's is None) and its counts by outcome.
type splitRow struct {
	pr, day, epic string
	known         bool
	n             map[string]int
}

// SplitBlock is the text the split block prints: the split table, one row per split in the window
// sorted by its PR, and then the gh-could-not-name line; "" when it has neither.
//
// A split is a PR with a split-pr record, which dates it and names its epic (the record's folder),
// or a PR the split critic has a fixed or declined finding on, or an escaped split-gap. One with no
// record is dated by its first row, and with --epic gh names its epic from its branch. Every escaped
// gap counts against its split whatever its own day. With --epic only that epic's splits show, and
// its parent's: the parent is read from the epic's front matter on the board, or, once the file is
// gone, from its last version in the board's git history.
func SplitBlock(in SplitInput) (string, error) {
	splits, order := map[string]*splitRow{}, []string{}
	add := func(key string, s *splitRow) {
		if _, ok := splits[key]; !ok {
			order = append(order, key)
		}
		splits[key] = s
	}
	records, err := in.Store.Glob(path.Dir(path.Clean(in.Findings)), splitRecordGlob)
	if err != nil {
		return "", err
	}
	for _, rec := range records {
		raw, err := in.Store.ReadFile(rec)
		if err != nil {
			continue // an OSError, such as a folder named split-pr: the Python skips it
		}
		f := strings.FieldsFunc(pytext.Text(raw, pytext.DecodeIgnore), splitSpace)
		if len(f) < splitFields {
			continue // the Python's ValueError: a record that is not a day and a URL
		}
		add(report.PRKey(f[1]), &splitRow{pr: f[1], day: f[0], epic: path.Base(path.Dir(rec)), known: true, n: map[string]int{}})
	}
	rows, err := report.Findings{Store: in.Store}.FindingRows(in.Findings, splitOutcomes, splitWidth)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		day, kind, pr, outcome, reviewer := r[0], r[1], r[2], r[4], r[5] // outcome-scan: ok findings.tsv's outcome, not events.tsv's
		if reviewer != splitCritic && (kind != splitGapKind || outcome != splitEscaped) {
			continue
		}
		key := report.PRKey(pr)
		s, ok := splits[key]
		if !ok {
			s = &splitRow{pr: pr, day: day, n: map[string]int{}}
			add(key, s)
		}
		if !s.known {
			s.day = min(s.day, day)
		}
		s.n[outcome]++
	}
	wanted := map[string]bool{}
	if in.Epic != "" && len(splits) > 0 {
		parent, err := splitParentOf(in, in.Epic)
		if err != nil {
			return "", err
		}
		for _, e := range []string{in.Epic, parent} {
			if e != "" {
				wanted[e] = true
			}
		}
	}
	var shown []*splitRow
	unknown := 0
	for _, key := range order {
		s := splits[key]
		inWindow := in.Since <= s.day && s.day <= in.Until
		if inWindow && in.Epic != "" && !s.known {
			epic, known, err := splitEpic(in, s.pr)
			if err != nil {
				return "", err
			}
			s.epic, s.known = epic, known
			if !known {
				unknown++
			}
		}
		if inWindow && (in.Epic == "" || wanted[s.epic]) { // an unknown epic is "", never wanted
			shown = append(shown, s)
		}
	}
	return splitText(shown, unknown), nil
}

// splitText is what the block prints for shown, sorted by PR as written (stably, as Python's
// sorted), and the count of splits gh could not name.
func splitText(shown []*splitRow, unknown int) string {
	var b strings.Builder
	if len(shown) > 0 {
		b.WriteString(splitHeader)
		slices.SortStableFunc(shown, func(a, b *splitRow) int { return strings.Compare(a.pr, b.pr) })
		for _, s := range shown {
			fmt.Fprintf(&b, "%s\t%d\t%d\t%d\n", s.pr, s.n[splitFixed], s.n[splitDeclined], s.n[splitEscaped])
		}
	}
	if unknown > 0 {
		fmt.Fprintf(&b, "%s%d%s", splitUnknownStart, unknown, splitUnknownEnd)
	}
	return b.String()
}

// splitEpic is the epic a split's board PR split, as the Python's split_epic: board-pr names its
// branch board/scope-<epic>, so the epic is the branch past that, and "" for any other branch. known
// is false when gh fails. A PR's branch never changes, so gh's answer is cached as head/<n>.
func splitEpic(in SplitInput, pr string) (epic string, known bool, err error) {
	repo, n, _ := strings.Cut(report.PRKey(pr), "#")
	var readErr error
	read := func() any {
		head, ok, err := splitHead(in.Host, repo, n)
		if err != nil {
			readErr = err
		}
		if !ok {
			return nil
		}
		return head
	}
	var got any
	if n != "" {
		got, err = ghcache.Cache{Store: in.Store}.Cached(ghcache.Key{Repo: repo, Name: splitHeadName + n}, read,
			func(h any) bool { _, ok := h.(string); return ok }, nil)
		if err != nil {
			return "", false, err
		}
	} else {
		got = read()
	}
	if readErr != nil {
		return "", false, readErr
	}
	head, ok := got.(string)
	if !ok {
		return "", false, nil
	}
	epic, _ = strings.CutPrefix(head, splitScopePrefix)
	if epic == head {
		epic = "" // a branch that is not board/scope-<epic>
	}
	return epic, true, nil
}

// splitHead runs gh pr view <n> -R <repo> --json headRefName --jq .headRefName, bounded by
// report.GHSeconds, and gives its output stripped; ok is false when gh does not start, runs past
// the bound or exits non-zero. Its output and its stderr are read as strict UTF-8 first, as the
// Python's text=True does, so either one that is not UTF-8 is an error even when gh failed.
func splitHead(host iface.CodeHost, repo, n string) (head string, ok bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), report.GHSeconds*time.Second)
	defer cancel()
	run := host.Run(ctx, "pr", "view", n, "-R", repo, "--json", "headRefName", "--jq", ".headRefName")
	if run.NoStart != nil || run.CutShort {
		return "", false, nil
	}
	out, err := pytext.Strict(run.Stdout)
	if err != nil {
		return "", false, err
	}
	if _, err := pytext.Strict(run.Stderr); err != nil {
		return "", false, err
	}
	if run.Exit != 0 { // -1 for a gh a signal killed
		return "", false, nil
	}
	return strings.TrimFunc(out, splitSpace), true, nil
}

// splitParentOf is a child epic's parent, as the Python's parent_of: from its front matter on the
// board, or, once its file is gone (a child that finished), from its last version in the board's
// git history; "" when neither has one.
func splitParentOf(in SplitInput, slug string) (string, error) {
	file := splitJoin(in.Board, splitEpicsDir, slug+splitEpicSuffix)
	if in.Store.IsFile(file) {
		raw, err := in.Store.ReadFile(file)
		if err != nil {
			return "", err
		}
		return splitParent(pytext.Text(raw, pytext.DecodeIgnore)), nil
	}
	rel := "./" + splitEpicsDir + "/" + slug + splitEpicSuffix
	out, _, err := splitGit(in, "log", "--diff-filter=D", "-1", "--format=%H", "--", rel)
	if err != nil {
		return "", err
	}
	commit := strings.TrimFunc(out, splitSpace)
	if commit == "" {
		return "", nil
	}
	text, _, err := splitGit(in, "show", commit+"^:"+rel)
	if err != nil {
		return "", err
	}
	return splitParent(text), nil
}

// splitGit runs git -C <board> args through the Repo, bounded by report.FetchSeconds, and gives its
// output; ok is false when git does not start, runs past the bound or exits non-zero, and the
// output is then "". Its output and its stderr are read as strict UTF-8 first, as the Python's
// text=True does.
func splitGit(in SplitInput, args ...string) (out string, ok bool, err error) {
	got, err := in.Repo.Run(iface.GitCall{Dir: in.Board, Bound: report.FetchSeconds * time.Second, Args: args})
	if err != nil || got.TimedOut {
		return "", false, nil
	}
	out, err = pytext.Strict([]byte(got.Stdout))
	if err != nil {
		return "", false, err
	}
	if _, err := pytext.Strict([]byte(got.Stderr)); err != nil {
		return "", false, err
	}
	if got.Code != 0 {
		return "", false, nil
	}
	return out, true, nil
}

// splitParent is the parent text's front matter names, as the Python's
// re.search(r"(?m)^parent:\s*[\"']?([a-z0-9-]+)", <front matter>): the front matter is the text up
// to its first \n--- when it starts with ---, and none otherwise. The space after parent: is
// Python's \s, which can run past the end of the line.
func splitParent(text string) string {
	if !strings.HasPrefix(text, splitFrontMark) {
		return ""
	}
	front, _, _ := strings.Cut(text, splitFrontEnd)
	for at := 0; at <= len(front); {
		if rest, ok := strings.CutPrefix(front[at:], splitParentKey); ok {
			rest = strings.TrimLeftFunc(rest, splitSpace)
			if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
				rest = rest[1:]
			}
			n := strings.IndexFunc(rest, splitNotSlugRune)
			if n < 0 {
				n = len(rest)
			}
			if n > 0 { // ([a-z0-9-]+) takes one rune or more
				return rest[:n]
			}
		}
		next := strings.IndexByte(front[at:], '\n')
		if next < 0 {
			break
		}
		at += next + 1
	}
	return ""
}

// splitNotSlugRune reports whether r is outside [a-z0-9-], the runes of an epic's slug.
func splitNotSlugRune(r rune) bool {
	return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
}

// splitSpace reports whether Python's str.isspace, and so its \s, split() and strip(), takes r:
// Unicode's White_Space, as unicode.IsSpace has it, and the four separators U+001C to U+001F.
func splitSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// splitJoin joins parts as Python's os.path.join does: a part starting with / starts the path
// again, and a / goes between two parts unless the path so far is empty or ends with one.
func splitJoin(first string, rest ...string) string {
	p := first
	for _, part := range rest {
		switch {
		case strings.HasPrefix(part, "/"):
			p = part
		case p == "" || strings.HasSuffix(p, "/"):
			p += part
		default:
			p += "/" + part
		}
	}
	return p
}
