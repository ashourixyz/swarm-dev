package next

// stage.go is next's stage step and the HLD read its plan-hld arm and gate make: bin/lib/board.sh's
// staged_draft, stage_pr_open, stage_due (and the `stage v<T>` step next_step prints from it),
// stage_worktrees and hld_blocked. Nothing runs it yet: next's step, idle lines and gate move onto it
// when next is switched to the binary.
//
// Front matter is read through the frontmatter.Reader, the board's folders and the worktrees through
// its store, and git through iface.Repo with a bound. The tags are origin's, through internal/release's
// OriginTagRead, as the release arm reads them, and the version rules are internal/release's StageOf,
// VersionGT, VersionField and HighestTag, called here, never copied. bash's worktree_for comes in as a
// func, as ReadyDeps takes it.
//
// A read bash prints an error for and reads as no value (an fm, an fm_list_each, an epics_last) reads
// as "" here too, and its error comes back beside the answer, joined. A read bash makes with
// 2>/dev/null (the HLDs' grants, the symbolic-ref) drops its error, as bash drops the message, but a
// git that could not start or ran past its bound comes back as an error.

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// The board's folders and the front matter the stage rules read, and the values they compare against.
const (
	stageEpics     = "epics"
	stageHLDDir    = "hld"
	stageSuffix    = ".md"
	stageKeyStatus = "status"
	stageKeyStage  = "stage"
	stageKeyHLD    = "hld"
	stageDraft     = "draft"
	stageAgreed    = "agreed"
	stageGrant     = "epics" // the grant a staged draft's HLD must list
)

// The git the stage step reads, and how long one call may run. The bash's call has no bound.
const (
	stageGitBound   = 30 * time.Second
	stageOriginHEAD = "refs/remotes/origin/HEAD"
	stageOrigin     = "origin/"
)

// The stage board PR's worktree: <project>-wt/_board-stage-v<x-y-z>, the dots as dashes.
const (
	stageBoardPR      = "_board-stage-v"
	stageWorktreeGlob = stageBoardPR + "*"
	stageVersionSep   = "."
	stageWorktreeSep  = "-"
	stagePrevPatch    = "0" // the patch field of a stage's Prev
)

// The lines next prints for a stage that opens, and hld_blocked's two whys.
const (
	stageStep    = "stage v"
	stageBadName = "its name needs only a-z, 0-9 and -, starting with a letter or digit: rename the file and every hld: that names it"
	stageNoEpics = "end the HLD with a line that is exactly ## Epics, and after it only blank lines and lines - [<slug>](../epics/<slug>.md) naming epics on the board"
)

// The patterns the bash checks with =~: an HLD name item_hld follows (no /), a stage worktree's
// version, and a name board-pr takes.
var (
	stageHLDNameRE  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	stageWorktreeRE = regexp.MustCompile(`^[0-9]+-[0-9]+-[0-9]+$`)
	stageBoardRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// StageDeps is what the stage rules read. Reader reads the board's front matter, and its Store the
// board's folders and the worktrees; its ProjectDir is bash's PROJECT_DIR, where git runs. Repo runs
// git. InRepo is bash's BOARD_IN_REPO = 1: a board inside the project's repo. WorktreeFor is
// worktree_for <src> <slug>: the worktree a board PR of <slug> from <src> uses. Tags is the run's one
// read of origin's tags, which the release arm shares; StageDue alone reads it.
type StageDeps struct {
	Reader      frontmatter.Reader
	Repo        iface.Repo
	InRepo      bool
	WorktreeFor func(src, slug string) string
	Tags        *release.OriginTagRead
}

// StageDraft is one staged_draft row: an epic's slug, its stage x.y.z as its stage: value writes it,
// and Prev, the minor before the stage (v0.30.0 gives 0.29.0).
type StageDraft struct{ Slug, Stage, Prev string }

// String is the row as staged_draft prints it: "<slug> <stage> <prev>".
func (s StageDraft) String() string { return s.Slug + " " + s.Stage + " " + s.Prev }

// StageOpen is stage_due's answer: Stage, the staged drafts' lowest stage, opens since origin/<Base>
// has a tag at or above When, the minor before it. Slugs are the drafts staged at Stage, in board
// order. Its zero value is no stage due. Held is the release-held: line when origin's tags could not
// be read, with no stage due.
type StageOpen struct {
	Stage, When, Base string
	Slugs             []string
	Held              string
}

// Line is stage_due's line, "<T> <P> <base> <slug>...", or "" for no stage due.
func (s StageOpen) Line() string {
	if s.Stage == "" {
		return ""
	}
	return strings.Join(append([]string{s.Stage, s.When, s.Base}, s.Slugs...), " ")
}

// Step is next's stage step for s, its step line and its why, as next_step prints them; both are ""
// for no stage due.
func (s StageOpen) Step() (step, why string) {
	if s.Stage == "" {
		return "", ""
	}
	return stageStep + s.Stage, fmt.Sprintf("origin/%s has a tag at or above v%s, so stage v%s opens: set %s active (board PR under the epics grant)",
		s.Base, s.When, s.Stage, strings.Join(s.Slugs, " "))
}

// StagedDraft is `staged_draft <epic file>...`: a row for each staged draft among the files, in their
// order. A staged draft has status: draft (fm), a stage: v<x.y.z> (get_fm, then release.StageOf)
// whose minor is above 0, and its own hld: (fm_list) naming an HLD file on the board with status:
// agreed (fm_list) whose grants: (hld.Grants) list epics; a parent:'s hld: does not count. Nothing on
// a board outside the repo (InRepo false). A grants: that cannot be read, or dies, grants nothing.
func (d StageDeps) StagedDraft(files []string) ([]StageDraft, error) {
	r := &stageRun{d: d}
	return r.staged(files), r.joined()
}

// StagePROpen is `stage_pr_open <x.y.z>`: true while the stage's board PR worktree (WorktreeFor of
// the project and _board-stage-v<x-y-z>) is there, its symlinks followed as [[ -e ]] does. It reads
// no git and calls no gh.
func (d StageDeps) StagePROpen(stage string) bool {
	_, err := d.Reader.Store.Stat(d.WorktreeFor(d.Reader.ProjectDir, stageBoardPR+strings.ReplaceAll(stage, stageVersionSep, stageWorktreeSep)))
	return err == nil
}

// StageDue is `stage_due`: the stage that opens, or the zero StageOpen. Of the board's staged drafts
// (StagedDraft over every epic), the lowest stage T by release.VersionGT is due when StagePROpen is
// false for T, the local origin/HEAD names a branch <base> (git symbolic-ref), and one of origin's
// v<x.y.z> tags (Tags) at or above T's Prev has its commit on origin/<base>. A tag only this clone has
// never counts. The tags at or above Prev are tried highest first (release.HighestTag), one ancestry
// read each, and the first on the base ends it. When origin's tags cannot be read, no stage is due and
// Held names the read.
// A draft whose stage is T as written is one of its slugs; one written apart but equal by version
// (v0.09.0 beside v0.9.0) is not, as in the bash. It reads no git while no draft is staged, nor while
// T's stage PR is open: status runs next on every call, and the lead's Stop hook on every turn.
func (d StageDeps) StageDue() (StageOpen, error) {
	r := &stageRun{d: d}
	return r.due(), r.joined()
}

// StageWorktrees is `stage_worktrees`: the stage of each stage board PR's worktree that is there
// (WorktreeFor of the project and _board-stage-v<x-y-z>), x.y.z each, in the glob's sorted order. A
// name past _board-stage-v that is not three dash-joined runs of digits is left out.
func (d StageDeps) StageWorktrees() ([]string, error) {
	st := d.Reader.Store
	dir := path.Dir(d.WorktreeFor(d.Reader.ProjectDir, stageBoardPR))
	found, err := st.Glob(dir, stageWorktreeGlob)
	var out []string
	for _, p := range found {
		if _, serr := st.Stat(p); serr != nil {
			continue
		}
		v := path.Base(p)[len(stageBoardPR):]
		if stageWorktreeRE.MatchString(v) {
			out = append(out, strings.ReplaceAll(v, stageWorktreeSep, stageVersionSep))
		}
	}
	return out, err
}

// HLDBlocked is `hld_blocked <hld file>`: why /plan-hld cannot plan the HLD, or "". A file name, less
// its .md, outside a-z, 0-9 and - or starting with -, is board-pr's refusal. On a board in the repo
// (InRepo), an HLD whose last section is not ## Epics (hld.PlanBoard.EpicsLast) is blocked too; one
// that cannot be read is, as its read says no.
func (d StageDeps) HLDBlocked(file string) (string, error) {
	name := path.Base(file)
	if n := strings.TrimSuffix(name, stageSuffix); n != "" {
		name = n
	}
	if !stageBoardRE.MatchString(name) {
		return stageBadName, nil
	}
	if !d.InRepo {
		return "", nil
	}
	last, err := hld.PlanBoard{Reader: d.Reader, InRepo: d.InRepo}.EpicsLast(file)
	if !last {
		return stageNoEpics, err
	}
	return "", err
}

// stageRun is one rule's call: the reads' errors.
type stageRun struct {
	d    StageDeps
	errs []error
}

func (r *stageRun) note(err error) {
	if err != nil {
		r.errs = append(r.errs, err)
	}
}

func (r *stageRun) joined() error { return errors.Join(r.errs...) }

// stageTrim is $(...)'s cut of every trailing newline.
func stageTrim(b []byte) string { return strings.TrimRight(string(b), "\n") }

func (r *stageRun) staged(files []string) []StageDraft {
	if !r.d.InRepo {
		return nil
	}
	rd := r.d.Reader
	var cands []string
	var rows []StageDraft
	for _, f := range files {
		status, _, err := rd.FM(f, stageKeyStatus)
		r.note(err)
		if stageTrim(status) != stageDraft {
			continue
		}
		raw, _, err := rd.GetFM(f, stageKeyStage)
		r.note(err)
		row, ok := stageRow(f, release.StageOf(stageTrim(raw)))
		if !ok {
			continue
		}
		cands = append(cands, f)
		rows = append(rows, row)
	}
	var hfiles []string
	var hrows []StageDraft
	for i, f := range cands {
		h, err := graph.FMList(rd, f, stageKeyHLD)
		r.note(err)
		if !stageHLDNameRE.MatchString(h) {
			continue
		}
		h = rd.Board + "/" + stageHLDDir + "/" + h + stageSuffix
		if info, err := rd.Store.Stat(h); err != nil || !info.Mode().IsRegular() {
			continue
		}
		hfiles = append(hfiles, h)
		hrows = append(hrows, rows[i])
	}
	var out []StageDraft
	for i, h := range hfiles {
		status, err := graph.FMList(rd, h, stageKeyStatus)
		r.note(err)
		if status != stageAgreed {
			continue
		}
		// hld-grants runs with 2>/dev/null: a grants: that dies prints an empty line, and one that
		// cannot be read prints none, so neither grants epics.
		if g, err := hld.Grants(rd, h); err == nil && slices.Contains(g, stageGrant) {
			out = append(out, hrows[i])
		}
	}
	return out
}

// stageRow is the row for an epic file staged at v, StageOf's answer, when v is x.y.z with a minor
// above 0: Prev is $((10#x)).$((10#y - 1)).0, through release.VersionField. ok is false for "-",
// "bad" or a minor of 0.
func stageRow(file, v string) (StageDraft, bool) {
	f := strings.Split(v, stageVersionSep)
	if len(f) != 3 {
		return StageDraft{}, false
	}
	major, mok := release.VersionField(f[0])
	minor, nok := release.VersionField(f[1])
	if !mok || !nok || minor <= 0 {
		return StageDraft{}, false
	}
	prev := strconv.FormatInt(major, 10) + stageVersionSep + strconv.FormatInt(minor-1, 10) + stageVersionSep + stagePrevPatch
	return StageDraft{Slug: readySlug(file), Stage: v, Prev: prev}, true
}

func (r *stageRun) due() StageOpen {
	rd := r.d.Reader
	files, err := graph.BoardFiles(rd.Store, rd.Board, stageEpics)
	r.note(err)
	if len(files) == 0 {
		return StageOpen{}
	}
	var open StageOpen
	for _, row := range r.staged(files) {
		if open.Stage == "" || release.VersionGT(open.Stage, row.Stage) {
			open = StageOpen{Stage: row.Stage, When: row.Prev}
		}
		if row.Stage == open.Stage {
			open.Slugs = append(open.Slugs, row.Slug)
		}
	}
	if open.Stage == "" || r.d.StagePROpen(open.Stage) {
		return StageOpen{}
	}
	base, ok := r.originHead()
	if !ok {
		return StageOpen{}
	}
	open.Base = base
	tags, err := r.d.Tags.Tags(base)
	if err != nil {
		return StageOpen{Held: release.OriginTagsHeld(err)}
	}
	if !r.tagOnBase(tags, open.When, base) {
		return StageOpen{}
	}
	return open
}

// tagOnBase is true when one of tags, a v<x.y.z> at or above when, has its commit on origin/<base>:
// `git merge-base --is-ancestor <commit> origin/<base>` exits 0. It asks highest first and stops at the
// first yes. A git that could not start or ran past stageGitBound is noted, and ends it as no.
func (r *stageRun) tagOnBase(tags []release.OriginTag, when, base string) bool {
	var names, commits []string
	for _, t := range tags {
		if v, ok := release.TagVersion(t.Name); ok && !release.VersionGT(when, v) {
			names, commits = append(names, t.Name), append(commits, t.Commit)
		}
	}
	for {
		i := release.HighestTag(names)
		if i < 0 {
			return false
		}
		args := []string{"merge-base", "--is-ancestor", commits[i], stageOrigin + base}
		res, err := r.d.Repo.Run(iface.GitCall{Dir: r.d.Reader.ProjectDir, Bound: stageGitBound, Args: args})
		switch {
		case err != nil:
			r.note(fmt.Errorf("git %s in %s could not start: %w", strings.Join(args, " "), r.d.Reader.ProjectDir, err))
			return false
		case res.TimedOut:
			r.note(fmt.Errorf("git %s in %s ran past %d s", strings.Join(args, " "), r.d.Reader.ProjectDir, int(stageGitBound/time.Second)))
			return false
		case res.Code == 0:
			return true
		}
		names, commits = slices.Delete(names, i, i+1), slices.Delete(commits, i, i+1)
	}
}

// originHead is `git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null`, origin/ taken off:
// the branch origin/HEAD names. ok is false when git exits non-zero, could not start or ran past
// stageGitBound; the last two are noted.
func (r *stageRun) originHead() (string, bool) {
	call := iface.GitCall{Dir: r.d.Reader.ProjectDir, Bound: stageGitBound, Args: []string{"symbolic-ref", "--short", stageOriginHEAD}}
	res, err := r.d.Repo.Run(call)
	switch {
	case err != nil:
		r.note(fmt.Errorf("git symbolic-ref --short %s in %s could not start: %w", stageOriginHEAD, call.Dir, err))
		return "", false
	case res.TimedOut:
		r.note(fmt.Errorf("git symbolic-ref --short %s in %s ran past %d s", stageOriginHEAD, call.Dir, int(stageGitBound/time.Second)))
		return "", false
	case res.Code != 0:
		return "", false
	}
	return strings.TrimPrefix(strings.TrimRight(res.Stdout, "\n"), stageOrigin), true
}
