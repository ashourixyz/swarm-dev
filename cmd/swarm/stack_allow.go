package main

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/guard"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stacked"
)

// stackAllowUsage starts the line a run with the wrong arguments dies with.
const stackAllowUsage = "_stack-allow takes add or set <slug> <parent branch>..., or check <project> <branch> <git subcommand> [<word>...]"

// The forms, and how many arguments each takes at least after its name.
const (
	stackAllowAdd      = "add"
	stackAllowSet      = "set"
	stackAllowCheck    = "check"
	stackAllowAddMin   = 2 // the slug and one branch
	stackAllowSetMin   = 1 // the slug
	stackAllowCheckMin = 3 // the project, the branch and git's subcommand
)

// stackAllowRefused is check's exit when the merge is refused. It is neither 0, 1 nor exitUsage, so
// the hook refuses on this code alone, and a binary that fails, or is too old to have _stack-allow,
// lets the call through, as the hook's other rules fail open.
const stackAllowRefused = 3

// stackAllowCannotRead is check's exit when the record is there but cannot be read.
const stackAllowCannotRead = 1

const (
	// stackAllowDeps is the key of a story's file that names its parents.
	stackAllowDeps = "depends_on"
	// stackAllowGitBound bounds the read of a story's file on the base.
	stackAllowGitBound = 30 * time.Second
)

func init() {
	// The story entry (story.go) runs set in process, and reconcile's restack and pull (reconcile_arms.go) add;
	// check runs with no frame, and no hook runs it: _guard calls stackAllowRefusal in process.
	register("_stack-allow", entry{run: stackAllow})
}

// stackAllow is the _stack-allow entry. The record is <project>/.swarm/stack/<slug>: the branches a
// Stacked line or a restack nudge may name for story <slug> to merge, and those of the parents its
// depends_on gained on the base after it started (stackAllowLate), story/<parent> one a line.
//
//	add <slug> <branch>...   adds each branch the record lacks, in the frame's project. Each must be
//	                         story/<parent>; on a bad one it writes nothing. A slug with no record, a
//	                         build started before the guard, keeps none: a record of one parent would
//	                         refuse the merge its other parents' Stacked lines name. It prints nothing.
//	set <slug> [<branch>...] makes the record hold just these branches, once each, as add checks them,
//	                         and nothing when none is given: a new build's start drops the branches an
//	                         earlier build's Stacked line named. It prints nothing.
//	check <project> <branch> <word>...
//	                         the hook's form: git <word>..., run by an agent in a checkout on <branch>,
//	                         against guard.StoryMerge, with <branch> and, when it is story/<slug>, the
//	                         record's lines allowed. A story/<slug> with no record at all is a build
//	                         started before the guard, whose Stacked line no record holds: every merge
//	                         passes. It exits 0 and prints nothing for a merge it allows, and prints the
//	                         refusal and exits stackAllowRefused for one it refuses. It writes no file.
//
// Any other arguments die with exitUsage.
func stackAllow(c *call) int {
	switch {
	case len(c.args) > stackAllowAddMin && c.args[0] == stackAllowAdd:
		return stackAllowAddRun(c, c.args[1], c.args[2:])
	case len(c.args) > stackAllowSetMin && c.args[0] == stackAllowSet:
		return stackAllowSetRun(c, c.args[1], c.args[2:])
	case len(c.args) > stackAllowCheckMin && c.args[0] == stackAllowCheck:
		return stackAllowCheckRun(c, c.args[1], c.args[2], c.args[3:])
	case len(c.args) == 0:
		return c.die(exitUsage, stackAllowUsage+", and was given no arguments")
	}
	return c.die(exitUsage, stackAllowUsage+", not '"+c.args[0]+"' with "+strconv.Itoa(len(c.args)-1)+" more argument(s)")
}

// stackAllowAddRun adds each of branches that slug's record lacks, after checking every one names a
// story's branch, so a bad argument leaves the record as it was.
func stackAllowAddRun(c *call, slug string, branches []string) int {
	if code := stackAllowArgs(c, stackAllowAdd, slug, branches); code != 0 {
		return code
	}
	path := stackAllowPath(c.frame.project, slug)
	have, found, err := stackAllowRead(c, path)
	if err != nil {
		return c.die(stackAllowCannotRead, "_stack-allow add: cannot read "+path+": "+err.Error())
	}
	if !found {
		return 0
	}
	for _, b := range branches {
		if have[b] {
			continue
		}
		if err := c.store.AppendLine(path, b); err != nil {
			return c.die(stackAllowCannotRead, "_stack-allow add: cannot write "+path+": "+err.Error())
		}
		have[b] = true
	}
	return 0
}

// stackAllowSetRun makes slug's record hold branches alone, written whole through a temp file; with
// no branches it is empty, which check reads as nothing allowed, where a missing record allows all.
func stackAllowSetRun(c *call, slug string, branches []string) int {
	if code := stackAllowArgs(c, stackAllowSet, slug, branches); code != 0 {
		return code
	}
	path := stackAllowPath(c.frame.project, slug)
	var lines []string
	seen := map[string]bool{}
	for _, b := range branches {
		if !seen[b] {
			seen[b] = true
			lines = append(lines, b+"\n")
		}
	}
	if err := c.store.MkdirAll(filepath.Dir(path)); err != nil {
		return c.die(stackAllowCannotRead, "_stack-allow set: cannot make "+filepath.Dir(path)+": "+err.Error())
	}
	if err := c.store.WriteAtomic(path, []byte(strings.Join(lines, ""))); err != nil {
		return c.die(stackAllowCannotRead, "_stack-allow set: cannot write "+path+": "+err.Error())
	}
	return 0
}

// stackAllowLate adds to the record of each open story that has one each open parent its depends_on names
// on the base and the record lacks: one a board edit added after the story started, which no Stacked line
// or restack nudge names. reconcile runs it once its pull has put the merged edits in the main checkout. An
// edit not on the base counts for nothing, nor does a parent the start left out, whose branch conflicts. It
// prints a line for each parent added and for each story it could not read, which the next pull reads again,
// and fails nothing.
func stackAllowLate(c *call) {
	quiet := *c
	quiet.kept = nil // a write that fails says why on stderr, and never becomes reconcile's outcome
	fm := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	files, err := graph.BoardFiles(c.store, c.frame.board, "stories")
	if err != nil {
		stackAllowSay(c, "the board's stories", err)
	}
	for _, file := range files {
		slug := strings.TrimSuffix(filepath.Base(file), ".md")
		late, err := stackAllowLateParents(c, fm, file, slug)
		if err != nil {
			stackAllowSay(c, slug, err)
			continue
		}
		for _, p := range late {
			if stackAllowAddRun(&quiet, slug, []string{"story/" + p}) == 0 {
				_, _ = io.WriteString(c.stdout, "late parent: "+slug+"'s depends_on on the base names "+p+", so story/"+p+
					" is in .swarm/stack/"+slug+" now and the guard lets "+slug+"'s builder merge it\n")
			}
		}
	}
}

// stackAllowSay says on stderr that the late parents of what could not be read.
func stackAllowSay(c *call, what string, err error) {
	_, _ = io.WriteString(c.stderr, "late parent: could not read "+what+" ("+err.Error()+
		"), so the guard may refuse a merge of a parent added since the start; the next pull reads it again\n")
}

// stackAllowLateParents is the open parents stackAllowLate adds for the story slug in file: none when it is
// done or has no record. The main checkout's file is read first, so a story with nothing to add starts no git.
func stackAllowLateParents(c *call, fm frontmatter.Reader, file, slug string) ([]string, error) {
	have, found, err := stackAllowRead(c, stackAllowPath(c.frame.project, slug))
	if err != nil || !found {
		return nil, err
	}
	board := graph.Graph{Reader: fm}
	if open, err := board.OpenItem(file); err != nil || !open {
		return nil, err
	}
	parents, err := board.OpenParents(file)
	if err != nil {
		return nil, err
	}
	late := slices.DeleteFunc(strings.Fields(parents), func(p string) bool { return have["story/"+p] })
	if len(late) == 0 {
		return nil, nil
	}
	rows, err := stackedParentsRows(c)
	if err != nil {
		return nil, err
	}
	left := strings.Fields(stacked.Parents(rows, slug, stacked.ParentsLeft))
	merged, err := stackAllowMergedDeps(c, fm, slug)
	return slices.DeleteFunc(late, func(p string) bool { return !slices.Contains(merged, p) || slices.Contains(left, p) }), err
}

// stackAllowMergedDeps is the depends_on of the story slug's file on the base, as the pull fetched it.
func stackAllowMergedDeps(c *call, fm frontmatter.Reader, slug string) ([]string, error) {
	res, err := git.Repo{}.Run(iface.GitCall{Dir: c.frame.project, Bound: stackAllowGitBound,
		Args: []string{"show", "@{upstream}:./" + c.frame.boardRel + "stories/" + slug + ".md"}})
	if err != nil {
		return nil, err
	}
	if res.TimedOut || res.Code != 0 {
		return nil, errors.New("git show of its file on the base failed: " + strings.TrimSpace(res.Stderr))
	}
	deps, _, err := fm.GetFMText([]byte(res.Stdout), stackAllowDeps)
	return strings.Fields(graph.SlugList(string(deps))), err
}

// stackAllowArgs checks add's and set's arguments before either writes: the frame's project, a slug as
// swarm.sh writes one, and story/<slug> branches. It returns 0, or the exit of the line it died with.
func stackAllowArgs(c *call, form, slug string, branches []string) int {
	if c.frame.project == "" {
		return c.die(exitUsage, "_stack-allow "+form+" needs the frame bin/swarm.sh sets up: run it through bin/swarm.sh")
	}
	if guard.OwnSlug("story/"+slug) == "" {
		return c.die(exitUsage, "_stack-allow "+form+": bad slug '"+slug+"'")
	}
	for _, b := range branches {
		if guard.OwnSlug(b) == "" {
			return c.die(exitUsage, "_stack-allow "+form+": '"+b+"' is no story/<slug> branch")
		}
	}
	return 0
}

// stackAllowCheckRun is check: words is git's subcommand and its arguments.
func stackAllowCheckRun(c *call, project, branch string, words []string) int {
	if !filepath.IsAbs(project) {
		return c.die(exitUsage, "_stack-allow check: the project must be an absolute path, not '"+project+"'")
	}
	refusal, err := stackAllowRefusal(c, project, branch, words)
	if err != nil {
		return c.die(stackAllowCannotRead, "_stack-allow check: "+err.Error())
	}
	if refusal == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, refusal+"\n"); err != nil {
		return c.die(exitUsage, "_stack-allow check: cannot print: "+err.Error())
	}
	return stackAllowRefused
}

// stackAllowRefusal is check's rule, which the _guard entry (guard.go) runs in process as the guard's
// StackRefusal, so the record has one reader: git <words>, run in a checkout on branch, against
// guard.StoryMerge, with branch and, when it is story/<slug>, project's record's lines allowed. It is
// the refusal, or "" when the merge is allowed, and every merge is for a story/<slug> with no record.
// An error says the record is there but cannot be read.
func stackAllowRefusal(c *call, project, branch string, words []string) (string, error) {
	allowed := []string{branch}
	if slug := guard.OwnSlug(branch); slug != "" {
		path := stackAllowPath(project, slug)
		have, found, err := stackAllowRead(c, path)
		if err != nil {
			return "", errors.New("cannot read " + path + ": " + err.Error())
		}
		if !found {
			return "", nil
		}
		for b := range have {
			allowed = append(allowed, b)
		}
	}
	refused := guard.StoryMerge(words, allowed)
	if refused == "" {
		return "", nil
	}
	return guard.StoryMergeRefusal(refused, branch), nil
}

// stackAllowPath is slug's record in project.
func stackAllowPath(project, slug string) string {
	return filepath.Join(project, ".swarm", "stack", slug)
}

// stackAllowRead is the set of the record's lines, empty ones left out, and whether the record is
// there; a missing record is an empty set.
func stackAllowRead(c *call, path string) (map[string]bool, bool, error) {
	data, err := c.store.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]bool{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			have[line] = true
		}
	}
	return have, true, nil
}
