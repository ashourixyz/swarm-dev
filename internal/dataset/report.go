package dataset

// report.go is swarm.sh dataset: it reads outcomes' rows, picks each finished story whose text and repo
// it can read, takes that story's merged PRs from outcomes' own PR read (or asks gh for them where
// outcomes gave none), and hands the rows and PR lines to the writer (Dataset.Run). It is bash's dataset_report, which it replaced. A story whose text, repo or PRs it
// cannot read is skipped and counted on stderr, and keeps its line from the last run. When outcomes
// fails, or gh itself is down, it stops before the writer runs, so the file stays as it was.

import (
	"context"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

// ReportUsage is dataset's usage line.
const ReportUsage = "usage: swarm.sh dataset"

// ReportOut is the file the writer writes, under the project.
const ReportOut = "/.swarm/dataset.jsonl"

// ReportGHSeconds bounds each gh run Report makes: a story's merged PR list, for a story outcomes gave
// no merged lines for, and gh auth status.
// Bash's dataset_report ran both with no bound.
const ReportGHSeconds = 60

// reportGHBound is ReportGHSeconds as a duration.
const reportGHBound = ReportGHSeconds * time.Second

// reportFilter is the --jq of a story's merged PR list: per PR, its URL, mergedAt, merge commit ("" for
// none) and commit headlines, each tab, newline and return made a space, joined by \001 (headSep).
const reportFilter = `.[] | [.url, .mergedAt, .mergeCommit.oid // "", ([.commits[].messageHeadline | gsub("[\t\n\r]"; " ")] | join("\u0001"))] | @tsv`

// reportMergedCol is the outcomes column that says whether a story merged: true, false, or empty when
// gh did not answer or the story's repo could not be found.
const reportMergedCol = "story_merged"

// reportSlugField is the outcomes column, from 0, that holds the slug (awk's $2).
const reportSlugField = 1

// reportMerged is story_merged's value for a story that merged.
const reportMerged = "true"

// reportRepoKey starts the story line that names its repo.
const reportRepoKey = "repo:"

// The lines Report says, as bash's dataset_report said them.
const (
	reportNoAgents     = "no agents recorded yet in "
	reportOutcomesFail = "dataset: outcomes failed; "
	reportDown         = "dataset: gh is not answering (see gh auth status); "
	reportLeft         = " is left as it was"
	reportSkippedHead  = "dataset: skipped "
	reportSkippedTail  = " stories whose story, repo or PRs could not be read; their lines from the last run stay"
	reportStopPrefix   = "swarm: " // the start of the line an entry that stops writes, as outcomes' did
	reportMkdirFail    = "dataset: cannot make "
)

// ReportIn is what Report reads. The paths are bash's, as binary_run's frame hands them.
type ReportIn struct {
	Args  []string // the command's arguments
	Store iface.Store
	Repo  iface.Repo // git, which reads a story's text from the board's history
	// Host gives the gh that runs in a folder, as `(cd <dir> && gh ...)` does; "" is the cwd.
	Host func(dir string) iface.CodeHost
	// Outcomes runs swarm.sh outcomes in-process: what it prints on stdout (the rows, then the
	// recurring block after a blank line) and its stop, or nil.
	Outcomes func() (string, error)
	// Merged is each story's merged PRs as outcomes read them, by slug, filled while Outcomes runs:
	// `url<TAB>mergedAt<TAB>oid<TAB>headlines` lines, as reportFilter writes them, joined by newlines,
	// or "" for none. A merged story in it makes no gh call; one missing from it, or a nil map, is read
	// from gh.
	Merged map[string]string
	// Write is the writer: Dataset.Run over the rows and the PR lines.
	Write func(rows, prs string) error
	// Board, ProjectDir and ReposDir are bash's BOARD, PROJECT_DIR and REPOS_DIR; AgentsLog is agents.tsv.
	Board, ProjectDir, ReposDir, AgentsLog string
	Stderr                                 io.Writer
}

// reportGH runs Report's gh calls, and keeps whether gh auth status passed once it has asked.
type reportGH struct {
	in    ReportIn
	asked bool // gh auth status has run
	up    bool // and passed
}

// Report is swarm.sh dataset. Its error is the run's stop, to print after "swarm: " with exit 1: the
// usage line for any argument, no agents.tsv, outcomes failing (after outcomes' own line on Stderr),
// gh down, .swarm that cannot be made, or the writer failing. Each stop but the writer's comes before
// the writer runs.
//
// Per slug of outcomes' rows, in byte order (sort's in the C locale), it reads story_merged from the
// slug's last row. It skips, and counts, a slug whose text is empty once its trailing newlines are cut
// (no story, a failed read, or a file of only newlines), and a slug whose repo: line names no repo
// RepoDir finds. A slug with an empty story_merged is skipped too, unless gh auth status fails: then
// gh is down. A slug that did not merge is passed over, uncounted. A merged one takes its lines from
// in.Merged, with no gh call. Where in.Merged has no entry for it, it runs
//
//	gh pr list --head story/<slug> --state merged --json url,mergedAt,mergeCommit,commits --jq <reportFilter>
//
// in the story's repo, bounded at ReportGHSeconds, and a failure there is a skip or gh down in the same
// way. Each non-empty line becomes `<slug>\t<repo>\t<line>` in the PR lines.
func Report(in ReportIn) error {
	if len(in.Args) != 0 {
		return errors.New(ReportUsage)
	}
	if !in.Store.IsFile(in.AgentsLog) {
		return errors.New(reportNoAgents + in.AgentsLog)
	}
	out := in.ProjectDir + ReportOut
	printed, err := in.Outcomes()
	if err != nil {
		if _, werr := io.WriteString(in.Stderr, reportStopPrefix+err.Error()+"\n"); werr != nil {
			return werr
		}
		return errors.New(reportOutcomesFail + out + reportLeft)
	}
	rows := ReportRows(printed)
	gh := &reportGH{in: in}
	var prs strings.Builder
	skipped := 0
	for _, s := range ReportMerged(rows) {
		lines, skip, down := gh.story(s[0], s[1])
		if down {
			return errors.New(reportDown + out + reportLeft)
		}
		if skip {
			skipped++
		}
		prs.WriteString(lines)
	}
	if skipped != 0 {
		if _, err := io.WriteString(in.Stderr, reportSkippedHead+strconv.Itoa(skipped)+reportSkippedTail+"\n"); err != nil {
			return err
		}
	}
	if err := in.Store.MkdirAll(in.ProjectDir + "/.swarm"); err != nil {
		return errors.New(reportMkdirFail + in.ProjectDir + "/.swarm: " + err.Error())
	}
	return in.Write(rows, prs.String())
}

// story is one slug's PR lines, whether it was skipped, and whether gh is down.
func (g *reportGH) story(slug, merged string) (lines string, skip, down bool) {
	text := reportSub(g.textOf(slug))
	if text == "" {
		return "", true, false
	}
	src, err := base.RepoDir(g.in.Store, g.in.ProjectDir, g.in.ReposDir, reportRepoName(text))
	if err != nil {
		return "", true, false
	}
	if merged == "" {
		return "", true, g.down()
	}
	if merged != reportMerged {
		return "", false, false
	}
	got, ok := g.mergedLines(src, slug)
	if !ok {
		return "", true, g.down()
	}
	var b strings.Builder
	for _, line := range strings.Split(reportSub(got), "\n") {
		if line != "" {
			b.WriteString(slug + "\t" + src + "\t" + line + "\n")
		}
	}
	return b.String(), false, false
}

// mergedLines is the slug's merged PR lines and whether they were read: outcomes' lines from
// in.Merged where it has the slug, else gh's merged PR list run in src.
func (g *reportGH) mergedLines(src, slug string) ([]byte, bool) {
	if lines, told := g.in.Merged[slug]; told {
		return []byte(lines), true
	}
	return g.run(src, "pr", "list", "--head", "story/"+slug, "--state", "merged",
		"--json", "url,mergedAt,mergeCommit,commits", "--jq", reportFilter)
}

// textOf is the slug's story text, nil where there is none or the read failed.
func (g *reportGH) textOf(slug string) []byte {
	text, _ := storytext.Text(g.in.Store, g.in.Repo, g.in.Board, slug)
	return text
}

// down reports whether gh auth status fails, run on the first call only, in the cwd.
func (g *reportGH) down() bool {
	if !g.asked {
		_, g.up = g.run("", "auth", "status")
		g.asked = true
	}
	return !g.up
}

// run runs gh in dir under reportGHBound, and gives its stdout and whether it exited 0 in time.
func (g *reportGH) run(dir string, args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), reportGHBound)
	defer cancel()
	got := g.in.Host(dir).Run(ctx, args...)
	if got.NoStart != nil || got.CutShort || got.Signal != 0 || got.Exit != 0 {
		return nil, false
	}
	return got.Stdout, true
}

// ReportRows is the rows of what outcomes printed, as bash's `rows="$(...)"` and `sed '/^$/,$d'` left
// them: every line before the first empty one, with no newline at the end.
func ReportRows(printed string) string {
	text := reportSub([]byte(printed))
	if i := strings.Index(text, "\n\n"); i >= 0 {
		text = text[:i]
	}
	if strings.HasPrefix(text, "\n") {
		return ""
	}
	return text
}

// ReportMerged is each slug of rows and the story_merged of its last row, in byte order, as bash's awk
// and sort gave them. A slug that is not a letter or digit then letters, digits, _ or - is dropped. A
// header with no story_merged column makes each row's whole line its value, as awk's $0 is.
func ReportMerged(rows string) [][2]string {
	lines := strings.Split(rows, "\n")
	col := -1
	for i, h := range strings.Split(lines[0], "\t") {
		if h == reportMergedCol {
			col = i
		}
	}
	merged := map[string]string{}
	for _, l := range lines[1:] {
		f := strings.Split(l, "\t")
		slug, value := "", l
		if len(f) > reportSlugField {
			slug = f[reportSlugField]
		}
		if col >= 0 {
			value = ""
			if col < len(f) {
				value = f[col]
			}
		}
		merged[slug] = value
	}
	var out [][2]string
	for slug, value := range merged {
		if reportSlug(slug) {
			out = append(out, [2]string{slug, value})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// reportSlug reports whether s matches ^[a-z0-9][a-z0-9_-]*$.
func reportSlug(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || i > 0 && (c == '_' || c == '-')
		if !ok {
			return false
		}
	}
	return true
}

// reportRepoName is the story's repo, as `sed -n 's/^repo: *//p' | head -1` gave it: the rest of the
// first line that starts with repo:, its leading spaces cut, or "" when no line does.
func reportRepoName(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(l, reportRepoKey); ok {
			return strings.TrimLeft(rest, " ")
		}
	}
	return ""
}

// reportSub is b as $( ) leaves it: its NUL bytes dropped and its trailing newlines cut.
func reportSub(b []byte) string {
	return strings.TrimRight(strings.ReplaceAll(string(b), "\x00", ""), "\n")
}
