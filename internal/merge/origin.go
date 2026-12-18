package merge

// origin.go is origin_repo (bin/lib/merge.sh): the project's origin as gh names it, owner/name in lower
// case. The binary's _origin-repo entry runs it for bash's origin_repo, and it is the one Go copy the
// own-repo checks (base_moved's, dropped_lines' --own) are to read.

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// originNameField is the field gh repo view is asked for, and read from its answer.
const originNameField = "nameWithOwner"

// originGitBound bounds the git read of the origin's URL. bash bounded none: a local read, it never
// waits on the network.
const originGitBound = 30 * time.Second

// OriginKind is why OriginRepo gave no name.
type OriginKind int

const (
	// OriginNone: the project has no origin remote, or git could not read it.
	OriginNone OriginKind = iota + 1
	// OriginNoAnswer: gh did not answer within the wait (within's 142).
	OriginNoAnswer
	// OriginFailed: gh failed; Last holds the last line of what it wrote.
	OriginFailed
	// OriginNoName: gh's answer named no nameWithOwner.
	OriginNoName
)

// OriginCause is why OriginRepo gave no name: its kind, the origin's URL ("" for OriginNone) and, for
// OriginFailed, gh's last line. Each caller words it; Words is origin_repo's own.
type OriginCause struct {
	Kind OriginKind
	URL  string
	Last string
}

// OriginReads are what OriginRepo reads through: git for the origin's URL, gh for its name, and the
// memory of names gh gave (.swarm/repo-names): Kept is `repo_name get`, the name kept for a URL or "",
// and Keep is `repo_name put`. Repo and Host should kill their whole process group at the bound's end,
// as within did, so no child of a cut read runs on.
type OriginReads struct {
	Repo iface.Repo
	Host iface.CodeHost
	Kept func(origin string) string
	Keep func(origin, own string)
	// Stop, when set, ends gh's read early too (a signal the entry caught); nil for none.
	Stop context.Context
}

// OriginRepo is origin_repo for the project at dir: git's origin URL; the name the memory keeps for it,
// if any; else gh repo view <origin> --json nameWithOwner within wait, its stdout read alone (gh_answer),
// the name as Python's print gives it, and kept. The name comes back lowered as tr lowers it, ASCII
// letters alone. A wait of 0 starts no gh: within's deadline already passed. With no name, the cause
// says why.
func OriginRepo(r OriginReads, dir string, wait time.Duration) (string, *OriginCause) {
	got, err := r.Repo.Run(iface.GitCall{Dir: dir, Bound: originGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.TimedOut || got.Code != 0 {
		return "", &OriginCause{Kind: OriginNone}
	}
	origin := strings.TrimRight(strings.ReplaceAll(got.Stdout, "\x00", ""), "\n")
	if own := r.Kept(origin); own != "" {
		return prHLDLower(own), nil
	}
	stop := r.Stop
	if stop == nil {
		stop = context.Background()
	}
	ctx, cancel := context.WithTimeout(stop, wait)
	defer cancel()
	run := r.Host.Run(ctx, "repo", "view", origin, "--json", originNameField)
	if run.CutShort {
		return "", &OriginCause{Kind: OriginNoAnswer, URL: origin}
	}
	if run.NoStart != nil || run.Signal != 0 || run.Exit != 0 {
		return "", &OriginCause{Kind: OriginFailed, URL: origin, Last: originLast(run)}
	}
	own, ok := originName(string(run.Stdout))
	if !ok {
		return "", &OriginCause{Kind: OriginNoName, URL: origin}
	}
	r.Keep(origin, own)
	return prHLDLower(own), nil
}

// originLast is the last line gh_answer gives a failed gh, as ${own##*$'\n'} reads it: its stdout, then
// its stderr, each as a command substitution keeps it (NUL bytes and trailing newlines off).
func originLast(run iface.GhResult) string {
	out := originSubst(string(run.Stdout))
	if out != "" {
		out += "\n"
	}
	all := originSubst(out + string(run.Stderr))
	return all[strings.LastIndexByte(all, '\n')+1:]
}

// originName is `json "d['nameWithOwner']"` over gh's stdout: the field of the object Python's json
// reads, as print writes it (str of a value that is no string), as $(...) keeps it. ok is false where
// Python fails: stdout that is not UTF-8 or not JSON, an answer that is no object or lacks the field,
// and a name print cannot write.
func originName(stdout string) (string, bool) {
	if !utf8.ValidString(stdout) {
		return "", false
	}
	v, err := Loads(originSubst(stdout))
	if err != nil {
		return "", false
	}
	o, ok := v.(*Object)
	if !ok {
		return "", false
	}
	field, ok := o.Get(originNameField)
	if !ok {
		return "", false
	}
	name := Str(field)
	if !utf8.ValidString(name) {
		return "", false // a lone surrogate, which print cannot write
	}
	return originSubst(name), true
}

// originSubst is s as a command substitution keeps it: NUL bytes and trailing newlines off.
func originSubst(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// Words is origin_repo's own line for c: "" for no origin, which it fails on with nothing printed.
// limit is the wait as the caller gave it, which the no-answer line names in seconds.
func (c *OriginCause) Words(limit string) string {
	switch c.Kind {
	case OriginNoAnswer:
		return "gh did not say within " + limit + "s which GitHub repo " + c.URL + " is"
	case OriginFailed:
		return "gh repo view failed (" + c.Last + ")"
	case OriginNoName:
		return "gh repo view named no GitHub repo for " + c.URL
	}
	return ""
}
