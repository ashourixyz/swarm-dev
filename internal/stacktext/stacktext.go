// Package stacktext holds the text a builder is given about merging other branches into its own:
// the rules every builder's brief carries, and the nudge a stacked child gets once its parent merged.
// It reads nothing and writes nothing: the caller passes every name and URL.
package stacktext

import "strings"

// ParentRule is the line every builder's brief carries. A builder that merged its unmerged parent's
// story branch held the dropped-lines check until that parent merged, so only a line of swarm.sh's
// own names a branch to merge.
func ParentRule() string {
	return "Merge no other story's branch into yours, not even a parent's your branch starts on, " +
		"unless a Stacked line in swarm.sh status or a restack nudge names it: " +
		"a parent's code reaches your branch through its own PR, and an unmerged parent's branch merged in " +
		"holds the dropped-lines check until that parent merges."
}

// BaseMergePush is the line a builder's brief and every nudge to merge the base in carry. Builders
// that held a clean merge of the base behind a long local test run saw the base move on and the merge
// go stale, and held machine test slots for hours: CI's full run tests the merge, so it goes up at once.
func BaseMergePush(base string) string {
	return "Once you have merged `origin/" + base + "` into your branch with no change of your own (git merged it clean), " +
		"push that merge at once and wait on its CI with `swarm.sh wait-pr`, running no local test for it: " +
		"CI's full run tests the merge, and a local run under load lets the base move on and the merge go stale. " +
		"Run local tests only for the files you changed yourself, such as a conflict you resolved."
}

// Nudge names what Restack's text is about.
type Nudge struct {
	Child    string // the stacked story's slug
	Parent   string // the parent story's slug
	ParentPR string // the parent's merged PR URL
	ChildPR  string // the child's open PR URL, whose body says Merge after ParentPR
	Base     string // the branch the parent merged into
}

// Restack is the nudge a stacked child's builder gets once its parent merged: pull its branch, fetch
// and merge origin/<base>, keep its own changes, build and vet the Go in a repo that has a go.mod (a
// sibling story's file in the same package can redeclare one of its names), and push as BaseMergePush
// says. Each line ends in a newline.
func Restack(n Nudge) string {
	base := "`origin/" + n.Base + "`"
	return strings.Join([]string{
		n.Parent + "'s PR " + n.ParentPR + " has merged, and your PR " + n.ChildPR +
			" is stacked on it: its body says `Merge after` that PR.",
		"A squash merge put " + n.Parent + "'s commits on `" + n.Base +
			"` under new hashes, so your branch still holds the old ones, and your PR conflicts or shows a stale diff.",
		"Pull your branch (`git pull --ff-only origin story/" + n.Child + "`), run `git fetch origin` and `git merge origin/" +
			n.Base + "`, and keep your own changes where it conflicts.",
		"In a repo with a go.mod, then run `go build ./... && go vet ./...` and fix what they report before the push: " +
			"a story merged since your branch started can declare a name your files declare too.",
		BaseMergePush(n.Base),
		"If " + base + " is already in your branch, there is nothing to do.",
		"Reply with your PR URL once you have pushed: your PR's review starts again on the new head.",
	}, "\n") + "\n"
}
