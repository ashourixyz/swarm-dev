package boardpr

import (
	"io"
	"strings"
)

// openUsage is open's usage line, for anything but a name, a title that is not empty and a body file.
const openUsage = `usage: swarm.sh board-pr open <name> "<title>" <body-file>`

// openSwarmDir is the project's folder of the swarm's own files, under which a plan's lead.json sits.
const openSwarmDir = "/.swarm"

// Open is board_pr open: it commits every change in board PR name's worktree with title and the
// brief's trailers, pushes, and opens the PR with the body file body, or pushes to the one open. It
// gives the PR's URL. In bash's order it refuses a name the rule does not take, a board outside the
// repo, an empty title (a caller given no title, body or more hands over none), a body file that is no
// readable regular file, and a worktree that is not on board/<name>. It fetches the base, refusing
// when it cannot, as the epic checks read it, then runs Checks and Publish. Last, on Stderr, it warns
// of each new code story no plan wrote (openPlanless) and of each link to a file the PR deletes
// (linksWarn), and says the PR's kind (KindLine).
func (d Deps) Open(name, title, body string) (string, error) {
	if err := d.checkName(name); err != nil {
		return "", err
	}
	if title == "" {
		return "", Refusal{Text: openUsage}
	}
	if !d.openReadable(body) {
		return "", Refusal{Text: "board-pr: no body file at " + body}
	}
	wt, b := d.worktree(name), branchOf(name)
	if doneTrim(d.git(d.LocalBound, wt, "symbolic-ref", "-q", "--short", "HEAD").Stdout) != b {
		return "", Refusal{Text: "board-pr: " + wt + " is not a worktree on " + b + "; run swarm.sh board-pr start " + name}
	}
	branch, said, err := d.pickBase()
	if err != nil {
		return "", Refusal{Text: "board-pr: cannot fetch origin's base branch, so whether an epic goes active with no ticket is unknown",
			Stderr: said}
	}
	_, _ = io.WriteString(d.Stderr, said)
	split, changes, err := d.Checks(ChecksIn{Name: name, Base: branch, BodyFile: body,
		Grants: d.Grants, LeadEpics: d.LeadEpics, ReposDir: d.ReposDir})
	if err != nil {
		return "", err
	}
	url, err := d.Publish(PublishIn{Worktree: wt, Base: branch, Branch: b, Name: name, Title: title, BodyFile: body,
		Trailers: d.Trailers(), SignCommits: d.SignCommits, SplitDir: split})
	if err != nil {
		return "", err
	}
	board := wt
	if rel := strings.TrimSuffix(d.BoardRel, "/"); rel != "" {
		board += "/" + rel
	}
	d.openPlanless(name, wt, board, changes)
	d.linksWarn(wt, changes)
	_, _ = io.WriteString(d.Stderr, KindLine(d.Store, name, board)+"\n")
	return url, nil
}

// openReadable reports whether body is a regular file, a symlink to one too, that can be read. A path
// that is no regular file, such as a FIFO, is never read.
func (d Deps) openReadable(body string) bool {
	if !d.Store.IsFile(body) {
		return false
	}
	_, err := d.Store.ReadFile(body)
	return err == nil
}

// openPlanless writes Warning to Stderr for each story the PR adds (AddedStories over changes) that is
// a plain code story (NeedsPlan) and that no plan wrote, and Unreadable for one it cannot read. A plan
// wrote a story when the PR is the scope-<epic> plan PR of the story's epic: (InScope), or when the
// epic's lead.json names its slug. It only warns, so it gives nothing the open could fail on.
func (d Deps) openPlanless(name, wt, board, changes string) {
	scope := ""
	if kindIs(name, kindScopePrefix) && Kind(d.Store, name, board) == kindPlan {
		scope = strings.TrimPrefix(name, kindScopePrefix)
	}
	for _, f := range AddedStories([]byte(changes), d.BoardRel) {
		story, err := d.Store.ReadFile(wt + "/" + f)
		if err != nil {
			_, _ = io.WriteString(d.Stderr, Unreadable(f)+"\n")
			continue
		}
		slug, epic := Slug(f), Epic(story)
		if !NeedsPlan(story) || InScope(epic, scope) || d.openPlanned(slug, epic) {
			continue
		}
		_, _ = io.WriteString(d.Stderr, Warning(slug)+"\n")
	}
}

// openPlanned reports whether epic's lead.json names slug. A plan with no lead.json, or one that
// cannot be read, names no story.
func (d Deps) openPlanned(slug, epic string) bool {
	p, ok := LeadPath(d.Project+openSwarmDir, epic)
	if !ok {
		return false
	}
	lead, err := d.Store.ReadFile(p)
	return err == nil && Named(slug, lead)
}
