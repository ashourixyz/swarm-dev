package story

// This file is build_story's start loop (bin/lib/build.sh:384-418 at 5038f55a): up to STARTS_PER_REVIEW
// starts of the builder, with the same worktree and brief, while each failed try ran nothing.

import (
	"cmp"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/start"
)

// startLoopDie is what starts die's line on stderr, which the loop splits a try's stderr at.
const startLoopDie = "swarm: "

// startLoopNotClosed is the start's words for a pane it could not close, which is never tried again.
const startLoopNotClosed = "could not be closed"

// startLoopNap is the seconds between a failed try and the next, before the scale: bash's `nap 3`.
const startLoopNap = 3

// StartLoopDeps is what the start loop runs through.
type StartLoopDeps struct {
	// Start is start_agent with OUTER_START_RETRY set: what it wrote on stderr, its die line
	// ("swarm: <why>") included, and its exit code. What it prints on stdout goes to stdout itself.
	Start func(start.Request) (stderr string, code int)
	// Retryable is start_retryable <stderr> with no state (startretry.Retryable): the class of a try
	// that ran nothing, and whether it did.
	Retryable func(stderr string) (string, bool)
	// Listed is true when herdr lists its agents and then its panes.
	Listed func() bool
	// AgentPane is agent_field <the builder's agent name> pane_id, "" for none. TabPane is tab_pane
	// <tab> <slug>.
	AgentPane func() string
	TabPane   func(tab string) string
	// ClosePane is herdr pane close.
	ClosePane func(pane string) error
	// Event is record_event <command> <slug> <outcome>, which never fails.
	Event func(command, outcome string)
	// Nap is nap: seconds, scaled.
	Nap func(seconds float64) error
	// Now is the clock a try's start is timed by, as date +%s.
	Now func() time.Time
}

// startLoop is step 13: a try is made again only when it ran nothing (Retryable), its stderr does not
// say a pane could not be closed, herdr lists its agents and its panes, and the failed try's pane, by
// its agent's record or else its tab's, is closed. Each retried failure says its line on stderr and
// records it as a story event ending (try N of M), then a stacked event when the story is stacked,
// then naps. The last try's line is the command's own. The start's stdout is its own; what its stderr
// said before its die line goes to stderr.
func (b *buildRun) startLoop() error {
	epic, err := b.fm(buildKeyEpic)
	if err != nil {
		return err
	}
	tab := cmp.Or(epic, b.slug)
	req := start.Request{Tab: tab, Name: b.slug, Cwd: b.wt, Role: b.role, PromptFile: b.prompt, PaneName: b.slug, Names: b.names,
		OuterRetry: true}
	for try := 1; ; try++ {
		b.since = b.d.Now().Unix()
		said, code := b.d.Start(req)
		said = strings.TrimRight(said, "\n")
		if code == 0 {
			b.say(startLoopLine(said))
			return nil
		}
		why, class, err := b.startLoopRetry(said, code, tab)
		if err != nil {
			return err
		}
		why = strings.ReplaceAll(why, "\n", " ") + "; it ran nothing: " + class + " (try " + strconv.Itoa(try) + " of " +
			strconv.Itoa(b.d.Starts) + ")"
		if try >= b.d.Starts {
			return errors.New(why)
		}
		b.say(startLoopDie + why + "\n")
		b.d.Event(buildEventStory, why)
		if len(b.parents) > 0 {
			b.d.Event(buildEventStacked, b.stacked.On())
		}
		if err := b.d.Nap(startLoopNap); err != nil {
			return err
		}
	}
}

// startLoopRetry reads a failed try's stderr, err: the die's why and the class of a try that may be made
// again once its pane is closed, or the stop. A try with no die line exits with its code, its stderr
// said; else what came before the die line is said, and the die's why is the stop when the try is not
// made again.
func (b *buildRun) startLoopRetry(err string, code int, tab string) (why, class string, stop error) {
	i := strings.LastIndex(err, startLoopDie)
	if i < 0 {
		b.say(startLoopLine(err))
		return "", "", &Exit{Code: code}
	}
	why = err[i+len(startLoopDie):]
	b.say(err[:i])
	class, ok := b.d.Retryable(err)
	if !ok || strings.Contains(err, startLoopNotClosed) {
		return "", "", errors.New(why)
	}
	if !b.d.Listed() {
		return "", "", errors.New(why + " (herdr could not list its agents or panes, so its pane may be left open: it is not started again)")
	}
	pane := b.d.AgentPane()
	if pane == "" {
		pane = b.d.TabPane(tab)
	}
	if pane != "" && b.d.ClosePane(pane) != nil {
		return "", "", errors.New(why + " (its pane " + pane + " could not be closed, so it is not started again: close it by hand)")
	}
	return why, class, nil
}

// startLoopLine is s as a line on stderr, or nothing for an empty s.
func startLoopLine(s string) string {
	if s == "" {
		return ""
	}
	return s + "\n"
}
