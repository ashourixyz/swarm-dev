// This file is restart_build (bin/lib/lifecycle.sh:424-491 at c9ad92228) and manual_marked (:1693-1698):
// swarm.sh restart's refusals in the bash's order, word for word, its choice of a resumed session or a
// fresh builder, and its check mode (upgrade_one's). The restart and _restart-check entries
// (cmd/swarm/restart.go) run it.

package restart

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/closebuild"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/panes"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The story's keys restart reads, the values it tests, and the paths and words its lines name.
const (
	restartDie       = "restart: "
	restartLine      = "swarm: "
	restartNothing   = "; nothing was started"
	restartStories   = "/stories/"
	restartMD        = ".md"
	restartBranch    = "story/"
	restartReady     = "ready"
	restartClaude    = "claude"
	restartNoSession = "-"
	restartBriefs    = "/.swarm/briefs/"
	restartMarker    = ".step-up"
	restartArgv      = ".argv"
	restartOpen      = "OPEN"
	restartKeyState  = "state"
	restartKeyURL    = "url"
)

// restartGitBound bounds each git read of the worktree, which bash gave no bound.
const restartGitBound = 30 * time.Second

// restartGitSteps are the files in a worktree's git dir that a git step left unfinished leaves, in the
// bash's order.
var restartGitSteps = []string{"index.lock", "MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD"}

// restartSlug is the slug restart takes: ^[a-z0-9-]+$.
var restartSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// Deps is what Restart and Check read and run. FM reads the board (its Board and ProjectDir are BOARD and
// PROJECT_DIR), and its Store every other file. Kinds is AGENT_KINDS and NameMax AGENT_NAME_MAX;
// EventsLog is EVENTS_LOG as the hold's die names it, HoldExit the exit `_hold --why` gives for holds it
// cannot read; AgentsLog, ResumeDir and LeadManual are AGENTS_LOG, RESUME_DIR and LEAD_MANUAL. Wait is
// ReadWait's text, which the lines name, and Bound within's reading of it, which bounds List and PRs.
// Stderr takes what bash's nested front-matter reads said on stderr.
type Deps struct {
	FM                               frontmatter.Reader
	ReposDir, Kinds                  string
	NameMax                          int
	EventsLog                        string
	HoldExit                         int
	AgentsLog, ResumeDir, LeadManual string
	Wait                             string
	Bound                            time.Duration
	Repo                             iface.Repo
	Stderr                           io.Writer

	Lock     func() bool                                                 // step_lock on ladder.LockDir, tried once
	Unlock   func()                                                      // its rm -rf
	List     func(ctx context.Context) ([]byte, error)                   // herdr agent list
	PRs      func(ctx context.Context, src, slug string) ([]byte, error) // origin's URL in src, then gh pr list --head story/<slug> --state all --json state,url,autoMergeRequest
	StoryEnv func(story string) ([]string, error)                        // story_env: its error is the die line
	Took     func(session string) bool                                   // restart_took
	Ready    func(slug, src, role string) error                          // restart_fresh_ready (FreshReady)
	Resume   func(ctx context.Context, r StartResumed) error             // restart_resume (Resume)
	Fresh    func(ctx context.Context, f StartFresh, pr string) error    // restart_fresh (Fresh); pr is STEP_PR, the open PR or ""
	Record   func(kind, target, outcome string)                          // record_event
	Out      func(line string)
}

// ReadWait is the wait restart's reads take, as bash spells it: setting (restart's read-wait setting,
// which the wiring reads from the environment) unless it is empty, else herdrListWait (HERDR_LIST_WAIT).
func ReadWait(setting string, herdrListWait int) string {
	if setting != "" {
		return setting
	}
	return strconv.Itoa(herdrListWait)
}

// ManualMarked is manual_marked: name's mark under leadManual names session, a non-empty one. A mark of
// an earlier session (a step-up or restart since started another) is not its state.
func ManualMarked(st iface.Store, leadManual, name, session string) bool {
	p := leadManual + "/" + name
	if !st.IsFile(p) {
		return false
	}
	data, err := st.ReadFile(p)
	s := strings.TrimRight(string(data), "\n")
	return err == nil && s != "" && s == session
}

// restartBuilder is the story's build as the refusals read it: its file, repo, worktree, agent name,
// the newest agents.tsv line's role, kind, model and session, its open PR and its env: names.
type restartBuilder struct {
	f, src, wt, name           string
	role, kind, model, session string
	pr                         string
	names                      []string
}

// Restart is restart_build <slug>: every refusal in the bash's order, with nothing started, then the
// builder's Claude session reopened (Resume) when it can be, else a fresh builder (Fresh), and its
// manual mark dropped. Its error is the die line without "swarm: ". The lock is freed on every return
// once taken, a stop's included (the context's cause, from a start).
func Restart(ctx context.Context, d Deps, slug string) error {
	return d.run(ctx, slug, false)
}

// Check is restart_build <slug> check, upgrade_one's: the refusals but herdr's list, which it never
// reads (the builder is still in its pane), then FreshReady's (Ready), and nothing started.
func Check(ctx context.Context, d Deps, slug string) error {
	return d.run(ctx, slug, true)
}

// run is Restart, or Check when check is true.
func (d Deps) run(ctx context.Context, slug string, check bool) error {
	f := d.FM.Board + restartStories + slug + restartMD
	if !restartSlug.MatchString(slug) || !d.FM.Store.IsFile(f) {
		return errors.New(restartDie + "no story " + f + " (swarm.sh restart <slug>)")
	}
	if !d.Lock() {
		return errors.New(restartDie + "a step-up, restart or top-rung hold of " + slug + " is running (it holds " +
			ladder.LockDir(d.FM.ProjectDir, slug) + ")" + restartNothing)
	}
	defer d.Unlock()
	b, err := d.builder(ctx, slug, f, check)
	if err != nil {
		return err
	}
	if check {
		return d.Ready(slug, b.src, b.role)
	}
	if err := d.start(ctx, slug, b); err != nil {
		return err
	}
	_ = d.FM.Store.Remove(d.LeadManual + "/" + b.name) // rm -f: a mark that is not there is no failure
	return nil
}

// builder runs the refusals in turn: the story's, its worktree's, herdr's list (but in check), the
// agents.tsv line, the PRs, and story_env.
func (d Deps) builder(ctx context.Context, slug, f string, check bool) (restartBuilder, error) {
	b := restartBuilder{f: f, name: agentnames.Cut(slug, d.NameMax)}
	steps := []func() error{
		func() error { return d.story(slug, f) },
		func() (err error) { b.src, b.wt, err = d.worktree(slug, f); return err },
		func() error {
			if check {
				return nil
			}
			return d.listed(ctx, slug, b.name)
		},
		func() error { return d.agentLine(slug, &b) },
		func() (err error) { b.pr, err = d.prs(ctx, slug, b.src); return err },
		func() (err error) { b.names, err = d.StoryEnv(f); return err },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return restartBuilder{}, err
		}
	}
	return b, nil
}

// story is the story's refusals: not ready, a kind the lead runs, held_for:, held_by:, the lead's hold
// (or holds that cannot be read), and a step-up waiting to start.
func (d Deps) story(slug, f string) error {
	if d.fm(f, "status") != restartReady {
		return errors.New(restartDie + slug + " is not status: ready" + restartNothing)
	}
	if kind := d.fm(f, "kind"); !closebuild.AgentKind(d.Kinds, kind) {
		return errors.New(restartDie + slug + " is kind: " + kind + ", which the lead runs, not an agent (an escalated story is too)" + restartNothing)
	}
	if v := d.value(d.FM.GetFM(f, "held_for")); v != "" {
		return errors.New(restartDie + slug + " is held for the lead (held_for: " + v + "): reset or drop it" + restartNothing)
	}
	if d.value(d.FM.GetFM(f, "held_by")) != "" {
		return errors.New(restartDie + slug + " is held until its parents merge (held_by:), and is reviewed again, never built again" + restartNothing)
	}
	if err := d.leadHold(slug); err != nil {
		return err
	}
	if _, err := d.FM.Store.Stat(d.FM.ProjectDir + restartBriefs + slug + restartMarker); err == nil {
		return errors.New(restartDie + slug + " has a step-up waiting to start (.swarm/briefs/" + slug +
			".step-up): run swarm.sh step-up --resume " + slug + " instead" + restartNothing)
	}
	return nil
}

// leadHold is `under_lead_hold <slug> restart`'s refusal: the lead's hold on slug, or holds that cannot be
// read (a missing log holds none, as _hold --why reads it), which dies as under_lead_hold dies.
func (d Deps) leadHold(slug string) error {
	data, err := d.FM.Store.ReadFile(d.FM.ProjectDir + "/" + events.LogFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New(restartDie + "the lead's holds in " + d.EventsLog + " could not be read (exit " + strconv.Itoa(d.HoldExit) +
			"), so whether " + slug + " is held is not known; nothing was done")
	}
	if why, held := hold.Why(data, slug); held {
		return errors.New(restartDie + slug + " is held by the lead (" + why + "): restart it only after swarm.sh hold --release " + slug + restartNothing)
	}
	return nil
}

// worktree is the repo and worktree, and their refusals: no repo, no worktree, git that cannot read it,
// a git step left unfinished, and a worktree off story/<slug>.
func (d Deps) worktree(slug, f string) (src, wt string, err error) {
	src, err = base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, d.fm(f, "repo"))
	if err != nil {
		return "", "", errors.New(restartDie + slug + ": " + err.Error())
	}
	wt = boardstate.WorktreeFor(src, slug)
	if info, err := d.FM.Store.Stat(wt); err != nil || !info.IsDir() {
		return "", "", errors.New(restartDie + slug + " has no worktree at " + wt + ", so there is no build to start again" + restartNothing)
	}
	gd, ok := d.git(wt, "rev-parse", "--absolute-git-dir")
	if !ok {
		return "", "", errors.New(restartDie + "git cannot read " + slug + "'s worktree " + wt + restartNothing)
	}
	for _, p := range restartGitSteps {
		if _, err := d.FM.Store.Stat(gd + "/" + p); err == nil {
			return "", "", errors.New(restartDie + slug + "'s worktree " + wt + " holds " + gd + "/" + p +
				", a git step left unfinished: finish or abort it there first" + restartNothing)
		}
	}
	if head, _ := d.git(wt, "symbolic-ref", "-q", "--short", "HEAD"); head != restartBranch+slug {
		return "", "", errors.New(restartDie + slug + "'s worktree " + wt + " is not on story/" + slug +
			" (switched or detached): put it back there first" + restartNothing)
	}
	return src, wt, nil
}

// git is `git -C <dir> <args>` as $( ) gives it, its trailing newlines cut, and whether it exited 0.
func (d Deps) git(dir string, args ...string) (string, bool) {
	r, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: restartGitBound, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// listed is the refusal while herdr lists the builder, or when its list fails or runs past the wait:
// any(a.get('name') == <name> for a in d['result']['agents']).
func (d Deps) listed(ctx context.Context, slug, name string) error {
	ctx, cancel := context.WithTimeout(ctx, d.Bound)
	defer cancel()
	list, err := d.List(ctx)
	var found bool
	if err == nil {
		found, err = restartListed(list, name)
	}
	if err != nil {
		return errors.New(restartDie + "herdr could not list its agents (it failed or took over " + d.Wait + "s), so whether " +
			slug + "'s builder is there is not known" + restartNothing)
	}
	if found {
		return errors.New(restartDie + slug + "'s builder " + name + " is still listed (herdr agent list): wait on it or tell it" + restartNothing)
	}
	return nil
}

// restartListed is the any() over list, stopping at the first match as any() does; an entry before it
// that is no object fails, as .get raised.
func restartListed(list []byte, name string) (bool, error) {
	agents, err := panes.Agents(list)
	if err != nil {
		return false, err
	}
	for _, e := range agents {
		a, ok := e.(pyjson.Object)
		if !ok {
			return false, errors.New("herdr's agent list holds an agent that is no object")
		}
		if v, _ := a.Get("name"); v == name {
			return true, nil
		}
	}
	return false, nil
}

// agentLine is the newest agents.tsv line naming the builder, as awk -F'\t' '$3 == n' reads it: its role
// ($2), kind ($4), model ($5) and session ($7), split back by read -r as bash's four words. No line, or
// one with no session, has no builder.
func (d Deps) agentLine(slug string, b *restartBuilder) error {
	data, _ := d.FM.Store.ReadFile(d.AgentsLog) // awk 2>/dev/null || true: a log that cannot be read has no line
	var l string
	for line := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) > 2 && f[2] == b.name {
			l = restartField(f, 1) + " " + restartField(f, 3) + " " + restartField(f, 4) + " " + restartField(f, 6)
		}
	}
	w := strings.Fields(l)
	for len(w) < 4 {
		w = append(w, "")
	}
	// ponytail: read -r keeps a fourth word's inner spaces as they are; Fields joins them by one space, and no recorded session holds one.
	b.role, b.kind, b.model, b.session = w[0], w[1], w[2], strings.Join(w[3:], " ")
	if b.session == "" {
		return errors.New(restartDie + slug + " has no builder in " + d.AgentsLog + ", so there is no build to start again" + restartNothing)
	}
	return nil
}

// restartField is awk's $(i+1): the field, or "" past the line's end.
func restartField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// prs is the PRs' refusals, as step_up_story reads them: a list that git or gh cannot give within the
// wait, or whose open PR cannot be read, and a PR merged or set to auto-merge. It gives the open PR's URL.
func (d Deps) prs(ctx context.Context, slug, src string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, d.Bound)
	defer cancel()
	prs, err := d.PRs(ctx, src, slug)
	var pr string
	if err == nil {
		pr, err = restartOpenURL(prs)
	}
	if err != nil {
		return "", errors.New(restartDie + "could not list the PRs on story/" + slug + " (git or gh failed, or gh took over " + d.Wait + "s)" + restartNothing)
	}
	if merging, err := closebuild.Merging(prs); merging || err != nil {
		return "", errors.New(restartDie + "a PR on story/" + slug + " has merged or is set to auto-merge, so its build is done" + restartNothing)
	}
	return pr, nil
}

// restartOpenURL is next((p['url'] for p in d if p['state'] == 'OPEN'), ”): the first open PR's URL, ""
// for none, stopping there as next() does. An entry it reads that is no object or has no state, or an
// open one with no string url, fails, as Python raised (or printed what no reader takes for a URL).
func restartOpenURL(text []byte) (string, error) {
	v, err := pyjson.Decode(text)
	if err != nil {
		return "", err
	}
	items, err := closebuild.Items(v)
	if err != nil {
		return "", err
	}
	for _, p := range items {
		obj, ok := p.(pyjson.Object)
		if !ok {
			return "", errors.New("a PR in gh's list is no object")
		}
		s, ok := obj.Get(restartKeyState)
		if !ok {
			return "", errors.New("a PR in gh's list has no state")
		}
		if s != restartOpen {
			continue
		}
		if u, ok := obj.Get(restartKeyURL); ok {
			if url, ok := u.(string); ok {
				return url, nil
			}
		}
		return "", errors.New("an open PR in gh's list has no url")
	}
	return "", nil
}

// start reopens the builder's session when it can, else starts a fresh one. A builder last seen in
// manual mode in this session starts fresh, as a resumed one comes back in manual mode; so does one
// that is no Claude builder, has no session or resume command, or whose session took no prompt.
func (d Deps) start(ctx context.Context, slug string, b restartBuilder) error {
	tab := d.fm(b.f, "epic")
	if tab == "" {
		tab = slug
	}
	manual := ManualMarked(d.FM.Store, d.LeadManual, b.name, b.session)
	resume := ""
	if argv := d.ResumeDir + "/" + b.session + restartArgv; !manual && b.kind == restartClaude && b.session != restartNoSession && d.FM.Store.IsFile(argv) {
		id, ok := Session(d.FM.Store, d.ResumeDir, b.session)
		if !ok {
			return errors.New(restartDie + argv + " is not a resume command swarm.sh wrote (env <binary> _restore <data file> claude --resume <session> ...)" + restartNothing)
		}
		if d.Took(id) {
			resume = id
		}
	}
	if resume == "" {
		return d.Fresh(ctx, StartFresh{Slug: slug, Name: b.name, Tab: tab, Src: b.src, Role: b.role, Model: b.model,
			Prompt: d.FM.ProjectDir + restartBriefs + slug + restartMD, Manual: manual, Names: b.names}, b.pr)
	}
	if err := d.Resume(ctx, StartResumed{Slug: slug, Name: b.name, Tab: tab, Worktree: b.wt, ResumeDir: d.ResumeDir,
		Session: b.session, ID: resume, Names: b.names}); err != nil {
		return err
	}
	d.Record("restart", slug, "ok (resumed session "+resume+")")
	d.Out("restarted: " + slug + ", its session " + resume + " reopened in " + b.wt)
	return nil
}

// fm is `fm <file> <key>`: the value, its newline cut as $( ) cuts it.
func (d Deps) fm(f, key string) string { return d.value(d.FM.FM(f, key)) }

// value is a front-matter read's value as $( ) gives it, or "" with the read's error on Stderr, as a
// die inside bash's $( ) said it there and left the value empty.
func (d Deps) value(out []byte, _ bool, err error) string {
	if err != nil {
		_, _ = io.WriteString(d.Stderr, restartLine+err.Error()+"\n")
		return ""
	}
	return string(bytes.TrimRight(out, "\n"))
}
