package main

// review_agent.go is the review-agent entry (marker bin/ported/review-agent), in place of bin/swarm.sh's
// review-agent arm and the bash start, --next and --recheck that bin/lib/build.sh held: its three forms
// run internal/reviewagent's Start, Next and Recheck over the frame, each step bash ran through its own
// binary_run run here in process. main still logs its events.tsv line, round= included (bin/swarm.sh's
// review-agent event arm).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/closepanes"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/reviewagent"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/startretry"
	"github.com/redscaresu/swarm-dev/internal/trust"
)

// The entry's name, its two flags, and the names it gives and reads.
const (
	reviewAgentEntry      = "review-agent"
	reviewAgentNext       = "--next"
	reviewAgentRecheck    = "--recheck"
	reviewAgentPrefix     = "review-"
	reviewAgentTryVar     = "SWARM_START_TRY"
	reviewAgentRecheckVar = "SWARM_RECHECK_CI_SECONDS"
	reviewAgentNoHerdr    = "not running inside a herdr pane (HERDR_ENV != 1)"
	reviewAgentDoneWhen   = "Done when"
	reviewAgentUnknown    = "unknown" // read_state's word when _read-state fails
	reviewAgentCIHead     = "head"    // ci_gate's mode --recheck runs
)

// reviewAgentHerdrBound bounds each herdr list and pane close the entry makes itself, where bash set none.
const reviewAgentHerdrBound = 10 * time.Second

// reviewAgentHost and reviewAgentRepo are the gh and git the forms read the PR and the worktree through,
// each run in a process group of its own that a timeout kills whole, as bash's within killed one: a
// fetch's ssh, or the real gh under the gh shim, never runs on past its bound.
var (
	reviewAgentHost iface.CodeHost = gh.Host{Group: true}
	reviewAgentRepo iface.Repo     = git.Repo{Group: true}
)

// The handled section's lines, as review.RecheckHandled gives them: none, or after its carried line.
const reviewAgentHandledNone = "None."

func init() {
	register(reviewAgentEntry, entry{needsFrame: true, run: func(c *call) int { return reviewAgentRun(c, os.Environ()) }})
}

// reviewAgentExit is a step that said its own words, as a binary_run bash ran under set -e did: the
// command exits code with nothing more said.
type reviewAgentExit struct{ code int }

func (e reviewAgentExit) Error() string { return "exit " + strconv.Itoa(e.code) }

// reviewAgentRun is `review-agent <slug> <PR URL>`, `review-agent --next <slug> <PR URL>` and
// `review-agent --recheck <slug> <PR URL> <old head> <file:line>...`, as the bash arm read them: it dies
// with require_herdr's words before all three, then runs reviewagent's Start, Next or Recheck over the
// frame (reviewAgentWire). A refusal is a die, whose first line main logs; a step that said its own
// words exits with its code.
func reviewAgentRun(c *call, environ []string) int {
	env := agentEnvMap(environ)
	if env[agentHerdrEnv] != "1" {
		return c.die(1, reviewAgentNoHerdr)
	}
	// From a background job (wait --lead's restart), every program it starts holds SIGQUIT ignored too, as bash's did.
	signalsJobQuit()
	w, err := newReviewAgentWire(c, env, environ)
	if err != nil {
		return c.die(exitUsage, reviewAgentEntry+": "+err.Error())
	}
	a := make([]string, 4)
	copy(a, c.args)
	switch a[0] {
	case reviewAgentNext:
		out, err := reviewagent.Next(w.deps(), a[1], a[2])
		return w.end(out, err)
	case reviewAgentRecheck:
		var points []string
		if len(c.args) > len(a) {
			points = c.args[len(a):]
		}
		out, err := reviewagent.Recheck(w.deps(), a[1], a[2], a[3], points)
		return w.end(out, err)
	}
	return w.end("", reviewagent.Start(w.startDeps(a[0], a[1]), a[0], a[1]))
}

// reviewAgentWire is what the forms' steps read: the call, swarm.sh's environment (the agent's, less
// SWARM_START_TRY), and the frame's readers and numbers.
type reviewAgentWire struct {
	c       *call
	env     map[string]string
	environ []string
	fm      frontmatter.Reader
	log     *events.Appender
	state   string
	nameMax int
	starts  int
	holder  string
}

// newReviewAgentWire reads the frame's fields the forms need; one it cannot read is the error.
func newReviewAgentWire(c *call, env map[string]string, environ []string) (*reviewAgentWire, error) {
	w := &reviewAgentWire{c: c, env: env, fm: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		log: events.New(c.store, c.frame.project, c.frame.home, c.stderr), holder: strings.Join(append([]string{reviewAgentEntry}, c.args...), " ")}
	for _, kv := range environ {
		if !strings.HasPrefix(kv, reviewAgentTryVar+"=") {
			w.environ = append(w.environ, kv)
		}
	}
	var err error
	if w.state, err = c.frame.stateDir(); err != nil {
		return nil, err
	}
	if w.starts, err = c.frame.startsPerReview(); err != nil {
		return nil, err
	}
	if w.nameMax, err = strconv.Atoi(c.frame.agentNameMax); err != nil || w.nameMax < 0 {
		return nil, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	return w, nil
}

// end prints out and ends the run on err: a Refusal or any other error is a die, a reviewAgentExit its code.
func (w *reviewAgentWire) end(out string, err error) int {
	_, _ = io.WriteString(w.c.stdout, out) // as bash's echo, a stdout that fails changes no exit
	var exit reviewAgentExit
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.code
	}
	return w.c.die(1, err.Error())
}

// sub is the call for an entry bash ran through its own binary_run: its arguments and streams, no stdin,
// and the die and fields files only where bash ran it at the command's own level (die), not in a $( ),
// a pipe or a subshell.
func (w *reviewAgentWire) sub(stdout, stderr io.Writer, die bool, args ...string) *call {
	s := *w.c
	s.args, s.stdin, s.stdout, s.stderr = args, nil, stdout, stderr
	if !die {
		s.frame.dieFile, s.frame.fieldsFile = "", ""
	}
	return &s
}

// deps is reviewagent.Deps over the frame, for AtHead, Next and Recheck.
func (w *reviewAgentWire) deps() reviewagent.Deps {
	c := w.c
	return reviewagent.Deps{Store: c.store, Host: reviewAgentHost, Repo: reviewAgentRepo, Project: c.frame.project, Board: c.frame.board,
		PaneID: w.env[startcheckPaneVar], RecheckSeconds: w.env[reviewAgentRecheckVar], Stderr: c.stderr,
		RepoDir:    w.repoDir,
		BaseMerged: func(slug, sha string) bool { return eventreads.BaseMerged(c.store, c.frame.eventsLog, slug, sha) },
		Record:     w.record,
		ReviewPane: func(slug string) string { return w.agentPane(reviewAgentPrefix + slug) },
		HerdrLists: w.listed,
		Rounds:     func(slug string) (int, int) { return review.Rounds(c.store, c.frame.eventsLog, slug) },
		Base: func(src string) (string, bool) {
			b, code := w.base(src)
			return b, code == 0
		},
		RoundLine:  func(round int) string { return strings.TrimSuffix(w.rule("round-line", strconv.Itoa(round)), "\n") },
		DroppedCmd: func(pr, head, on string) string { return w.rule("dropped-lines-cmd", pr, head, on) },
		Pass:       w.pass, Named: w.named, Hunks: w.hunks, Handled: w.handled, CI: w.ci}
}

// startDeps is reviewagent.StartDeps over the frame, for the start of review-<slug> on pr.
func (w *reviewAgentWire) startDeps(slug, pr string) reviewagent.StartDeps {
	c := w.c
	failed := reviewagent.StartFailedDeps{FM: w.fm, AgentPane: w.agentPane, Listed: w.listed, ReadState: w.readState,
		TabPane: func(tab, name string) string { return startretry.TabPane(c.store, herdr.Runner{}, w.state, tab, name) },
		Took:    w.took, LoginExpired: w.loginExpired, Close: w.close}
	return reviewagent.StartDeps{StartFailedDeps: failed, Starts: w.starts, Out: c.stdout, Err: c.stderr,
		StartTry: w.startTry, DoneWhen: w.doneWhen,
		AtHead: func() (string, string, string, error) {
			h, err := reviewagent.AtHead(w.deps(), slug, pr, reviewagent.ModeStart)
			return h.Src, h.Worktree, h.Head, err
		},
		Pass:      func(head string) bool { return w.pass(slug, head, "") },
		NameClash: func() error { return w.nameClash(slug) },
		Trusted:   w.trusted,
		Claude:    func() error { return startcheck.RequireClaude(herdr.Runner{}, "", w.env[startcheckPaneVar]) },
		FreeName:  w.freeName,
		// `base="$(base_for <src>)"` under set -e: _base's die said, the command exits with its code.
		Base: func(src string) (string, error) {
			b, code := w.base(src)
			if code != 0 {
				return "", reviewAgentExit{code}
			}
			return b, nil
		},
		Round: func() (string, error) { return strconv.Itoa(review.Round(c.store, c.frame.eventsLog, slug)), nil },
		Brief: func(on, out, head, round string) (string, error) { return w.brief(slug, pr, on, out, head, round) },
		Start: w.start,
		// record_event: a log that cannot be written fails nothing.
		Event: func(command, outcome string) { _ = w.log.Append(clock.Real(), command, slug, outcome) },
		Nap:   reviewAgentNap}
}

// reviewAgentNap is nap <seconds>: sleep from PATH for the seconds scaled, as "%.3f" prints them, as
// bash's `sleep "$(scaled N)"` ran it, so a test's stub sleep sees each nap between tries.
func reviewAgentNap(seconds float64) error {
	d, err := clock.Scaled(seconds)
	if err != nil {
		return err
	}
	return herdr.Runner{}.Sleep(context.Background(), strconv.FormatFloat(d.Seconds(), 'f', 3, 64))
}

// repoDir is `repo_dir "$(fm <story> repo)"`: the story's repo folder, or with ok false why not. An fm
// that fails says so and reads as no repo: the project.
func (w *reviewAgentWire) repoDir(slug string) (string, bool) {
	repo, _, err := w.fm.FM(w.c.frame.board+"/stories/"+slug+".md", "repo")
	if err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, "swarm: "+err.Error())
	}
	dir, err := base.RepoDir(w.c.store, w.c.frame.project, w.c.frame.setting(reposDirKey), strings.TrimRight(string(repo), "\n"))
	if err != nil {
		return err.Error(), false
	}
	return dir, true
}

// record is `$(binary_run _unreviewed record <slug> <origin> <PR URL> <undone>)`: its line and exit.
func (w *reviewAgentWire) record(slug, origin, pr, undone string) (string, int) {
	var out bytes.Buffer
	rc := unreviewed(w.sub(&out, w.c.stderr, false, unreviewedRecord, slug, origin, pr, undone), reviewAgentHost)
	return out.String(), rc
}

// agentPane is agent_field <name> pane_id: the pane of this project's agent under name, cut as
// agent_name cuts it, read from herdr's list whatever herdr exits; "" for none.
func (w *reviewAgentWire) agentPane(name string) string {
	list, _ := herdr.Runner{}.Agents(reviewAgentHerdrBound)
	pane, _ := agentnames.Field(list, agentnames.OwnPanes(w.c.store, w.state),
		agentnames.Query{Name: agentnames.Cut(name, w.nameMax), Field: agentnames.FieldPane})
	return pane
}

// listed is `herdr agent list >/dev/null 2>&1` exiting 0.
func (w *reviewAgentWire) listed() bool {
	_, err := herdr.Runner{}.Agents(reviewAgentHerdrBound)
	return err == nil
}

// base is `$(base_for <src>)`: _base's output and exit, its die said on stderr.
func (w *reviewAgentWire) base(src string) (string, int) {
	var out bytes.Buffer
	code := baseByDir(w.sub(&out, w.c.stderr, false, src), reviewAgentRepo)
	return strings.TrimRight(out.String(), "\n"), code
}

// rule is `binary_run _rule <name> <args>...`'s text.
func (w *reviewAgentWire) rule(name string, args ...string) string {
	var out bytes.Buffer
	ruleEntry(w.sub(&out, w.c.stderr, false, append([]string{name}, args...)...))
	return out.String()
}

// pass is review_pass <slug> <head> [file]: file, or the story's findings file when it is "", is a pass of head.
func (w *reviewAgentWire) pass(slug, head, file string) bool {
	if file == "" {
		file = reviewPassFile(w.c, slug, reviewPassItemExt)
	}
	return review.Pass(reviewPassRead(w.c, file), head, reviewPassBases(w.c, slug))
}

// named is internal/review's RecheckNamed over file.
func (w *reviewAgentWire) named(file, worktree string, points []string) (string, bool) {
	why := review.RecheckNamed([]byte(reviewPassRead(w.c, file)), file, worktree, points)
	return why, why == ""
}

// hunks is --recheck's diff rule: internal/review's RecheckHunks over git's diff of old..head in worktree. A
// git that could not start, failed or ran past its bound refuses, whatever part of the diff it printed,
// as bash's pipefail refused it: a prefix of the diff can name only the points and hide the rest.
func (w *reviewAgentWire) hunks(worktree, old, head string, points []string) (string, bool) {
	return reviewAgentHunks(reviewAgentRepo, worktree, old, head, points)
}

// reviewAgentHunks is hunks over repo.
func reviewAgentHunks(repo iface.Repo, worktree, old, head string, points []string) (string, bool) {
	r, err := repo.Run(iface.GitCall{Dir: worktree, Bound: reviewagent.GitBound, Args: []string{"-c", "core.quotePath=false",
		"diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", old, head}})
	why := review.RecheckHunks([]byte(r.Stdout), points)
	switch {
	case why != "":
		return why, false
	case err != nil:
		return "could not be read: git diff did not start (" + err.Error() + ")", false
	case r.TimedOut:
		return "could not be read: git diff ran past " + reviewagent.GitBound.String(), false
	case r.Code != 0:
		return "could not be read: git diff failed (exit " + strconv.Itoa(r.Code) + ")", false
	}
	return "", true
}

// handled is the round file's ## Handled by the review agent lines that are not blank or none.
func (w *reviewAgentWire) handled(file string) string {
	carried := review.RecheckHandled([]byte(reviewPassRead(w.c, file)), "")
	if carried == reviewAgentHandledNone {
		return ""
	}
	_, lines, _ := strings.Cut(carried, "\n")
	return lines
}

// ci is `ci_gate head <repo> <head> <base> <number> <changed>` under ctx, its stdout and stderr together.
func (w *reviewAgentWire) ci(ctx context.Context, repo, head, on, number, changed string) (string, int) {
	var out bytes.Buffer
	d := ciGateDeps(w.c)
	d.Host, d.Context, d.Stdout, d.Stderr = reviewAgentHost, ctx, &out, &out
	rc := merge.CIGate(d, []string{reviewAgentCIHead, repo, head, on, number, changed})
	return out.String(), rc
}

// readState is read_state <name>: agentnames.ReadState's word, unknown when the frame cannot be read.
func (w *reviewAgentWire) readState(name string) string {
	d, err := freeNameDeps(w.c)
	if err != nil {
		return reviewAgentUnknown
	}
	return agentnames.ReadState(d, name)
}

// took is session_took <name> 0 <line> logonly.
func (w *reviewAgentWire) took(name, line string) bool {
	f := w.c.frame
	return sessionTookFor(w.c, sessionTookAsk{agents: f.agentsLog, name: name, projects: f.claudeProjects, mark: "0", line: line}, nil)
}

// loginExpired is login_expired <name>.
func (w *reviewAgentWire) loginExpired(name string) bool {
	f := w.c.frame
	return loginExpired(w.sub(io.Discard, w.c.stderr, false, f.agentsLog, name, f.claudeProjects)) == 0
}

// close is StartFailed's close of pane: close_pane alone, so events.tsv has its pane-closed line;
// a pane no tab record has closes through herdr, logged the same way. False when the pane stays open.
func (w *reviewAgentWire) close(pane, name, slug string) bool {
	switch runClosePane(w.sub(io.Discard, io.Discard, false, pane, name, "", closePanesAlone)) {
	case closepanes.ExitClosed:
		return true
	case closepanes.ExitNoRecord:
		if _, _, err := (herdr.Runner{}).PaneClose(pane, reviewAgentHerdrBound); err != nil {
			return false
		}
		runPaneClosed(w.sub(w.c.stdout, w.c.stderr, false, pane, name, "", slug))
		return true
	}
	return false
}

// startTry is SWARM_START_TRY. The agent never inherits it: its environment is w.environ, which leaves
// it out, as bash's unset did.
func (w *reviewAgentWire) startTry() string { return w.env[reviewAgentTryVar] }

// doneWhen is `$(story_items <story> 'Done when')`.
func (w *reviewAgentWire) doneWhen(story string) (string, error) {
	var out bytes.Buffer
	storyReadersItems(w.sub(&out, w.c.stderr, false, story, reviewAgentDoneWhen))
	return strings.TrimRight(out.String(), "\n"), nil
}

// nameClash is name_clash review-agent review-<slug>, over one read of herdr's list (none when it fails).
func (w *reviewAgentWire) nameClash(slug string) error {
	list, _ := herdr.Runner{}.Agents(freeNameWait)
	s := agentnames.Start{Command: reviewAgentEntry, Name: reviewAgentPrefix + slug, Max: w.nameMax}
	if line := agentnamesClashLine(w.c, w.state, s, list); line != "" {
		return errors.New(line)
	}
	return nil
}

// trusted is require_trusted <wt>, over the .claude.json the frame names.
func (w *reviewAgentWire) trusted(wt string) error {
	cfg, err := w.c.frame.claudeJSON()
	if err != nil {
		return err
	}
	return trust.Require(reviewAgentRepo, w.c.store, wt, cfg)
}

// freeName is free_agent_name <name>.
func (w *reviewAgentWire) freeName(name string) error {
	d, err := freeNameDeps(w.c)
	if err != nil {
		return err
	}
	return agentnames.FreeName(d, name)
}

// brief is the review brief bash wrote to <prompt>: _review-brief's text, at the command's own level, so its die
// is the command's; one that failed exits with its code. Before its green step goes the start's FAIL-line
// paragraph (reviewagent.FailLines), which _review-brief, reading no PR, never has.
func (w *reviewAgentWire) brief(slug, pr, on, out, head, round string) (string, error) {
	var text bytes.Buffer
	if code := reviewBriefCmd(w.sub(&text, w.c.stderr, true, slug, pr, on, out, head, round)); code != 0 {
		return "", reviewAgentExit{code}
	}
	return reviewagent.FailLinesInto(text.String(), reviewagent.FailLines(reviewAgentHost, pr, head)), nil
}

// start is start_agent in the review's frame, as the bash start ran it inside its tee: SWARM_CALL_LINE is
// this command's while it runs, so the agents.tsv lock's holder file and a clash refusal name it; the
// agent's environment never has it. It gives what the start said on stderr, its die line included, and
// its exit; its stdout is the command's.
func (w *reviewAgentWire) start(r start.Request) (string, int) {
	var said strings.Builder
	was := os.Getenv(stateCallLineVar)
	_ = os.Setenv(stateCallLineVar, w.holder) // a name and a value Go accepts, so it cannot fail
	defer func() { _ = os.Setenv(stateCallLineVar, was) }()
	code := agentStart(w.sub(w.c.stdout, &said, false), r, w.environ)
	return said.String(), code
}
