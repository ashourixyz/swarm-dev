package main

// This file holds the stall reads a wait and a step-up make on a builder, and the builders that fill
// internal/stall's funcs for them. The wait (wait.go) runs stall.Stalled's AgentStalled and Activity in
// process, over stallReadsDeps; two entries run the reads for others:
//   - _stall-reads <name> <pane> is stall_reads: its Reads. step-up's Go (internal/stepup's StallReads)
//     runs it through swarm.sh by this name.
//   - _wait-activity <name> <target> <since> is its Activity, for a caller outside the wait.
// stallReadsDeps fills stall.Stalled, and stallReadsHeld stall.Held, from the frame and the adapters,
// each herdr, gh and git call under the wait's bound for it.
//
// Those reads give nothing for one that failed. stallReadsKeep is the same reads for swarm.sh work, which
// says why instead. Its own work is over every session of the story's builder, where the stall reads take
// the newest session alone: they ask whether the builder that runs now is stuck.

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// The bounds the wait gives each herdr, gh and git call, which bash's wait had as WAIT_HERDR_SECONDS,
// WAIT_GH_SECONDS and WAIT_GIT_SECONDS.
const (
	stallReadsHerdrBound = 10 * time.Second
	stallReadsGHBound    = 30 * time.Second
	stallReadsGitBound   = 10 * time.Second
)

// How many arguments each entry takes: _wait-activity <name> <target> <since>, _stall-reads <name> <pane>.
const (
	stallReadsSinceArgs = 3
	stallReadsPaneArgs  = 2
)

// The story's front-matter fields the stall reads take: story_rows' status and prs, and repo_dir's repo.
const (
	stallReadsStatusKey = "status"
	stallReadsPRsKey    = "prs"
	stallReadsRepoKey   = "repo"
)

// The board's stories, as bash's `board stories` lists them: <board>/stories/*.md but its README.md.
const (
	stallReadsStories = "/stories"
	stallReadsStoryMD = ".md"
	stallReadsReadme  = "README.md"
)

// stallReadsIncident is the events.tsv command of the signer's sign-blocked: and sign-clear: lines.
const stallReadsIncident = "incident"

// stallReadsHerdr is herdr as the stall reads use it: process info, ps and lsof.
type stallReadsHerdr interface {
	iface.AgentRunner
	iface.Waits
}

// stallReadsIO is what the reads run beyond the frame and the store: herdr, gh, git and the clock.
type stallReadsIO struct {
	herdr stallReadsHerdr
	host  iface.CodeHost
	repo  iface.Repo
	now   func() time.Time
}

func init() {
	register("_stall-reads", entry{needsFrame: true, run: func(c *call) int { return stallReadsReads(c, stallReadsReal(c)) }})
	register("_wait-activity", entry{needsFrame: true, run: func(c *call) int { return stallReadsActivity(c, stallReadsReal(c)) }})
}

// stallReadsReal is the adapters, each call in a process group of its own that its bound kills whole, as
// bash's within kills, and the real clock.
func stallReadsReal(c *call) stallReadsIO {
	return stallReadsIO{herdr: herdr.Runner{Group: true, Ctx: c.readCtx()}, host: gh.Host{Group: true}, repo: git.Repo{Group: true}, now: clock.Real}
}

// stallReadsReads is `_stall-reads <name> <pane>`, bash's stall_reads: it prints `bg=0|1 test=0|1
// sign=0|1` (stall.Stalled's Reads), read fresh, and exits 0. Bad arguments, or a frame it cannot read,
// exit exitUsage with one line.
func stallReadsReads(c *call, rw stallReadsIO) int {
	s, code := stallReadsStart(c, rw, "_stall-reads", "<name> <pane>", stallReadsPaneArgs)
	if code >= 0 {
		return code
	}
	return stallReadsPrint(c, s.Reads(c.args[0], c.args[1]))
}

// stallReadsActivity is `_wait-activity <name> <target> <since>`, bash's wait_activity: with no progress
// since <since> (epoch seconds), it prints `activity=` and the reads that are 1 (stall.Stalled's
// Activity), and with progress nothing; it exits 0. Bad arguments, a <since> that is no epoch, or a frame
// it cannot read, exit exitUsage with one line.
func stallReadsActivity(c *call, rw stallReadsIO) int {
	s, code := stallReadsStart(c, rw, "_wait-activity", "<name> <target> <since>", stallReadsSinceArgs)
	if code >= 0 {
		return code
	}
	since, err := strconv.ParseInt(c.args[2], 10, 64)
	if err != nil {
		return c.die(exitUsage, "_wait-activity: <since> is "+strconv.Quote(c.args[2])+", not epoch seconds")
	}
	if line := s.Activity(c.args[0], c.args[1], since); line != "" {
		return stallReadsPrint(c, line)
	}
	return 0
}

// stallReadsStart checks an entry's argument count and builds its reads: the reads and -1, or nothing
// and the exit code of the one line it died with.
func stallReadsStart(c *call, rw stallReadsIO, name, form string, args int) (stall.Stalled, int) {
	if len(c.args) != args {
		return stall.Stalled{}, c.die(exitUsage, name+" takes "+form+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	s, err := stallReadsDeps(c, rw)
	if err != nil {
		return stall.Stalled{}, c.die(exitUsage, name+": "+err.Error())
	}
	return s, -1
}

// stallReadsDeps is stall.Stalled over the frame, the store and rw: the board's story rows as story_rows
// gives them, stall_minutes, each session's log and newest own work, herdr's process info within
// stallReadsHerdrBound and each gh call within stallReadsGHBound, with stallReadsHeld's WorkTime and
// SignHeld. The error is a frame whose stall_minutes, AGENT_NAME_MAX or PANE_DIR it cannot read.
func stallReadsDeps(c *call, rw stallReadsIO) (stall.Stalled, error) {
	held, fields, err := stallReadsHeld(c, rw)
	if err != nil {
		return stall.Stalled{}, err
	}
	s := sessions.Sessions{Store: c.store, Projects: c.frame.claudeProjects}
	return stall.Stalled{
		Store: c.store, Runner: rw.herdr, Host: rw.host, Events: c.frame.eventsLog,
		Stories: stallReadsRows(c, fields.Max), StallMinutes: held.StallMinutes, GHBound: stallReadsGHBound, Now: rw.now,
		Session: func(name string) []string {
			lines, _ := s.Log(s.SessionID(c.frame.agentsLog, name))
			return lines
		},
		Newest: func(name string) (int64, bool) {
			return sessionNewest(c, c.frame.agentsLog, name, c.frame.claudeProjects)
		},
		WorkTime: held.WorkTime,
		ProcessInfo: func(target string) string {
			return rw.herdr.ProcessInfo(target, stallReadsHerdrBound).Stdout
		},
		SignHeld: held.SignHeld,
	}, nil
}

// stallReadsHeld is stall.Held over the frame, the store and rw: each git run within stallReadsGitBound,
// the story's repo as repo_dir finds it from its repo field, its worktree as worktree_for names it, the
// signer's verdict as signBlockedProbe gives it, and each incident logged as record_incident logs it, with
// the slug= and role= of the agentnames.FieldsDeps it gives too. The error is a frame whose stall_minutes,
// AGENT_NAME_MAX or PANE_DIR it cannot read.
func stallReadsHeld(c *call, rw stallReadsIO) (stall.Held, agentnames.FieldsDeps, error) {
	minutes, err := strconv.Atoi(c.frame.setting(stallMinutesKey))
	if err != nil {
		return stall.Held{}, agentnames.FieldsDeps{}, errors.New("the frame's stall_minutes is " + strconv.Quote(c.frame.setting(stallMinutesKey)) + ", not a whole number")
	}
	limit, err := strconv.Atoi(c.frame.agentNameMax)
	if err != nil || limit < 0 {
		return stall.Held{}, agentnames.FieldsDeps{}, errors.New("the frame's AGENT_NAME_MAX is " + strconv.Quote(c.frame.agentNameMax) + ", not a whole number")
	}
	paneDir, err := c.frame.paneDir()
	if err != nil {
		return stall.Held{}, agentnames.FieldsDeps{}, err
	}
	fields := agentnames.FieldsDeps{Store: c.store, Agents: c.frame.agentsLog, Stories: c.frame.board + stallReadsStories,
		Roles: c.frame.builderRoles, Backlog: agentnamesConductors(c).Backlog, Max: limit}
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return stall.Held{
		Repo: rw.repo, Store: c.store, Now: rw.now, GitBound: stallReadsGitBound,
		StallMinutes: minutes, PaneDir: paneDir, Events: c.frame.eventsLog,
		RepoDir: func(slug string) (string, error) {
			name := stallReadsField(fm, c.frame.board+stallReadsStories+"/"+slug+stallReadsStoryMD, stallReadsRepoKey)
			return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
		},
		WorktreeFor: boardstate.WorktreeFor,
		Verdict:     func(worktree string) string { return string(signBlockedProbe(c, rw.repo, worktree)) },
		Incident: func(name, line, story string) {
			// As record_event's || true: a line that cannot be written holds no wait.
			_ = log.Append(rw.now(), stallReadsIncident, name, line, strings.Fields(fields.Fields(name, story, false))...)
		},
	}, fields, nil
}

// stallReadsRows is story_rows: for each story on the board, in the order its folder sorts, its slug, its
// agent name (agentnames.Cut at limit), its status and its prs, as fm reads them.
func stallReadsRows(c *call, limit int) [][]string {
	dir := c.frame.board + stallReadsStories
	// A folder that cannot be listed holds no story, as bash's glob matched none.
	files, _ := c.store.Glob(dir, "*"+stallReadsStoryMD)
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	var rows [][]string
	for _, f := range files {
		file := f[strings.LastIndexByte(f, '/')+1:]
		if file == stallReadsReadme {
			continue
		}
		slug := strings.TrimSuffix(file, stallReadsStoryMD)
		rows = append(rows, []string{slug, agentnames.Cut(slug, limit),
			stallReadsField(fm, f, stallReadsStatusKey), stallReadsField(fm, f, stallReadsPRsKey)})
	}
	return rows
}

// stallReadsField is `$(fm <file> <key>)`: the value with its trailing newlines cut, "" for none or a
// read that fails.
func stallReadsField(fm frontmatter.Reader, file, key string) string {
	out, _, err := fm.FM(file, key)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// stallReadsPrint prints line and a newline: 0, or 1 with one line when stdout fails.
func stallReadsPrint(c *call, line string) int {
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(1, "cannot write the stall reads: "+err.Error())
	}
	return 0
}

// stallReadsKept is stallReadsDeps' reads of a builder with each error they drop kept. It logs no incident.
type stallReadsKept struct {
	stalled  stall.Stalled
	held     stall.Held
	sessions sessions.Sessions
	log      string   // agents.tsv
	roles    []string // the roles a builder's line in it has
	// files is why a file of the sessions last read, or of a task of theirs, could not be read, and pane why
	// herdr or ps did not answer about the pane.
	files, pane *[]error
}

// stallReadsKeep is stallReadsDeps and stallReadsHeld over c and rw, with the errors kept. Its error is theirs.
func stallReadsKeep(c *call, rw stallReadsIO) (stallReadsKept, error) {
	k := stallReadsKept{log: c.frame.agentsLog, roles: strings.Fields(c.frame.builderRoles), files: &[]error{}, pane: &[]error{}}
	kc := *c
	kc.store = stallReadsStore{Store: c.store, errs: k.files}
	rw.herdr = &stallReadsPane{stallReadsHerdr: rw.herdr, errs: k.pane, tasks: k.files}
	var err error
	if k.held, _, err = stallReadsHeld(&kc, rw); err != nil {
		return k, err
	}
	if k.stalled, err = stallReadsDeps(&kc, rw); err != nil {
		return k, err
	}
	k.sessions = sessions.Sessions{Store: kc.store, Projects: c.frame.claudeProjects}
	k.stalled.SignHeld = func(string, string, string) bool { return false } // the real one can log an incident
	lines := k.stalled.Session
	k.stalled.Session = func(name string) []string {
		got := lines(name)
		if _, err := bgtasks.Scan(got); err != nil { // Reads takes such a log as one with no task
			*k.files = append(*k.files, err)
		}
		return got
	}
	return k, nil
}

// session is the newest own work over every session agents.tsv records for builder name, the zero time with
// no session or no work in any. A restart or a step-up gives the builder a new session, and what it did in
// the older ones still counts. A session with no log counts for nothing, but none with one is an error.
func (k stallReadsKept) session(name string) (time.Time, error) {
	*k.files = nil
	var newest time.Time
	logs := 0
	ids := k.sessions.SessionIDs(k.log, name, k.roles)
	for _, sid := range ids {
		path := report.Logs{Store: k.sessions.Store}.SessionLog(k.sessions.Projects, sid, "")
		if path == "" {
			continue
		}
		logs++
		if at, found := sessionNewestIn(k.sessions.Store, path); found && time.Unix(at, 0).After(newest) {
			newest = time.Unix(at, 0)
		}
	}
	if len(ids) > 0 && logs == 0 && len(*k.files) == 0 {
		return time.Time{}, errors.New("no log of its session " + strings.Join(ids, " or ") + " is under " + k.sessions.Projects)
	}
	return newest, errors.Join(*k.files...)
}

// running is whether pane runs a test suite and whether name's session has a live background task (Reads),
// each with why it is not known. With no pane, herdr is not asked.
func (k stallReadsKept) running(name, pane string) (test, bg bool, testErr, bgErr error) {
	*k.files, *k.pane = nil, nil
	got := " " + k.stalled.Reads(name, pane) + " "
	return strings.Contains(got, " test=1 "), strings.Contains(got, " bg=1 "), errors.Join(*k.pane...), errors.Join(*k.files...)
}

// stallReadsStore keeps in errs each error of a session's reads but a file that is not there.
type stallReadsStore struct {
	iface.Store
	errs *[]error
}

func (s stallReadsStore) keep(err error) {
	again := func(e error) bool { return e.Error() == err.Error() } // a log is read for its work and for its tasks
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !slices.ContainsFunc(*s.errs, again) {
		*s.errs = append(*s.errs, err)
	}
}

// ReadFile is the store's, its error kept.
func (s stallReadsStore) ReadFile(path string) ([]byte, error) {
	b, err := s.Store.ReadFile(path)
	s.keep(err)
	return b, err
}

// Glob is the store's, which takes a folder it cannot list as an empty one: that error is kept.
func (s stallReadsStore) Glob(dir, pattern string) ([]string, error) {
	listed := dir // the folder pattern's first wildcard is in
	for level, rest, more := strings.Cut(pattern, "/"); more && !strings.ContainsAny(level, `*?[\`); level, rest, more = strings.Cut(rest, "/") {
		listed += "/" + level
	}
	_, err := s.Store.ReadDir(listed)
	s.keep(err)
	return s.Store.Glob(dir, pattern)
}

// ReadTail is the store's, its error kept.
func (s stallReadsStore) ReadTail(path string, n int64) ([]byte, int64, error) {
	b, size, err := s.Store.ReadTail(path, n)
	s.keep(err)
	return b, size, err
}

// stallReadsPane keeps in errs why a pane's reads failed and in tasks why a background task's did, and runs
// ps once for every pane it is asked about.
type stallReadsPane struct {
	stallReadsHerdr
	errs  *[]error
	tasks *[]error
	ps    string
	psErr error
	psRan bool
}

// ProcessInfo is herdr's. An answer that names no shell is an error too, as no test run can be seen in it.
func (p *stallReadsPane) ProcessInfo(pane string, bound time.Duration) iface.HerdrCall {
	if pane == "" {
		return iface.HerdrCall{}
	}
	got := p.stallReadsHerdr.ProcessInfo(pane, bound)
	var info struct {
		Result struct {
			Info struct {
				Shell any `json:"shell_pid"`
			} `json:"process_info"`
		} `json:"result"`
	}
	switch {
	case got.Err != nil:
		*p.errs = append(*p.errs, errors.New("herdr pane process-info: "+got.Err.Error()))
	case json.Unmarshal([]byte(got.Stdout), &info) != nil || info.Result.Info.Shell == nil:
		*p.errs = append(*p.errs, errors.New("herdr pane process-info named no shell"))
	}
	return got
}

// FileHeld is herdr's, but a file it cannot tell about is not held: Reads would count that task as running
// now, and here its error says so instead.
func (p *stallReadsPane) FileHeld(path string, bound time.Duration) (bool, error) {
	held, err := p.stallReadsHerdr.FileHeld(path, bound)
	if err != nil {
		*p.tasks = append(*p.tasks, errors.New("whether a task still runs: "+err.Error()))
	}
	return held && err == nil, nil
}

// Processes is ps's list, which the first call reads.
func (p *stallReadsPane) Processes(columns string, bound time.Duration) (string, error) {
	if !p.psRan {
		p.psRan = true
		p.ps, p.psErr = p.stallReadsHerdr.Processes(columns, bound)
	}
	if p.psErr != nil {
		*p.errs = append(*p.errs, errors.New("ps: "+p.psErr.Error()))
	}
	return p.ps, p.psErr
}
