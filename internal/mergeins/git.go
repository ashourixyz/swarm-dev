// Package mergeins is flow's merge_ins section as Go, built part by part before the section runs it.
// git.go is flow_merge_ins.py's git reads of one merge-in (bin/lib/flow_merge_ins.py:26-113): the
// owner/repo of a root's origin, outcomes' base_merge rule on a headline, why a sha is not in a root,
// and the cause of one merge-in. Every git call goes through report.Git's QuietGit or GitFetch, so it
// never prompts and stops at report.FetchSeconds, as quiet_git's default bound.
package mergeins

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// The causes Cause gives one merge-in, as flow_merge_ins.py's CAUSES.
const (
	Conflict = "conflict" // the two parents conflict, or a hand fix changed a path the PR changes
	Behind   = "behind"   // they merge clean and the base had commits the branch lacked
	Neither  = "neither"  // they merge clean and the base had no commit the branch lacked
	Unread   = "unread"   // git could not read it, or it is not a merge of two
)

const (
	gitShort         = 12       // how many of a sha's characters a why names, as oid[:12]
	gitMergeParents  = 2        // a merge-in's parents: the branch, then the base
	gitConflictExit  = 1        // merge-tree's exit when the two parents conflict
	gitNotAncestor   = 1        // merge-base --is-ancestor's exit when the base is not in the branch
	gitNameSep       = "\x00"   // what a -z git call puts between paths
	gitMergeWord     = "Merge " // how a base merge's headline starts
	gitTrackingWord  = "remote-tracking "
	gitBranchWord    = "branch "
	gitOriginPrefix  = "origin/"
	gitQuote         = "'"
	gitOriginURL     = "remote.origin.url"
	gitGitHubPrefix  = "github.com/"
	gitEndOfOptions  = "--end-of-options"
	gitFetchedPrefix = "merge ins: fetched "
)

// gitOrigin is flow_merge_ins.py's ORIGIN under fullmatch: an origin URL on github.com, with
// owner/repo as its group.
var gitOrigin = regexp.MustCompile(`^(?:https://|ssh://git@|git@)github\.com[/:]([^/]+/[^/]+?)(?:\.git)?/?$`)

// Git runs merge_ins' git reads through one report.Git. Notes keeps the `merge ins: fetched` lines
// Missing leaves, in order, as flow_merge_ins.py appends them to notes. It is not safe for
// concurrent use.
type Git struct {
	git   *report.Git
	Notes []string
}

// GitPR is one PR's fetch state in its story's repo, as the fetched dict flow_merge_ins.py makes for
// each PR: whether refs/pull/<n>/head was fetched or refused, and why not when it failed.
type GitPR struct {
	root   string
	n      string
	tried  bool   // the fetch ran, or was refused from the start
	failed string // ": <why>" once the fetch failed or was refused, else ""
}

// GitCause is what Cause gives one merge-in: its cause, the files that conflicted (sorted, for a
// conflict alone) and why it is unread (for unread alone).
type GitCause struct {
	Cause string
	Files []string
	Why   string
}

// NewGit gives a Git that runs git through repo.
func NewGit(repo iface.Repo) *Git {
	return &Git{git: report.NewGit(repo)}
}

// Origin is the owner/repo of root's origin on github.com, lowercase, or "" for any other origin
// and for a root with none.
func (g *Git) Origin(root string) (string, error) {
	got, err := g.run(root, "config", "--get", gitOriginURL)
	if err != nil {
		return "", err
	}
	m := gitOrigin.FindStringSubmatch(strings.TrimFunc(got.Stdout, gitSpace))
	if m == nil {
		return "", nil
	}
	return report.Lower(m[1]), nil
}

// BaseMerge reports whether headline merges base in, by outcomes' jq base_merge rule:
// `Merge origin/main into x`, `Merge branch 'main' into x` and
// `Merge remote-tracking branch 'origin/main' into x` all merge main.
func BaseMerge(headline, base string) bool {
	name, ok := strings.CutPrefix(headline, gitMergeWord)
	if !ok {
		return false
	}
	name = strings.TrimPrefix(name, gitTrackingWord)
	name = strings.TrimPrefix(name, gitBranchWord)
	name, _, _ = strings.Cut(name, " ")
	name = strings.TrimPrefix(name, gitQuote)
	name = strings.TrimSuffix(name, gitQuote)
	return strings.TrimPrefix(name, gitOriginPrefix) == base
}

// PR is PR n of repo (owner/repo, as its URL names it) in root, for Missing. Unless root's origin is
// repo, Missing never fetches for it: a fork's or another repo's origin has no refs/pull/<n>/head of
// this PR.
func (g *Git) PR(root, repo, n string) (*GitPR, error) {
	origin, err := g.Origin(root)
	if err != nil {
		return nil, err
	}
	pr := &GitPR{root: root, n: n}
	if origin != report.Lower(repo) {
		pr.tried, pr.failed = true, ": its origin is not "+gitGitHubPrefix+repo
	}
	return pr, nil
}

// Missing is why oid is not in pr's root, or "" once it is there. The first time a sha of pr is
// missing, it fetches refs/pull/<n>/head from origin, without touching FETCH_HEAD, and notes the
// fetch once it worked; it never fetches for pr again, and never when PR refused it.
func (g *Git) Missing(pr *GitPR, oid string) (string, error) {
	there, err := g.has(pr.root, oid)
	if err != nil || there {
		return "", err
	}
	if !pr.tried {
		pr.tried = true
		ref := "refs/pull/" + pr.n + "/head"
		failed, err := g.git.GitFetch(pr.root, "--no-write-fetch-head", "origin", ref)
		if err != nil {
			return "", err
		}
		if failed != "" {
			pr.failed = ": git fetch origin " + ref + ": " + failed
		} else {
			g.Notes = append(g.Notes, gitFetchedPrefix+ref+" into "+pr.root)
			there, err := g.has(pr.root, oid)
			if err != nil || there {
				return "", err
			}
		}
	}
	return gitShortSha(oid) + ": not in " + pr.root + pr.failed, nil
}

// Cause is the cause of merge-in oid in root, whose first parent is the branch and second the base.
// It re-merges the two with merge-tree: an exit of 1 is a conflict on the files it names. A clean
// merge whose tree differs from oid's is a conflict on the paths it differs on that the PR also
// changes against the base (a hand fix), and a difference elsewhere is another strategy's clean
// merge; the first diff that fails leaves it unread. Then the base is behind when it had commits
// the branch lacked, and neither when it had none. The error is only for one QuietGit gave, or a
// git log that printed no tree, where flow_merge_ins.py stops on a ValueError.
func (g *Git) Cause(root, oid string) (GitCause, error) {
	short := gitShortSha(oid)
	got, err := g.run(root, "log", "-1", "--format=%T %P", gitEndOfOptions, oid)
	if err != nil {
		return GitCause{}, err
	}
	if got.Code != 0 {
		return gitUnread(short + ": git log: " + gitSaid(got)), nil
	}
	fields := strings.FieldsFunc(got.Stdout, gitSpace)
	if len(fields) == 0 {
		return GitCause{}, fmt.Errorf("%s: git log printed no tree", short)
	}
	tree, parents := fields[0], fields[1:]
	if len(parents) != gitMergeParents { // a headline that says merge on a commit that is not one (a squash, a rebase)
		return gitUnread(fmt.Sprintf("%s: %d parent(s), not a merge of two", short, len(parents))), nil
	}
	ours, base := parents[0], parents[1]
	merged, err := g.run(root, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", gitEndOfOptions, ours, base)
	if err != nil {
		return GitCause{}, err
	}
	if merged.Code == gitConflictExit {
		out := strings.Split(merged.Stdout, gitNameSep)
		return GitCause{Cause: Conflict, Files: gitSorted(gitSet(out[1:]))}, nil
	}
	if merged.Code != 0 {
		return gitUnread(short + ": git merge-tree: " + gitSaid(merged)), nil
	}
	clean, _, _ := strings.Cut(merged.Stdout, gitNameSep)
	if clean = strings.TrimFunc(clean, gitSpace); clean != tree {
		fixed, why, err := g.fixed(root, tree, clean, base)
		if err != nil {
			return GitCause{}, err
		}
		if why != "" {
			return gitUnread(short + ": git diff: " + why), nil
		}
		if len(fixed) > 0 {
			return GitCause{Cause: Conflict, Files: gitSorted(fixed)}, nil
		}
	}
	ancestor, err := g.run(root, "merge-base", "--is-ancestor", gitEndOfOptions, base, ours)
	if err != nil {
		return GitCause{}, err
	}
	switch ancestor.Code {
	case 0:
		return GitCause{Cause: Neither}, nil
	case gitNotAncestor:
		return GitCause{Cause: Behind}, nil
	}
	return gitUnread(short + ": git merge-base: " + gitSaid(ancestor)), nil
}

// fixed is the paths tree differs on from both git's clean merge and the base: the paths a builder
// changed in the merge that the PR also changes. why is the first failing diff's, and the diff after
// it does not run, so a timed-out diff costs one bound.
func (g *Git) fixed(root, tree, clean, base string) (map[string]bool, string, error) {
	var fixed map[string]bool
	for _, side := range []string{clean, base} {
		got, err := g.run(root, "diff", "--name-only", "--no-renames", "-z", gitEndOfOptions, side, tree)
		if err != nil {
			return nil, "", err
		}
		if got.Code != 0 {
			return nil, gitSaid(got), nil
		}
		paths := gitSet(strings.Split(got.Stdout, gitNameSep))
		if fixed == nil {
			fixed = paths
			continue
		}
		for f := range fixed {
			if !paths[f] {
				delete(fixed, f)
			}
		}
	}
	return fixed, "", nil
}

// has reports whether oid names a commit in root.
func (g *Git) has(root, oid string) (bool, error) {
	got, err := g.run(root, "cat-file", "-e", gitEndOfOptions, oid+"^{commit}")
	return err == nil && got.Code == 0, err
}

// run is git <args> in root through QuietGit, with quiet_git's default bound.
func (g *Git) run(root string, args ...string) (report.Completed, error) {
	return g.git.QuietGit(root, report.FetchSeconds, args...)
}

// gitUnread is an unread cause, with why.
func gitUnread(why string) GitCause {
	return GitCause{Cause: Unread, Why: why}
}

// gitSaid is flow_merge_ins.py's said: the last line of got's stderr that is not blank, stripped,
// else "exit <code>".
func gitSaid(got report.Completed) string {
	var last string
	for _, line := range strings.FieldsFunc(got.Stderr, gitLineBreak) {
		if said := strings.TrimFunc(line, gitSpace); said != "" {
			last = said
		}
	}
	if last == "" {
		return fmt.Sprintf("exit %d", got.Code)
	}
	return last
}

// gitSet is the paths in names that are not empty, once each.
func gitSet(names []string) map[string]bool {
	set := map[string]bool{}
	for _, f := range names {
		if f != "" {
			set[f] = true
		}
	}
	return set
}

// gitSorted is set's paths in Python's sorted order, by code point, which is UTF-8's byte order.
func gitSorted(set map[string]bool) []string {
	paths := make([]string, 0, len(set))
	for f := range set {
		paths = append(paths, f)
	}
	sort.Strings(paths)
	return paths
}

// gitShortSha is oid[:12]: its first 12 characters, or all of a shorter one.
func gitShortSha(oid string) string {
	r := []rune(oid)
	if len(r) > gitShort {
		r = r[:gitShort]
	}
	return string(r)
}

// gitSpace reports whether Python's str.isspace, and so strip() and split(), takes r: Go's
// unicode.IsSpace and the information separators U+001C to U+001F.
func gitSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
}

// gitLineBreak reports whether Python's str.splitlines ends a line at r.
func gitLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}
