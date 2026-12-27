package closeagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// keepNotClosed is NOT_CLOSED: what a close prints when the builder's pane could not be closed, with
// keepNamePlaceholder for the name.
const (
	keepNotClosed       = "not closed: <name>'s pane is still open, so nothing was counted or cleared; close it again once herdr answers"
	keepNamePlaceholder = "<name>"
)

// The story keys and values keep_build and back_to_ready write and read.
const (
	keepKeyStatus  = "status"
	keepKeyPRs     = "prs"
	keepKeyHeldBy  = "held_by"
	keepKeyKept    = "kept"
	keepReady      = "ready"
	keepReview     = "review"
	keepStoriesDir = "/stories/"
	keepItemSuffix = ".md"
	keepNoHead     = "-"
	keepEvent      = "kept"
)

// What heads_green exits with: 0 when every head is green, keepChecksUnread when the checks could
// not be read, and any other code when a head is not green.
const keepChecksUnread = 2

// The states conductor_busy tells apart: session_state's words, the two that hand the state to
// herdr, and the words busy is turned into.
const (
	keepBusy      = "busy"
	keepIdle      = "idle"
	keepUnknown   = "unknown"
	keepHerdr     = "herdr"
	keepGone      = "gone"
	keepStopped   = "stopped"
	keepBetween   = "between"
	keepHerdrPref = "herdr:"
	keepMergeOn   = "agent"
	keepBacklog   = "backlog"
	keepFinish    = "board/finish-"
	keepPROpen    = "OPEN"
)

// The BUSY_WHY texts that name no value.
const (
	keepWhyWorking   = "is working"
	keepWhyNoHerdr   = "could not have its state read (herdr gave no agent list), so whether it is working is not known"
	keepWhyNoSession = "could not have its state read (Claude Code's agent list failed), so whether it is working is not known"
)

// keepGhBound is the longest the Finish PR read may run, as a report bounds each gh read.
const keepGhBound = report.GHSeconds * time.Second

// KeepDeps is what Keep, BackToReady and Busy read and act through, so the package reads herdr,
// Claude Code and the board's other rules in no function of its own. Writer reads and writes the
// story's state, and Writer.Board is BOARD. Money is money_walk's board. Today is `date +%F`.
//
// Keep's rules: HeadsGreen is `LEAD_FRESH=1 heads_green <urls>`'s exit code; ReviewPass is
// review_pass <slug> <head>; ReviewState is review_state <file> <kept> <urls> (internal/review.s
// MarkState, which close runs in process), giving REVIEW_HELD, and its die as the error; Shut is shut_agent <slug>, giving
// CLOSE_PANE_KEPT and CLOSE_REFUSED, and a die of close_panes' as the error; Record is record_event,
// which never fails.
//
// Busy's rules, over the close's one read of herdr's and Claude Code's lists (close_lists): Session
// is session_state of a name; Herdr is the name's status in herdr's agent list, and whether herdr gave
// a list (CLOSE_AGENTS_OK); APIStopped is api_stopped of the name and its pane (agent_field); Between
// is between_turns of the name and the status Herdr gave; Epic is conduct_epic. Merge is the merge
// setting, BoardInRepo BOARD_IN_REPO, Origin `git remote get-url origin` ("" for none,
// an error when git could not say), and Gh runs gh for the Finish PR read.
type KeepDeps struct {
	Writer      frontmatter.Writer
	Money       graph.MoneyBoard
	Today       string
	HeadsGreen  func(urls []string) int
	ReviewPass  func(slug, head string) bool
	ReviewState func(file, kept string, urls []string) (held string, err error)
	Shut        func(slug string) (kept, refused bool, err error)
	Record      func(command, target, outcome string)
	Session     func(name string) string
	Herdr       func(name string) (status string, listed bool)
	APIStopped  func(name string) bool
	Between     func(name, status string) bool
	Epic        func(name string) string
	Merge       string
	BoardInRepo bool
	Origin      func() (string, error)
	Gh          iface.CodeHost
	Out, Err    io.Writer
}

// Keep is keep_build <slug> <cause> <urls> <heads>: a bare close of a story's builder whose PRs urls
// are open, heads their head SHAs (- for one gh did not give). Its heads' checks (HeadsGreen) and
// review (ReviewPass) are read once, and what has not passed goes in the note. The story goes in
// review with those PRs as review puts it (ReviewState), or is held as review holds it, with kept:
// <date> close[ <cause>][ (<note>)]. That state is written before the builder shuts, so a write that
// fails leaves the builder open. When the pane is kept, the story goes back to ready, and NOT_CLOSED
// is said unless the close was refused. Else the kept event is logged and the kept line says where
// the story stands: held under a parent (costs money when money_walk says so), or in review. A line
// that cannot be written to Out is the error, as a failed echo ends bash's close.
func (d KeepDeps) Keep(slug, cause string, urls, heads []string) error {
	f := d.Writer.Board + keepStoriesDir + slug + keepItemSuffix
	prs := strings.Join(urls, " ")
	note := keepNote(d.HeadsGreen(urls), d.reviewed(slug, heads))
	held, err := d.ReviewState(f, d.Today+" close"+keepWrap(" ", cause, "")+keepWrap(" (", note, ")"), urls)
	if err != nil {
		return err
	}
	kept, refused, err := d.Shut(slug)
	if err != nil {
		return err
	}
	if kept {
		if err := d.Writer.Set(f, []frontmatter.Pair{{Key: keepKeyStatus, Value: keepReady}, {Key: keepKeyPRs},
			{Key: keepKeyHeldBy}, {Key: keepKeyKept}}); err != nil {
			return err
		}
		if refused {
			return nil
		}
		_, err := fmt.Fprintln(d.Out, strings.ReplaceAll(keepNotClosed, keepNamePlaceholder, slug))
		return err
	}
	d.Record(keepEvent, slug, "ok ("+prs+keepWrap("; ", note, "")+")")
	head := "kept" + keepWrap(" (", note, ")") + ": "
	drop := "swarm.sh close " + slug + " " + keepWrap("", cause, " ") + "--drop"
	if held != "" {
		_, err := fmt.Fprintf(d.Out, "%s%s's PR %s, its branch story/%s and its worktree stay, and nothing was counted or cleared; held: it waits for %s%s to merge, as review holds it. %s closes the PR and clears the build\n",
			head, slug, prs, slug, held, d.money(held), drop)
		return err
	}
	_, err = fmt.Fprintf(d.Out, "%s%s is in review with its PR %s, its branch story/%s and its worktree, and nothing was counted or cleared; it is not offered to merge until swarm.sh review %s %s marks it reviewed. %s closes the PR and sends the story back to ready\n",
		head, slug, prs, slug, slug, prs, drop)
	return err
}

// reviewed is true when every head is one gh gave and its review passed; true for no heads.
func (d KeepDeps) reviewed(slug string, heads []string) bool {
	ok := true
	for _, h := range heads {
		if h == keepNoHead || !d.ReviewPass(slug, h) {
			ok = false
		}
	}
	return ok
}

// money is " (costs money)" when money_walk of the held parents names one, else "". A read the walk
// could not make is said on Err, as money_walk prints it, and the walk's answer stands.
func (d KeepDeps) money(held string) string {
	why, err := graph.MoneyWalk(d.Money, held)
	if err != nil {
		_, _ = fmt.Fprintln(d.Err, err)
	}
	if why == "" {
		return ""
	}
	return " (costs money)"
}

// keepNote is keep_build's note: what of the checks' exit code rc and the review has not passed.
func keepNote(rc int, reviewed bool) string {
	var parts []string
	switch rc {
	case 0:
	case keepChecksUnread:
		parts = append(parts, "checks not read")
	default:
		parts = append(parts, "not green")
	}
	if !reviewed {
		parts = append(parts, "not reviewed")
	}
	return strings.Join(parts, ", ")
}

// keepWrap is bash's ${v:+<pre>${v}<post>}: v between pre and post, or "" when v is empty.
func keepWrap(pre, v, post string) string {
	if v == "" {
		return ""
	}
	return pre + v + post
}

// BackToReady is back_to_ready <slug>: a story in review goes back to ready, its PRs and kept: line
// cleared. A status that cannot be read is not review, as bash's $(fm) reads it, so nothing is
// written.
func (d KeepDeps) BackToReady(slug string) error {
	f := d.Writer.Board + keepStoriesDir + slug + keepItemSuffix
	status, _, err := d.Writer.FM(f, keepKeyStatus)
	if err != nil || strings.TrimRight(string(status), "\n") != keepReview {
		return nil
	}
	return d.Writer.Set(f, []frontmatter.Pair{{Key: keepKeyStatus, Value: keepReady}, {Key: keepKeyPRs}, {Key: keepKeyKept}})
}

// Busy is conductor_busy <conductor>: busy, with BUSY_WHY saying why, when closing the conductor now
// could cut its work short. Its state is Session's under herdr's name for it (agentnames.Cut), or
// herdr's status where the session says herdr or gone. A busy turn that stopped on an API error is
// stopped, and one with only its own swarm.sh waits live, which herdr reads done or idle, is between
// turns: herdr's list is read for that too, and for no other state. Idle, stopped, between,
// herdr's idle or done, and no agent under the name in a list herdr gave, let the close go on; every
// other state is busy, an unreadable one too (fail closed). With merge = agent a conductor whose
// epic's Finish PR is open is busy too, and so is one whose Finish PR list gh could not give.
func (d KeepDeps) Busy(name string) (string, bool) {
	n := agentnames.Cut(name, CutLen)
	state, listed := d.Session(n), true
	if state == keepHerdr || state == keepGone {
		var status string
		status, listed = d.Herdr(n)
		state = keepHerdrPref + status
	}
	if state == keepBusy && d.APIStopped(n) {
		state = keepStopped
	}
	if state == keepBusy {
		if status, _ := d.Herdr(n); d.Between(n, status) {
			state = keepBetween
		}
	}
	if why, busy := keepStateWhy(state, listed); busy {
		return why, true
	}
	return d.finishOpen(name)
}

// keepStateWhy is conductor_busy's case over the state: why it is busy, or false when the state is a
// finished one.
func keepStateWhy(state string, listed bool) (string, bool) {
	switch state {
	case keepIdle, keepStopped, keepBetween, keepHerdrPref + keepIdle, keepHerdrPref + "done":
		return "", false
	case keepHerdrPref:
		return keepWhyNoHerdr, !listed
	case keepBusy, keepHerdrPref + "working":
		return keepWhyWorking, true
	case keepUnknown:
		return keepWhyNoSession, true
	}
	return "is " + strings.TrimPrefix(state, keepHerdrPref) + ", not idle", true
}

// keepPR is the part of one PR in gh's list that finishOpen reads.
type keepPR struct {
	URL   string `json:"url"`
	State string `json:"state"`
	Head  string `json:"headRefName"`
}

// finishOpen is conductor_busy's Finish PR read: only with merge = agent, for a conductor of an epic
// (not the backlog) on a board in the project's repo with an origin, is gh asked for the PRs on
// board/finish-<epic>. An open one is busy; an origin git could not read, or a list gh could not give,
// is busy too.
func (d KeepDeps) finishOpen(name string) (string, bool) {
	if d.Merge != keepMergeOn {
		return "", false
	}
	epic := d.Epic(name)
	if epic == keepBacklog || !d.BoardInRepo {
		return "", false
	}
	head := keepFinish + epic
	origin, err := d.Origin()
	if err != nil {
		return "could not have its Finish PR read (git could not read the project's origin, for the PRs on " + head + "), so whether a swarm.sh merge --board of it still runs in its pane is not known", true
	}
	if origin == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), keepGhBound)
	defer cancel()
	res := d.Gh.Run(ctx, "pr", "list", "-R", origin, "--head", head, "--state", "all", "--json", "url,state,headRefName")
	var prs []keepPR
	if res.Exit != 0 || json.Unmarshal(res.Stdout, &prs) != nil {
		return "could not have its Finish PR read (gh could not list the PRs on " + head + "), so whether a swarm.sh merge --board of it still runs in its pane is not known", true
	}
	var open []string
	for _, p := range prs {
		if p.Head == head && p.State == keepPROpen {
			open = append(open, p.URL)
		}
	}
	if len(open) == 0 {
		return "", false
	}
	return "has its Finish PR " + strings.Join(open, " ") + " open, and the swarm.sh merge --board that lands it may be running in its pane", true
}
