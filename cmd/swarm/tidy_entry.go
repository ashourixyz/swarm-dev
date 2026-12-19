package main

// tidy_entry.go registers tidy beside its marker bin/ported/tidy, and builds the tidy.Closers runTidy
// reads open PRs and logs closed panes with (newTidyClosers).

import (
	"context"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// tidyEntryGitBound bounds close_heads' git remote get-url origin, and tidyEntryGhBound its gh pr list.
// Bash ran both with no bound; a run cut at either says nothing of the open PRs, so it reads as a gh
// that could not tell, which keeps every worktree that gets that far.
const (
	tidyEntryGitBound = 30 * time.Second
	tidyEntryGhBound  = 60 * time.Second
)

// tidyEntryHeadsLimit is close_heads' --limit: the open PRs it reads per repo.
// ponytail: 1000 open PRs per repo, as close_heads; page through gh api if a repo ever holds more.
const tidyEntryHeadsLimit = "1000"

// tidyEntryPaneClosed is the bash form that writes pane_closed's line for each pane it is given, three
// words a pane (bin/swarm.sh's _pane-closed arm).
const tidyEntryPaneClosed = "_pane-closed"

func init() {
	register("tidy", entry{needsFrame: true, run: tidyEntry})
}

// tidyEntry is tidy: runTidy with newTidyClosers, then the pane-closed lines of the panes it closed.
func tidyEntry(c *call) int {
	var closed []string
	code := runTidy(c, c.args, newTidyClosers(&closed))
	tidyEntryLog(c, closed)
	return code
}

// newTidyClosers is tidy's Closers: OpenHeads is close_heads through git and gh, and PaneClosed adds
// the pane, its name and its record's name to closed, for tidyEntryLog. close's port, which gives
// pane_closed a Go form, moves PaneClosed onto it.
func newTidyClosers(closed *[]string) tidy.Closers {
	return tidy.Closers{
		OpenHeads:  func(dir string) ([]string, tidy.HeadsEnd) { return tidyEntryHeads(git.Repo{}, gh.Host{}, dir) },
		PaneClosed: func(pane, name, recorded string) { *closed = append(*closed, pane, name, recorded) },
	}
}

// tidyEntryLog runs bash's pane_closed for each pane tidy closed, in one start of bash's _pane-closed
// arm, as close_pane and close_tabs, still bash, run it too; none closed starts nothing. Its stderr,
// append_event's warnings, is tidy's; its exit is not read, as record_event's never was.
// ponytail: the lines go once tidy is done, where bash wrote each as its pane closed, so a tidy killed
// after a close writes none; the Go form of pane_closed writes each at once again.
func tidyEntryLog(c *call, closed []string) {
	if len(closed) == 0 {
		return
	}
	_ = c.swarm(c.stdout, tidyEntryPaneClosed, closed...)
}

// tidyEntryHeads is close_heads <dir>: the head of each open PR on the origin of the repo at dir, each
// line of gh's that holds a word, as awk's NF read it. HeadsNoOrigin when git gives no origin, as a
// repo with none has no PR, and HeadsUnknown when gh could not list them or either run timed out.
func tidyEntryHeads(repo iface.Repo, host iface.CodeHost, dir string) ([]string, tidy.HeadsEnd) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: tidyEntryGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err == nil && got.TimedOut {
		return nil, tidy.HeadsUnknown
	}
	// A git that cannot start, or that fails, is no origin: close_heads' rc=1.
	if err != nil || got.Code != 0 {
		return nil, tidy.HeadsNoOrigin
	}
	ctx, cancel := context.WithTimeout(context.Background(), tidyEntryGhBound)
	defer cancel()
	res := host.Run(ctx, "pr", "list", "-R", strings.TrimRight(got.Stdout, "\n"), "--state", "open",
		"--limit", tidyEntryHeadsLimit, "--json", "headRefName", "--jq", ".[].headRefName")
	if res.Exit != 0 {
		return nil, tidy.HeadsUnknown
	}
	var heads []string
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.Trim(line, " \t") != "" {
			heads = append(heads, line)
		}
	}
	return heads, tidy.HeadsRead
}
