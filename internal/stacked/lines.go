package stacked

// lines.go is status's Stacked lines, from stacked_lines, stacked_child and stacked_parent in
// bin/lib/merge.sh: for each ready or blocked story whose current build stacked on parents, one line
// per parent the child must act on, and one line for the base once parents have merged.
//
// It reads nothing itself. Every read is a func in Deps, which the wiring fills: the board's stories
// and their fields, the repo's folder, the worktree, gh's PR states, the fetch, the ancestry check,
// the base and the builder's state. The wiring also gives git its no-prompt env, closes stdin and
// bounds each read.

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// The PR states gh gives, in the order the parent's state is taken: an open PR over a merged one over
// a closed one.
const (
	linesOpen   = "OPEN"
	linesMerged = "MERGED"
	linesClosed = "CLOSED"
)

// Merged is what Parent gives for a parent whose code has reached the base: its PR merged, or it has
// no PR and no story file. Child joins these into one base line.
const Merged = "merged"

// The modes Deps.Parents takes, as stacked_parents does: the parents merged in, and those left out.
const (
	ModeOn   = "on"
	ModeLeft = "left"
)

// The values Deps.FetchBranch and Deps.RefIn give, as fetch_branch and ref_in return them.
const (
	RefYes   = 0 // fetched; or the ref's head is in the branch
	RefNo    = 1 // a failed fetch; or the ref's head is not in the branch
	RefOther = 2 // origin has no such branch; or git cannot tell
	RefCut   = 3 // FetchBranch only: a read was cut, or never started, for lack of the window's time
)

// Field values and words the lines use.
const (
	linesReady     = "ready"
	linesBlocked   = "blocked"
	linesStatus    = "status"
	linesRepo      = "repo"
	linesStoryPfx  = "story/"
	linesOriginPfx = "origin/"
	linesStoryExt  = ".md"
	linesNone      = "none" // builder_state's word for no builder open
	linesNoBuilder = " (no builder)"
	linesStateKey  = "state"
)

// linesSlug is the shape of a parent's slug that may go into a git ref or a gh call.
var linesSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// errLinesState is a gh reply whose shape is not a list of PRs with a state each, which bash's json
// read fails on.
var errLinesState = errors.New("gh's PR list is not a list of states")

// Deps is what Lines, Child and Parent read.
type Deps struct {
	// Stories is `board stories`: the story files, in board order.
	Stories func() []string
	// Field is fm: a story file's front-matter value for key, "" for none.
	Field func(story, key string) string
	// HasStory is true when the board has a story file for slug.
	HasStory func(slug string) bool
	// RepoDir is repo_dir: the folder of the repo a story's repo: names ("" is the project's).
	RepoDir func(repo string) (string, error)
	// HasWorktree is true when the child's worktree of the repo in dir (worktree_for) is a folder.
	HasWorktree func(dir, child string) bool
	// Parents is stacked_parents <child> <mode>: the parents, separated by spaces or commas.
	Parents func(child, mode string) string
	// Herdr is HERDR_ENV=1: herdr can tell whether the builder is open.
	Herdr bool
	// Builder is builder_state: open, none or unknown. It is read only when Herdr is set.
	Builder func(child string) string
	// PRList is gh pr list --head story/<p> --state all --json state, run in dir: its output.
	PRList func(dir, p string) (string, error)
	// FetchBranch is fetch_branch: RefYes, RefNo for a failed fetch, RefOther when origin has no such
	// branch.
	FetchBranch func(dir, branch string) int
	// HasRef is true when the repo in dir already has ref, such as origin/story/<child> from an earlier
	// fetch. It is read only after FetchBranch gives RefCut.
	HasRef func(dir, ref string) bool
	// RefIn is ref_in: RefYes when ref's head is in branch, RefNo when it is not, RefOther when git
	// cannot tell.
	RefIn func(dir, ref, branch string) int
	// Base is base_for: the branch the repo in dir merges into.
	Base func(dir string) (string, error)
}

// BaseCache is the last repo whose base Child read, and that base ("" when the read failed), so a run
// of stories in one repo reads it once. Its zero value has read none.
type BaseCache struct {
	dir, base string
}

// Lines gives status's Stacked lines: Child's lines for each ready or blocked story, in board order,
// reading each repo's base once for a run of stories in it.
func Lines(d Deps) []string {
	var c BaseCache
	var out []string
	for _, story := range d.Stories() {
		switch d.Field(story, linesStatus) {
		case linesReady, linesBlocked:
			out = append(out, Child(d, story, &c)...)
		}
	}
	return out
}

// Child gives one story's lines, each `<child>: <line>`, ending ` (no builder)` when herdr shows no
// builder open for it:
//
//	merge origin/story/<p>          the parent's head is not in the child's branch
//	lost story/<p>                  the parent's PR closed unmerged, or origin lost its branch
//	merge origin/<base> (<ps> merged)  parents merged and the base's head is not in the child's branch
//	could not check <p>             a read about the parent failed, or its slug is not one
//	could not check story/<child> on origin
//	could not fetch story/<child> in status's time
//	could not check the base for <ps>
//
// The child's branch is origin's, fetched, so a merge not yet pushed still shows; its local branch
// only while origin has none. A parent the build left out gives no merge line while its PR is open,
// as that merge conflicts; once it merges it is in the base line. A story with no repo folder, no
// worktree or no parents gives nothing.
func Child(d Deps, story string, c *BaseCache) []string {
	child := strings.TrimSuffix(filepath.Base(story), linesStoryExt)
	dir, err := d.RepoDir(d.Field(story, linesRepo))
	if err != nil || !d.HasWorktree(dir, child) {
		return nil
	}
	on := d.Parents(child, ModeOn)
	if on == "" {
		return nil
	}
	left := " " + d.Parents(child, ModeLeft) + " "
	// Outside herdr the agents cannot be read, so no line claims the builder is gone.
	tail := ""
	if d.Herdr && d.Builder(child) == linesNone {
		tail = linesNoBuilder
	}
	pfx := child + ": "
	var have string
	switch d.FetchBranch(dir, linesStoryPfx+child) {
	case RefYes:
		have = linesOriginPfx + linesStoryPfx + child
	case RefOther:
		have = linesStoryPfx + child
	case RefCut:
		// The window ran out, so origin was not asked: the ref from an earlier fetch stands in, said to
		// be possibly stale, and with none the line names the time limit.
		have = linesOriginPfx + linesStoryPfx + child
		if !d.HasRef(dir, have) {
			return []string{pfx + "could not fetch " + linesStoryPfx + child + " in status's time" + tail}
		}
		tail = " (" + have + " as last fetched)" + tail
	default:
		return []string{pfx + "could not check " + linesStoryPfx + child + " on origin" + tail}
	}
	var out, done []string
	for _, p := range append(linesWords(strings.ReplaceAll(on, ",", " ")), linesWords(left)...) {
		if !linesSlug.MatchString(p) {
			out = append(out, pfx+"could not check "+p+tail)
			continue
		}
		line, err := Parent(d, dir, have, p)
		if err != nil {
			line = "could not check " + p
		}
		// A left-out parent's branch conflicts with the child's: it arrives through the base line.
		if strings.Contains(left, " "+p+" ") && line == linesMergeLine(p) {
			continue
		}
		switch line {
		case Merged:
			done = append(done, p)
		case "":
		default:
			out = append(out, pfx+line+tail)
		}
	}
	if done == nil {
		return out
	}
	ps := strings.Join(done, ", ")
	if c.dir != dir {
		c.base, err = d.Base(dir)
		if err != nil {
			c.base = ""
		}
		c.dir = dir
	}
	rc := RefOther
	if c.base != "" {
		rc = d.RefIn(dir, linesOriginPfx+c.base, have)
	}
	switch rc {
	case RefYes:
	case RefNo:
		out = append(out, pfx+"merge "+linesOriginPfx+c.base+" ("+ps+" merged)"+tail)
	default:
		out = append(out, pfx+"could not check the base for "+ps+tail)
	}
	return out
}

// Parent gives what the child, whose branch is have in the repo in dir, must do about parent p:
// `merge origin/story/<p>` when p's PR is open (or p, on the board, has none) and its head is not in
// have; Merged when p's PR merged, or p has no PR and no story file; `lost story/<p>` when p's PRs
// all closed unmerged, or origin lacks its branch. "" when the child has it. A failed read is an
// error.
func Parent(d Deps, dir, have, p string) (string, error) {
	reply, err := d.PRList(dir, p)
	if err != nil {
		return "", err
	}
	state, err := linesState(reply)
	if err != nil {
		return "", err
	}
	if state == "" && !d.HasStory(p) {
		state = linesMerged // finished with no PR
	}
	switch state {
	case linesClosed:
		return "lost " + linesStoryPfx + p, nil
	case linesMerged:
		return Merged, nil
	}
	switch d.FetchBranch(dir, linesStoryPfx+p) {
	case RefYes:
	case RefOther:
		return "lost " + linesStoryPfx + p, nil
	default:
		return "", errors.New("could not fetch " + linesStoryPfx + p)
	}
	switch d.RefIn(dir, linesOriginPfx+linesStoryPfx+p, have) {
	case RefYes:
		return "", nil
	case RefNo:
		return linesMergeLine(p), nil
	}
	return "", errors.New("could not tell whether " + linesStoryPfx + p + " is in " + have)
}

// linesState is the first of OPEN, MERGED and CLOSED that some PR in gh's reply has, "" for none. It
// fails where bash's python read did: on a reply that is not JSON, and on a PR with no state that it
// reaches before it finds the state it looks for. Python iterates any reply, so an empty object or
// string reads as no PR, and anything else that is not a list fails.
func linesState(reply string) (string, error) {
	var v any
	if err := json.Unmarshal([]byte(reply), &v); err != nil {
		return "", err
	}
	prs, ok := v.([]any)
	if !ok {
		if m, isMap := v.(map[string]any); isMap && len(m) == 0 || v == "" {
			return "", nil
		}
		return "", errLinesState
	}
	for _, want := range []string{linesOpen, linesMerged, linesClosed} {
		for _, pr := range prs {
			m, ok := pr.(map[string]any)
			if !ok {
				return "", errLinesState
			}
			s, ok := m[linesStateKey]
			if !ok {
				return "", errLinesState
			}
			if s == want {
				return want, nil
			}
		}
	}
	return "", nil
}

// linesMergeLine is the line that asks the child to merge parent p's branch.
func linesMergeLine(p string) string { return "merge " + linesOriginPfx + linesStoryPfx + p }

// linesWords splits v as bash's unquoted expansion does, on spaces, tabs and newlines; nil for none.
func linesWords(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}
