package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/costsdiff"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// mergeReadsDiffBound bounds merge's gh pr diff read of a --board or --lead PR, which bash's merge_pr
// ran with no bound, and of an --asked-file run's. A read cut there is a read that failed, so merge
// refuses the PR as it does when gh cannot read the diff, never reading it as a diff with no costs: line.
const mergeReadsDiffBound = 60 * time.Second

// mergeReadsExclude starts each of board_excludes' pathspecs.
const mergeReadsExclude = ":(exclude)"

// mergeReadsExited is the line release_reader --failed-line adds after a form that exited non-zero with
// no failed: line of its own, before the exit code.
const mergeReadsExited = "failed: the swarm binary exited "

// mergeReads is the reads swarm.sh merge's pane check (merge_caller) and holds (merge_hold, the
// --board, --lead and --asked-file costs check, minor_note and port_unlisted) take from other packages,
// each built over that package's Go, one copy each. Each method's signature holds only strings, []string, []byte,
// ints, bools and error, so the binary's merge (cmd/swarm/merge.go) assigns it to its internal/merge field.
// diffBound bounds the diff read (prDiff).
type mergeReads struct {
	c         *call
	runner    iface.AgentRunner
	host      iface.CodeHost
	repo      iface.Repo
	diffBound time.Duration
}

// mergeReadsFor is the reads over c's frame, with the real herdr, gh and git and mergeReadsDiffBound.
func mergeReadsFor(c *call) mergeReads {
	return mergeReads{c: c, runner: herdr.Runner{}, host: gh.Host{}, repo: git.Repo{}, diffBound: mergeReadsDiffBound}
}

// agents is merge_caller's `herdr agent list 2>/dev/null` in $( ): herdr's stdout, its trailing newlines
// off, under redScanBound, the bound review_pane's own read of that list has. The error is for a herdr
// that could not start, failed or was cut at the bound: bash's failed list.
func (r mergeReads) agents() ([]byte, error) {
	list, err := r.runner.Agents(redScanBound)
	if err != nil {
		return nil, err
	}
	return bytes.TrimRight(list, "\n"), nil
}

// ownPanes is own_panes: the panes the project's tab records name (agentnames.OwnPanes), from the
// state folder redScanPane reads, so the two never read different records.
func (r mergeReads) ownPanes() []string {
	return agentnames.OwnPanes(r.c.store, r.c.frame.project+redScanState)
}

// reviewPane is review_pane <list>: <slug> when the pane running this (HERDR_PANE_ID) is
// review-<slug>'s by exact record and list, the agent list merge_caller already read, holds that agent
// in it; else "". It is red_scan.go's read, handed that list, as tell's reviewPane is.
func (r mergeReads) reviewPane(list []byte) string {
	return redScanReviewPane(r.c, tellListRunner{list: list}, report.AgentName)
}

// prStories is pr_stories <url>: the slugs of the stories whose prs: lists the PR (storyprs.Stories).
// A story it cannot read is an error, said on stderr in one line as _reader pr-stories says it, so its
// callers fail closed.
func (r mergeReads) prStories(url string) ([]string, error) {
	fm := frontmatter.Reader{Store: r.c.store, Board: r.c.frame.board, ProjectDir: r.c.frame.project}
	slugs, err := storyprs.Stories(fm, url, storyprsRepo(r.c, r.host, r.repo))
	if err != nil {
		readerStoryPRsSay(r.c, err)
		return nil, err
	}
	return slugs, nil
}

// heldRaw is `pr_held <url> raw`, merge_hold's read: money_why's walk (readerGraphWhyAnswer, which
// costs_lifted does not empty, never money_walk's) over the PR's stories, so merge_hold can say what it
// lifts. It is "" when nothing holds the PR, the walk's line when a story's costs: does, and the URL
// with prs_held's words when a story cannot be read. Each read the walk took as no value goes on
// stderr, as _reader money-why prints it, and the walk's answer stands, as money_why's did.
func (r mergeReads) heldRaw(url string) string {
	slugs, err := r.prStories(url)
	if err != nil {
		return url + grantsMoneyUnknown
	}
	g, m := readerGraphBoards(r.c, r.repo)
	why, err := readerGraphWhyAnswer(g, m, strings.Join(slugs, "\n"))
	if err != nil {
		for _, l := range strings.Split(err.Error(), "\n") {
			_, _ = io.WriteString(r.c.stderr, "swarm: _reader "+readerGraphMoneyWhy+": "+l+"\n")
		}
	}
	return why
}

// costsLifted is costs_lifted: merge = agent with merge_costs = on (graph.CostsLifted).
func (r mergeReads) costsLifted() bool {
	return graph.CostsLifted(r.c.frame.setting(mergeKey), r.c.frame.setting(mergeCostsKey))
}

// costsValue is costs_value <story-file>: the story's costs: value (graph.CostsValue), unreadable for a
// file it cannot read.
func (r mergeReads) costsValue(file string) string {
	g, _ := readerGraphBoards(r.c, r.repo)
	return graph.CostsValue(g.Reader, file)
}

// prDiff is merge_pr's `gh pr diff <n> --repo <repo> --color never` for its --board, --lead and
// --asked-file costs check: gh's stdout, with gh's stderr passed on. A gh that could not start, failed,
// was killed or was cut at diffBound is an error.
func (r mergeReads) prDiff(repo, n string) (string, error) {
	ctx, cancel := context.WithTimeout(r.c.readCtx(), r.diffBound)
	defer cancel()
	run := r.host.Run(ctx, "pr", "diff", n, "--repo", repo, "--color", "never")
	_, _ = r.c.stderr.Write(run.Stderr)
	what := "gh pr diff " + n + " --repo " + repo
	switch {
	case run.NoStart != nil:
		return "", errors.New(what + " did not start: " + run.NoStart.Error())
	case run.CutShort:
		return "", errors.New(what + " was cut at " + r.diffBound.String())
	case run.Signal != 0 || run.Exit != 0:
		return "", errors.New(what + " exited " + strconv.Itoa(run.Exit) + ", signal " + strconv.Itoa(run.Signal))
	}
	return string(run.Stdout), nil
}

// costsPath is _costs-diff's answer for diff: the first file whose added or removed lines change a
// costs: line, or "" (costsdiff.Path).
func (r mergeReads) costsPath(diff string) string { return costsdiff.Path(diff) }

// pluginOwn is plugin_own <repo>: repo is this plugin's own (release.Deps.Own over plugin.json under
// the frame's home), false when plugin.json cannot say.
func (r mergeReads) pluginOwn(repo string) bool { return r.release().Own(repo) }

// storyText is minor_note's `cat <file> 2>/dev/null` in $( ): the file's text, its NUL bytes and
// trailing newlines off. The error is a file it cannot read, where minor_note prints no note.
func (r mergeReads) storyText(file string) (string, error) {
	b, err := r.c.store.ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.ReplaceAll(string(b), "\x00", ""), "\n"), nil
}

// fixOrPort is minor_note's question of a story's text: whether its fix: or port: is true by the patch
// gate's judge rule (release.Deps.FixOrPort over release.Reads.FMText), so the note and the gate read
// the two keys alike.
func (r mergeReads) fixOrPort(text string) bool { return r.release().FixOrPort(text) }

// release is release.Deps with only the reads pluginOwn and fixOrPort take: the frame's store, board,
// project and home.
func (r mergeReads) release() release.Deps {
	c := r.c
	return release.Deps{Reads: releaseReads{store: c.store, home: c.frame.home, project: c.frame.project,
		fm:       frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		reposDir: c.frame.setting(reposDirKey)}}
}

// portUnlisted is port_unlisted's `release_reader --failed-line port-unlisted <repo> <n> <head> <base>
// <branch>` in $( ): _reader port-unlisted run in process (readerNonfixPortForm) on release_reader's
// three words (the non-fix wait nextNonFixWait names, no report deadline, and REPORT_SECONDS from
// nextEnvSeconds), its own five, then -- and board_excludes' lines, with no stdin and its stderr dropped.
// It gives what the form printed, trailing newlines off, with release_reader's failed: line after it
// when the form exited non-zero with none of its own, and the form's exit: 0 with nothing or with
// merge's refusal, 1 with a failed: line, or 128 plus a TERM, HUP or INT's number. Excludes the frame
// cannot give are a failed: line and exit 1.
func (r mergeReads) portUnlisted(repo, n, head, base, branch string) (string, int) {
	ex, err := mergeReadsExcludes(r.c.frame)
	if err != nil {
		return readerStageFailed + err.Error(), readerNonfixExitFailed
	}
	var out bytes.Buffer
	sub := *r.c
	sub.args = append([]string{os.Getenv(nextNonFixWait), releaseReadsNoDeadline,
		strconv.Itoa(reportwindow.Seconds(os.Getenv(nextEnvSeconds))),
		repo, n, head, base, branch, releaseReadsSeparator}, ex...)
	sub.stdin, sub.stdout, sub.stderr = strings.NewReader(""), &out, io.Discard
	sub.frame.dieFile, sub.frame.fieldsFile = "", ""
	rc := readerNonfixPortForm(&sub)
	got := strings.TrimRight(out.String(), "\n")
	if rc != 0 && !strings.HasPrefix(got[strings.LastIndexByte(got, '\n')+1:], readerStageFailed) {
		if got != "" {
			got += "\n"
		}
		got += mergeReadsExited + strconv.Itoa(rc)
	}
	return got, rc
}

// mergeReadsExcludes is board_excludes: the :(exclude) pathspec of the board's path from the project root
// for a board in the repo below it, else one for each of board_paths' lines (the frame's), none for a
// board outside the repo.
func mergeReadsExcludes(f frame) ([]string, error) {
	if f.boardInRepo && f.boardRel != "" {
		return []string{mergeReadsExclude + f.boardRel}, nil
	}
	paths, err := f.boardPaths()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, mergeReadsExclude+p)
	}
	return out, nil
}
