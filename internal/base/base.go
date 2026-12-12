// Package base holds the rules of bash's base_for and repo_dir: the branch a story's repo starts from
// and merges into, asked of origin and fetched, and the folder a story's repo is in.
package base

import (
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GitBound is how long each git run may take before it is killed. ls-remote, fetch and
// remote set-head --auto each ask origin over the network. bash's base_for gave them no bound, so a
// hung origin held a build start for good.
const GitBound = 5 * time.Minute

// MinLeft is the least time a report must have left for a read to start, as within's @<epoch> form
// has it (bin/lib/merge.sh): with less, the read never runs and counts as cut.
const MinLeft = time.Millisecond

// The names status's git wrapper (status_reads in bin/lib/merge.sh) gives the two reads that reach
// origin, which report_skipped prints.
const (
	ReadLsRemote = "git ls-remote"
	ReadFetch    = "git fetch"
)

// headsPrefix is the ref prefix of a branch, as ls-remote --heads names it.
const headsPrefix = "refs/heads/"

// originPrefix is what symbolic-ref --short gives before origin's default branch.
const originPrefix = "origin/"

// gitDir is the name whose presence makes a folder a git checkout: a folder, or a worktree's file.
const gitDir = ".git"

// cutWhy is what Pick's error adds for a read the report's deadline cut or never let start.
const cutWhy = " (cut at the report's deadline)"

// Report is a report's deadline, which status hands base_for: its git wrapper ran ls-remote and fetch
// within the time the report had left (report_read), and so does Pick. set-head is left to GitBound,
// as the wrapper leaves it unbounded: a kill mid-write would leave a stale ref lock.
type Report struct {
	Left func() time.Duration // the time left before the deadline, on the real clock
	Cut  func(read string)    // names a read cut at the deadline, or due at or past it
}

// Input is what Pick reads.
type Input struct {
	Repo iface.Repo
	Dir  string // the repo's checkout, as git -C takes it
	// Branches is base_branches as the frame hands it: branch names separated by spaces or tabs, tried
	// in order. With no name in it, Pick takes origin's default branch.
	Branches string
	Stdout   io.Writer // gets fetch's stdout, as base_for left it on its own stdout
	Stderr   io.Writer // gets the stderr of ls-remote, fetch and symbolic-ref, as base_for left it on the terminal
	Report   *Report   // nil outside status
}

// ran is one git run's outcome: ok when git exited 0 within its bound, and otherwise why, what Pick's
// error adds ("" when git ran and failed, as its own stderr has said why).
type ran struct {
	got iface.GitResult
	ok  bool
	why string
}

// Pick is base_for: the branch Dir's stories start from and merge into, fetched into
// refs/remotes/origin/<branch>. With Branches set it is the first one origin has, asked of origin with
// ls-remote, never of the clone's cached refs. With Branches empty it is origin's default branch, as
// remote set-head --auto reads it from origin. A listed branch origin has but that will not fetch stops
// Pick, never falling back to the next. The error is base_for's die text, past "swarm: ", and says so
// when git did not start, ran past GitBound or was cut at the report's deadline.
func Pick(in Input) (string, error) {
	if strings.ReplaceAll(in.Branches, " ", "") != "" {
		r := in.run(true, ReadLsRemote, "ls-remote", "--heads", "origin")
		if !r.ok {
			return "", errors.New(in.Dir + ": cannot list origin's branches" + r.why)
		}
		heads := branchRefs(r.got.Stdout)
		for _, b := range branchNames(in.Branches) {
			if heads[headsPrefix+b] {
				return in.fetch(b)
			}
		}
		return "", errors.New(in.Dir + ": origin has none of base_branches (" + in.Branches + ")")
	}
	// set-head's own output is dropped, as base_for sent both its streams to /dev/null.
	r := in.run(false, "", "remote", "set-head", "origin", "--auto")
	if r.ok {
		r = in.run(true, "", "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD")
	}
	if !r.ok {
		return "", errors.New(in.Dir + ": cannot tell origin's default branch" + r.why)
	}
	// A command substitution drops every trailing newline.
	return in.fetch(strings.TrimPrefix(strings.TrimRight(r.got.Stdout, "\n"), originPrefix))
}

// fetch fetches origin's branch b into refs/remotes/origin/b (fetchArgs), and gives b, or "" and the
// die text when the fetch fails.
func (in Input) fetch(b string) (string, error) {
	r := in.run(true, ReadFetch, fetchArgs(b)...)
	_, _ = io.WriteString(in.Stdout, r.got.Stdout)
	if !r.ok {
		return "", errors.New(in.Dir + ": cannot fetch " + b + r.why)
	}
	return b, nil
}

// fetchArgs is git's arguments for a fetch of origin's branch b into refs/remotes/origin/b, forced and
// quiet: the one fetch base_for (Pick) and fetch_branch (FetchBranch) both run.
func fetchArgs(b string) []string {
	return []string{"fetch", "-q", "origin", "+" + headsPrefix + b + ":refs/remotes/" + originPrefix + b}
}

// run runs git -C Dir with args under GitBound. read names a read that reaches origin: with a Report,
// it runs only within the time left, and is named to Report.Cut when cut there or due at or past it.
// With loud, git's stderr goes on to Stderr, as bash left it; without, it is dropped.
func (in Input) run(loud bool, read string, args ...string) ran {
	bound, byReport := GitBound, false
	if read != "" && in.Report != nil {
		left := in.Report.Left()
		if left < MinLeft {
			in.Report.Cut(read)
			return ran{why: cutWhy}
		}
		if left <= GitBound {
			bound, byReport = left, true
		}
	}
	got, err := in.Repo.Run(iface.GitCall{Dir: in.Dir, Bound: bound, Args: args})
	if err != nil {
		return ran{why: " (git did not start: " + err.Error() + ")"}
	}
	if loud {
		_, _ = io.WriteString(in.Stderr, got.Stderr)
	}
	switch {
	case got.TimedOut && byReport:
		in.Report.Cut(read)
		return ran{got: got, why: cutWhy}
	case got.TimedOut:
		return ran{got: got, why: " (git ran past " + strconv.Itoa(int(GitBound/time.Second)) + " s)"}
	}
	return ran{got: got, ok: got.Code == 0}
}

// isBlank is a field separator as bash's default IFS and awk's default FS split a line: a space or a
// tab.
func isBlank(r rune) bool { return r == ' ' || r == '\t' }

// branchNames is base_branches split as bash's read -r -a split it, on runs of spaces and tabs.
func branchNames(v string) []string { return strings.FieldsFunc(v, isBlank) }

// branchRefs is the set of refs ls-remote's output names: each line's second field, split on spaces
// and tabs as awk's $2 is.
func branchRefs(out string) map[string]bool {
	refs := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.FieldsFunc(line, isBlank); len(f) >= 2 {
			refs[f[1]] = true
		}
	}
	return refs
}

// RepoDir is repo_dir: where a story's repo is. It is project itself when name is empty, or when name
// is project's own folder name and project is a git checkout (it has a .git). Otherwise it is
// reposDir/name, and name must be one folder name: a letter or digit, then letters, digits, dots,
// underscores or dashes. The error is repo_dir's line saying why there is no such repo: project is no
// git checkout, name is bad, or the folder has no .git. Each .git is checked through st.
func RepoDir(st iface.Store, project, reposDir, name string) (string, error) {
	isGit := exists(st, project+"/"+gitDir)
	if name == "" || name == path.Base(project) && isGit {
		if !isGit {
			return "", errors.New("no repo: named, and the project " + project + " is not a git repo")
		}
		return project, nil
	}
	if !folderName(name) {
		return "", errors.New("bad repo '" + name + "'")
	}
	dir := reposDir + "/" + name
	if !exists(st, dir+"/"+gitDir) {
		return "", errors.New("no repo at " + dir)
	}
	return dir, nil
}

// exists reports whether p is there, following a symlink, as bash's -e does.
func exists(st iface.Store, p string) bool {
	_, err := st.Stat(p)
	return err == nil
}

// folderName reports whether name matches ^[A-Za-z0-9][A-Za-z0-9._-]*$, in ASCII.
func folderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		alnum := c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || c != '.' && c != '_' && c != '-') {
			return false
		}
	}
	return true
}
