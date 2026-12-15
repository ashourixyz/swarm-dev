package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/costsdiff"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// grantsName is the entry's name: swarm.sh grants, a read-only command, which bin/swarm.sh's dispatch
// runs in the binary through its marker bin/ported/grants.
const grantsName = "grants"

// The entry's usage line, the prefix that makes its argument a PR URL, the line for no HLD and no
// grant, and the prefix of the line for a PR under no HLD, before Find's reason.
const (
	grantsUsage    = "usage: swarm.sh grants <story | epic | hld | PR URL>"
	grantsPRPrefix = "https://"
	grantsNone     = "none"
	grantsHeld     = "held: "
)

// The board folder of HLDs, an HLD's status key, and the status that makes it count.
const (
	grantsHLDDir    = "hld"
	grantsStatusKey = "status"
	grantsAgreed    = "agreed"
)

// grantsMoneyUnknown is the tail of the held line for a PR whose stories' costs: walk failed, after
// its URL: prs_held's words. grantsCostsLine is the middle of the held line for a board PR whose diff
// changes a costs: line, between its URL and the path, and grantsDiffUnread the tail of the line
// grants dies with when gh cannot read that diff: merge's words.
const (
	grantsMoneyUnknown = " (a story on the board cannot be read, so whether it costs money is unknown)"
	grantsCostsLine    = " changes a costs: line in "
	grantsDiffUnread   = ", so whether it changes a costs: line is unknown"
)

// grantsDiffBound bounds the gh pr diff read, which merge sets no bound on.
const grantsDiffBound = 60 * time.Second

func init() {
	register(grantsName, entry{needsFrame: true, run: func(c *call) int { return grantsRun(c, gh.Host{}, git.Repo{}) }})
}

// grantsRun is `swarm.sh grants <story | epic | hld | PR URL>`: the agreed HLD over its one argument
// (grantsHLD) and that HLD's grants (hld.Grants), one a line after the HLD's file, or none in their
// place for an HLD that grants nothing. With no HLD over a story, epic or HLD, it prints none alone,
// and over a PR URL, held: and Find's reason why (grantsHLD) alone. It exits 0 then. A
// grants: that hld_grants dies on, a PR whose HLD cannot be read, a name that is no story, epic or
// HLD, and any other number of arguments die with exit 1; a frame with no board or home exits
// exitUsage. A read bash took as no value goes on stderr, each of its lines after "swarm: ", and the
// run goes on. It writes nothing.
func grantsRun(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != 1 {
		return c.die(1, grantsUsage)
	}
	if msg := readerPRHLDFrame(c, grantsName); msg != "" {
		return c.die(exitUsage, msg)
	}
	h, held, stories, msg := grantsHLD(c, host, repo, c.args[0])
	if msg != "" {
		return c.die(1, msg)
	}
	if h != "" && strings.HasPrefix(c.args[0], grantsPRPrefix) {
		if held, msg = grantsMoney(c, host, repo, c.args[0], stories); msg != "" {
			return c.die(1, msg)
		}
		if held != "" {
			h = ""
		}
	}
	lines := []string{grantsNone}
	if held != "" {
		lines = []string{grantsHeld + held}
	}
	if h != "" {
		g, err := hld.Grants(readerHLDReader(c), h)
		var die *hld.DieError
		if errors.As(err, &die) {
			return c.die(1, die.Msg)
		}
		grantsSay(c, err)
		if len(g) == 0 {
			g = []string{grantsNone}
		}
		lines = append([]string{h}, g...)
	}
	if _, err := io.WriteString(c.stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return c.die(1, "grants: cannot print: "+err.Error())
	}
	return 0
}

// grantsHLD is grants' HLD over arg, or "" for none, and else "" and the line it dies with. A PR URL
// (one that starts https://) is under readerPRHLDFind's HLD, unpinned; with none over it, the second
// value is Find's reason why, which is "" for every other name. The third is the slugs of the stories
// whose prs: lists the PR, as Find read them, and nil for every other name. Any other name is its story or
// epic file (readerItemFilePath), under hld.ItemHLD's HLD. A slug with neither, whose HLD file
// hld/<slug>.md is on the board, is that HLD when its status is agreed, and none otherwise: a story or
// epic of the name wins. readerItemFilePath's slug test is the HLD's too, so the two stay in step.
func grantsHLD(c *call, host iface.CodeHost, repo iface.Repo, arg string) (string, string, []string, string) {
	if strings.HasPrefix(arg, grantsPRPrefix) {
		h, held, stories, err := readerPRHLDFind(c, host, repo, arg, "", "")
		if err != nil {
			return "", "", nil, err.Error()
		}
		return h, held.String(), stories, ""
	}
	file, msg := readerItemFilePath(c, arg)
	if msg != "" {
		f := c.frame.board + "/" + grantsHLDDir + "/" + arg + readerItemFileExt
		if !readerItemFileSlug.MatchString(arg) || !c.store.IsFile(f) {
			return "", "", nil, msg
		}
		status, _, err := readerHLDReader(c).GetFM(f, grantsStatusKey)
		grantsSay(c, err)
		if strings.TrimRight(string(status), "\n") != grantsAgreed {
			return "", "", nil, ""
		}
		return f, "", nil, ""
	}
	h, err := hld.ItemHLD(readerHLDReader(c), file, "", "")
	grantsSay(c, err)
	return h, "", nil, ""
}

// grantsMoney is why merge's two money holds hold the PR at url, under an HLD, or "", and else "" and
// the line grants dies with. internal/merge has neither hold, so grants runs merge's own. For a PR
// stories list, it is graph.MoneyWalk over them under the frame's merge and merge_costs, as prs_held
// walks them for merge_hold. A walk that fails holds the PR, its error on stderr, as prs_held holds a
// story it cannot read. For a PR no story lists, which merge takes only by --board or --lead, it is
// a costs: line its diff changes (costsdiff.Path), unless graph.CostsLifted, as merge holds a board
// PR; a diff gh cannot read dies with merge's words.
func grantsMoney(c *call, host iface.CodeHost, repo iface.Repo, url string, stories []string) (string, string) {
	if len(stories) > 0 {
		_, m := readerGraphBoards(c, repo)
		why, err := graph.MoneyWalk(m, strings.Join(stories, "\n"))
		if err != nil {
			grantsSay(c, err)
			return url + grantsMoneyUnknown, ""
		}
		return why, ""
	}
	unread := "gh cannot read the diff of " + url + grantsDiffUnread
	pr := readerPRHLDURL.FindStringSubmatch(strings.TrimRight(readerPRHLDLower(url), "\n"))
	if pr == nil {
		return "", unread
	}
	ctx, cancel := context.WithTimeout(context.Background(), grantsDiffBound)
	defer cancel()
	run := host.Run(ctx, "pr", "diff", pr[2], "--repo", pr[1], "--color", "never")
	if run.NoStart != nil || run.CutShort || run.Signal != 0 || run.Exit != 0 {
		_, _ = c.stderr.Write(run.Stderr)
		return "", unread
	}
	p := costsdiff.Path(string(run.Stdout))
	if p == "" || graph.CostsLifted(c.frame.setting(mergeKey), c.frame.setting(mergeCostsKey)) {
		return "", ""
	}
	return url + grantsCostsLine + p, ""
}

// grantsSay prints err on stderr, each of its lines after "swarm: ", as _reader's HLD forms print a
// read bash took as no value, and does nothing for nil. The run goes on: its exit already holds what
// bash's did.
func grantsSay(c *call, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = io.WriteString(c.stderr, "swarm: "+l+"\n")
	}
}
