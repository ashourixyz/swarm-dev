package tidy

// tidy.go is `tidy [--yes]`: bin/lib/lifecycle.sh's tidy_panes loop (Panes), tidy_worktrees
// (Worktrees) and kb_size (KBSize). The panes to close come from the caller (the binary's _tidy-panes
// pick, cmd/swarm/tidy_panes.go), herdr's pane list and pane close and the disk size come in as func
// fields, and git runs through iface.Repo with each run bounded.

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// tidyGitBound bounds each git run but base.Pick's, which has its own (base.GitBound). Bash ran these
// with no bound; a run cut at it reads as a git that failed.
const tidyGitBound = 2 * time.Minute

// tidyHerdrBound bounds each herdr pane list and pane close. Bash ran them with no bound; one cut at it
// reads as a herdr that failed.
const tidyHerdrBound = 10 * time.Second

// The words of tidy's lines and the git names it reads.
const (
	tidyDonePrefix  = "done;"
	tidyDetached    = "-"
	tidyBoardPrefix = "board/"
	tidyOriginRefs  = "refs/remotes/origin/"
	tidyHeadsPrefix = "refs/heads/"
	tidyStories     = "/stories/"
	tidyStoryEnd    = ".md"
	tidyShortSHA    = 7
)

// tidyMergedOnly is the board branches a closed PR's row never removes: a plan's, whose critic.json
// board-pr done clears, and a stage PR's, whose worktree says to next that the stage's PR is still there.
var tidyMergedOnly = regexp.MustCompile(`^board/(?:plan-|scope-|stage-v)`)

// The lines of git worktree list --porcelain that tidy reads.
const (
	tidyPorcWorktree = "worktree "
	tidyPorcHead     = "HEAD "
	tidyPorcBranch   = "branch " + tidyHeadsPrefix
	tidyPorcLocked   = "locked"
)

// kb_size's steps, in KB.
const (
	tidyKBPerMB = 1024
	tidyKBPerGB = 1024 * 1024
)

// HeadsEnd is how close_heads' read of a repo's open PRs went, as its exit code.
type HeadsEnd int

const (
	// HeadsRead is close_heads' 0: the heads were read.
	HeadsRead HeadsEnd = iota
	// HeadsNoOrigin is its 1: the repo has no origin, so no PR.
	HeadsNoOrigin
	// HeadsUnknown is its 2: gh could not tell.
	HeadsUnknown
	// HeadsOriginUnread is its 3: git could not read the repo's origin.
	HeadsOriginUnread
)

// Closers is what tidy reads open PRs and logs closed panes with, as cmd/swarm/close_panes.go's
// newTidyClosers fills it.
type Closers struct {
	// OpenHeads is close_heads <dir>: the head branch of each open PR on dir's origin, and how the read
	// went. Worktrees calls it at most once.
	OpenHeads func(dir string) ([]string, HeadsEnd)
	// PaneClosed is pane_closed <pane> <name> <recorded>: events.tsv's pane-closed line for a pane tidy
	// closed, with the name the pane's tab record held ("" for none).
	PaneClosed func(pane, name, recorded string)
}

// Pane is one line of the _tidy-panes pick: a pane tidy may close, or keeps and names (Keep), with its
// agent's name, why, and the tab record file under StateDir that names it.
type Pane struct {
	Pane, Name, Reason, Tab string
	Keep                    bool
}

// Deps are what Panes, Worktrees, OldLeads and StopOldLeads read, write and run. Out is tidy's stdout and
// Err its stderr.
type Deps struct {
	Closers
	Repo     iface.Repo
	Store    iface.Store
	Out, Err io.Writer
	Project  string // PROJECT_DIR
	IsGit    bool   // PROJECT_IS_GIT
	Board    string // BOARD
	StateDir string // STATE_DIR
	Branches string // base_branches, as base.Pick takes it
	Me       string // HERDR_PANE_ID; "" when unset
	// Closable is herdr's two lists read and the _tidy-panes pick over them; its error is tidy's die
	// for a list that could not be read.
	Closable func() ([]Pane, error)
	// PaneList is herdr pane list's stdout (iface.Workspaces' PaneList).
	PaneList func(bound time.Duration) ([]byte, error)
	// PaneClose is herdr pane close <pane> (iface.Panes' PaneClose).
	PaneClose func(pane string, bound time.Duration) (stdout, stderr string, err error)
	// DiskKB is du -sk's number for path; on an error, the number it could count.
	DiskKB func(path string) (int64, error)
	// ProcessesWide is ps -A -ww -o columns' stdout (iface.AgentRunner's ProcessesWide). Only OldLeads,
	// at most once, and StopOldLeads call it.
	ProcessesWide func(columns string, bound time.Duration) (string, error)
}

// Panes is tidy_panes past its herdr reads: each pane Closable gives, listed, then each kept one
// named; with yes, each listed pane closed, its lines dropped from its tab record (every line whose
// first field is the pane, a record left empty removed), PaneClosed called with the name the record
// held, and `closed <n>`. yes with no Me refuses before any read. Its error is tidy's die, past
// "swarm: ".
func Panes(d Deps, yes bool) error {
	if yes && d.Me == "" {
		return errors.New("tidy --yes: HERDR_PANE_ID is not set, so this pane could not be kept open")
	}
	all, err := d.Closable()
	if err != nil {
		return err
	}
	var closing []Pane
	var b strings.Builder
	for _, p := range all {
		if !p.Keep {
			closing = append(closing, p)
		}
	}
	for _, p := range closing {
		if strings.HasPrefix(p.Reason, tidyDonePrefix) {
			b.WriteString("  close " + p.Name + " (" + p.Reason + ")  [" + p.Tab + " " + p.Pane + "]\n")
		} else {
			b.WriteString("  " + p.Name + "  " + p.Reason + "  [" + p.Tab + " " + p.Pane + "]\n")
		}
	}
	for _, p := range all {
		if p.Keep {
			b.WriteString("  keep " + p.Name + " (" + p.Reason + ")  [" + p.Tab + " " + p.Pane + "]\n")
		}
	}
	switch {
	case len(closing) == 0:
		b.WriteString("no pane to close\n")
	case !yes:
		b.WriteString("(swarm.sh tidy --yes closes them)\n")
	}
	tidySay(d.Out, b.String())
	if len(closing) == 0 || !yes {
		return nil
	}
	n := 0
	for _, p := range closing {
		if _, _, err := d.PaneClose(p.Pane, tidyHerdrBound); err != nil {
			tidySay(d.Out, "could not close "+p.Pane+" ("+p.Name+")\n")
			continue
		}
		rec, err := tidyDropPane(d.Store, d.StateDir+"/"+p.Tab, p.Pane)
		if err != nil {
			return errors.New("tidy: closed " + p.Pane + " but could not update " + d.StateDir + "/" + p.Tab)
		}
		d.PaneClosed(p.Pane, p.Name, rec)
		n++
	}
	tidySay(d.Out, "closed "+strconv.Itoa(n)+"\n")
	return nil
}

// tidyDropPane drops every line of the tab record at path whose first field is pane, as awk's
// `$1 != p` does, and removes a record left empty. It gives the name the first two-field line for the
// pane held, "" when none did.
func tidyDropPane(st iface.Store, path, pane string) (string, error) {
	data, err := st.ReadFile(path)
	if err != nil {
		return "", err
	}
	rec, found := "", false
	var kept strings.Builder
	for _, line := range tidyLines(string(data)) {
		f := tidyFields(line)
		if len(f) == 0 || f[0] != pane {
			kept.WriteString(line + "\n")
			continue
		}
		if !found && len(f) == 2 {
			rec, found = f[1], true
		}
	}
	if kept.Len() == 0 {
		return rec, st.Remove(path)
	}
	return rec, st.WriteAtomic(path, []byte(kept.String()))
}

// tidyLines is text's lines as awk reads them: split on LF, a last line with no LF still a line.
func tidyLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// tidyFields is line's fields as awk's default FS splits them: on runs of spaces and tabs.
func tidyFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
}

// tidySay writes s to w; tidy's echo to a stdout that is gone loses the line, not the run.
func tidySay(w io.Writer, s string) { _, _ = io.WriteString(w, s) }

// tidyTree is one worktree git lists: its folder, HEAD, branch (tidyDetached when detached) and whether
// git has locked it.
type tidyTree struct {
	path, head, branch string
	locked             bool
}

// tidyRun is one run of Worktrees: tidy_worktrees' locals.
type tidyRun struct {
	d       Deps
	wtdir   string
	panes   [][2]string // herdr's panes, id and cwd; read once
	read    bool        // panes was read
	heads   map[string]bool
	headsOK HeadsEnd
	asked   bool           // OpenHeads was called
	every   []tidyTree     // every worktree git listed, the main checkout and those outside wtdir too
	ends    map[string]End // the rows of .swarm/pr-ends.tsv, by branch
	base    string
	fetched bool
}

// Worktrees is tidy_worktrees: the worktrees of Project under <repo>-wt/ that hold nothing to lose.
// One is removable when, in this order: its folder name is no story on the board; git has not locked
// it; it is not a board/<name> branch with no origin ref (its board PR is not opened yet); no herdr
// pane is open in it or under it; its branch has no open PR; git status prints nothing in it; and its
// HEAD is on origin/<branch> or on origin's base branch, fetched once. A branch with a row in
// .swarm/pr-ends.tsv (a board/* or release/v* one) skips the origin ref and the HEAD on origin, and
// ended decides in their place. A folder removed by hand is skipped. It lists each removable one, then
// each kept one with the first reason that kept it. With yes it removes each (never --force), and the
// local branch of one its row removed, runs git worktree prune and prints `removed <n> of <m>
// worktrees, freed <size>`. herdr's pane list, the open PRs and the base are read only once a worktree
// gets that far, and at most once. Rows that cannot be read are said once on Err and count as none. It
// returns tidy_worktrees' exit: 1 when git cannot list the worktrees or herdr gives no pane list, else 0.
func Worktrees(d Deps, yes bool) int {
	if !d.IsGit {
		tidySay(d.Out, "worktrees: the project is not a git repo, so none were looked at\n")
		return 0
	}
	r := &tidyRun{d: d, wtdir: strings.TrimSuffix(boardstate.WorktreeFor(d.Project, "x"), "/x")}
	trees, ok := r.list()
	if !ok {
		tidySay(d.Out, "worktrees: git could not list the worktrees of "+d.Project+"\n")
		return 1
	}
	if len(trees) == 0 {
		tidySay(d.Out, "worktrees: none under "+r.wtdir+"\n")
		return 0
	}
	tidySay(d.Out, "worktrees under "+r.wtdir+":\n")
	var err error
	if r.ends, err = ReadEnds(d.Store, d.Project); err != nil {
		tidySay(d.Err, "swarm: tidy: cannot read "+d.Project+EndsFile+", so no worktree is judged by its ended PR: "+err.Error()+"\n")
	}
	var kept strings.Builder
	var gone []tidyTree
	for _, t := range trees {
		if !tidyIsDir(d.Store, t.path) {
			continue
		}
		why, ok := r.keep(t)
		if !ok {
			tidySay(d.Out, "worktrees: herdr gave no pane list, so none were removed\n")
			return 1
		}
		if why != "" {
			kept.WriteString("  keep    " + tidyBase(t.path) + "  " + why + "\n")
			continue
		}
		gone = append(gone, t)
		where := t.branch
		if where == tidyDetached {
			where = "detached HEAD"
		}
		safe := "HEAD on origin"
		if e, ok := r.ends[t.branch]; ok {
			safe = "its PR " + e.URL + " " + e.State + " at HEAD " + tidyShort(t.head)
		}
		tidySay(d.Out, "  remove  "+tidyBase(t.path)+"  ("+where+": nothing uncommitted, "+safe+")\n")
	}
	tidySay(d.Out, kept.String())
	m := strconv.Itoa(len(gone))
	if len(gone) == 0 {
		tidySay(d.Out, "no worktree to remove\n")
		return 0
	}
	if !yes {
		tidySay(d.Out, "(swarm.sh tidy --yes removes the "+m+" marked remove)\n")
		return 0
	}
	r.remove(gone)
	return 0
}

// remove is Worktrees' --yes: each worktree removed with no --force, its size counted first, and then
// the local branch of one its PR's row removed; then git worktree prune and the count.
func (r *tidyRun) remove(gone []tidyTree) {
	n, freed := 0, int64(0)
	for _, t := range gone {
		kb, _ := r.d.DiskKB(t.path)
		got, err := r.git(r.d.Project, "worktree", "remove", t.path)
		if err == nil && got.Code == 0 && !got.TimedOut {
			n++
			freed += kb
			if _, ok := r.ends[t.branch]; ok {
				r.dropBranch(t)
			}
			continue
		}
		tidySay(r.d.Out, "could not remove "+tidyBase(t.path)+": "+tidyFirst(got, err)+"\n")
	}
	got, err := r.git(r.d.Project, "worktree", "prune")
	tidySay(r.d.Out, got.Stdout)
	tidySay(r.d.Err, got.Stderr)
	if err != nil || got.Code != 0 || got.TimedOut {
		tidySay(r.d.Out, "worktrees: git worktree prune failed in "+r.d.Project+"\n")
	}
	tidySay(r.d.Out, "removed "+strconv.Itoa(n)+" of "+strconv.Itoa(len(gone))+" worktrees, freed "+KBSize(freed)+"\n")
}

// dropBranch deletes t's local branch while it is still at the HEAD keep checked: update-ref refuses one
// that moved since, which stays with what it gained.
func (r *tidyRun) dropBranch(t tidyTree) {
	got, err := r.git(r.d.Project, "update-ref", "-d", tidyHeadsPrefix+t.branch, t.head)
	if err != nil || got.Code != 0 || got.TimedOut {
		tidySay(r.d.Out, "could not delete branch "+t.branch+": "+tidyFirst(got, err)+"\n")
		return
	}
	tidySay(r.d.Out, "deleted branch "+t.branch+"\n")
}

// tidyFirst is the first line of why a git run failed: err, or what git printed.
func tidyFirst(got iface.GitResult, err error) string {
	why := got.Stdout + got.Stderr
	if err != nil {
		why = err.Error()
	}
	first, _, _ := strings.Cut(strings.TrimRight(why, "\n"), "\n")
	return first
}

// list is git worktree list --porcelain, each worktree whose folder is right under wtdir, as git
// names it or through any symlink in the way, with every one git listed kept in r.every; ok is false
// when git fails.
func (r *tidyRun) list() ([]tidyTree, bool) {
	real := r.wtdir
	if tidyIsDir(r.d.Store, r.wtdir) {
		if p, err := r.d.Store.RealPath(r.wtdir); err == nil {
			real = p
		}
	}
	got, err := r.git(r.d.Project, "worktree", "list", "--porcelain")
	tidySay(r.d.Err, got.Stderr)
	if err != nil || got.Code != 0 || got.TimedOut {
		return nil, false
	}
	r.every = tidyEveryTree(got.Stdout)
	return tidyTrees(got.Stdout, r.wtdir, real), true
}

// TreeBranches is the branch of each worktree that tidyTrees finds in porcelain, in its order, with none
// for a detached one. reconcile asks GitHub about them.
func TreeBranches(porcelain, wtdir, real string) []string {
	var branches []string
	for _, t := range tidyTrees(porcelain, wtdir, real) {
		if t.branch != tidyDetached {
			branches = append(branches, t.branch)
		}
	}
	return branches
}

// tidyTrees reads git worktree list --porcelain's output: each worktree whose folder is right under
// wtdir, or under real, the same folder with its symlinks followed.
func tidyTrees(porcelain, wtdir, real string) []tidyTree {
	return slices.DeleteFunc(tidyEveryTree(porcelain), func(t tidyTree) bool {
		up := t.path
		if i := strings.LastIndex(up, "/"); i >= 0 {
			up = up[:i]
		}
		return up != wtdir && up != real
	})
}

// tidyEveryTree reads every worktree in git worktree list --porcelain's output, the main checkout first.
func tidyEveryTree(porcelain string) []tidyTree {
	var trees []tidyTree
	var t *tidyTree
	for _, line := range tidyLines(porcelain) {
		switch {
		case strings.HasPrefix(line, tidyPorcWorktree):
			trees = append(trees, tidyTree{path: line[len(tidyPorcWorktree):], branch: tidyDetached})
			t = &trees[len(trees)-1]
		case t == nil:
		case strings.HasPrefix(line, tidyPorcHead):
			if f := tidyFields(line); len(f) > 1 {
				t.head = f[1]
			}
		case strings.HasPrefix(line, tidyPorcBranch):
			t.branch = line[len(tidyPorcBranch):]
		case strings.HasPrefix(line, tidyPorcLocked):
			t.locked = true
		}
	}
	return trees
}

// keep is the first reason that keeps t, "" for none; ok is false when herdr gave no pane list.
func (r *tidyRun) keep(t tidyTree) (string, bool) {
	name := tidyBase(t.path)
	end, hasEnd := r.ends[t.branch]
	switch {
	case r.d.Store.IsFile(r.d.Board + tidyStories + name + tidyStoryEnd):
		return "its story is on the board", true
	case t.locked:
		return "it is locked (git worktree unlock it first)", true
	case !hasEnd && strings.HasPrefix(t.branch, tidyBoardPrefix) && !r.ok(r.d.Project, "show-ref", "-q", "--verify", tidyOriginRefs+t.branch):
		return "its board PR is not opened yet", true
	}
	pane, ok := r.paneIn(t.path, r.wtdir+"/"+name)
	if !ok || pane != "" {
		return pane, ok
	}
	if why := r.openPR(t.branch); why != "" {
		return why, true
	}
	got, err := r.git(t.path, "status", "--porcelain")
	switch {
	case err != nil || got.Code != 0 || got.TimedOut:
		return "git status fails in it", true
	case strings.TrimRight(got.Stdout, "\n") != "":
		return "it has uncommitted work", true
	case hasEnd:
		return r.ended(t, end), true
	}
	return r.onOrigin(t), true
}

// ended is why t stays though e says its branch's PR ended, "" when it goes: e is a whole row, t's HEAD is
// exactly that PR's head, the branch is checked out nowhere else, and a plan, scope or stage PR merged.
func (r *tidyRun) ended(t tidyTree, e End) string {
	switch {
	case e.Unreadable:
		return "its row in " + EndsFile[1:] + " cannot be read, so whether its PR ended at its HEAD is unknown"
	case !endHead.MatchString(t.head):
		return "git gave no whole commit for its HEAD (" + strconv.Quote(t.head) + "), so whether its PR " + e.URL + " ended there is unknown"
	case t.head != e.Head:
		return "it has unpushed work (its HEAD " + tidyShort(t.head) + " is not " + tidyShort(e.Head) + ", where its PR " + e.URL + " " + e.State + ")"
	}
	for _, o := range r.every {
		if o.branch == t.branch && o.path != t.path {
			return "its branch " + t.branch + " is checked out at " + o.path + " too"
		}
	}
	if e.State != EndMerged && tidyMergedOnly.MatchString(t.branch) {
		return "its PR " + e.URL + " closed unmerged; swarm.sh board-pr done " + strings.TrimPrefix(t.branch, tidyBoardPrefix) + " clears it"
	}
	return ""
}

// paneIn names the first herdr pane open in folder a or b or under either, read once; ok is false
// when herdr gave no pane list.
func (r *tidyRun) paneIn(a, b string) (string, bool) {
	if !r.read {
		r.read = true
		out, err := r.d.PaneList(tidyHerdrBound)
		if err != nil {
			return "", false
		}
		if r.panes, err = tidyPaneCwds(out); err != nil {
			return "", false
		}
	}
	for _, p := range r.panes {
		c := p[1]
		if c != "" && (c == a || strings.HasPrefix(c, a+"/") || c == b || strings.HasPrefix(c, b+"/")) {
			return "pane " + p[0] + " is open in it", true
		}
	}
	return "", true
}

// tidyPaneCwds is each pane in herdr's pane list, its id (- for none) and its cwd less trailing
// slashes, as tidy_worktrees' json read them; an error for a list with no result.panes.
func tidyPaneCwds(out []byte) ([][2]string, error) {
	var list struct {
		Result struct {
			Panes *[]struct {
				Pane *string `json:"pane_id"`
				Cwd  *string `json:"cwd"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	if list.Result.Panes == nil {
		return nil, errors.New("herdr's pane list has no result.panes")
	}
	var got [][2]string
	for _, p := range *list.Result.Panes {
		id := tidyText(p.Pane)
		if id == "" {
			id = tidyDetached
		}
		got = append(got, [2]string{id, strings.TrimRight(tidyText(p.Cwd), "/")})
	}
	return got, nil
}

// tidyText is s, or "" for a field herdr left out or gave as null.
func tidyText(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// openPR is why branch's open PR keeps its worktree, "" for none; the open PRs are read once, and a
// detached HEAD has no PR.
func (r *tidyRun) openPR(branch string) string {
	if branch == tidyDetached {
		return ""
	}
	if !r.asked {
		r.asked = true
		var heads []string
		heads, r.headsOK = r.d.OpenHeads(r.d.Project)
		r.heads = map[string]bool{}
		for _, h := range heads {
			r.heads[h] = true
		}
	}
	switch {
	case r.headsOK == HeadsRead && r.heads[branch]:
		return "its branch " + branch + " has an open PR"
	case r.headsOK == HeadsUnknown:
		return "gh could not list the open PRs, so whether " + branch + " has one is unknown"
	case r.headsOK == HeadsOriginUnread:
		return "git could not read the repo's origin, so whether " + branch + " has an open PR is unknown"
	}
	return ""
}

// onOrigin is why t's HEAD keeps it, "" when origin/<branch> or origin's base branch (fetched once)
// holds it.
func (r *tidyRun) onOrigin(t tidyTree) string {
	if t.branch != tidyDetached && r.ok(r.d.Project, "merge-base", "--is-ancestor", t.head, tidyOriginRefs+t.branch) {
		return ""
	}
	if !r.fetched {
		r.fetched = true
		b, err := base.Pick(base.Input{Repo: r.d.Repo, Dir: r.d.Project, Branches: r.d.Branches, Stdout: io.Discard, Stderr: r.d.Err})
		if err != nil {
			tidySay(r.d.Err, "swarm: "+err.Error()+"\n")
		}
		r.base = b
	}
	short := tidyShort(t.head)
	if r.base == "" {
		return "origin's base branch could not be fetched, so whether its HEAD " + short + " is on origin is unknown"
	}
	if r.ok(r.d.Project, "merge-base", "--is-ancestor", t.head, tidyOriginRefs+r.base) {
		return ""
	}
	where := "its detached HEAD " + short + " is not on origin/" + r.base
	if t.branch != tidyDetached {
		where = "its HEAD " + short + " is on neither origin/" + t.branch + " nor origin/" + r.base
	}
	return "it has commits not on origin (" + where + ")"
}

// git runs git -C dir args under tidyGitBound.
func (r *tidyRun) git(dir string, args ...string) (iface.GitResult, error) {
	return r.d.Repo.Run(iface.GitCall{Dir: dir, Bound: tidyGitBound, Args: args})
}

// ok is whether git -C dir args exited 0 within its bound; its output is dropped.
func (r *tidyRun) ok(dir string, args ...string) bool {
	got, err := r.git(dir, args...)
	return err == nil && got.Code == 0 && !got.TimedOut
}

// tidyIsDir is bash's [[ -d p ]]: p, its symlinks followed, is a folder.
func tidyIsDir(st iface.Store, p string) bool {
	fi, err := st.Stat(p)
	return err == nil && fi.IsDir()
}

// tidyShort is the first tidyShortSHA characters of a commit, all of a shorter one.
func tidyShort(sha string) string { return sha[:min(len(sha), tidyShortSHA)] }

// tidyBase is ${p##*/}: all after p's last slash.
func tidyBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// KBSize is kb_size <kb>: a size in KB as tidy prints it, in whole KB under 1 MB, whole MB (cut, not
// rounded) under 1 GB, and GB to one decimal place from there.
func KBSize(kb int64) string {
	switch {
	case kb < tidyKBPerMB:
		return strconv.FormatInt(kb, 10) + " KB"
	case kb < tidyKBPerGB:
		return strconv.FormatInt(kb/tidyKBPerMB, 10) + " MB"
	}
	return strconv.FormatFloat(float64(kb)/tidyKBPerGB, 'f', 1, 64) + " GB"
}
