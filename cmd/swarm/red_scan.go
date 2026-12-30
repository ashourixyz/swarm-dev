package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/redscan"
)

// The paths under the project the red scan reads and writes, as bash named them: RED_HEADS, the tab
// records (STATE_DIR) and repo_name's memory of each origin's owner/name.
const (
	redScanHeads     = "/.swarm/red-heads.tsv"
	redScanState     = "/.swarm/state"
	redScanRepoNames = "/.swarm/repo-names"
)

// redScanLadderKey is the setting that turns the ladder on: any value but empty.
const redScanLadderKey = "escalate_ladder"

// redScanBound bounds each herdr, claude and git read the scan starts. bash bounded none of them on
// their own; wait-pr's within bounds the whole _review-red-scan run, and this keeps a hung read from
// holding a watch's poll for ever.
const redScanBound = 30 * time.Second

// redScanCounted is an entry's exit when the scan stepped the story up; redScanNot when it did not.
const (
	redScanCounted = 0
	redScanNot     = 1
)

// redScanOwnerName is an owner/name, as repo_name keeps it.
var redScanOwnerName = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

func init() {
	// wait-pr's red arm runs _review-red-scan in a swarm.sh of its own under within; the watch entry runs
	// the CI scan in process (redscan.Scan over redScanDeps), and
	// tests/diff_fixtures_red_scan.sh runs _ci-red-scan; bash's base_merged runs _base-merged, and the tests read _build-started.
	register("_review-red-scan", entry{needsFrame: true, run: redScanReview})
	register("_ci-red-scan", entry{needsFrame: true, run: redScanCI})
	register("_build-started", entry{needsFrame: true, run: redScanBuildStarted})
	register("_base-merged", entry{needsFrame: true, run: redScanBaseMerged})
}

// redScanReview is `_review-red-scan <owner/repo> <head> [<head branch>] [<pr>]`: redscan.Review over
// redScanDeps. It exits redScanCounted when the scan stepped the story up, else redScanNot.
func redScanReview(c *call) int {
	if len(c.args) < 2 || len(c.args) > 4 {
		return c.die(exitUsage, "_review-red-scan takes <owner/repo> <head> [<head branch>] [<pr>], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	a := append(slices.Clone(c.args), "", "")
	d, ok := redScanDeps(c, gh.Host{}, herdr.Runner{}, git.Repo{})
	if !ok {
		return redScanNot
	}
	return redScanExit(redscan.Review(c.readCtx(), d, a[0], a[1], a[2], a[3]))
}

// redScanCI is `_ci-red-scan <owner/repo> <head> <slug>`: redscan.Scan over redScanDeps, as a
// conductor's watch runs it on each poll. It exits redScanCounted when it stepped the story up.
func redScanCI(c *call) int {
	if len(c.args) != 3 {
		return c.die(exitUsage, "_ci-red-scan takes <owner/repo> <head> <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	d, ok := redScanDeps(c, gh.Host{}, herdr.Runner{}, git.Repo{})
	if !ok {
		return redScanNot
	}
	return redScanExit(redscan.Scan(c.readCtx(), d, c.args[0], c.args[1], c.args[2]))
}

// redScanBuildStarted is `_build-started <slug>`: eventreads.BuildStarted on its own line, empty with
// no build, exit 0.
func redScanBuildStarted(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_build-started takes <slug>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	name, ok := redScanAgentName(c, c.args[0])
	if !ok {
		return 1
	}
	if _, err := io.WriteString(c.stdout, eventreads.BuildStarted(c.store, c.frame.eventsLog, c.args[0], name)+"\n"); err != nil {
		return c.die(1, "_build-started: cannot print: "+err.Error())
	}
	return 0
}

// redScanBaseMerged is `_base-merged <slug> <sha>`: exit 0 when eventreads.BaseMerged finds <sha> a
// merge of the base into <slug>'s PR (any story's, for an empty <slug>), else 1. It prints nothing.
func redScanBaseMerged(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_base-merged takes <slug> <sha>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if eventreads.BaseMerged(c.store, c.frame.eventsLog, c.args[0], c.args[1]) {
		return 0
	}
	return 1
}

// redScanExit is the entry's exit for a scan that stepped up or did not.
func redScanExit(stepped bool) int {
	if stepped {
		return redScanCounted
	}
	return redScanNot
}

// redScanAgentName is agent_name: slug as herdr names its agent, cut at the frame's AGENT_NAME_MAX.
// ok is false, after a die line, when the frame's limit is no number.
func redScanAgentName(c *call, slug string) (string, bool) {
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil {
		c.die(1, "the frame's AGENT_NAME_MAX is not a number: '"+c.frame.agentNameMax+"'")
		return "", false
	}
	return agentnames.Cut(slug, limit), true
}

// redScanDeps is redscan.Deps for the call c over host, runner and repo: the wiring _review-red-scan
// and _ci-red-scan run, and that wait-pr's and watch's ports reuse. ci_gate's head mode runs in
// process; build_started and base_merged are eventreads'; the builder's pane, its state and the
// review pane read herdr's list, claude's sessions and the tab records as bash's agent_field,
// read_state and review_pane did; repo_slug is redScanRepoSlug; ladder_step is newLadderStep's, its
// step-up under c's context, and story_env runs through the bridge only for a story with an env: key.
// ok is false, after a die line, when the frame's AGENT_NAME_MAX or STEP_UP_BUSY is no number.
func redScanDeps(c *call, host iface.CodeHost, runner iface.AgentRunner, repo iface.Repo) (redscan.Deps, bool) {
	if _, ok := redScanAgentName(c, ""); !ok {
		return redscan.Deps{}, false
	}
	step, err := newLadderStep(c)
	if err != nil {
		c.die(1, "_ladder-step: "+err.Error())
		return redscan.Deps{}, false
	}
	name := func(s string) string { n, _ := redScanAgentName(c, s); return n }
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	return redscan.Deps{
		Host: host, Store: c.store, Now: clock.Real,
		RedHeads: c.frame.project + redScanHeads, Board: c.frame.board,
		Ladder: c.frame.setting(redScanLadderKey) != "", PaneID: os.Getenv("HERDR_PANE_ID"), Stderr: c.stderr,
		CIGate:       func(_ context.Context, r, h string) (string, int) { return redScanCIGate(c, host, r, h) },
		BuildStarted: func(slug string) string { return eventreads.BuildStarted(c.store, c.frame.eventsLog, slug, name(slug)) },
		BaseMerged:   func(slug, sha string) bool { return eventreads.BaseMerged(c.store, c.frame.eventsLog, slug, sha) },
		BuilderPane:  func(slug string) string { return redScanAgents(c, runner).pane(name(slug)) },
		ReadState:    func(slug string) string { return redScanReadState(c, runner, name(slug)) },
		ReviewPane:   func() string { return redScanReviewPane(c, runner, name) },
		StoryEnv: func(f string) bool {
			return redScanStoryEnv(fm, f, func() int { return c.swarm(io.Discard, "_story-env", f) })
		},
		LadderStep: func(slug, trigger string) int { return step(slug, trigger, "") },
		RepoSlug:   func(r string) (string, bool) { return redScanRepoSlug(c, host, repo, r) },
		Field: func(f, key string) string {
			out, _, _ := fm.FM(f, key)
			return strings.TrimRight(string(out), "\n")
		},
	}, true
}

// redScanCIGate is `ci_gate head <repo> <head> 2>/dev/null`, run in process as the _ci-gate entry
// runs it: its stdout and exit.
func redScanCIGate(c *call, host iface.CodeHost, repo, head string) (string, int) {
	var out bytes.Buffer
	d := ciGateDeps(c)
	d.Host, d.Stdout, d.Stderr = host, &out, io.Discard
	rc := merge.CIGate(d, []string{"head", repo, head})
	return out.String(), rc
}

// redScanAgents is one read of herdr's agent list, as agent_field and list_field read it: this
// project's agents, those in a pane its tab records name. A list herdr did not give has no agents.
func redScanAgents(c *call, runner iface.AgentRunner) *leadStuckList {
	list, err := runner.Agents(redScanBound)
	if err != nil {
		list = nil
	}
	return &leadStuckList{list: list, own: stallsRead{c: c}.ownPanes}
}

// redScanReadState is read_state <name>: session_state's word for the agent's Claude session, from
// one claude agents --json read (none when it failed), or `herdr:<herdr's status>` for an agent with
// no session recorded, from a fresh read of herdr's list.
func redScanReadState(c *call, runner iface.AgentRunner, name string) string {
	ctx, cancel := context.WithTimeout(c.readCtx(), redScanBound)
	defer cancel()
	claude, err := runner.ClaudeAgents(ctx)
	if err != nil {
		claude = nil
	}
	s := leadStuckSession(c, name, string(claude))
	if s != sessionHerdr {
		return s
	}
	return "herdr:" + redScanAgents(c, runner).status(name)
}

// redScanReviewPane is review_pane over one read of herdr's agent list, which bash read before it
// looked at anything else: <slug> when the pane running this (HERDR_PANE_ID) is review-<slug>'s by exact
// record (paneagent's Name), else "".
func redScanReviewPane(c *call, runner iface.AgentRunner, name func(string) string) string {
	list, err := runner.Agents(redScanBound)
	if err != nil {
		list = nil
	}
	p := redScanPane(c, os.Getenv("HERDR_PANE_ID"), name)
	return strings.TrimPrefix(p.Name(paneagent.Review, func() []byte { return list }), "review-")
}

// redScanPane is the pane id and the project's records of it, with name agent_name. A note's sender
// (tell.go) is read from it too.
func redScanPane(c *call, id string, name func(string) string) paneagent.Pane {
	return paneagent.Pane{Store: c.store, ID: id, State: c.frame.project + redScanState, AgentsLog: c.frame.agentsLog,
		Conductors: agentnamesConductors(c), Cut: name}
}

// redScanStoryEnv is `story_env <file> >/dev/null` as the review scan reads it. A story whose front
// matter has no env: key has no names, which story_env always passes, so the bridge runs only for a
// story that has one (or whose key cannot be read); its exit 0 passes.
func redScanStoryEnv(fm frontmatter.Reader, file string, bridge func() int) bool {
	if _, printed, err := fm.GetFM(file, "env"); err == nil && !printed {
		return true
	}
	return bridge() == 0
}

// redScanRepoSlug is repo_slug <name>: the repo's owner/name, from its clone's origin. A name repo_name
// keeps for that origin URL is given with no gh read; else gh repo view names it, and the name is
// kept. With ok false, out says why: there is no such repo, or no GitHub origin for it.
func redScanRepoSlug(c *call, host iface.CodeHost, repo iface.Repo, name string) (out string, ok bool) {
	src, err := base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
	if err != nil {
		return "watch " + name + ": " + err.Error(), false
	}
	origin := redScanOrigin(repo, src)
	if own := redScanKept(c, origin); own != "" {
		return own, true
	}
	ctx, cancel := context.WithTimeout(c.readCtx(), redScanBound)
	defer cancel()
	r := host.Run(ctx, redScanView(origin)...)
	if r.Exit != 0 {
		return "no GitHub origin for " + src, false
	}
	own := strings.TrimRight(string(r.Stdout), "\n")
	redScanKeep(c, origin, own)
	return own, true
}

// redScanOrigin is the origin URL of the clone at src, "" when git gives none.
func redScanOrigin(repo iface.Repo, src string) string {
	got, err := repo.Run(iface.GitCall{Dir: src, Bound: redScanBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return ""
	}
	return strings.TrimRight(got.Stdout, "\n")
}

// redScanView is gh's arguments for the owner/name of the repo at origin.
func redScanView(origin string) []string {
	return []string{"repo", "view", origin, "--json", "nameWithOwner", "-q", ".nameWithOwner"}
}

// redScanKept is `repo_name get <origin>`: the last owner/name the memory keeps for origin, "" with
// none. A last line with no newline is still being written, and read -r never reads it.
func redScanKept(c *call, origin string) string {
	if origin == "" || strings.ContainsAny(origin, " \t\n\v\f\r") {
		return ""
	}
	data, err := c.store.ReadFile(c.frame.project + redScanRepoNames)
	if err != nil {
		return ""
	}
	data = data[:bytes.LastIndexByte(data, '\n')+1]
	got := ""
	for l := range strings.SplitSeq(string(data), "\n") {
		// read -r url own: a third word stays in own, which then is no owner/name.
		if f := strings.Fields(l); len(f) == 2 && f[0] == origin && redScanOwnerName.MatchString(f[1]) {
			got = f[1]
		}
	}
	return got
}

// redScanKeep is `repo_name put <origin> <own>`: one line added to the memory, when origin has no
// blank, own is an owner/name and .swarm is there. A line that cannot be written is lost.
func redScanKeep(c *call, origin, own string) {
	f := c.frame.project + redScanRepoNames
	if origin == "" || strings.ContainsAny(origin, " \t\n\v\f\r") || !redScanOwnerName.MatchString(own) {
		return
	}
	if info, err := c.store.Stat(f[:strings.LastIndex(f, "/")]); err != nil || !info.IsDir() {
		return
	}
	_ = c.store.AppendLine(f, origin+" "+own)
}
