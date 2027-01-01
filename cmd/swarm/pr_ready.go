package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// prReadyUsage names _pr-ready's two forms in its usage line, prReadyArgs and prReadyMergeArgs are how
// many arguments each takes, and prReadyMerge is the flag of swarm.sh merge's form.
const (
	prReadyUsage     = "_pr-ready takes <slug> <PR URL>, the story whose review passed and its PR, or --merge <head> <PR URL>, the head merge checked"
	prReadyArgs      = 2
	prReadyMergeArgs = 3
	prReadyMerge     = "--merge"
)

// The exits of _pr-ready beside 0 and exitUsage: the review's form marked nothing, as the findings
// file is no pass, the PR is not open, or a review bot's thread on it is open or its threads cannot be
// read, so the review hands nothing on, and at merge the merge is held (review.ReadyNot); a read of the PR failed (review.ReadyUnread, at merge only a warning) or gh pr ready did (review.ReadyFailed);
// merge's form marked a draft, so merge stops (review.ReadyMarked); or either form marked nothing, as
// the PR's head moved, before or while its threads were read (review.ReadyMoved).
const (
	prReadyNot    = 1
	prReadyFailed = 3
	prReadyMarked = 4
	prReadyMoved  = 5
)

// prReadyReviews is the folder of the review agents' findings files, under the project: <slug>.md.
const prReadyReviews = ".swarm/reviews"

func init() {
	// The review brief's pass step (internal/brief's Handoff) has the review agent run the first form once its round
	// passes, before swarm.sh review hands the PR on; merge_pr (bin/lib/merge.sh) runs --merge.
	register("_pr-ready", entry{needsFrame: true, run: waitGithubRun(func(c *call) int { return prReady(c, gh.Host{}) })})
}

// prReady is the _pr-ready entry. `<slug> <PR URL>` is the review's step: it reads story <slug>'s
// findings file and runs review.AfterPass, which marks the PR ready for review when the file is a pass
// on the PR's head and the PR is an open draft. It prints the step's line on stdout and exits 0 when
// it marked the PR or left it as it is, prReadyMoved when the PR's head is not the head the file
// passed, and prReadyNot when the file is missing, unreadable or no pass, the PR is not open, or a
// review bot's thread on it is unresolved or its threads cannot be read (bot_logins names the logins
// that count as bots beside GitHub's): the brief then hands nothing on. It exits prReadyFailed when the read of the PR or gh pr ready failed,
// after the file passed, its line then a die on stderr. `--merge <head> <PR URL>` is swarm.sh
// merge's, run once merge's checks have passed on <head>: review.AtMerge marks an open draft at <head>
// ready, as gh pr merge refuses a draft, and exits prReadyMarked with its line on stdout, which merge
// refuses with. A draft at another head (a push since merge's checks) exits prReadyMoved, its line on
// stdout, unmarked, and merge refuses with that too. Marked, merge stops all the same: a workflow that
// runs when a PR is marked ready starts again on the head after merge's CI check, so merge never
// merges in the run that marked it. An open PR on which a review bot's thread is open, or whose threads
// cannot be read (bot_logins as above), is not marked, even when the PR itself could not be read: it exits
// prReadyNot with a held: line naming the thread or the read on stdout, and merge refuses with that line.
// Any other PR that is not a draft prints nothing and exits 0. A read of the PR that fails, with no bot
// thread open, only warns on stderr and exits 0, so merge goes on: GitHub refuses to merge a draft
// whatever this step reads, so the miss costs at most a refused merge, never a merged draft. A draft
// gh pr ready fails to mark exits prReadyFailed, its line on stdout, as merge cannot merge it.
// Bad arguments touch nothing. As an entry it runs under waitGithubRun (wait_github.go).
func prReady(c *call, host iface.CodeHost) int {
	host = waitGithubHost(c, host)
	want := prReadyArgs
	if len(c.args) > 0 && c.args[0] == prReadyMerge {
		want = prReadyMergeArgs
	}
	if len(c.args) != want {
		return c.die(exitUsage, prReadyUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	url := c.args[want-1]
	if _, _, ok := review.PRRepo(url); !ok {
		return c.die(exitUsage, "_pr-ready: not a GitHub PR URL: "+url)
	}
	if c.args[0] == prReadyMerge {
		if !review.ReadyHead(c.args[1]) {
			return c.die(exitUsage, "_pr-ready: --merge takes a full 40-character SHA, not '"+c.args[1]+"'")
		}
		done, line := review.AtMerge(host, url, c.args[1], review.ParseBots(c.frame.setting(reviewThreadsBotsKey)))
		switch done {
		case review.ReadyNot:
			prReadySay(c, line)
			return prReadyNot
		case review.ReadyMoved:
			prReadySay(c, line)
			return prReadyMoved
		case review.ReadyUnread:
			_, _ = fmt.Fprintln(c.stderr, "warning: _pr-ready: "+line)
			return 0
		case review.ReadyFailed:
			prReadySay(c, line)
			return prReadyFailed
		case review.ReadyMarked:
			prReadySay(c, line)
			return prReadyMarked
		}
		return 0
	}
	slug := c.args[0]
	if err := review.HeldSlug(slug); err != nil {
		return c.die(exitUsage, "_pr-ready: "+slug+" is not a board slug")
	}
	rv := review.ReadyReview{Slug: slug, Rel: filepath.Join(prReadyReviews, slug+boardFileExt),
		Bots: review.ParseBots(c.frame.setting(reviewThreadsBotsKey))}
	data, err := c.store.ReadFile(filepath.Join(c.frame.project, rv.Rel))
	switch {
	case err == nil:
		rv.Text, rv.Found = string(data), true
	case !errors.Is(err, fs.ErrNotExist):
		// A file that cannot be read is no pass this step has seen: the review hands nothing on.
		prReadySay(c, "not marked ready: "+url+" is left as it is, as "+rv.Rel+" cannot be read: "+err.Error())
		return prReadyNot
	}
	carried, err := prReadyCarried(c, slug)
	if err != nil {
		// The heads merged in cannot be told, so a head past the pass would read as moved: say why instead.
		return c.die(prReadyFailed, "_pr-ready: "+url+" is left as it is, as .swarm/events.tsv cannot be read: "+err.Error())
	}
	rv.Carried = carried
	done, line := review.AfterPass(host, rv, url)
	switch done {
	case review.ReadyUnread, review.ReadyFailed:
		return c.die(prReadyFailed, "_pr-ready: "+line)
	case review.ReadyNot:
		prReadySay(c, line)
		return prReadyNot
	case review.ReadyMoved:
		prReadySay(c, line)
		return prReadyMoved
	}
	prReadySay(c, line)
	return 0
}

// prReadyCarried is slug's heads made by merging the base into its PR, each mapped to the head it was
// made from, from the project's .swarm/events.tsv (stalls.Carried): the base-merged line's, else the
// base-accepted line's. A file that is not there holds none.
func prReadyCarried(c *call, slug string) (map[string]string, error) {
	text, err := c.store.ReadFile(filepath.Join(c.frame.project, ".swarm", "events.tsv"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	merged, accepted := stalls.Carried(string(text))
	out := map[string]string{}
	for h, from := range accepted[slug] {
		out[h] = from
	}
	for h, from := range merged[slug] {
		out[h] = from
	}
	return out, nil
}

// prReadySay prints line on stdout, when there is one; a stream that fails to take it changes nothing
// the run did.
func prReadySay(c *call, line string) {
	if line != "" {
		_, _ = fmt.Fprintln(c.stdout, line)
	}
}
