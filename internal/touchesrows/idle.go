package touchesrows

// The blocked and ready stories' idle: lines, and the active epics' order-only lines, that next, wait
// --lead and status print: the binary's next runs Idle for them (cmd/swarm/next.go's idleRows). They
// began as bin/lib/touches_rows.py's --idle mode, which is gone; TestIdle keeps the
// lines it printed.

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/hold"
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
	idleSplit         = "split"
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

// The text of the blocked stories' and the order-only epics' lines.
const (
	idleLinePrefix = "idle: "
	idleWaitsOn    = " waits on "
	idleDepJoin    = ", "
	idleDropOne    = " but shares no touches part with it and needs nothing from it"
	idleDropMany   = " but shares no touches part with them and needs nothing from them"
	idleEpicPrefix = "idle: epic "
	idleEpicWaits  = " waits on epic "
	idleEpicOrder  = " for order only: "
	idleEpicShare  = " stories share no touches part with it and need nothing from it, exit: drop "
	idleEpicExit   = " from the epic's and those stories' depends_on in a board PR"
)

// The text of the ready stories' lines.
const (
	idleNoBuild  = " is ready with no build, "
	idleExit     = "exit: "
	idleClashOn  = "waits on "
	idleClashPR  = "'s PR ("
	idleClashFix = "), exit: merge "
	idleClashAdd = "'s PR, or add it to "
	idleClashEnd = "'s depends_on"
)

// idleReadies are the events that put a story back to ready, or may have, as touches_rows.py's
// READIES. Its board edits are dated by its files' mtimes.
var idleReadies = []string{"unblock", "reset", "reset:held", "reconcile", "close"}

// Idle gives the idle: lines, in this order, for the board b names. First, a line for each ready story
// that next would build (an agent's kind, no held_by:, no lead hold (hold.Leads), no epic: or an active
// one) with no build started, ready for QueueMinutes or more, that has no story/<slug> branch and clashes
// by part with no running build (a story in review or one whose build started, unless one of the two
// waits on the other). Its exit is a note to its epic's conductor while one runs, or that conductor's
// restart while a note in its inbox is unread (unread.go), else swarm.sh story --strict. Such a story
// that clashes with one in review gets `idle: <story> is ready with no build, waits on <blocker>'s PR
// (<file:part>), exit: merge <blocker>'s PR, or add it to <story>'s depends_on` in its place, naming the
// first such blocker by slug and the first of its entries that clashes; one that clashes only with
// builds not in review gets no line. Then a line for each blocked story an agent builds, with no
// held_by:, no lead hold and with touches, whose depends_on and stacked_on still hold it (holds) only by
// stories it could drop: each one in its depends_on, built by an agent, with touches that share no part
// with its own (Overlap), and not named in its needs: line. One such story gives `idle: <story> waits on
// <dep> but shares no touches part with it and needs nothing from it`; several give one line naming them
// all, `waits on <a>, <b> but shares no touches part with them and needs nothing from them`. A story that
// anything else holds, an open epic in its depends_on or in its epic's, gets no line: dropping those
// stories would start nothing. Then, for each active epic whose stories wait on an epic in its
// depends_on for order only (epicOrder), `idle: epic <epic> waits on epic <dep> for order only: <n>
// stories share no touches part with it and need nothing from it, exit: drop <dep> from the epic's and
// those stories' depends_on in a board PR`. A story's front matter is read as Front reads it. The branch
// read is one git for-each-ref per checkout, through repo, made only for a story about to get its line;
// a read past IdleGitWait counts every branch as there and ends git reads for the call. The error is the
// store's for a story or epic file that cannot be read, or repo's for a git that could not start, where
// the Python raises.
func Idle(st iface.Store, repo iface.Repo, b Board, a IdleArgs) ([]string, error) {
	fms, err := idleFronts(st, b)
	if err != nil {
		return nil, err
	}
	evPath := pyJoin(pyJoin(b.Project, idleSwarmDir), idleEventsFile)
	ev, err := OkEvents(st, evPath)
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	if raw, rerr := st.ReadFile(evPath); rerr == nil {
		for _, h := range hold.Leads(raw) {
			held[h.Slug] = true
		}
	}
	epics, err := idleEpics(st, b)
	if err != nil {
		return nil, err
	}
	r := idleRead{st: st, repo: repo, b: b, a: a, fms: fms, epics: epics, ev: ev, held: held, kinds: map[string]bool{"": true},
		branches: map[string]map[string]bool{}}
	for _, k := range a.Kinds {
		r.kinds[k] = true
	}
	r.slugs = make([]string, 0, len(fms))
	for s := range fms {
		r.slugs = append(r.slugs, s)
	}
	sort.Strings(r.slugs)
	out, err := r.ready()
	if err != nil {
		return nil, err
	}
	out = append(out, r.blocked()...)
	return append(out, r.epicOrder()...), nil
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

// idleEpics is each epic's front matter by slug, read as epicActive reads one, from the epics folder
// beside b's stories folder; none when that folder is not there.
func idleEpics(st iface.Store, b Board) (map[string]map[string]string, error) {
	dir := pyJoin(pyDirname(b.Stories), idleEpicsDir)
	paths, err := st.Glob(dir, mdGlob)
	if err != nil {
		return nil, err
	}
	fms := map[string]map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "/"+readme) {
			continue
		}
		fm, err := Front(st, p, pyJoin(pyDirname(b.State), idleEpicsDir))
		if err != nil {
			return nil, err
		}
		fms[dropChars(pyBasename(p), storyExt)] = fm
	}
	return fms, nil
}

// idleRead is one Idle call: its inputs, the board's story and epic front matter, events.tsv's ok lines and each
// checkout's story branches once read (nil for a read that went past its bound).
type idleRead struct {
	st       iface.Store
	repo     iface.Repo
	b        Board
	a        IdleArgs
	fms      map[string]map[string]string
	epics    map[string]map[string]string
	held     map[string]bool // the stories under a lead hold (hold.Leads)
	slugs    []string
	ev       map[EventKey][]float64
	kinds    map[string]bool
	branches map[string]map[string]bool
	cut      bool // a branch read went past its bound, so no further checkout is read
}

// blocked is the blocked stories' lines: one per story whose open dependencies could all be dropped.
func (r *idleRead) blocked() []string {
	var out []string
	for _, slug := range r.slugs {
		fm := r.fms[slug]
		mine := Entries(r.st, fm, r.b.Project, r.b.Repos)
		if fm["status"] != idleBlocked || !r.kinds[fm["kind"]] || fm["held_by"] != "" || r.held[slug] || len(mine) == 0 {
			continue
		}
		if r.epicWaits(fm["epic"], "") {
			continue
		}
		needs := idleNeeds(fm["needs"])
		own := Deps(fm)
		var drop []string
		held := false
		for _, d := range idleSorted(Links(fm)) {
			if !r.holds(d, fm) {
				continue
			}
			if own[d] && r.droppable(d, mine, needs) {
				drop = append(drop, d)
			} else {
				held = true
			}
		}
		switch {
		case held || len(drop) == 0:
		case len(drop) == 1:
			out = append(out, idleLinePrefix+slug+idleWaitsOn+drop[0]+idleDropOne)
		default:
			out = append(out, idleLinePrefix+slug+idleWaitsOn+strings.Join(drop, idleDepJoin)+idleDropMany)
		}
	}
	return out
}

// droppable reports whether a blocked story, whose touches are mine and whose needs: line names
// needs, waits on the story d for order only: d is a story on the board an agent builds, with touches
// that share no part with mine (Overlap), and needs: does not name it.
func (r *idleRead) droppable(d string, mine []Entry, needs map[string]bool) bool {
	dfm, ok := r.fms[d]
	if !ok || needs[d] || !r.kinds[dfm["kind"]] {
		return false
	}
	theirs := Entries(r.st, dfm, r.b.Project, r.b.Repos)
	return len(theirs) > 0 && !idleClash(mine, theirs)
}

// holds reports whether the depends_on word d still keeps a story blocked. A story on the board holds
// it while it is not done, and, for a word of the story's own depends_on or stacked_on (stacker is
// its front matter), while it is not in review in the story's repo either: unblock stacks only on a
// story in review in the same repo. An epic's depends_on gets no stacking (stacker nil), so there a
// story in review holds. An epic on the board holds it while it is not done; a word that is not a plain slug, such as the hand step
// operator:x, always holds it; anything else has left the board and holds nothing. An epic with no
// story left open still counts as open here, where unblock may count it closed: that can cost a line,
// never give a false one.
func (r *idleRead) holds(d string, stacker map[string]string) bool {
	if d == "" {
		return false
	}
	if fm, ok := r.fms[d]; ok {
		stacks := stacker != nil && fm["status"] == idleReview && fm["repo"] == stacker["repo"]
		return fm["status"] != idleDone && !stacks
	}
	if fm, ok := r.epics[d]; ok {
		return fm["status"] != idleDone
	}
	return !idlePlainSlug(d)
}

// epicWaits reports whether epic's depends_on, less its parent: and less skip, names a word that
// still holds its stories (holds, with no stacking). No epic, or one not on the board, waits on nothing.
func (r *idleRead) epicWaits(epic, skip string) bool {
	for _, d := range r.epicDeps(epic) {
		if d != skip && r.holds(d, nil) {
			return true
		}
	}
	return false
}

// epicDeps is epic's depends_on words, as Deps splits them, less those its parent: names (split the
// same way, past its # comment), sorted.
func (r *idleRead) epicDeps(epic string) []string {
	fm, ok := r.epics[epic]
	if !ok || epic == "" {
		return nil
	}
	parent := map[string]bool{}
	for p := range Deps(map[string]string{"depends_on": fm["parent"]}) {
		parent[p] = true
	}
	var out []string
	for _, d := range idleSorted(Deps(fm)) {
		if d != "" && !parent[d] {
			out = append(out, d)
		}
	}
	return out
}

// epicOrder is the active epics' order-only lines: one per active epic and epic in its depends_on that
// holds its stories (holds) for nothing but order. A split epic's stories are its child epics', so a
// split dependency gets no line, as the clash check cannot see them, and so does one with no story
// left that is not done and that an agent builds: one not yet planned, whose stories the check cannot
// see either, or one left with only an after: lead story, which unblock counts closed. Otherwise the line comes when no story of the epic that is not done
// shares a touches part with a story of the dependency that is not done (each an agent's kind, and
// each needing touches for the check to tell), no such story's needs: line names the dependency or a
// story of it, and dropping the dependency would start at least one story: one blocked, of an agent's
// kind, with no held_by: and no lead hold, whose own depends_on and stacked_on (less the dependency)
// and its epic's other entries hold it by nothing. The line counts those stories.
func (r *idleRead) epicOrder() []string {
	var out []string
	for _, e := range idleSorted(r.epicSet()) {
		if r.epics[e]["status"] != idleActive {
			continue
		}
		for _, d := range r.epicDeps(e) {
			if dfm, ok := r.epics[d]; !ok || dfm["status"] == idleSplit || !r.holds(d, nil) {
				continue
			}
			if n := r.orderOnly(e, d); n > 0 {
				out = append(out, idleEpicPrefix+e+idleEpicWaits+d+idleEpicOrder+strconv.Itoa(n)+idleEpicShare+d+idleEpicExit)
			}
		}
	}
	return out
}

// orderOnly is how many of epic's stories would start were dep dropped from its depends_on and theirs,
// or 0 when a story of epic clashes with one of dep or needs it (epicOrder's rule).
func (r *idleRead) orderOnly(epic, dep string) int {
	var theirs [][]Entry
	names := map[string]bool{dep: true}
	for _, s := range r.slugs {
		fm := r.fms[s]
		if fm["epic"] != dep || fm["status"] == idleDone {
			continue
		}
		names[s] = true
		if !r.kinds[fm["kind"]] {
			continue
		}
		t := Entries(r.st, fm, r.b.Project, r.b.Repos)
		if len(t) == 0 {
			return 0
		}
		theirs = append(theirs, t)
	}
	if len(theirs) == 0 {
		return 0 // nothing of dep's to compare: unplanned, or left with only lead stories (after-only)
	}
	n := 0
	for _, s := range r.slugs {
		fm := r.fms[s]
		if fm["epic"] != epic || fm["status"] == idleDone {
			continue
		}
		for w := range idleNeeds(fm["needs"]) {
			if names[w] {
				return 0
			}
		}
		if !r.kinds[fm["kind"]] {
			continue
		}
		mine := Entries(r.st, fm, r.b.Project, r.b.Repos)
		if len(mine) == 0 {
			return 0
		}
		for _, t := range theirs {
			if idleClash(mine, t) {
				return 0
			}
		}
		if fm["status"] == idleBlocked && fm["held_by"] == "" && !r.held[s] && r.freeWithout(fm, dep) {
			n++
		}
	}
	return n
}

// freeWithout reports whether a story would be held by nothing with dep gone from its depends_on and
// its epic's: no other word of either, nor of its stacked_on, holds it.
func (r *idleRead) freeWithout(fm map[string]string, dep string) bool {
	if r.epicWaits(fm["epic"], dep) {
		return false
	}
	for d := range Links(fm) {
		if d != dep && r.holds(d, fm) {
			return false
		}
	}
	return true
}

// epicSet is the board's epics' slugs.
func (r *idleRead) epicSet() map[string]bool {
	out := map[string]bool{}
	for e := range r.epics {
		out[e] = true
	}
	return out
}

// idleSorted is set's keys, sorted.
func idleSorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// idlePlainSlug reports whether w is a plain slug, [a-z0-9-]+, as open_deps reads one.
func idlePlainSlug(w string) bool {
	if w == "" {
		return false
	}
	for _, c := range w {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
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

// ready is the ready stories' lines: the --idle mode's second half's, and the ones that name a story in
// review they clash with.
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
		if fm["status"] != idleReady || !r.kinds[fm["kind"]] || fm["held_by"] != "" || r.held[slug] || r.started(slug, fm) {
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
		blocker, entry, clash := r.clashesRunning(slug, fm, mine, running)
		if clash && blocker == "" {
			continue
		}
		has, err := r.branched(slug, fm)
		if err != nil {
			return nil, err
		}
		if has {
			continue
		}
		if blocker != "" {
			out = append(out, idleLinePrefix+slug+idleNoBuild+idleClashOn+blocker+idleClashPR+entry+idleClashFix+blocker+idleClashAdd+slug+idleClashEnd)
			continue
		}
		exit := "swarm.sh story --strict " + slug
		if c := r.conductor(fm["epic"]); c != "" {
			exit = "swarm.sh tell " + c + " note <file>"
			if r.unread(c) {
				exit = UnreadRestart(c, fm["epic"])
			}
		}
		out = append(out, idleLinePrefix+slug+idleNoBuild+idleExit+exit)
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
// story waits on the other (Links): a stacked start builds on its parent's branch. blocker is the first
// of those in review, and entry the first of its entries that clashes, as file or file:part; both are ""
// when every one that clashes is a build not in review.
func (r *idleRead) clashesRunning(slug string, fm map[string]string, mine []Entry, running []idleRunning) (blocker, entry string, clash bool) {
	links := Links(fm)
	for _, run := range running {
		if run.slug == slug || links[run.slug] || Links(r.fms[run.slug])[slug] {
			continue
		}
		hit := clashing(run.entries, mine)
		if len(hit) == 0 {
			continue
		}
		if r.fms[run.slug]["status"] == idleReview {
			return run.slug, hit[0], true
		}
		clash = true
	}
	return "", "", clash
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
