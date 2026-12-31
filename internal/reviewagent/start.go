package reviewagent

// This file is review-agent's start (bin/lib/build.sh:229-304 at 8dda2f2e) and StartFailed with its
// put-back of the stop note (:762-829): the checks before a review agent starts, its tries, and what a
// failed try leaves. The review-agent entry (cmd/swarm) runs it, filling StartDeps from the packages each
// func names.

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startretry"
	"github.com/redscaresu/swarm-dev/internal/story"
)

// The paths a start reads and writes, from the board's and the project's folders.
const (
	startStories = "/stories/"
	startReviews = "/.swarm/reviews/"
	startBriefs  = "/.swarm/briefs/"
	startMD      = ".md"
	startPrev    = ".prev"
	startHead    = ".head"
	startStop    = ".stop.md"
)

// The names a start gives: its agent's prefix, the command it is, and its events.
const (
	startAgent      = "review-"
	startCommand    = "review-agent"
	startEventTry   = "review-agent:try"
	startKeyStatus  = "status"
	startKeyEpic    = "epic"
	startReady      = "ready"
	startUsage      = " (swarm.sh review-agent <slug> <PR URL>)"
	startNap        = 3 // the seconds between a try that ran nothing and the next, before the scale: bash's `nap 3`
	startDie        = "swarm: "
	startStateIdle  = "idle"
	startStateAuth  = "auth"
	startStateRun   = "running"
	startStateNoAns = "unlisted"
)

var (
	startTryRe  = regexp.MustCompile(`^[1-9][0-9]*$`)
	startSlugRe = regexp.MustCompile(`^[a-z0-9-]+$`)
	startPRRe   = regexp.MustCompile(`^https://[^[:space:]]+/pull/[0-9]+$`)
)

// StartFailedDeps is what StartFailed reads and runs through. FM reads the board (its Board is BOARD)
// and its Store the project's files under its ProjectDir.
type StartFailedDeps struct {
	FM frontmatter.Reader
	// AgentPane is agent_field <name> pane_id: "" for none, and when herdr's list fails.
	AgentPane func(name string) string
	// Listed is true when `herdr agent list` succeeds.
	Listed func() bool
	// ReadState is read_state <name> (agentnames.ReadState), unknown when it cannot be read.
	ReadState func(name string) string
	// TabPane is tab_pane <tab> <pane-name> (startretry.TabPane).
	TabPane func(tab, paneName string) string
	// Took is session_took <name> 0 <line> logonly: true when the session's log has line as a prompt.
	Took func(name, line string) bool
	// LoginExpired is login_expired <name> (sessions' LoginExpired).
	LoginExpired func(name string) bool
	// Close closes pane alone, through closepanes' ClosePane, or else herdr's pane close, and logs its
	// pane-closed line (closepanes' PaneClosed) for name and slug; false when the pane stays open.
	Close func(pane, name, slug string) bool
}

// StartDeps is what Start reads and runs through. Starts is STARTS_PER_REVIEW. Out and Err are bash's
// stdout and stderr. Each func is a step another package holds, named for the bash it stands in for and
// asked of the slug Start is given. An error one gives is its die line without "swarm: ", and Start
// returns it as it is.
type StartDeps struct {
	StartFailedDeps
	Starts   int
	Out, Err io.Writer

	// StartTry is SWARM_START_TRY, "" when unset, after which the variable is gone from the environment
	// the agent starts with.
	StartTry func() string
	// DoneWhen is story_items <story> 'Done when'.
	DoneWhen func(story string) (string, error)
	// AtHead is AtHead in ModeStart: the story's repo folder, its worktree and the PR's head.
	AtHead func() (src, wt, head string, err error)
	// Pass is review_pass <slug> <head>.
	Pass func(head string) bool
	// NameClash is name_clash review-agent review-<slug>.
	NameClash func() error
	// Trusted is require_trusted, Claude require_claude and FreeName free_agent_name.
	Trusted  func(wt string) error
	Claude   func() error
	FreeName func(name string) error
	// Base is base_for, and Round review_round <slug>.
	Base  func(src string) (string, error)
	Round func() (string, error)
	// Brief is the _review-brief entry over <slug> <pr> <base> <out> <head> <round>: the brief's text.
	Brief func(base, out, head, round string) (string, error)
	// Start is start_agent with OUTER_START_RETRY set: what it wrote on stderr, its die line included,
	// and its exit code. What it prints on stdout goes to stdout itself.
	Start func(start.Request) (stderr string, code int)
	// Event is record_event <command> <slug> <outcome>, which never fails.
	Event func(command, outcome string)
	// Nap is nap: seconds, scaled.
	Nap func(seconds float64) error
}

// StartFailure is one failed try, as Start hands it to StartFailed: the slug, whether
// this try moved the findings file aside, the start's stderr, the stop note's path, and the try as
// "N of M" ("" for none).
type StartFailure struct {
	Slug        string
	Moved       bool
	Err         string
	Stop, Tries string
}

// startRun is one Start as it goes.
type startRun struct {
	d                     StartDeps
	slug, pr, story, out  string
	src, wt, head, prompt string
	tab, name             string
	first                 int
}

// Start is review-agent <slug> <PR URL>: it starts review-<slug> on the story's PR in its worktree, or
// refuses, its error the die line without "swarm: ". In bash's order: SWARM_START_TRY read and checked;
// the slug, the URL, the story, no review-<slug> story, a Done when; the PR's head; a pass of that head
// on a story no longer ready; the name clash; an open review-<slug> with no findings file; then, past
// bash's, a story text changed since its build began; the trust, Claude and free-name checks; the base,
// the round and the brief; then the tries.
func Start(d StartDeps, slug, pr string) error {
	r := &startRun{d: d, slug: slug, pr: pr, story: d.FM.Board + startStories + slug + startMD,
		out: d.FM.ProjectDir + startReviews + slug + startMD, name: report.AgentName(startAgent + slug)}
	for _, step := range []func() error{r.args, r.checks, r.text, r.ready, r.brief, r.tries} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// args reads SWARM_START_TRY once and checks the arguments and the story.
func (r *startRun) args() error {
	try := cmp.Or(r.d.StartTry(), "1")
	n, err := strconv.Atoi(try)
	if !startTryRe.MatchString(try) || err != nil || n > r.d.Starts {
		return errors.New("review-agent: SWARM_START_TRY is '" + try + "', not a try from 1 to " + strconv.Itoa(r.d.Starts) +
			"; nothing was started")
	}
	r.first = n
	if !startSlugRe.MatchString(r.slug) {
		return errors.New("review-agent: bad slug '" + r.slug + "'" + startUsage)
	}
	if !startPRRe.MatchString(r.pr) {
		return errors.New("review-agent: '" + r.pr + "' is not a PR URL" + startUsage)
	}
	st := r.d.FM.Store
	if !st.IsFile(r.story) {
		return errors.New("no story " + r.story)
	}
	if st.IsFile(r.d.FM.Board + startStories + startAgent + r.slug + startMD) {
		return errors.New("review-agent: the board has a story named " + startAgent + r.slug +
			", whose builder's agent name would be the same; nothing was started")
	}
	items, err := r.d.DoneWhen(r.story)
	if err != nil {
		return err
	}
	if items == "" {
		return errors.New(r.slug + ": " + r.story + " has no **Done when** with an item under it")
	}
	return nil
}

// checks is the PR's head, the passed-head refusal, the name clash and the still-reviewing refusal.
func (r *startRun) checks() error {
	var err error
	if r.src, r.wt, r.head, err = r.d.AtHead(); err != nil {
		return err
	}
	// A status that cannot be read is not ready, as bash's [[ "$(fm ...)" ]] read it, after fm's die.
	status, err := r.fm(startKeyStatus)
	if err != nil {
		r.say(startDie + err.Error() + "\n")
	}
	if status != startReady && r.d.Pass(r.head) {
		return errors.New("review-agent: " + r.out + " is a pass of " + r.head + ", the PR's head, and " + r.slug +
			" is no longer ready, so its hand-off (review, then merge or the user's merge) has the PR; nothing was started: " +
			"a conductor starts nothing for this head, and the lead moves " + r.out + " aside first to review it again")
	}
	if err := r.d.NameClash(); err != nil {
		return err
	}
	if !r.d.FM.Store.IsFile(r.out) && r.d.AgentPane(r.name) != "" {
		return errors.New("review-agent: " + startAgent + r.slug + " is still reviewing (no " + r.out +
			" yet); nothing was started: it still has the PR, so a conductor starts nothing; the lead may wait for it with swarm.sh wait " +
			startAgent + r.slug + ", close it, then start the review again")
	}
	return nil
}

// text refuses a story whose text below its front matter is no longer what its build began from, by the
// hash that build wrote; a build that wrote none passes. It runs after checks, so a head that passed or
// is still under review keeps its own refusal, which wait --lead's no-review: line reads.
func (r *startRun) text() error {
	st, file := r.d.FM.Store, story.BuildTextFile(r.d.FM.ProjectDir, r.slug)
	built, err := st.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	text, err := st.ReadFile(r.story)
	if err != nil {
		return err
	}
	was, now := strings.TrimSpace(string(built)), story.BuildTextSum(text)
	if was == now {
		return nil
	}
	return fmt.Errorf("review-agent: the text of %s changed after its build began (sha256 %.12s then, %.12s now), so its builder never had what a review would hold it to; "+
		"nothing was started: build it again (swarm.sh close %s --drop, then swarm.sh story %s), or delete %s to keep the build and review it against the text as it is now",
		r.slug, was, now, r.slug, r.slug, file)
}

// ready is what start_agent would refuse on, before any file is touched.
func (r *startRun) ready() error {
	for _, check := range []func() error{func() error { return r.d.Trusted(r.wt) }, r.d.Claude,
		func() error { return r.d.FreeName(r.name) }} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

// brief writes the brief, and reads the story's tab: its epic's, or the slug's own.
func (r *startRun) brief() error {
	base, err := r.d.Base(r.src)
	if err != nil {
		return err
	}
	st := r.d.FM.Store
	r.prompt = r.d.FM.ProjectDir + startBriefs + startAgent + r.slug + startMD
	for _, dir := range []string{r.d.FM.ProjectDir + startReviews, r.d.FM.ProjectDir + startBriefs} {
		if err := st.MkdirAll(dir); err != nil {
			return err
		}
	}
	round, err := r.d.Round()
	if err != nil {
		return err
	}
	text, err := r.d.Brief(base, r.out, r.head, round)
	if err != nil {
		return err
	}
	if err := st.WriteFile(r.prompt, []byte(text)); err != nil {
		return err
	}
	epic, err := r.fm(startKeyEpic)
	r.tab = cmp.Or(epic, r.slug)
	return err
}

// tries starts the agent from the first try on. Each try is logged as it begins, then the findings file
// and the stop note go aside. A start drops both; a failed try is StartFailed's, which returns only for
// an unclear start whose agent runs (the stop note goes, the findings file stays aside). Its die ending
// (try N of M) is tried again after a nap while tries are left; any other, or the last try's, is the
// command's. The head goes in .head only for an agent this start leaves running.
func (r *startRun) tries() error {
	base := strings.TrimSuffix(r.out, startMD)
	stop := base + startStop
	if err := startRemove(r.d.FM.Store, base+startHead); err != nil {
		return err
	}
	// The role is a literal, as the roles tests (cmd/swarm/roles_check_test.go) read a start's.
	req := start.Request{Command: startCommand, Tab: r.tab, Name: startAgent + r.slug, Cwd: r.wt, Role: "review",
		PromptFile: r.prompt, OuterRetry: true, ClaudeChecked: true}
	for try := r.first; ; try++ {
		tries := strconv.Itoa(try) + " of " + strconv.Itoa(r.d.Starts)
		r.d.Event(startEventTry, "(try "+tries+") started")
		moved, err := r.aside(stop)
		if err != nil {
			return err
		}
		said, code := r.d.Start(req)
		r.say(said)
		if code == 0 {
			if err := startRemove(r.d.FM.Store, r.out+startPrev); err != nil {
				return err
			}
			break
		}
		line, err := StartFailed(r.d.StartFailedDeps, StartFailure{Slug: r.slug, Moved: moved, Err: said, Stop: stop, Tries: tries})
		if err == nil {
			if line != "" {
				_, _ = io.WriteString(r.d.Out, line+"\n")
			}
			break
		}
		if try >= r.d.Starts || !strings.HasSuffix(err.Error(), " (try "+tries+")") {
			return err
		}
		r.say(startDie + err.Error() + "\n")
		r.d.Event(startCommand, err.Error())
		if err := r.d.Nap(startNap); err != nil {
			return err
		}
	}
	if err := startRemove(r.d.FM.Store, stop+startPrev); err != nil {
		return err
	}
	return r.d.FM.Store.WriteFile(base+startHead, []byte(r.head+"\n"))
}

// aside moves the findings file and the stop note to their .prev, saying whether the findings file went.
func (r *startRun) aside(stop string) (bool, error) {
	st, moved := r.d.FM.Store, false
	for _, f := range []string{r.out, stop} {
		if !st.IsFile(f) {
			continue
		}
		if err := st.Rename(f, f+startPrev); err != nil {
			return false, err
		}
		moved = moved || f == r.out
	}
	return moved, nil
}

func (r *startRun) fm(key string) (string, error) {
	out, _, err := r.d.FM.FM(r.story, key)
	return strings.TrimRight(string(out), "\n"), err
}

func (r *startRun) say(s string) {
	if s != "" {
		_, _ = io.WriteString(r.d.Err, s)
	}
}

// startRemove is rm -f: a file that is not there is no error.
func startRemove(st iface.Store, path string) error {
	if err := st.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// StartFailed runs after a try of review-<slug> failed with f.Err: it returns the
// line to print on stdout, and no error, only when the start was unclear (startretry.Unclear) and the
// agent runs: busy, waiting or herdr's working or blocked, or idle with its session log holding the
// brief's first line and no expired login. The findings file then stays aside. Otherwise its error is
// the die line, and each die first puts the stop note back (startFailedDie). An unclear start whose agent
// herdr cannot list, that took its brief and stopped on an expired login, or that reads any other
// state but none, gone or herdr: keeps the findings file aside and says what to do. In every other
// case it closes the pane (the agent's, else its tab's record for review-<slug>) through Close, puts
// back the findings file this try moved unless a quick agent's is there again, and ends
// " (try <Tries>)" when the start ran nothing (startretry.Retryable), the pane is closed and no
// findings file is there: a try to make again.
func StartFailed(d StartFailedDeps, f StartFailure) (string, error) {
	file := d.FM.ProjectDir + startReviews + f.Slug + startMD
	name := report.AgentName(startAgent + f.Slug)
	state, pane, err := startFailedState(d, f.Slug, name)
	if err != nil {
		return "", err
	}
	st := d.FM.Store
	kept := ""
	if st.IsFile(file + startPrev) {
		kept = "; the last review is kept aside in " + file + startPrev
	}
	unclear := startretry.Unclear(f.Err)
	if unclear && state == startStateIdle && d.Took(name, startFailedLine(st, d.FM.ProjectDir+startBriefs+startAgent+f.Slug+startMD)) {
		state = startStateRun
		if d.LoginExpired(name) {
			state = startStateAuth
		}
	}
	agent := startAgent + f.Slug
	if unclear {
		switch {
		case state == startStateNoAns:
			return "", startFailedDie(d, f.Stop, "review-agent: "+agent+"'s start was unclear and herdr could not list its agents, so its state is unknown"+
				kept+"; no head is on record. A conductor starts nothing; once herdr answers, the lead looks at it (herdr agent read "+name+
				") and, to review again, closes it and runs swarm.sh review-agent "+f.Slug+" <PR URL>")
		case state == "none" || state == "gone" || state == "herdr:":
			// nothing runs to have the brief
		case state == "busy" || state == startStateRun || strings.HasPrefix(state, "waiting") || state == "herdr:working" || state == "herdr:blocked":
			return "review-agent: " + agent + "'s start was unclear, but the agent is running" + kept +
				": it has the PR, so a conductor starts nothing; the lead may wait for it with swarm.sh wait " + agent, nil
		case state == startStateAuth:
			return "", startFailedDie(d, f.Stop, "review-agent: "+agent+" took its brief and stopped on an expired login"+kept+
				"; no head is on record. A conductor starts nothing: only the user's /login clears it, and then the lead closes it (herdr pane close "+
				pane+") and runs swarm.sh review-agent "+f.Slug+" <PR URL>")
		default:
			return "", startFailedDie(d, f.Stop, "review-agent: "+agent+"'s start was unclear: it reads "+state+" and may have its brief"+kept+
				"; no head is on record. A conductor starts nothing; the lead looks at it (herdr agent read "+name+
				") and, to review again, closes it (herdr pane close "+pane+") and runs swarm.sh review-agent "+f.Slug+" <PR URL>")
		}
	}
	tail, err := startFailedClose(d, f, state, pane, name)
	if err != nil {
		return "", err
	}
	return "", startFailedDie(d, f.Stop, "review-agent: "+agent+" did not start"+tail)
}

// startFailedState is the agent's state and pane: read_state's for a pane agent_field names; unlisted
// when herdr cannot list its agents; else none, and the pane its tab's record holds.
func startFailedState(d StartFailedDeps, slug, name string) (state, pane string, err error) {
	if pane = d.AgentPane(name); pane != "" {
		return d.ReadState(name), pane, nil
	}
	if !d.Listed() {
		return startStateNoAns, "", nil
	}
	epic, _, err := d.FM.FM(d.FM.Board+startStories+slug+startMD, startKeyEpic)
	if err != nil {
		return "", "", err
	}
	return "none", d.TabPane(cmp.Or(strings.TrimRight(string(epic), "\n"), slug), startAgent+slug), nil
}

// startFailedClose closes the pane and puts the findings file back: the die line's tail after
// "did not start".
// A put-back that fails is the error, as bash's mv under set -e ended it.
func startFailedClose(d StartFailedDeps, f StartFailure, state, pane, name string) (string, error) {
	st := d.FM.Store
	file := d.FM.ProjectDir + startReviews + f.Slug + startMD
	note, back, retry, left := "", "", "", false
	if pane != "" {
		note = " (its pane " + pane + " is closed)"
		if !d.Close(pane, name, f.Slug) {
			note, left = " (its pane "+pane+" could not be closed: close it by hand)", true
		}
	}
	// A findings file there now is a quick agent's: it ran, so this start is not tried again. Nor is one
	// whose pane is left open, which may still hold the agent's name.
	if f.Tries != "" && !left && !st.IsFile(file) {
		if class, ok := startretry.Retryable(f.Err, state); ok {
			retry = "; it ran nothing: " + class + " (try " + f.Tries + ")"
		}
	}
	if f.Moved && !st.IsFile(file) {
		if err := st.Rename(file+startPrev, file); err != nil {
			return "", err
		}
		back = "; " + file + " is put back"
	}
	if st.IsFile(file + startPrev) {
		back += "; the last review is kept aside in " + file + startPrev
	}
	return note + back + retry, nil
}

// startFailedDie puts the stop note back, unless stop is "" or a stop note is there
// again (the new agent's). The die line is the error.
func startFailedDie(d StartFailedDeps, stop, line string) error {
	st := d.FM.Store
	if stop != "" && st.IsFile(stop+startPrev) {
		if _, err := st.Stat(stop); errors.Is(err, fs.ErrNotExist) {
			if err := st.Rename(stop+startPrev, stop); err != nil {
				return err
			}
		}
	}
	return errors.New(line)
}

// startFailedLine is the brief's first line with a word on it, as awk 'NF { print; exit }' prints it
// without its newline: "" for a brief that cannot be read.
func startFailedLine(st iface.Store, path string) string {
	b, err := st.ReadFile(path)
	if err != nil {
		return ""
	}
	for l := range strings.SplitSeq(string(b), "\n") {
		if strings.Trim(l, " \t") != "" {
			return l
		}
	}
	return ""
}
