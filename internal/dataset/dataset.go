// Package dataset writes .swarm/dataset.jsonl for `swarm.sh dataset`, through the binary's _dataset
// entry: one JSON line per finished story, its plan beside what its build took. It is
// bin/lib/dataset.py's rules in Go, and each name it gives a Python one (planned, diff_of, was_easy)
// is that function of the Python it replaced.
package dataset

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The fields of a SWARM_PRS line: the slug, its repo, then one merged PR of story/<slug> as gh lists
// it (its URL, mergedAt, merge commit and commit headlines).
const (
	prFields   = 6
	prSlugCol  = 0
	prRepoCol  = 1
	prURLCol   = 2
	prAtCol    = 3
	prMergeCol = 4
	prHeadsCol = 5
)

// headSep joins a PR's commit headlines in SWARM_PRS.
const headSep = "\x01"

// ghBackslash is a backslash as gh's @tsv writes it, doubled; ghBackslashRead is what it stands for.
const (
	ghBackslash     = `\\`
	ghBackslashRead = `\`
)

// slugCol is the SWARM_ROWS column a build's slug is in.
const slugCol = "slug"

// dsLineBreaks are the characters Python's str.splitlines ends a line at, besides \r\n.
const dsLineBreaks = "\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// dsCRLF is the one two-character line break str.splitlines takes.
const dsCRLF = "\r\n"

// MergedPR is one merged PR of a story, as SWARM_PRS lists it: its URL, when it merged, gh's merge
// commit ("" where gh gave none) and its commit headlines, each backslash read back as one.
type MergedPR struct {
	URL, MergedAt, Merge string
	Heads                []string
}

// StoryPRs is one story of SWARM_PRS: its slug, the repo its first line names, and its merged PRs in
// the order SWARM_PRS lists them.
type StoryPRs struct {
	Slug, Repo string
	PRs        []MergedPR
}

// Newest is the PR that merged last, by mergedAt as a string; of two that tie, the first, as Python's
// max keeps it. It is MergedPR{} for a story with no PR, which ReadPRs never gives.
func (s StoryPRs) Newest() MergedPR {
	var newest MergedPR
	for i, p := range s.PRs {
		if i == 0 || p.MergedAt > newest.MergedAt {
			newest = p
		}
	}
	return newest
}

// ReadRows is SWARM_ROWS as dataset.py reads it: its first line the header, then one build a line,
// each value by its header's column name. A line with fewer values than the header has no value for
// the columns past them, and one with more drops the rest, as Python's zip does; of two columns with
// one name, the later wins, as dict does.
func ReadRows(text string) []map[string]string {
	lines := dsSplitLines(text)
	if len(lines) == 0 {
		return nil
	}
	head := strings.Split(lines[0], "\t")
	rows := []map[string]string{}
	for _, l := range lines[1:] {
		row := map[string]string{}
		for i, v := range strings.Split(l, "\t") {
			if i >= len(head) {
				break
			}
			row[head[i]] = v
		}
		rows = append(rows, row)
	}
	return rows
}

// ReadPRs is SWARM_PRS as dataset.py reads it: each line of six tab-separated fields with a mergedAt
// is one merged PR, and the others are skipped. The stories come in the order their slugs first
// appear, each with the repo of its first line. The headlines are split at headSep, none for an empty
// field, and in each a doubled backslash, as gh's @tsv writes one, is read as one.
func ReadPRs(text string) []StoryPRs {
	var stories []StoryPRs
	at := map[string]int{}
	for _, l := range dsSplitLines(text) {
		f := strings.Split(l, "\t")
		if len(f) != prFields || f[prAtCol] == "" {
			continue
		}
		var heads []string
		if f[prHeadsCol] != "" {
			for _, h := range strings.Split(f[prHeadsCol], headSep) {
				heads = append(heads, strings.ReplaceAll(h, ghBackslash, ghBackslashRead))
			}
		}
		i, ok := at[f[prSlugCol]]
		if !ok {
			i, at[f[prSlugCol]] = len(stories), len(stories)
			stories = append(stories, StoryPRs{Slug: f[prSlugCol], Repo: f[prRepoCol]})
		}
		stories[i].PRs = append(stories[i].PRs, MergedPR{URL: f[prURLCol], MergedAt: f[prAtCol], Merge: f[prMergeCol], Heads: heads}) // outcome-scan: ok a SWARM_PRS line, not a row of events.tsv
	}
	return stories
}

// BuildsOf is the rows of slug's builds, in their order. A row with no slug column fails, as
// dataset.py's r["slug"] raises KeyError at it.
func BuildsOf(rows []map[string]string, slug string) ([]map[string]string, error) {
	var builds []map[string]string
	for _, r := range rows {
		s, ok := r[slugCol]
		if !ok {
			return nil, fmt.Errorf("a row of SWARM_ROWS has no %s column", slugCol)
		}
		if s == slug {
			builds = append(builds, r)
		}
	}
	return builds, nil
}

// ProjectOf is the project's root as dataset.py has it: the folder two above findings.tsv, by
// Python's os.path.dirname twice.
func ProjectOf(findings string) string { return dsDirname(dsDirname(findings)) }

// Dataset is dataset.py's run: one record per story of SWARM_PRS, written with the last run's lines
// it has no record of kept.
type Dataset struct {
	Records Records
	Git     *Git
	Board   string // the board's folder, which holds stories/
	Stdout  io.Writer
}

// Run makes a record for each story of prs, the SWARM_PRS text, from its builds in rows, the
// SWARM_ROWS text, then writes the file and prints dataset.py's `wrote` line on Stdout. Each story's
// text is the story as the board PR merged it (Git.Planned), and its diff is its newest PR's
// (Git.DiffOf), unknown for a story with no repo. It fails where dataset.py raises, before it writes,
// so the file stays as it was.
func (d Dataset) Run(rows, prs string) error {
	builds := ReadRows(rows)
	var records []*merge.Object
	for _, s := range ReadPRs(prs) {
		rec, err := d.dsRecord(s, builds)
		if err != nil {
			return err
		}
		records = append(records, rec)
	}
	line, err := d.Records.Write(records)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(d.Stdout, line)
	return err
}

// dsRecord is the record of one story of SWARM_PRS, in dataset.py's order: its builds, its newest
// PR, its planned text, then its diff.
func (d Dataset) dsRecord(s StoryPRs, rows []map[string]string) (*merge.Object, error) {
	builds, err := BuildsOf(rows, s.Slug)
	if err != nil {
		return nil, err
	}
	newest := s.Newest()
	text, err := d.Git.Planned(d.Board, s.Slug)
	if err != nil {
		return nil, err
	}
	epic := strings.TrimFunc(touchesrows.FrontText(text)["epic"], recSpace)
	var size DiffSize
	if s.Repo != "" {
		diff, err := d.Git.DiffOf(s.Repo, d.Board, s.Slug, epic, newest.URL, newest.Merge, newest.Heads)
		if err != nil {
			return nil, err
		}
		size = DiffSize{Lines: diff.Lines, Files: diff.Files, Known: diff.Known}
	}
	urls := make([]string, len(s.PRs))
	for i, p := range s.PRs {
		urls[i] = p.URL
	}
	return d.Records.Record(Story{Slug: s.Slug, Text: text, PR: newest.URL, MergedAt: newest.MergedAt, PRs: urls,
		Diff: size, Builds: builds})
}

// dsSplitLines is Python's str.splitlines: \r\n or any of dsLineBreaks ends a line, and a last line
// that ends in one adds no empty line.
func dsSplitLines(s string) []string {
	var lines []string
	for s != "" {
		i := strings.IndexAny(s, dsLineBreaks)
		if i < 0 {
			return append(lines, s)
		}
		lines = append(lines, s[:i])
		if strings.HasPrefix(s[i:], dsCRLF) {
			s = s[i+len(dsCRLF):]
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		s = s[i+size:]
	}
	return lines
}

// dsDirname is Python's posixpath.dirname: everything before the last /, its trailing slashes
// dropped unless it is all slashes.
func dsDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}
