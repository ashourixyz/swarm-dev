// Package cmdevent decides the events.tsv line a swarm.sh command gets, rule for rule from the
// main bin/swarm.sh had: whether it gets one (Logged), its command and target before it runs (Start), and its
// outcome when it ends (Event.End) or a signal stops it (Event.Interrupted). It writes nothing: its
// caller, cmd/swarm's mainLogged, appends the line.
package cmdevent

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/logfinding"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/tell"
)

// The targets that stand for how a command logs, as bash's main held them.
const (
	cmdeventPerItem = "+" // the command logs a line per item itself: main logs only its failure
	cmdeventOwn     = "!" // the command logs every line itself: main logs only an interrupt
	cmdeventNone    = "-" // the command has no target
)

const (
	cmdeventOK          = "ok"
	cmdeventInterrupted = "interrupted"
	// cmdeventWorker is the environment entry of upgrade's detached worker, which logs the run's one line.
	cmdeventWorker = "SWARM_UPGRADE_WORKER=1"
	// cmdeventUnread is close_cut's die, before any line is logged.
	cmdeventUnread = "close: the names recorded under %s could not be read"
)

// cmdeventSlugRE is main's check of a reset's slug before it reads the story.
var cmdeventSlugRE = regexp.MustCompile(`^[a-z0-9-]+$`)

// Deps is what the rules read. Items reads the board, and its Store every file. Events is events.tsv's
// path. Records gives the names the project's records hold, for a close by herdr's cut of a name; Start's
// error does not say why it failed, so it says so itself on stderr. Now is the real clock.
type Deps struct {
	Items   frontmatter.Reader
	Events  string
	Records func() (closeagent.Records, error)
	Now     func() time.Time
}

// Event is a command's line as it stands before the command runs. Args is what the command must be
// run with: the arguments Start was given, but for a close by a cut name one recorded name has, which
// gets that full name in the cut's place.
type Event struct {
	Command string
	Args    []string
	target  string
	ok      string   // the outcome when the command succeeds
	fields  []string // the line's key=value fields known before the command runs
	since   string   // when the command started, in UTC, as events.tsv writes a time
}

// Line is one events.tsv line to append. An empty Target is the appender's to write as -. The fields
// the command kept while it ran go after Fields.
type Line struct {
	Command, Target, Outcome string
	Fields                   []string
}

// Logged reports whether the command name, run with args, gets a line. An empty name gets none, nor a
// read-only command, which readOnly says it is, nor tidy without --yes, which only lists. Nor does an
// upgrade that only detaches its worker: one that is not that worker, as environ says, and has no
// --foreground. The caller has checked that name is a command: a typo is not logged.
func Logged(name string, args []string, readOnly bool, environ []string) bool {
	switch {
	case name == "" || readOnly:
		return false
	case name == "tidy":
		return cmdeventArg(args, 0) == "--yes"
	case name == "upgrade":
		return slices.Contains(environ, cmdeventWorker) || strings.Contains(" "+cmdeventFrom(args, 0)+" ", " --foreground ")
	}
	return true
}

// Start is the event of the command name with args, read before the command runs. It fails only for a
// close whose recorded names cannot be read: its error is the line to die with, and nothing is logged.
func Start(d Deps, name string, args []string) (Event, error) {
	e := Event{Command: name, Args: args, target: cmdeventArg(args, 0), ok: cmdeventOK, since: d.Now().UTC().Format(time.RFC3339)}
	switch name {
	case "agent":
		e.target = ""
		if n := cmdeventArg(args, 1); n != "" {
			e.target = agentnames.Cut(n, closeagent.CutLen)
		}
	case "reconcile", "unblock":
		e.target = cmdeventPerItem
	case "merge", "intervene", "hold":
		e.target = cmdeventOwn
	case "tidy", "request": // the user's words can stand where request's verb or file goes
		e.target = cmdeventNone
	case "upgrade":
		e.target = cmdeventLastWord(args)
	case "dialog":
		e.ok = cmdeventOKWith(cmdeventArg(args, 1))
	case "review":
		e.ok = cmdeventOKWith(cmdeventFrom(args, 1))
		if cmdeventArg(args, 1) == "--head" { // --head <sha> is no PR URL: the outcome lists the URLs alone
			e.ok = cmdeventOKWith(cmdeventFrom(args, 3))
		}
	case "story":
		if e.target == "--strict" {
			e.target = cmdeventArg(args, 1)
		}
	case "close":
		return e.startClose(d)
	default:
		e.startNamed(d)
	}
	return e, nil
}

// startNamed is Start for the commands whose first arguments go with the command's name, so the target
// stays the slug: log-finding, tell, reset, drop, board-pr, step-up and review-agent. Any other
// command keeps its name and its first argument.
func (e *Event) startNamed(d Deps) {
	first, second := cmdeventArg(e.Args, 0), cmdeventArg(e.Args, 1)
	switch e.Command {
	case "log-finding":
		f := logfinding.ParseFlags(e.Args)
		if f.Outcome != logfinding.Fixed {
			e.Command += ":" + f.Outcome
		}
		words := e.Args[f.Skip:]
		e.target = strings.Join(words[:min(len(words), 2)], " ") // <kind> <pr>
	case "tell":
		// Only a real kind: the old form, tell <slug> <file>, would put a path there.
		switch second {
		case tell.KindFindings, tell.KindNudge, tell.KindResume, tell.KindNote:
			e.Command += ":" + second
		}
	case "reset", "drop":
		e.ok = cmdeventOKWith(cmdeventFrom(e.Args, 1))
		// Lifting a hold is not the story's one reset, so it has a name of its own.
		if e.Command == "reset" && cmdeventHeld(d.Items, first) {
			e.Command = "reset:held"
		}
	case "board-pr":
		e.target = second
		switch first {
		case "start", "open", "done":
			e.Command += ":" + first
		}
	case "step-up":
		if first == "--resume" {
			e.Command, e.target = "step-up:resume", second
		}
	case "review-agent":
		e.startReview(d, first, second)
	}
}

// startReview is Start for review-agent. A --next round and a --recheck are no review start, so each
// has a name of its own. A start and a --next carry round=, the round they start.
func (e *Event) startReview(d Deps, first, second string) {
	switch first {
	case "--recheck":
		e.Command, e.target = "review-agent:recheck", second
		return
	case "--next":
		e.Command, e.target = "review-agent:next", second
	}
	round := strconv.Itoa(review.Round(d.Items.Store, d.Events, e.target))
	e.fields = []string{"round=" + round}
	if first == "--next" {
		e.ok = cmdeventOKWith("round " + round)
	}
}

// startClose is Start for close: its cause goes with the command, only a real one. A cut herdr printed
// stands for the one recorded name under it, so the close, its line and End's step-up read all take
// the full name. A cut two names share stays as given, for the close to refuse.
func (e Event) startClose(d Deps) (Event, error) {
	if len(e.Args) > 0 {
		rec, err := d.Records()
		if err != nil {
			return Event{}, fmt.Errorf(cmdeventUnread, e.target)
		}
		e.target = closeagent.Cut(e.target, rec).Name
		e.Args = append([]string{e.target}, e.Args[1:]...)
	}
	if cause := cmdeventArg(e.Args, 1); closeagent.IsCause(cause) {
		e.Command += ":" + cause
	}
	return e, nil
}

// End is the line of a command that exited with code, and false when it gets none. die is what the
// call kept: the line it died with, or the queued: or replaced: line of a tell that sent nothing.
func (e Event) End(d Deps, code int, die string) (Line, bool) {
	why, _, _ := strings.Cut(die, "\n")
	line := Line{Command: e.Command, Target: e.target, Outcome: e.ok, Fields: e.fields}
	switch {
	case e.target == cmdeventOwn:
		return Line{}, false
	case code != 0:
		line.Target = strings.TrimPrefix(e.target, cmdeventPerItem)
		line.Outcome = why
		if why == "" {
			line.Outcome = fmt.Sprintf("failed (exit %d)", code)
		}
	case strings.HasPrefix(e.Command, "close") && eventreads.SteppedUpSince(d.Items.Store, d.Events, e.target, e.since):
		return Line{}, false // a step-up took the close's place: its escalate line ends that build
	case e.Command == "restart":
		return Line{}, false // restart logged its own ok line, naming how it started the builder
	case strings.HasPrefix(e.Command, "tell:") && (strings.HasPrefix(why, "queued:") || strings.HasPrefix(why, "replaced:")):
		line.Outcome = why // nothing was sent, so not ok
	case e.target == cmdeventPerItem:
		return Line{}, false
	}
	return line, true
}

// Interrupted is the line of a command a signal stopped, which every logged command gets.
func (e Event) Interrupted() Line {
	target := e.target
	if strings.HasPrefix(target, cmdeventPerItem) || strings.HasPrefix(target, cmdeventOwn) {
		target = target[1:]
	}
	return Line{Command: e.Command, Target: target, Outcome: cmdeventInterrupted}
}

// cmdeventHeld reports whether slug names a story on the board that is held for the lead (held_for:, its
// state file first). A story that cannot be read is not held: the reset itself says why.
func cmdeventHeld(r frontmatter.Reader, slug string) bool {
	story := r.Board + "/stories/" + slug + ".md"
	if !cmdeventSlugRE.MatchString(slug) || !r.Store.IsFile(story) {
		return false
	}
	v, _, err := r.GetFM(story, "held_for")
	return err == nil && strings.TrimRight(string(v), "\n") != ""
}

// cmdeventLastWord is the last of args that is no --flag, "" with none.
func cmdeventLastWord(args []string) string {
	for _, a := range slices.Backward(args) {
		if !strings.HasPrefix(a, "--") {
			return a
		}
	}
	return ""
}

// cmdeventOKWith is the ok outcome that says what.
func cmdeventOKWith(what string) string { return cmdeventOK + " (" + what + ")" }

// cmdeventArg is args[i], "" past its end.
func cmdeventArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// cmdeventFrom is args from i on, joined by spaces, "" past its end.
func cmdeventFrom(args []string, i int) string { return strings.Join(args[min(i, len(args)):], " ") }
