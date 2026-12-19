// Package stack is a stacked story's start, from stack_start, stack_brief and merge_clash in
// bin/lib/build.sh: the worktree on story/<slug> at the first parent's open PR branch, each other
// parent's branch merged in, a parent whose merge conflicts left out, the stacked event, and the
// brief's stacked lines. Nothing runs it yet: story-port wires Start and Brief and deletes the bash.
//
// It starts no process itself. Git runs through Repo, each call under a bound, and each parent's open
// PR is read through Parent, which the wiring fills with unblock.Board's ParentBranch, whose gh the
// Board's Wait bounds.
package stack

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

const (
	stackBranch = "story/"  // a story's branch is story/<slug>
	stackOrigin = "origin/" // a parent's branch is fetched to origin/<branch>
	stackEvent  = "stacked" // the event Start records, which stacked_parents reads
)

// The exits a git that stopped the start gives, as within (bin/lib/merge.sh) gives them: 127 for one
// that did not start, 142 for one cut at its bound, 128+N for one signal N killed. A die exits 1.
const (
	stackNoStart = 127
	stackCut     = 142
	stackSignal  = 128
	stackDie     = 1
)

// Deps is what Start is handed. NetBound bounds the fetch of each parent's branch and LocalBound every
// other git. Sign is sign_commits = true: each merge of a parent is signed with -S.
type Deps struct {
	Repo iface.Repo
	// Parent is the open PR a stacked story starts on for one parent, and its head branch, for the
	// repo at dir: unblock.Board's ParentBranch, failing with unblock.ErrNoOpenPR when there is none.
	Parent     func(dir, slug string) (unblock.Parent, error)
	Events     *events.Appender
	Now        func() time.Time
	NetBound   time.Duration
	LocalBound time.Duration
	Sign       bool
}

// Started is what Start made: each parent's PR URL in the parents' order (STACK_PRS), the parents
// merged in, the first among them (STACK_MERGED), a `<p>: conflicts with <q> in <files>` line per
// parent left out (STACK_LEFT), and the branches of the parents merged in. The caller records those
// branches with `_stack-allow set <slug> <branches>`, the ones the guard lets the builder merge, and
// a failed write there warns and starts the build all the same, as stack_start's did.
type Started struct {
	PRs      []string
	Merged   []string
	Left     []string
	Branches []string
}

// Refusal is a start that stopped. Text is die's text past "swarm: ", and Code is then 1. A git that
// stopped the start as set -e stopped bash has no Text: Code is its exit and Stderr what it wrote,
// which bash let through. Blocked is a start whose story goes back to blocked, before anything is
// made: the caller sets the status, as stack_start's set_status did, then dies.
type Refusal struct {
	Text    string
	Stderr  string
	Code    int
	Blocked bool
}

func (r Refusal) Error() string {
	if r.Text != "" {
		return r.Text
	}
	return "git exited " + strconv.Itoa(r.Code) + ": " + strings.TrimSpace(r.Stderr)
}

// Clashed is why merging a ref failed (merge_clash): Line says it, Files are the files git left
// unmerged, and With is the first merged ref that changes one of them, or the first merged ref when
// none does. With no file unmerged, With is empty and Line names what the ref was merged into.
type Clashed struct {
	Line  string
	With  string
	Files []string
}

// Start is stack_start: story/<slug> made at wt, in the repo at src, on the first parent's open PR
// branch, fetched from origin, with --no-track, so a plain push never reaches the parent's branch.
// Each other parent's branch is merged in, signed under Sign. A merge that conflicts is aborted and
// its parent left out, and the start goes on. Any other failed merge removes the worktree and the
// branch and refuses, naming what it was merged into and why. A parent with no open PR, PRs that
// cannot be told apart, or a branch git cannot fetch refuses with Blocked, before anything is made.
// Once every parent is in or left out, it records the stacked event, `ok (on <merged>[; left ...])`.
func (d Deps) Start(slug, src, wt string, parents []string) (Started, error) {
	if len(parents) == 0 {
		return Started{}, Refusal{Text: slug + ": no parent to stack on, so nothing was made", Code: stackDie}
	}
	s, refs, err := d.fetchParents(slug, src, parents)
	if err != nil {
		return Started{}, err
	}
	branch := stackBranch + slug
	if res := d.git(d.LocalBound, src, "worktree", "add", "-q", "--no-track", "-b", branch, wt, refs[0]); !stackOK(res) {
		return Started{}, stackBare(res)
	}
	merged := refs[:1:1]
	s.Merged = parents[:1:1]
	s.Branches = []string{strings.TrimPrefix(refs[0], stackOrigin)}
	for i := 1; i < len(parents); i++ {
		args := []string{"merge", "-q", "--no-edit"}
		if d.Sign {
			args = append(args, "-S")
		}
		res := d.git(d.LocalBound, wt, append(args, refs[i])...)
		if stackOK(res) {
			merged = append(merged, refs[i])
			s.Merged = append(s.Merged, parents[i])
			s.Branches = append(s.Branches, strings.TrimPrefix(refs[i], stackOrigin))
			continue
		}
		c := d.Clash(wt, refs[i], merged, stackLastLine(res))
		if len(c.Files) > 0 && stackOK(d.git(d.LocalBound, wt, "merge", "--abort")) {
			s.Left = append(s.Left, parents[i]+": conflicts with "+stackSlugOf(c.With, refs[:i], parents)+" in "+strings.Join(c.Files, ", "))
			continue
		}
		return Started{}, d.undo(src, wt, branch, slug+": "+c.Line+"; no worktree or branch was made")
	}
	_ = d.Events.Append(d.Now(), stackEvent, slug, s.On()) // record_event: a failed append starts the build all the same
	return s, nil
}

// fetchParents reads each parent's open PR and fetches its branch to origin/<branch>, giving the PR
// URLs and the refs; a parent it cannot read or fetch refuses with Blocked.
func (d Deps) fetchParents(slug, src string, parents []string) (Started, []string, error) {
	var s Started
	var refs []string
	again := ", so " + slug + " is blocked again and nothing was made"
	for _, p := range parents {
		got, err := d.Parent(src, p)
		if errors.Is(err, unblock.ErrNoOpenPR) {
			return s, nil, stackBlocked(slug + ": " + p + " has no open PR on " + stackBranch + p + " (or git or gh cannot reach it)" + again)
		}
		if err != nil {
			return s, nil, stackBlocked(slug + ": " + stackLast(err.Error()) + "; " + slug + " is blocked again and nothing was made")
		}
		spec := "+refs/heads/" + got.Branch + ":refs/remotes/" + stackOrigin + got.Branch
		if !stackOK(d.git(d.NetBound, src, "fetch", "-q", "origin", spec)) {
			return s, nil, stackBlocked(slug + ": " + p + "'s open PR " + got.URL + " is on " + got.Branch + ", which git cannot fetch from origin" + again)
		}
		s.PRs = append(s.PRs, got.URL)
		refs = append(refs, stackOrigin+got.Branch)
	}
	return s, refs, nil
}

// undo removes the worktree and the branch a failed merge leaves, then refuses with text. A removal
// that fails stops there, as set -e stopped bash.
func (d Deps) undo(src, wt, branch, text string) error {
	if res := d.git(d.LocalBound, src, "worktree", "remove", "--force", wt); !stackOK(res) {
		return stackBare(res)
	}
	if res := d.git(d.LocalBound, src, "branch", "-q", "-D", branch); !stackOK(res) {
		return stackBare(res)
	}
	return Refusal{Text: text, Code: stackDie}
}

// Clash is merge_clash: why merging ref failed in wt, after the refs merged so far, with last the
// last line git printed. A ref whose merge-base or diff cannot be read changes no file.
func (d Deps) Clash(wt, ref string, merged []string, last string) Clashed {
	files := stackLines(d.git(d.LocalBound, wt, "diff", "--name-only", "--diff-filter=U"))
	if len(files) == 0 {
		return Clashed{Line: "cannot merge " + ref + " into " + strings.Join(merged, " + ") + " (" + last + ")"}
	}
	with := merged[0]
	for _, r := range merged {
		if d.changesAny(wt, r, ref, files) {
			with = r
			break
		}
	}
	return Clashed{Line: ref + " and " + with + " conflict in " + strings.Join(files, ", "), With: with, Files: files}
}

// changesAny says whether r changes one of files since it and ref parted.
func (d Deps) changesAny(wt, r, ref string, files []string) bool {
	base := d.git(d.LocalBound, wt, "merge-base", r, ref)
	if !stackOK(base) {
		return false
	}
	for _, f := range stackLines(d.git(d.LocalBound, wt, "diff", "--name-only", strings.TrimSpace(base.Stdout), r)) {
		if slices.Contains(files, f) {
			return true
		}
	}
	return false
}

// On is the stacked event's outcome (STACK_ON): `ok (on <merged>)`, with `; left <line>` per parent
// left out before the `)`. stacked_parents reads both parts.
func (s Started) On() string {
	on := "ok (on " + strings.Join(s.Merged, " ")
	for _, l := range s.Left {
		on += "; left " + l
	}
	return on + ")"
}

// Brief is stack_brief: the brief's stacked lines, each ending in a LF. They name the branches the
// story starts on, a line per parent left out saying its code reaches the branch through base once its
// PR merges, and ask for the PR against base with `Merge after <every parent's PR>`.
func (s Started) Brief(base string) string {
	var b strings.Builder
	b.WriteString("This story is stacked: your branch starts on the branches of " + strings.Join(s.Merged, " ") + ", whose PRs are still open.\n")
	for _, l := range s.Left {
		p, rest, _ := strings.Cut(l, ":")
		b.WriteString(p + " is left out, as its branch" + rest + ": its code is not in yours. It reaches your branch through `" + base +
			"` once its PR merges, when `swarm.sh status` says to merge `origin/" + base + "` in.\n")
	}
	b.WriteString("Open your PR against `" + base + "` all the same, with `Merge after " + strings.Join(s.PRs, " ") + "` in its body.\n")
	return b.String()
}

// git runs git -C dir args under bound. A git that could not start is stackNoStart, with why on Stderr.
func (d Deps) git(bound time.Duration, dir string, args ...string) iface.GitResult {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: bound, Args: args})
	if err != nil {
		return iface.GitResult{Code: stackNoStart, Stderr: err.Error() + "\n"}
	}
	return res
}

// stackOK says git exited 0 within its bound.
func stackOK(res iface.GitResult) bool { return res.Code == 0 && !res.TimedOut }

// stackBare is a git that stopped the start, with the exit bash's shell would give it.
func stackBare(res iface.GitResult) Refusal {
	code := res.Code
	switch {
	case res.TimedOut:
		code = stackCut
	case code < 0:
		code = stackSignal - code
	}
	return Refusal{Stderr: res.Stderr, Code: code}
}

// stackBlocked is a die that sends the story back to blocked.
func stackBlocked(text string) Refusal { return Refusal{Text: text, Code: stackDie, Blocked: true} }

// stackLastLine is the last line a failed git printed, as `${why##*$'\n'}` takes it from its 2>&1:
// stderr's, where git says why, or stdout's when stderr is empty.
func stackLastLine(res iface.GitResult) string {
	if strings.TrimRight(res.Stderr, "\n") != "" {
		return stackLast(res.Stderr)
	}
	return stackLast(res.Stdout)
}

// stackLast is s's last line once its trailing LFs are cut, as $( ) cuts them.
func stackLast(s string) string {
	s = strings.TrimRight(s, "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// stackLines is what a git that exited 0 printed, a line each; none when it failed or printed nothing.
func stackLines(res iface.GitResult) []string {
	out := strings.TrimRight(res.Stdout, "\n")
	if !stackOK(res) || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// stackSlugOf is the parent whose ref is ref, or ref itself when none is.
func stackSlugOf(ref string, refs, parents []string) string {
	for i, r := range refs {
		if r == ref {
			return parents[i]
		}
	}
	return ref
}
