// Package guard holds the rules of the plugin's guard hook (hooks/merge-guard.sh) that run in Go.
// It reaches git only through iface.Repo and files only through iface.Store, which the caller passes
// with every word and every record.
package guard

import (
	"regexp"
	"strings"
)

// storyPrefix starts every story's branch: swarm.sh builds story <slug> on story/<slug>.
const storyPrefix = "story/"

// slugRe is a story slug as swarm.sh writes one, the only form OwnSlug gives.
var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// integrates are the git subcommands StoryMerge reads: those that merge a branch into the checkout's.
var integrates = map[string]bool{"merge": true, "pull": true}

// valueLongs are git merge's and pull's long options that take their value as the next word when no =
// joins it. A word after one is never read as a ref.
var valueLongs = map[string]bool{
	"--message": true, "--file": true, "--strategy": true, "--strategy-option": true, "--into-name": true,
	"--cleanup": true, "--depth": true, "--deepen": true, "--shallow-since": true, "--shallow-exclude": true,
	"--jobs": true, "--upload-pack": true, "--server-option": true, "--negotiation-tip": true, "--refmap": true,
}

// valueShorts are the short options that take a value: the rest of their word, or the next word when
// they end it (-m msg, -qm msg, -mmsg).
const valueShorts = "mFsXjo"

// optionalShorts are the short options whose value, when they have one, is the rest of their word
// alone: -S<key id> (a signed merge) and pull's -r<mode>. Nothing after one is an option letter.
const optionalShorts = "Sr"

// StoryMerge is the story branch that git <words> merges and allowed does not name, or "" when it
// merges none. words start at git's subcommand, after git's own options; only merge and pull are read.
// Each word that is no option, nor an option's value, is read as a ref: a refspec's sides, a leading +
// and a revision suffix (~, ^, @{) set aside. A ref names a story branch when it is story/<slug>, or
// that branch behind a remote (origin/story/<slug>, remotes/origin/..., refs/remotes/origin/...) or
// refs/heads/. Every other ref, origin/main and the base among them, is allowed. allowed holds branches
// read the same way, one a line as .swarm/stack/<slug> keeps them; a line that names no story branch
// counts for nothing.
func StoryMerge(words, allowed []string) string {
	if len(words) == 0 || !integrates[words[0]] {
		return ""
	}
	ok := map[string]bool{}
	for _, a := range allowed {
		if b := storyBranch(strings.TrimSpace(a)); b != "" {
			ok[b] = true
		}
	}
	for _, ref := range storyMergeRefs(words[1:]) {
		for _, side := range strings.Split(strings.TrimPrefix(ref, "+"), ":") {
			if b := storyBranch(storyMergeBare(side)); b != "" && !ok[b] {
				return b
			}
		}
	}
	return ""
}

// OwnSlug is the slug of the story whose branch is branch, exactly story/<slug>, or "" for any other
// branch. The caller reads that story's .swarm/stack/<slug> and allows branch itself, so a builder may
// pull its own branch.
func OwnSlug(branch string) string {
	slug, found := strings.CutPrefix(branch, storyPrefix)
	if !found || !slugRe.MatchString(slug) {
		return ""
	}
	return slug
}

// StoryMergeRefusal is the reason the hook gives for refusing a merge of branch into into: a Stacked line,
// a restack nudge or the story's depends_on on the base must name every branch a story may take in.
func StoryMergeRefusal(branch, into string) string {
	if into == "" {
		into = "this checkout's branch"
	}
	return branch + " is another story's branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for " +
		into + ", nor does its story's depends_on on the base: merge it only when one of them does. " +
		"A parent's code reaches your branch through its own PR, " +
		"and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges"
}

// storyMergeRefs are the words of a merge or pull past its options and their values: every word after
// --, and before it each word that does not start with - and is not the value of the option before it.
func storyMergeRefs(args []string) []string {
	var refs []string
	for k := 0; k < len(args); k++ {
		w := args[k]
		switch {
		case w == "--":
			return append(refs, args[k+1:]...)
		case strings.HasPrefix(w, "--"):
			if !strings.Contains(w, "=") && valueLongs[w] {
				k++
			}
		case strings.HasPrefix(w, "-") && len(w) > 1:
			if storyMergeTakesNext(w) {
				k++
			}
		default:
			refs = append(refs, w)
		}
	}
	return refs
}

// storyMergeTakesNext reports whether the short option cluster w (-qm) ends in an option whose value
// is the next word. It reads w's letters in order, as git does: the first letter that takes a value
// takes the rest of w, so -STim is -S with the key id Tim and takes nothing after it.
func storyMergeTakesNext(w string) bool {
	for i := 1; i < len(w); i++ {
		switch {
		case strings.IndexByte(optionalShorts, w[i]) >= 0:
			return false
		case strings.IndexByte(valueShorts, w[i]) >= 0:
			return i == len(w)-1
		}
	}
	return false
}

// storyMergeBare is ref with its revision suffix set aside: the part before its first ~, ^ or @{.
func storyMergeBare(ref string) string {
	for _, cut := range []string{"~", "^", "@{"} {
		ref, _, _ = strings.Cut(ref, cut)
	}
	return ref
}

// storyBranch is the story branch ref names, story/<rest>, or "" when it names none. story must stand
// first, or behind one remote, remotes/<remote>, refs/heads or refs/remotes/<remote>, with something
// after it and no empty part.
func storyBranch(ref string) string {
	parts := strings.Split(ref, "/")
	for _, p := range parts {
		if p == "" {
			return ""
		}
	}
	for i := 0; i < len(parts)-1 && i < 4; i++ {
		if parts[i] != "story" {
			continue
		}
		before := parts[:i]
		switch {
		case i <= 1,
			i == 2 && (before[0] == "remotes" || (before[0] == "refs" && before[1] == "heads")),
			i == 3 && before[0] == "refs" && before[1] == "remotes":
			return storyPrefix + strings.Join(parts[i+1:], "/")
		}
	}
	return ""
}
