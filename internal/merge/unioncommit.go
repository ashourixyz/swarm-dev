package merge

// base_union's commit and push (bin/lib/merge.sh:964-973): merge's own signed merge of the base into
// a PR's head, pushed to the PR's branch. Nothing runs it yet: union-switch's Union will.

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// unionCommitSHA is a commit id as base_union takes commit-tree's output: 40 hex digits, nothing else.
var unionCommitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// unionCommitFloor is within's least wait: it runs any wait under a second for a second.
const unionCommitFloor = time.Second

// UnionCommitCall is what UnionCommit commits, and where it pushes it.
type UnionCommitCall struct {
	Dir      string        // the clone, passed as git -C <Dir>
	Tree     string        // the resolved tree the commit holds
	Head     string        // the PR's head: the commit's first parent
	Tip      string        // the fetched base tip: its second parent
	Message  string        // the message, before the trailers
	Trailers string        // the brief's trailers (brief_trailers); empty or only newlines adds none
	SignWait time.Duration // how long the signed commit may take (UNION_SIGN_WAIT)
	PushWait time.Duration // how long the push may take (base_union's fetch wait)
	Branch   string        // the PR's branch on origin
}

// UnionCommit makes call.Tree a commit with parents call.Head then call.Tip, signed with -S whatever
// sign_commits says (merge pushes no unsigned commit of its own), its message call.Message, then a
// blank line and call.Trailers when they hold more than newlines. It then pushes it to origin's
// call.Branch with a plain push, never a forced one, so a branch that moved refuses it. It gives the
// new commit, or an error whose text is why on one line, in base_union's words: a push past its wait
// says the commit may yet land there.
func UnionCommit(repo iface.Repo, call UnionCommitCall) (string, error) {
	msg := call.Message
	// bash's $(brief_trailers) drops the trailing newlines.
	if trailers := strings.TrimRight(call.Trailers, "\n"); trailers != "" {
		msg += "\n\n" + trailers
	}
	got, err := repo.Run(iface.GitCall{Dir: call.Dir, Bound: unionCommitBound(call.SignWait),
		Args: []string{"commit-tree", "-S", "-p", call.Head, "-p", call.Tip, "-m", msg, call.Tree}})
	if err != nil {
		return "", fmt.Errorf("git cannot make the signed merge commit: %v", err)
	}
	if got.TimedOut {
		return "", fmt.Errorf("git did not sign the merge commit within %ss (a locked signing key?)", unionCommitSecs(call.SignWait))
	}
	newCommit := strings.TrimRight(got.Stdout, "\n")
	if got.Code != 0 || !unionCommitSHA.MatchString(newCommit) {
		return "", fmt.Errorf("git cannot make the signed merge commit: %s", unionCommitTail(got.Stderr))
	}
	short := newCommit[:7]
	got, err = repo.Run(iface.GitCall{Dir: call.Dir, Bound: unionCommitBound(call.PushWait),
		Args: []string{"push", "-q", "origin", newCommit + ":refs/heads/" + call.Branch}})
	if err != nil {
		return "", fmt.Errorf("git cannot push %s to origin's %s: %v", short, call.Branch, err)
	}
	if got.TimedOut {
		return "", fmt.Errorf("git did not push %s to origin's %s within %ss, so it may yet land there: pull the branch before any push",
			short, call.Branch, unionCommitSecs(call.PushWait))
	}
	if got.Code != 0 {
		// bash reads push's 2>&1 as one stream; push -q writes only to stderr, so stdout then stderr
		// ends on the same line.
		return "", fmt.Errorf("git cannot push %s to origin's %s: %s", short, call.Branch, unionCommitLastLine(got.Stdout+got.Stderr))
	}
	return newCommit, nil
}

// unionCommitBound is wait as within runs it: never under unionCommitFloor.
func unionCommitBound(wait time.Duration) time.Duration {
	return max(wait, unionCommitFloor)
}

// unionCommitSecs is wait in seconds as base_union names it: 60, or 0.5.
func unionCommitSecs(wait time.Duration) string {
	return fmt.Sprintf("%g", wait.Seconds())
}

// unionCommitTail is out's last line, as $(tail -n 1 <file>) gives it for the commit's stderr: empty
// when out ends in a blank line.
func unionCommitTail(out string) string {
	out = strings.TrimSuffix(out, "\n")
	return out[strings.LastIndex(out, "\n")+1:]
}

// unionCommitLastLine is out's last line once its trailing newlines are gone, as ${out##*$'\n'} on a
// $( ) gives it for the push's output.
func unionCommitLastLine(out string) string {
	return unionCommitTail(strings.TrimRight(out, "\n"))
}
