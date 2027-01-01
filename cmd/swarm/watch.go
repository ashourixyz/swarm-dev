package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/redscan"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/watch"
)

// The watch entry is swarm.sh watch: bash's conductor_watch and watch_prs (bin/lib/merge.sh), with
// watch_scope --cloned and watch_repos die, wired to internal/watch's loop. swarm.sh execs the binary,
// so a TERM, HUP or INT to swarm.sh's pid or group reaches it.

// The flags that scope a watch to an epic's stories or the backlog's.
const (
	watchEpicFlag    = "--epic"
	watchBacklogFlag = "--backlog"
)

// watchBacklog is the backlog's scope, and the first word of a scoped watch's heads.
const watchBacklog = "-"

// The board's and the project's paths a watch reads and writes.
const (
	watchStories   = "/stories/"
	watchEpics     = "/epics/"
	watchItemExt   = ".md"
	watchReadme    = "README.md"
	watchSeen      = "/.swarm/state/watch-seen"
	watchStateDir  = "/.swarm/state"
	watchPollCache = "/.swarm/poll-cache"
	watchReviews   = "/.swarm/reviews/"
	watchHeadExt   = ".head"
)

// The story branch prefix, and a fix-main story's slug's: such a story is in every conductor's scope.
const (
	watchBranch  = "story/"
	watchFixMain = "fix-main-"
)

// The settings a watch reads, and the value that turns the conductor's hold off.
const (
	watchPollKey  = "watch_poll"
	watchQueueKey = "queue_minutes"
	watchFloorOff = "off"
)

// The variables a watch reads: WATCH_STALL_SECS, how long a head may have no check before it is said
// stalled (watchStallDefault unset), and WATCH_UNTIL, the epoch second whose first poll past it ends the
// watch with no line.
const (
	watchStallEnv     = "WATCH_STALL_SECS"
	watchStallDefault = 600
	watchUntilEnv     = "WATCH_UNTIL"
	watchHerdrEnv     = "HERDR_ENV"
	watchHerdrOn      = "1"
)

// watchBound bounds each herdr and claude read of the waiting agents, which bash left unbounded, so a
// hung read cannot hold the watch for ever.
const watchBound = 30 * time.Second

// watchHeld is the events.tsv command of the conductor's hold, with its outcome.
const (
	watchHeld   = "wake-held"
	watchHeldOK = "ok"
)

// watchQueued is queued_line's line: the repo, the PR, its branch, the minutes it has been green and
// the head's first seven characters.
const watchQueued = "queued: %s #%d %s green %dm with no review on %s"

// watchShortSha is how many characters of a head the queued line keeps.
const watchShortSha = 7

func init() {
	register("watch", entry{needsFrame: true, run: func(c *call) int {
		signalsAlarmExit(os.Exit)
		return watchRun(c, signalsReportCatch, os.Exit)
	}})
}

// watchScope is watch_scope's reading of a watch's arguments, with the epic watch_prs says epic-done
// for.
type watchScope struct {
	heads []string // WATCH_HEADS' words: "-", then each story/<slug>, for --epic or --backlog; nil else
	scope string   // the epic's slug, - for the backlog, "" for the bare watch: merged records' key
	epic  string   // the epic of `watch --epic <slug>` with no repo named, which may say epic-done
	names []string // WATCH_NAMES: the repos, as the board names them
}

// watchWire is one watch: its scope, its repos and the hold's lines, which a signal prints.
type watchWire struct {
	c      *call
	sc     watchScope
	repos  []string
	share  int
	plain  watchHost
	cond   watchHost
	git    git.Repo // the watch's git: its group killed, and its read ended, when the catch's context ends
	mu     sync.Mutex
	hold   bool        // the conductor's hold runs: its lines are kept, not printed as found
	first  watchBuffer // the first watch's lines
	more   watchBuffer // the hold's lines
	held   bool        // the hold is on and its wake-held line not logged yet
	name   string      // the conductor the hold logs
	reason string      // the held line's reason
	start  time.Time   // when the hold began
}

// watchRun is the watch entry over c, its TERM, HUP and INT caught by catch, which exits with 128+N
// once the watch has stopped: the reads in flight and the nap end, nothing more is written to
// watch-seen, and a hold prints the lines found so far and logs its wake-held line.
func watchRun(c *call, catch statusCatch, exit func(int)) int {
	w := &watchWire{c: c}
	ctx, stop := catch(context.Background(), w.stopped, exit)
	defer stop()
	c.ctx = ctx
	plain, cond := ghEnvHosts(c.frame.project)
	plain.Group, cond.Group = true, true
	w.plain, w.cond = watchHost{host: plain, ctx: ctx}, watchHost{host: cond, ctx: ctx}
	w.git = git.Repo{Group: true, Stop: ctx}
	sc, msg := watchScopeOf(c, true)
	if msg != "" {
		return c.die(1, msg)
	}
	w.sc = sc
	for _, name := range sc.names {
		r, ok := redScanRepoSlug(c, w.plain, w.git, name)
		if !ok {
			return c.die(1, r)
		}
		if !slices.Contains(w.repos, r) {
			w.repos = append(w.repos, r)
		}
	}
	w.share = watchShare(watchPoll(c))
	// watch_prs' touch: watch-seen is there from the start, empty where there was none, so a reader that
	// counts its records finds it (docs/port/locks.tsv's row: this create is no lock).
	_ = c.store.MkdirAll(c.frame.project + watchStateDir)
	_ = c.store.CreateExclusive(c.frame.project+watchSeen, nil)
	return w.run(ctx)
}

// run is conductor_watch: the plain watch, or with wake_action_floor on a scoped watch's hold of the
// line it found (_wake-delay's rule), polling on until the hold ends and printing what it found then too.
func (w *watchWire) run(ctx context.Context) int {
	c := w.c
	if c.frame.setting(wakeFloorKey) == watchFloorOff || w.sc.heads == nil {
		return w.exit(w.loop(c.stdout, watchUntil()).Run(ctx))
	}
	w.mu.Lock()
	w.hold = true
	w.mu.Unlock()
	rc := w.exit(w.loop(&w.first, nil).Run(ctx))
	if ctx.Err() != nil {
		return 1 // the catch prints the lines and exits
	}
	if first := w.first.text(); rc == 0 && first != "" {
		start := clock.Real()
		delay, reason, err := wakeDelayFor(c, strings.TrimRight(first, "\n"))
		if n, _ := strconv.ParseInt(fmt.Sprintf("%.0f", delay), 10, 64); err == nil && n >= 1 {
			w.holdOn(w.conductor(), reason, start)
			until := start.Unix() + n
			_ = w.loop(&w.more, &until).Run(ctx)
			if ctx.Err() != nil {
				return 1
			}
			w.heldLogged()
		}
	}
	w.printLines()
	return rc
}

// exit is the watch's exit for the loop's end: 0, or with a pause that could not run, 1 and why.
func (w *watchWire) exit(err error) int {
	if err == nil || w.c.readCtx().Err() != nil {
		return 0
	}
	return w.c.die(1, "watch: "+err.Error())
}

// stopped is the catch's cleanup on a TERM, HUP or INT: a hold logs its wake-held line and prints the
// lines found so far, as conductor_watch's trap did. The plain watch has printed each as it found it.
func (w *watchWire) stopped() {
	w.heldLogged()
	w.mu.Lock()
	hold := w.hold
	w.mu.Unlock()
	if hold {
		w.printLines()
	}
}

// printLines is watch_lines: the first watch's lines, then the hold's.
func (w *watchWire) printLines() {
	_, _ = io.WriteString(w.c.stdout, w.first.text()+w.more.text())
}

// holdOn starts the hold: the conductor it logs, the line's reason and when it began.
func (w *watchWire) holdOn(name, reason string, start time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.held, w.name, w.reason, w.start = true, name, reason, start
}

// heldLogged is held_logged: the hold's wake-held line, once, with its reason and the seconds since it
// began.
func (w *watchWire) heldLogged() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.held {
		return
	}
	w.held = false
	now := clock.Real()
	secs := int64(now.Sub(w.start) / time.Second)
	_ = events.New(w.c.store, w.c.frame.project, w.c.frame.home, w.c.stderr).Append(now, watchHeld, w.name, watchHeldOK,
		"reason="+w.reason, "seconds="+strconv.FormatInt(secs, 10))
}

// conductor is conductor_name of the watch's scope: conduct-<epic>, or the backlog conductor's name
// (conductor.Name).
func (w *watchWire) conductor() string {
	if w.sc.scope != watchBacklog {
		return next.FrontConductor(w.sc.scope)
	}
	return conductor.Name(w.c.frame.project, conductor.Backlog)
}

// watchScopeOf is watch's scope over c's arguments, and the epic it says epic-done for: the scope, or
// the line watch dies with. cloned leaves out each repo with no clone, saying so on stderr; next's
// queued: lines (next_queued.go) keep it, and warn of it when they resolve its name.
func watchScopeOf(c *call, cloned bool) (watchScope, string) {
	args := c.args
	sc := watchScope{}
	stories, _ := c.store.Glob(c.frame.board+watchStories, "*"+watchItemExt)
	agentOnly := false
	if len(args) > 0 && (args[0] == watchEpicFlag || args[0] == watchBacklogFlag) {
		epic := ""
		if args[0] == watchEpicFlag {
			if len(args) < 2 || args[1] == "" {
				return sc, "watch --epic needs an epic slug"
			}
			epic, sc.scope = args[1], args[1]
			if len(args) == 2 {
				sc.epic = epic
			}
			if !c.store.IsFile(c.frame.board + watchEpics + epic + watchItemExt) {
				return sc, "watch: no epic " + c.frame.board + watchEpics + epic + watchItemExt
			}
			args = args[2:]
		} else {
			sc.scope, args = watchBacklog, args[1:]
		}
		stories, sc.heads, agentOnly = watchEpicStories(c, stories, epic), []string{watchBacklog}, true
		for _, f := range stories {
			sc.heads = append(sc.heads, watchBranch+watchSlug(f))
		}
	}
	sc.names = args
	if len(sc.names) == 0 {
		sc.names = watchNamesOf(c, agentOnly, cloned, stories, c.stderr)
	}
	if len(sc.names) == 0 {
		if sc.scope != "" && sc.scope != watchBacklog {
			return sc, "watch: no repo to watch for epic " + sc.scope
		}
		return sc, "watch: no repo to watch"
	}
	return sc, ""
}

// watchHeadsOf is WATCH_HEADS: "-" first, then each story file's story/<slug> branch.
func watchHeadsOf(stories []string) []string {
	heads := []string{watchBacklog}
	for _, f := range stories {
		heads = append(heads, watchBranch+watchSlug(f))
	}
	return heads
}

// watchRescope is the heads of the watch's scope read from the board's files again, so a story filed
// after the watch started joins on the next poll and one removed leaves. It reads file names and front
// matter only, as watchScopeOf did: no gh call.
func (w *watchWire) watchRescope(c *call) []string {
	epic := w.sc.scope
	if epic == watchBacklog {
		epic = ""
	}
	stories, _ := c.store.Glob(c.frame.board+watchStories, "*"+watchItemExt)
	return watchHeadsOf(watchEpicStories(c, stories, epic))
}

// watchEpicStories is the story files of files (README.md left out) whose epic: is epic, and for an
// epic each fix-main story's too: no epic, but every conductor builds and merges one.
func watchEpicStories(c *call, files []string, epic string) []string {
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "/"+watchReadme) || !c.store.IsFile(f) {
			continue
		}
		if watchField(c, f, "epic") == epic || epic != "" && strings.HasPrefix(watchSlug(f), watchFixMain) {
			out = append(out, f)
		}
	}
	return out
}

// watchSlug is a story file's slug: its name less .md.
func watchSlug(f string) string {
	return strings.TrimSuffix(f[strings.LastIndex(f, "/")+1:], watchItemExt)
}

// watchField is fm <file> <key>: the front matter value, "" with none or no file.
func watchField(c *call, file, key string) string {
	out, _, _ := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}.FM(file, key)
	return strings.TrimRight(string(out), "\n")
}

// watchPoll is the watch_poll setting, the seconds between polls; 60, its default, when it is no
// whole number from 1.
func watchPoll(c *call) int {
	if n, err := strconv.Atoi(c.frame.setting(watchPollKey)); err == nil && n > 0 {
		return n
	}
	return 60
}

// watchShare is watch_share: the poll cache's max age for a watch's reads, one second under a poll
// scaled as nap scales it, and 0 (off) for a scaled poll under 2 s.
func watchShare(poll int) int {
	d, err := clock.Scaled(float64(poll))
	if err != nil {
		return 0
	}
	return max(int(d.Seconds())-1, 0)
}

// watchUntil is WATCH_UNTIL's epoch second, nil when it is unset or no whole number.
func watchUntil() *int64 {
	n, err := strconv.ParseInt(os.Getenv(watchUntilEnv), 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// watchStall is WATCH_STALL_SECS, watchStallDefault when it is unset or no whole number.
func watchStall() int {
	if n, err := strconv.Atoi(os.Getenv(watchStallEnv)); err == nil {
		return n
	}
	return watchStallDefault
}

// loop is one watch_prs run: its lines to out, ending at until's epoch second when it is set.
func (w *watchWire) loop(out io.Writer, until *int64) *watch.Loop {
	c := *w.c
	c.stdout = out
	project := c.frame.project
	l := &watch.Loop{
		Repos: w.repos, Names: w.sc.names, Heads: w.sc.heads, Scope: w.sc.scope, Epic: w.sc.epic,
		Poll: watchPoll(&c), Until: until, Seen: project + watchSeen,
		Rule: watch.HeadRule{
			AgentKinds: c.frame.agentKinds, StallSecs: watchStall(), Kind: w.kind,
			Reviews: func(slug string) (string, string) { return w.reviews(slug) },
			BaseMerged: func(slug, sha string) bool {
				return eventreads.BaseMerged(c.store, c.frame.eventsLog, slug, sha)
			},
		},
		Queued: func(repo string, n int, sha, branch string) string {
			return w.queued(repo, n, sha, branch, func() string { return w.age(repo, sha) })
		},
		MergedState: func(repo string, n int) (string, bool) { return watchMergedState(w.plain, repo, n) },
		StoryEpic:   func(slug string) string { return watchField(&c, c.frame.board+watchStories+slug+watchItemExt, "epic") },
		BaseRefusals: func() map[string]watch.BaseRefusal {
			text, _ := c.store.ReadFile(c.frame.eventsLog)
			return watch.BaseRefusals(string(text))
		},
		BaseShut:     w.baseShut,
		StoryPRs:     w.storyPRs,
		ReviewPassed: func(slug, sha string) bool { return leadReadsReviewPass(&c, slug, sha) },
		WorkLeft:     w.workLeft,
		EpicNames:    w.epicNames,
		Resolve:      w.resolve,
		Reads: watch.Reads{Plain: w.plain, Conditional: w.cond, Store: c.store, Pid: os.Getpid(), Pause: clock.Sleep,
			PollCache: project + watchPollCache, Share: w.share, Now: func() int64 { return clock.Real().Unix() },
			Shared: func() string { return ghEnvShared(os.LookupEnv, store.Files{}) }},
		Rate: &ghrate.Loop{Name: "watch", File: ghrate.File{Store: c.store, Path: project + "/" + rateBackoffFile}, Stderr: c.stderr,
			Mode: ghrate.Mode(c.frame.setting(rateBackoffMode))},
		Store:  c.store,
		Events: events.New(c.store, project, c.frame.home, c.stderr),
		Sleep:  watchNap(c.ctx),
		Now:    clock.Real,
		Stdout: out,
		Stderr: c.stderr,
	}
	if w.sc.heads != nil {
		l.Rescope = func() []string { return w.watchRescope(&c) }
	}
	if c.frame.setting(redScanLadderKey) != "" {
		l.Home = func(slug string) (string, bool) {
			r, ok := redScanRepoSlug(&c, w.plain, w.git, watchField(&c, c.frame.board+watchStories+slug+watchItemExt, "repo"))
			return r, ok
		}
		l.Red = func(repo, sha, slug string) bool {
			d, ok := redScanDeps(&c, w.plain, herdr.Runner{Ctx: c.ctx, Group: true}, w.git)
			return ok && redscan.Scan(c.readCtx(), d, repo, sha, slug)
		}
	}
	if os.Getenv(watchHerdrEnv) == watchHerdrOn {
		l.Waiting = w.waiting
	}
	return l
}

// watchStopWait is how long a nap that failed waits for the catch's stop: a TERM, HUP or INT to the
// watch's group kills the nap's sleep at the moment the catch gets it, so the sleep can fail first.
const watchStopWait = time.Second

// watchNap is the loop's pause: sleep from PATH, cut when ctx ends. A sleep that fails is a stop when
// ctx ends within watchStopWait, so a signal to the group ends the watch with no line of its own.
func watchNap(ctx context.Context) func(context.Context, string) error {
	return func(lctx context.Context, arg string) error {
		err := herdr.Runner{Ctx: ctx}.Sleep(lctx, arg)
		if err == nil {
			return nil
		}
		wait, cancel := context.WithTimeout(lctx, watchStopWait)
		defer cancel()
		<-wait.Done()
		if lctx.Err() != nil {
			return lctx.Err()
		}
		return err
	}
}

// kind is the kind: of slug's story file as fm gives it, false when there is no such file.
func (w *watchWire) kind(slug string) (string, bool) {
	f := w.c.frame.board + watchStories + slug + watchItemExt
	if !w.c.store.IsFile(f) {
		return "", false
	}
	return watchField(w.c, f, "kind"), true
}

// reviews is the text of slug's findings file and of its .head file, each "" when it is not there.
func (w *watchWire) reviews(slug string) (string, string) {
	f := w.c.frame.project + watchReviews + slug
	findings, _ := w.c.store.ReadFile(f + watchItemExt)
	head, _ := w.c.store.ReadFile(f + watchHeadExt)
	return string(findings), string(head)
}

// queued is queued_line: `queued: <repo> #<n> <branch> green <m>m with no review on <sha7>` for a PR
// whose story an agent builds, with no review agent's review on sha (watch.ReviewOnHead), green by
// ci_gate age's rule for queue_minutes or more. age is ci_gate age's answer for the PR, asked last, so a
// reviewed head costs no gh call. Nothing otherwise, or when gh cannot tell. next's queued: lines
// (next_queued.go) run it with an age of their own.
func (w *watchWire) queued(repo string, n int, sha, branch string, age func() string) string {
	c := w.c
	slug := strings.TrimPrefix(branch, watchBranch)
	if kind, ok := w.kind(slug); ok && kind != "" && !slices.Contains(strings.Fields(c.frame.agentKinds), kind) {
		return ""
	}
	if watch.ReviewOnHead(w.onHead(slug), sha) {
		return ""
	}
	m, ok := watchMinutes(strings.TrimRight(age(), "\n"))
	q, err := strconv.Atoi(c.frame.setting(watchQueueKey))
	if !ok || err != nil || m < q {
		return ""
	}
	return fmt.Sprintf(watchQueued, repo, n, branch, m, sha[:min(len(sha), watchShortSha)])
}

// age is `ci_gate age <repo> <sha>`, "" when it fails. It runs in process, through the poll cache and by
// conditional reads, as watch's.
func (w *watchWire) age(repo, sha string) string {
	var out bytes.Buffer
	d := ciGateDeps(w.c)
	d.Host, d.Stdout, d.Stderr, d.Context = w.cond, &out, io.Discard, w.c.readCtx()
	d.Getenv = ghEnvPollGetenv(os.Getenv, w.c.frame.project, w.share, "")
	if merge.CIGate(d, []string{"age", repo, sha}) != 0 {
		return ""
	}
	return out.String()
}

// watchMinutes is ci_gate age's answer as a whole number of minutes, false unless it is digits alone,
// as queued_line's ^[0-9]+$ takes it.
func watchMinutes(s string) (int, bool) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// onHead is review_on_head's reads for slug: its findings and .head files, its carried heads from
// events.tsv, and whether review-<slug> is open in a pane of this project (reviewPassOpen),
// read from herdr's list only when asked.
func (w *watchWire) onHead(slug string) watch.OnHead {
	c := w.c
	findings, head := w.reviews(slug)
	text, _ := c.store.ReadFile(c.frame.eventsLog)
	merged, accepted := stalls.Carried(string(text))
	return watch.OnHead{Findings: findings, Head: head, Merged: merged[slug], Accepted: accepted[slug],
		Open: func() bool { return reviewPassOpen(c, slug) }}
}

// baseShut is why swarm.sh merge would refuse a story PR into repo's base now, "" when it would not: merge's
// own red-base rule (mergeBranchRedBase), by conditional reads as watch's are. It names no story, so a
// fix-main story's PR, which merges over the red it fixes, is judged as any other. ci_gate's stderr is
// dropped, since the refusal says why a read failed and a poll asks again.
func (w *watchWire) baseShut(repo, base string) string {
	c := *w.c
	c.stderr = io.Discard
	return mergeBranchRedBase(c.readCtx(), &c, w.cond, merge.RedBaseIn{Repo: repo, Base: base})
}

// storyPRs is the PR URLs on slug's prs: line, none when it has none or cannot be read.
func (w *watchWire) storyPRs(slug string) []string {
	c := w.c
	urls, _ := boardstate.StoryPRs(frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		c.frame.board+watchStories+slug+watchItemExt)
	return urls
}

// workLeft is agent_work_left <epic>: internal/next's rule over the board as it is now. A board that
// cannot be read has none, as bash's failed _next-form read.
func (w *watchWire) workLeft(epic string) bool {
	nw, err := newNextWire(w.c, nextMode{})
	if err != nil {
		return false
	}
	defer nw.close(false)
	yes, err := nw.holds().AgentWorkLeft(epic)
	nw.warn(err)
	nw.flush()
	return yes
}

// epicNames is epic_repo_names: the repos the epic's stories name, a lead story's too, the project's
// own first, as _watch-names --cloned lists them; a repo with no clone is left out, unsaid.
func (w *watchWire) epicNames(epic string) ([]string, error) {
	files, _ := w.c.store.Glob(w.c.frame.board+watchStories, "*"+watchItemExt)
	var stories []string
	for _, f := range files {
		if !strings.HasSuffix(f, "/"+watchReadme) && w.c.store.IsFile(f) && watchField(w.c, f, "epic") == epic {
			stories = append(stories, f)
		}
	}
	return watchNamesOf(w.c, false, true, stories, io.Discard), nil
}

// resolve is repo_slug: a repo name's owner/name, or why it has none.
func (w *watchWire) resolve(name string) (string, error) {
	r, ok := redScanRepoSlug(w.c, w.plain, w.git, name)
	if !ok {
		return "", fmt.Errorf("%s", r)
	}
	return r, nil
}

// waiting is the agents of this project waiting now, as watch_prs read them: herdr's agent list (in a
// process group of its own, killed whole at the bound or the watch's stop), then claude agents --json,
// each within watchBound, then panes.WaitingLines over this project's panes
// (waitingAgentsLines). A read that fails is false: it changes nothing.
func (w *watchWire) waiting(ctx context.Context) ([]string, bool) {
	runner := herdr.Runner{Ctx: ctx, Group: true}
	list, err := runner.Agents(watchBound)
	if err != nil {
		return nil, false
	}
	cctx, cancel := context.WithTimeout(ctx, watchBound)
	defer cancel()
	listing, err := runner.ClaudeAgents(cctx)
	if err != nil {
		return nil, false
	}
	own := map[string]bool{}
	for _, p := range agentnames.OwnPanes(w.c.store, w.c.frame.project+watchStateDir) {
		own[p] = true
	}
	lines, err := waitingAgentsLines(w.c, w.c.frame.agentsLog, list, own, strings.TrimRight(string(listing), "\n"))
	if err != nil {
		return nil, false
	}
	return lines, true
}

// watchHost is a code host whose every run also ends when the watch's context does, so a TERM, HUP or
// INT ends a read internal/watch starts with a context of its own, or none.
type watchHost struct {
	host iface.CodeHost
	ctx  context.Context
}

// Run runs gh with args under ctx, cut too when the watch's context ends.
func (h watchHost) Run(ctx context.Context, args ...string) iface.GhResult {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(h.ctx, cancel)()
	return h.host.Run(ctx, args...)
}

// watchBuffer is a buffer the loop writes to while a signal's cleanup may read it.
type watchBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *watchBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

// text is what was written so far.
func (b *watchBuffer) text() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

var _ iface.CodeHost = watchHost{}
