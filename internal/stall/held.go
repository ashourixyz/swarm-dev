package stall

// This file holds the two worktree reads a wait --stall makes on a builder's story, rule for rule with
// the bash in bin/lib/agents.sh that they replace:
//   - WorkTime is story_work_time: when the story's worktree last showed work.
//     Edits is its answer without the commit, with what could not be read, for internal/work.
//   - SignHeld is sign_held: whether the worktree holds work its signer cannot sign, logging each
//     change of that verdict as an incident under a lock.
//
// cmd/swarm/stall_reads.go fills Held's funcs from the adapters, and Stalled's WorkTime and SignHeld
// with these.

import (
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// StallPaths is how many of a worktree's changed and untracked files WorkTime and Edits read the mtime of
// (the bash's STALL_PATHS).
const StallPaths = 300

// The verdicts of signing's probe (sign_blocked) that SignHeld acts on; any other logs nothing.
const (
	heldBlocked = "blocked"
	heldClear   = "clear"
)

// heldLockSuffix ends the lock folder SignHeld takes under PaneDir, after the agent's name.
const heldLockSuffix = ".sign.lock"

// heldLockStale is the age past which SignHeld clears a lock a killed wait left, as find -mmin +1.
const heldLockStale = time.Minute

// heldIncidentKind and heldIncidentLine pick the incidents SignHeld compares its line with: the
// events.tsv kind, and the outcome's start.
const heldIncidentKind = "incident"

var heldIncidentLine = regexp.MustCompile(`^sign-(blocked|clear):`)

// heldNoCommit stands in for the commit time in a sign-blocked line when the worktree has none.
const heldNoCommit = "no commit"

// heldPorcelainMin is the shortest status entry that names a path: two status letters, a space, a path.
const heldPorcelainMin = 4

// Held is what WorkTime, Edits and SignHeld read. Each func is a read wait-agent-stall-wire fills.
type Held struct {
	Repo     iface.Repo
	Store    iface.Store
	Now      func() time.Time
	GitBound time.Duration // each git run's bound (WAIT_GIT_SECONDS)
	// StallMinutes is stall_minutes; PaneDir holds the sign lock; Events is events.tsv.
	StallMinutes int
	PaneDir      string
	Events       string
	// RepoDir is the folder of the story's repo (repo_dir over its repo field), an error when there is none.
	RepoDir func(slug string) (string, error)
	// WorktreeFor is the story's worktree in that repo (worktree_for).
	WorktreeFor func(repoDir, slug string) string
	// Verdict is sign_blocked over a worktree: blocked, clear, or anything else for unknown.
	Verdict func(worktree string) string
	// Incident is record_incident: its line and its story.
	Incident func(name, line, story string)
}

// WorkTime is story_work_time: the newer of the worktree's last commit and its newest edit (heldEdits), as
// epoch seconds; "" with neither, or when the story's repo is not here. A git read that fails or runs
// past GitBound gives nothing.
func (h Held) WorkTime(slug string) string {
	src, err := h.RepoDir(slug)
	if err != nil {
		return ""
	}
	wt := h.WorktreeFor(src, slug)
	ct := h.heldGit(wt, nil, "log", "-1", "--format=%ct")
	best, _ := h.heldEdits(wt) // what was read counts, whatever could not be
	if ct != "" {
		n, err := strconv.ParseInt(ct, 10, 64)
		if err != nil {
			return ct // the Python's float(ct) raised, and bash echoed ct
		}
		if best.IsZero() || n > best.Unix() {
			return ct
		}
	}
	if best.IsZero() {
		return ""
	}
	return strconv.FormatInt(best.Unix(), 10)
}

// Edits is when the story's worktree was last edited, WorkTime's answer without the commit: the zero time
// with no edit. The error is what could not be read, beside the newest edit that was.
func (h Held) Edits(slug string) (time.Time, error) {
	src, err := h.RepoDir(slug)
	if err != nil {
		return time.Time{}, err
	}
	return h.heldEdits(h.WorktreeFor(src, slug))
}

// heldEdits is the newest lstat mtime, to the second, of the first StallPaths entries git status lists in
// wt (a rename's or copy's source skipped, a deleted file passed over), the zero time with none. The
// error is a git status that failed or ran past GitBound, a file it could not stat, or entries past
// StallPaths; the time is then the newest of what was read.
func (h Held) heldEdits(wt string) (time.Time, error) {
	res, err := h.Repo.Run(iface.GitCall{Dir: wt, Env: []string{"GIT_OPTIONAL_LOCKS=0"}, Bound: h.GitBound,
		Args: []string{"status", "--porcelain", "-z", "--untracked-files=all"}})
	switch {
	case err != nil:
		return time.Time{}, err
	case res.TimedOut:
		return time.Time{}, errors.New("git status did not end within " + h.GitBound.String())
	case res.Code != 0:
		why, _, _ := strings.Cut(strings.TrimSpace(res.Stderr), "\n")
		err = errors.New("git status exited " + strconv.Itoa(res.Code) + ": " + why)
	}
	var best time.Time
	es := strings.Split(res.Stdout, "\x00")
	left := StallPaths
	for i := 0; i < len(es); {
		e := es[i]
		i++
		if len(e) < heldPorcelainMin {
			continue
		}
		if left == 0 {
			return best, errors.Join(err, errors.New("only its first "+strconv.Itoa(StallPaths)+" changed files were read"))
		}
		if e[0] == 'R' || e[0] == 'C' {
			i++ // a rename or copy: its source path follows
		}
		left--
		info, serr := h.Store.Lstat(filepath.Join(wt, e[3:]))
		if serr != nil {
			if !errors.Is(serr, fs.ErrNotExist) { // else deleted
				err = errors.Join(err, serr)
			}
			continue
		}
		if t := time.Unix(info.ModTime().Unix(), 0); best.IsZero() || t.After(best) {
			best = t
		}
	}
	return best, err
}

// SignHeld is sign_held: true when slug's worktree holds work its signer cannot sign (Verdict says
// blocked) and age, the minutes since the builder's own last sign of life, is under TestRunStalls
// times StallMinutes. An empty age, one at that cap or past it, no repo and no worktree folder fail
// before Verdict is asked. Under PaneDir/<name>.sign.lock, taken once with a one-minute stale clear,
// it logs `sign-blocked: <slug> (unsigned work since <commit time UTC>)` unless the newest
// sign-blocked: or sign-clear: incident for name is that line, and `sign-clear: <slug>` when the
// newest is a sign-blocked: one. A lock it cannot take logs nothing. Unknown logs nothing and fails.
func (h Held) SignHeld(name, slug, age string) bool {
	n, err := strconv.Atoi(age)
	if err != nil || n >= bgtasks.TestRunStalls*h.StallMinutes {
		return false
	}
	src, err := h.RepoDir(slug)
	if err != nil {
		return false
	}
	wt := h.WorktreeFor(src, slug)
	if info, err := h.Store.Stat(wt); err != nil || !info.IsDir() {
		return false
	}
	state := h.Verdict(wt)
	var line string
	switch state {
	case heldBlocked:
		at := h.heldGit(wt, []string{"TZ=UTC"}, "log", "-1", "--format=%cd", "--date=format-local:%Y-%m-%dT%H:%M:%SZ")
		if at == "" {
			at = heldNoCommit
		}
		line = "sign-blocked: " + slug + " (unsigned work since " + at + ")"
	case heldClear:
		line = "sign-clear: " + slug
	default:
		return false
	}
	h.heldLog(name, slug, state, line)
	return state == heldBlocked
}

// heldLog writes line as name's incident, under the sign lock, when it changes the newest sign incident.
func (h Held) heldLog(name, slug, state, line string) {
	_ = h.Store.MkdirAll(h.PaneDir)
	lock := h.PaneDir + "/" + name + heldLockSuffix
	d := dirlock.Deps{Store: h.Store, Now: h.Now, Sleep: func(time.Duration) {}}
	if dirlock.Take(d, dirlock.Lock{Path: lock, StaleAfter: heldLockStale}) != nil {
		return
	}
	defer func() { _ = dirlock.Release(h.Store, lock) }()
	last := h.heldLast(name)
	if (state == heldBlocked && last != line) || (state == heldClear && strings.HasPrefix(last, "sign-blocked:")) {
		h.Incident(name, line, slug)
	}
}

// heldLast is the outcome of name's newest sign-blocked: or sign-clear: incident in Events, "" with none.
func (h Held) heldLast(name string) string {
	b, err := h.Store.ReadFile(h.Events)
	if err != nil {
		return ""
	}
	last := ""
	for _, l := range strings.Split(string(b), "\n") {
		row := strings.Split(l, "\t")
		if len(row) < 3 || row[eventKind] != heldIncidentKind || row[eventTarget] != name {
			continue
		}
		if o := eventsoutcome.Outcome(row); heldIncidentLine.MatchString(o) {
			last = o
		}
	}
	return last
}

// heldGit is git -C wt <args> under GitBound with env added, its output with trailing newlines cut, as
// $(...) gives it; "" when git could not start or ran past its bound.
func (h Held) heldGit(wt string, env []string, args ...string) string {
	res, err := h.Repo.Run(iface.GitCall{Dir: wt, Env: env, Bound: h.GitBound, Args: args})
	if err != nil || res.TimedOut {
		return ""
	}
	return strings.TrimRight(res.Stdout, "\n")
}
