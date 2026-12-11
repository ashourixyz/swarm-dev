package touchesrows

// The idle: lines of bin/lib/touches_rows.py's --idle mode, which bash's idle_now (bin/lib/board.sh)
// prints for next, wait --lead and status. Nothing runs this Go yet: the Python mode stays until the
// next-switch story moves idle_now to the binary, and idle_compare_test.go runs both over the same
// boards until then.

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// IdleGitWait is how long Idle's one git read of a checkout's story branches may take, as
// touches_rows.py's GIT_WAIT. Each checkout's read has its own bound; after one read passes it, no
// other checkout is read in that call.
const IdleGitWait = 5 * time.Second

// IdleArgs is what Idle reads beside the board.
type IdleArgs struct {
	// Kinds are the story kinds an agent builds, as bash's AGENT_KINDS lists them. A story with no
	// kind: is one too, whatever Kinds holds.
	Kinds []string
	// QueueMinutes is the queue_minutes setting: how long a ready story waits with no build before it
	// gets a line.
	QueueMinutes int
	// Backlog is the backlog conductor's name, as bash's conductor_name backlog gives it. "" means
	// conduct-backlog, its name in older logs, as the Python reads an empty backlog name.
	Backlog string
	// Now is the time, in seconds since the epoch, a story's wait is measured to.
	Now float64
}

// The board's words and the paths Idle reads.
const (
	idleBlocked       = "blocked"
	idleReady         = "ready"
	idleReview        = "review"
	idleDone          = "done"
	idleActive        = "active"
	idleEpicsDir      = "epics"
	idleWorktreeExt   = "-wt"
	idleGitDir        = ".git"
	idleSwarmDir      = ".swarm"
	idleEventsFile    = "events.tsv"
	idleConductPrefix = "conduct-"
	idleBacklog       = "backlog"
	idleBacklogTarget = "--backlog"       // conduct --backlog's target in events.tsv
	idleLegacyBacklog = "conduct-backlog" // the backlog conductor's name in older logs
	idleReportExt     = ".report.md"
	idleStoryBranches = "refs/heads/story/"
	idleMinuteSecs    = 60
	idleNanoSecs      = 1e-9
	idleCloseCommand  = "close"
	idleStoryCommand  = "story"
	idleConductCmd    = "conduct"
	idleReportCommand = "report"
)

// idleReadies are the events that put a story back to ready, or may have, as touches_rows.py's
// READIES. Its board edits are dated by its files' mtimes.
var idleReadies = []string{"unblock", "reset", "reset:held", "reconcile", "close"}

// Idle gives touches_rows.py --idle's lines, in its order, for the board b names. First, a line for
// each blocked story an agent builds, with no held_by: and with touches, per story it depends_on that
// an agent builds, is neither done nor in review, has touches, shares no touches part with it
// (Overlap) and is not named in its needs: line. Then a line for each ready story that next would
// build (an agent's kind, no held_by:, no epic: or an active one) with no build started, ready for
// QueueMinutes or more, that clashes by part with no running build (a story in review or one whose
// build started, unless one of the two waits on the other) and has no story/<slug> branch. Its exit
// is a note to its epic's conductor while one runs, else swarm.sh story --strict. A story's front
// matter is read as Front reads it. The branch read is one git for-each-ref per checkout, through
// repo, made only for a story about to get its line; a read past IdleGitWait counts every branch as
// there and ends git reads for the call. The error is the store's for a story or epic file that
// cannot be read, or repo's for a git that could not start, where the Python raises.
func Idle(st iface.Store, repo iface.Repo, b Board, a IdleArgs) ([]string, error) {
	fms, err := idleFronts(st, b)
	if err != nil {
		return nil, err
	}
	ev, err := OkEvents(st, pyJoin(pyJoin(b.Project, idleSwarmDir), idleEventsFile))
	if err != nil {
		return nil, err
	}
	r := idleRead{st: st, repo: repo, b: b, a: a, fms: fms, ev: ev, kinds: map[string]bool{"": true},
		branches: map[string]map[string]bool{}}
	for _, k := range a.Kinds {
		r.kinds[k] = true
	}
	r.slugs = make([]string, 0, len(fms))
	for s := range fms {
		r.slugs = append(r.slugs, s)
	}
	sort.Strings(r.slugs)
	out := r.blocked()
	ready, err := r.ready()
	if err != nil {
		return nil, err
	}
	return append(out, ready...), nil
}

// idleFronts is each story's front matter by slug, as Rows reads the board.
func idleFronts(st iface.Store, b Board) (map[string]map[string]string, error) {
	paths, err := st.Glob(b.Stories, mdGlob)
	if err != nil {
		return nil, err
	}
	fms := map[string]map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "/"+readme) {
			continue
		}
		fm, err := Front(st, p, b.State)
		if err != nil {
			return nil, err
		}
		fms[dropChars(pyBasename(p), storyExt)] = fm
	}
	return fms, nil
}

// idleRead is one Idle call: its inputs, the board's front matter, events.tsv's ok lines and each
// checkout's story branches once read (nil for a read that went past its bound).
type idleRead struct {
	st       iface.Store
	repo     iface.Repo
	b        Board
	a        IdleArgs
	fms      map[string]map[string]string
	slugs    []string
	ev       map[EventKey][]float64
	kinds    map[string]bool
	branches map[string]map[string]bool
	cut      bool // a branch read went past its bound, so no further checkout is read
}

// blocked is the blocked stories' lines: one per story and dependency it waits on for nothing.
func (r *idleRead) blocked() []string {
	var out []string
	for _, slug := range r.slugs {
		fm := r.fms[slug]
		mine := Entries(r.st, fm, r.b.Project, r.b.Repos)
		if fm["status"] != idleBlocked || !r.kinds[fm["kind"]] || fm["held_by"] != "" || len(mine) == 0 {
			continue
		}
		needs := idleNeeds(fm["needs"])
		var deps []string
		for d := range Deps(fm) {
			if _, ok := r.fms[d]; ok && !needs[d] {
				deps = append(deps, d)
			}
		}
		sort.Strings(deps)
		for _, d := range deps {
			dfm := r.fms[d]
			theirs := Entries(r.st, dfm, r.b.Project, r.b.Repos)
			if dfm["status"] != idleDone && dfm["status"] != idleReview && r.kinds[dfm["kind"]] && len(theirs) > 0 &&
				!idleClash(mine, theirs) {
				out = append(out, "idle: "+slug+" waits on "+d+" but shares no touches part with it and needs nothing from it")
			}
		}
	}
	return out
}

// idleNeeds is the words of a needs: line, as {w.strip(".") for w in re.findall(r"[\w.-]+", needs)}:
// each run of word characters, dots and dashes, with its leading and trailing dots dropped.
func idleNeeds(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(c rune) bool { return !idleWordChar(c) }) {
		out[strings.Trim(w, ".")] = true
	}
	return out
}

// idleWordChar is a character of [\w.-] for a Python str: a letter, a number, an underscore, a dot or a
// dash. Python's \w takes what str.isalnum() does, which Go's unicode.IsLetter and IsNumber match but
// for a few characters with a numeric value outside Unicode's N categories.
func idleWordChar(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsNumber(c) || c == '_' || c == '.' || c == '-'
}

// idleClash reports whether any of a's entries clashes with any of b's (Overlap).
func idleClash(a, b []Entry) bool {
	for _, e := range a {
		for _, m := range b {
			if Overlap(e, m) {
				return true
			}
		}
	}
	return false
}

// idleRunning is a story in review or whose build started, with its touches.
type idleRunning struct {
	slug    string
	entries []Entry
}

// ready is the ready stories' lines, as the --idle mode's second half gives them.
func (r *idleRead) ready() ([]string, error) {
	var running []idleRunning
	for _, s := range r.slugs {
		if fm := r.fms[s]; fm["status"] == idleReview || r.started(s, fm) {
			running = append(running, idleRunning{slug: s, entries: Entries(r.st, fm, r.b.Project, r.b.Repos)})
		}
	}
	var out []string
	for _, slug := range r.slugs {
		fm := r.fms[slug]
		if fm["status"] != idleReady || !r.kinds[fm["kind"]] || fm["held_by"] != "" || r.started(slug, fm) {
			continue
		}
		active, err := r.epicActive(fm["epic"])
		if err != nil {
			return nil, err
		}
		if !active {
			continue
		}
		if r.a.Now-r.since(slug) < float64(r.a.QueueMinutes*idleMinuteSecs) {
			continue
		}
		mine := Entries(r.st, fm, r.b.Project, r.b.Repos)
		if r.clashesRunning(slug, fm, mine, running) {
			continue
		}
		has, err := r.branched(slug, fm)
		if err != nil {
			return nil, err
		}
		if has {
			continue
		}
		exit := "swarm.sh story --strict " + slug
		if c := r.conductor(fm["epic"]); c != "" {
			exit = "swarm.sh tell " + c + " note <file>"
		}
		out = append(out, "idle: "+slug+" is ready with no build, exit: "+exit)
	}
	return out, nil
}

// epicActive reports whether a story of epic may build: no epic, or an epic file whose status, under
// its state file in the epics state folder, is active. The error is Front's.
func (r *idleRead) epicActive(epic string) (bool, error) {
	if epic == "" {
		return true, nil
	}
	path := pyJoin(pyJoin(pyDirname(r.b.Stories), idleEpicsDir), epic+".md")
	if !r.exists(path) {
		return false, nil
	}
	fm, err := Front(r.st, path, pyJoin(pyDirname(r.b.State), idleEpicsDir))
	if err != nil {
		return false, err
	}
	return fm["status"] == idleActive, nil
}

// clashesRunning reports whether one of running, not slug itself, clashes with mine, where neither
// story waits on the other (Links): a stacked start builds on its parent's branch.
func (r *idleRead) clashesRunning(slug string, fm map[string]string, mine []Entry, running []idleRunning) bool {
	links := Links(fm)
	for _, run := range running {
		if run.slug != slug && !links[run.slug] && !Links(r.fms[run.slug])[slug] && idleClash(run.entries, mine) {
			return true
		}
	}
	return false
}

// since is when slug last went ready, or may have: the newest of its story file's and state file's
// mtimes and its idleReadies events, 0 for none.
func (r *idleRead) since(slug string) float64 {
	var times []float64
	for _, p := range []string{pyJoin(r.b.Stories, slug+".md"), pyJoin(r.b.State, slug)} {
		if info, err := r.st.Stat(p); err == nil {
			times = append(times, float64(info.ModTime().Unix())+float64(info.ModTime().Nanosecond())*idleNanoSecs)
		}
	}
	for _, c := range idleReadies {
		times = append(times, r.ev[EventKey{Command: c, Target: slug}]...)
	}
	newest := 0.0
	for i, t := range times {
		if i == 0 || t > newest {
			newest = t
		}
	}
	return newest
}

// checkout is the folder a story's build runs from, as bash's repo_dir finds it: the project for no
// repo:, or for the project's own name when the project is a git repo, else the repo's folder under
// the repos folder. Entries' checkout has no git check, which is not this rule.
func (r *idleRead) checkout(fm map[string]string) string {
	repo := fm["repo"]
	if repo == "" || repo == pyBasename(r.b.Project) && r.exists(pyJoin(r.b.Project, idleGitDir)) {
		return r.b.Project
	}
	return pyJoin(r.b.Repos, repo)
}

// started reports whether slug's build has started: its worktree, <checkout>-wt/<slug>, is a folder,
// or an ok story event is no older than its since.
func (r *idleRead) started(slug string, fm map[string]string) bool {
	src := r.checkout(fm)
	wt := pyJoin(pyJoin(pyDirname(src), pyBasename(src)+idleWorktreeExt), slug)
	if info, err := r.st.Stat(wt); err == nil && info.IsDir() {
		return true
	}
	since := r.since(slug)
	for _, t := range r.ev[EventKey{Command: idleStoryCommand, Target: slug}] {
		if t >= since {
			return true
		}
	}
	return false
}

// branched reports whether slug's checkout has the branch story/<slug>, reading the checkout's story
// branches once. A read that fails gives none; one past IdleGitWait counts every branch as there, and
// every checkout not yet read is then counted the same, unread. The error is repo's, for a git that
// could not start.
func (r *idleRead) branched(slug string, fm map[string]string) (bool, error) {
	src := r.checkout(fm)
	got, seen := r.branches[src]
	if !seen {
		if r.cut {
			got = nil
		} else {
			res, err := r.repo.Run(iface.GitCall{Dir: src, Bound: IdleGitWait,
				Args: []string{"for-each-ref", "--format=%(refname)", idleStoryBranches}})
			switch {
			case err != nil:
				return false, err
			case res.TimedOut:
				r.cut, got = true, nil
			default:
				got = map[string]bool{}
				if res.Code == 0 {
					for _, ref := range words(res.Stdout) {
						got[ref] = true
					}
				}
			}
		}
		r.branches[src] = got
	}
	return got == nil || got[idleStoryBranches+slug], nil
}

// conductor is the agent name of epic's running conductor, or the backlog's for no epic, else "".
// One runs when it has an ok conduct event, no report file (done names it: the epic, or backlog),
// and no close of its agent or report event since. The backlog's name is Backlog, or conduct-backlog; a close of either ends it.
func (r *idleRead) conductor(epic string) string {
	name, names, target, done := report.AgentName(idleConductPrefix+epic), map[string]bool{}, epic, epic
	if epic == "" {
		name, target, done = r.a.Backlog, idleBacklogTarget, idleBacklog
		if name == "" {
			name = idleLegacyBacklog
		}
		names[idleLegacyBacklog] = true
	}
	names[name] = true
	if r.exists(pyJoin(pyJoin(r.b.Project, idleSwarmDir), idleConductPrefix+done+idleReportExt)) {
		return ""
	}
	starts := r.ev[EventKey{Command: idleConductCmd, Target: target}]
	if len(starts) == 0 {
		return ""
	}
	start := starts[0]
	for _, t := range starts {
		start = max(start, t)
	}
	ends := append([]float64(nil), r.ev[EventKey{Command: idleReportCommand, Target: done}]...)
	for k, ts := range r.ev {
		if c, _, _ := strings.Cut(k.Command, ":"); c == idleCloseCommand && names[report.AgentName(k.Target)] {
			ends = append(ends, ts...)
		}
	}
	for _, t := range ends {
		if t >= start {
			return ""
		}
	}
	return name
}

// exists reports whether path is there, following a symlink, as os.path.exists does.
func (r *idleRead) exists(path string) bool {
	_, err := r.st.Stat(path)
	return err == nil
}

// pyDirname is os.path.dirname: path up to its last /, with the slashes that end it dropped unless
// it is all slashes.
func pyDirname(path string) string {
	head := path[:strings.LastIndex(path, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}
