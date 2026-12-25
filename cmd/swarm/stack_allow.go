package main

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/guard"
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

func init() {
	// The story entry (story.go) runs set in process, and restack_children (bin/lib/lifecycle.sh) add,
	// through binary_run, which hands over the frame; check runs with no frame, and no hook runs it:
	// _guard calls stackAllowRefusal in process.
	register("_stack-allow", entry{run: stackAllow})
}

// stackAllow is the _stack-allow entry. The record is <project>/.swarm/stack/<slug>: the branches a
// Stacked line or a restack nudge may name for story <slug> to merge, story/<parent> one a line.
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
