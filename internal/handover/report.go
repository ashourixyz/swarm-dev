// This file holds Report, bash's handover_report, which the binary's handover entry runs: its
// arguments, its checks on the board, the out folder and the memory folder, the board patch, the
// reads of gh's open PRs and herdr's agents, and then Write. reportWithin is path_within.

package handover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/retro"
)

// ReportUsage is the line every wrong argument list stops with.
const ReportUsage = "usage: swarm.sh handover <dir> [--memory <dir>]"

// reportOutMode is the mode the out folder is left at, the owner's alone, as chmod 700 sets it.
const reportOutMode = 0o700

// reportOwnerEnter is the owner's x bit, without which a folder cannot be entered or listed by ls.
const reportOwnerEnter = 0o100

// reportTempPattern names the temp folder of the board patch, as mktemp -d's handover.XXXXXX does.
const reportTempPattern = "handover.*"

// The line Report adds on the store, and what the reason of a store that cannot be copied ends with.
const (
	reportStoreCopied = "handover: " + outSwarm + "/" + StoreDB + " is a whole copy of the store, with the lead's request lines in it, and only you can read it"
	reportNoStore     = "handover: no store to copy, as .swarm/" + StoreDB + " is not made yet"
	reportStoreFix    = "; for the fix, run swarm.sh doctor"
)

// The texts Report puts in place of what gh and herdr would have given snapshot.md.
const (
	reportNoHerdr     = "not inside a herdr pane, so herdr's agent list was not asked"
	reportHerdrFailed = "herdr gave no agent list"
	reportGhFailed    = "gh pr list failed in %s"
)

// ReportDeps are what Report reads through, and what bash took from its frame.
type ReportDeps struct {
	Repo   iface.Repo
	Store  iface.Store
	Host   iface.CodeHost    // gh, which runs in the project's folder
	Agents iface.AgentRunner // herdr
	Stderr io.Writer         // takes git's stderr for each call bash did not send to /dev/null
	// Board is BOARD, the board's folder; Project is PROJECT_DIR.
	Board, Project string
	// BoardPaths are board_paths' lines: the board's own paths in the project's repo, none for a board
	// outside it.
	BoardPaths []string
	// CopyStore writes a whole copy of the project's store to path, and reports whether there is a store.
	CopyStore func(path string) (there bool, err error)
	HerdrEnv  string        // HERDR_ENV: herdr is asked only when it is 1
	Bound     time.Duration // HANDOVER_WAIT: how long each git, gh and herdr call may run
	When      string        // the time snapshot.md and RESTORE.md give, as Deps.When
}

// ReportCopyError is the error for a Write, or a copy of the store, that failed once board.patch was
// written. Its text is handover_report's; Unwrap gives the failure's own error, which the entry prints
// first, as _handover did.
type ReportCopyError struct {
	Out string
	Err error
}

func (e *ReportCopyError) Error() string {
	return "handover: copying into " + e.Out + " failed; delete it before you try again"
}

func (e *ReportCopyError) Unwrap() error { return e.Err }

// reportBoard is what git says about the board: its folder in the main checkout, the checkout that
// holds it, its path there, the commit and branch the patch is against, and the git folders of the
// board's repo and the project's ("" for a project in no repo).
type reportBoard struct {
	dir, top, spec, commit, branch, common, pcommon string
}

// Report is handover_report: it writes into the folder args name, a new or empty folder outside the
// project's repo, the board's repo, .swarm/ and the memory folder, board.patch (the main checkout's
// uncommitted board edits, untracked files too, against its HEAD), then runs Write and copies the store. It
// returns Write's line and a line on the store. Each error's text is the line bash died with; where bash
// stopped under set -e on a cd or chmod that failed, with that program's message and no line of its own, the error is the os
// error. git's stderr goes to d.Stderr where bash let it through. An out folder it made is removed
// on a refusal, and one it did not make is kept; past the refusals the folder stays, whatever fails.
func Report(d ReportDeps, args []string) (string, error) {
	out, memory, err := reportArgs(args)
	if err != nil {
		return "", err
	}
	if memory != "" {
		if info, err := d.Store.Stat(memory); err != nil || !info.IsDir() {
			return "", fmt.Errorf("handover: --memory %s is not a folder", memory)
		}
		if memory, err = d.Store.RealPath(memory); err != nil {
			return "", err
		}
	}
	b, err := reportReadBoard(d)
	if err != nil {
		return "", err
	}
	if out, err = reportOut(d, b, out, memory); err != nil {
		return "", err
	}
	if err := reportPatch(d, b, out); err != nil {
		return "", err
	}
	return reportCopy(d, b, out, memory)
}

// reportArgs reads <dir> [--memory <dir>], in any order, as handover_report's loop does: an empty
// <dir> counts as none, so a second one may follow it.
func reportArgs(args []string) (out, memory string, err error) {
	usage := errors.New(ReportUsage)
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--memory":
			if i+1 >= len(args) || args[i+1] == "" {
				return "", "", usage
			}
			memory = args[i+1]
			i++
		case strings.HasPrefix(a, "-"):
			return "", "", usage
		case out != "":
			return "", "", usage
		default:
			out = a
		}
	}
	if out == "" {
		return "", "", usage
	}
	return out, memory, nil
}

// reportReadBoard reads the board's checkout, commit, branch and git folders, in bash's order.
func reportReadBoard(d ReportDeps) (reportBoard, error) {
	var b reportBoard
	var err error
	if b.dir, err = retro.MainCheckout(d.Repo, d.Board); err != nil {
		return b, fmt.Errorf("handover: the board %s is not in a git repo", d.Board)
	}
	var ok bool
	if b.top, ok = reportGit(d, b.dir, true, nil, "rev-parse", "--show-toplevel"); !ok {
		return b, fmt.Errorf("handover: no checkout holds the board %s", b.dir)
	}
	b.spec = strings.TrimPrefix(strings.TrimPrefix(b.dir, b.top), "/")
	if b.spec == "" {
		b.spec = "."
	}
	if b.commit, ok = reportGit(d, b.top, true, nil, "rev-parse", "-q", "--verify", "HEAD"); !ok {
		return b, fmt.Errorf("handover: %s has no commit for the board patch to be against", b.top)
	}
	if b.branch, ok = reportGit(d, b.top, true, nil, "rev-parse", "--abbrev-ref", "HEAD"); !ok {
		return b, fmt.Errorf("handover: cannot read the branch of %s", b.top)
	}
	if b.common, ok = reportGit(d, b.top, true, nil, "rev-parse", "--path-format=absolute", "--git-common-dir"); !ok {
		return b, fmt.Errorf("handover: cannot read the git folder of %s", b.top)
	}
	// A project that is no git repo has none, and is then never the board's repo.
	b.pcommon, _ = reportGit(d, d.Project, false, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return b, nil
}

// reportOut checks the out folder, making it when it is missing, and returns its real path, set to
// 0700. It refuses one inside the project's repo or the board's (any worktree of either), where the
// handover could be committed, and one inside .swarm/ or the memory folder, which it would copy into
// itself; a folder it made is removed again then.
func reportOut(d ReportDeps, b reportBoard, out, memory string) (string, error) {
	made := false
	if info, err := d.Store.Stat(out); err == nil {
		// A folder that cannot be listed may hold anything, so it is not taken as empty. ls -A lists
		// one it may enter only, as macOS's fts does, so one without its owner's x bit is not listed.
		entries, err := d.Store.ReadDir(out)
		if !info.IsDir() || info.Mode().Perm()&reportOwnerEnter == 0 || err != nil || len(entries) > 0 {
			return "", fmt.Errorf("handover: %s is not an empty folder; name a new one", out)
		}
	} else {
		if d.Store.MkdirAll(filepath.Dir(out)) != nil || d.Store.MakePrivateDir(out) != nil {
			return "", fmt.Errorf("handover: cannot make %s", out)
		}
		made = true
	}
	real, err := d.Store.RealPath(out)
	if err != nil {
		return "", err
	}
	if why := reportRefusal(d, b, real, memory); why != "" {
		if made {
			if err := d.Store.RemoveDir(real); err != nil {
				return "", err
			}
		}
		return "", fmt.Errorf("handover: %s is inside %s; name a folder outside it", real, why)
	}
	if !made {
		if err := d.Store.Chmod(real, reportOutMode); err != nil {
			return "", err
		}
	}
	return real, nil
}

// reportRefusal is why out may not hold the handover, as the middle of its refusal's line, or "".
// .swarm/ is read as its real path, since a symlink to a folder elsewhere is copied as that folder.
func reportRefusal(d ReportDeps, b reportBoard, out, memory string) string {
	ocommon, _ := reportGit(d, out, false, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if ocommon != "" && (ocommon == b.common || ocommon == b.pcommon) || reportWithin(out, d.Project) {
		return "the project's repo, where it could be committed"
	}
	if sdir, err := d.Store.RealPath(d.Project + "/.swarm"); err == nil && reportWithin(out, sdir) {
		return sdir + ", the project's .swarm/, which it would copy into itself"
	}
	if memory != "" && reportWithin(out, memory) {
		return "--memory " + memory + ", which it would copy into itself"
	}
	return ""
}

// reportWithin is path_within: p is dir or under it, both real paths. / holds every path.
func reportWithin(p, dir string) bool {
	return dir == "/" || p == dir || strings.HasPrefix(p, dir+"/")
}

// reportPatch writes out/board.patch: the board's files, tracked, deleted or untracked, as git
// ls-files lists them, staged in a throwaway index in a temp folder, then diffed against HEAD. A board
// in the project's repo is BoardPaths (a board_dir of . is the project's root, whose other files are
// no board edit); one in a repo of its own is its whole folder. An empty list stages nothing, where
// git add -A with no path would take every file. The diff's flags hold its form against the user's
// config: a/ and b/ prefixes for git apply, no color, no external or textconv driver, three lines of
// context. The temp folder is removed whatever happens.
func reportPatch(d ReportDeps, b reportBoard, out string) error {
	tmp, err := d.Store.MkdirTemp("", reportTempPattern)
	if err != nil {
		return errors.New("handover: cannot make a temp folder")
	}
	defer func() { _ = d.Store.RemoveAll(tmp) }()
	paths := []string{b.spec}
	if b.pcommon == b.common && len(d.BoardPaths) > 0 {
		paths = d.BoardPaths
	}
	failed := fmt.Errorf("handover: cannot write the board patch from %s", b.top)
	index := []string{"GIT_INDEX_FILE=" + tmp + "/index"}
	if _, ok := reportGit(d, b.top, true, index, "read-tree", "HEAD"); !ok {
		return failed
	}
	files, ok := reportGitRaw(d, b.top, index, append([]string{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, paths...))
	if !ok || d.Store.WriteFile(tmp+"/files", []byte(files)) != nil {
		return failed
	}
	if files != "" {
		if _, ok := reportGit(d, b.top, true, append(index, "GIT_LITERAL_PATHSPECS=1"),
			"add", "-A", "--pathspec-from-file="+tmp+"/files", "--pathspec-file-nul"); !ok {
			return failed
		}
	}
	patch, ok := reportGitRaw(d, b.top, index, append([]string{"diff", "--cached", "--binary", "--no-renames", "--no-color",
		"--no-ext-diff", "--no-textconv", "--unified=3", "--src-prefix=a/", "--dst-prefix=b/", "HEAD", "--"}, paths...))
	// The redirect wrote what git gave, even when git failed.
	if d.Store.WriteFile(out+"/"+outPatch, []byte(patch)) != nil || !ok {
		return failed
	}
	return nil
}

// reportCopy reads gh's open PRs and herdr's agents, then runs Write with them as the HANDOVER_
// values. Write's project is the board's checkout again when the board is in the project's repo, so
// RESTORE.md names a board repo of its own only when there is one. Last it copies the store, which is no
// plain file to read, beside the records Write copied.
func reportCopy(d ReportDeps, b reportBoard, out, memory string) (string, error) {
	env := map[string]string{"HANDOVER_BOARD": b.dir}
	env["HANDOVER_PRS"], env["HANDOVER_PRS_ERR"] = reportPRs(d)
	env["HANDOVER_AGENTS"], env["HANDOVER_AGENTS_ERR"] = reportAgents(d)
	project := d.Project
	if b.pcommon == b.common {
		project = b.top
	}
	line, err := Write(Deps{Repo: d.Repo, Store: d.Store, When: d.When, Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }},
		Args{Out: out, Swarm: d.Project + "/.swarm", Memory: memory, Checkout: b.top, Commit: b.commit, Branch: b.branch, Project: project})
	if err != nil {
		return "", &ReportCopyError{Out: out, Err: err}
	}
	there, err := d.CopyStore(pyJoin(pyJoin(out, outSwarm), StoreDB))
	switch {
	case err != nil:
		return "", &ReportCopyError{Out: out, Err: fmt.Errorf("%w%s", err, reportStoreFix)}
	case !there:
		return line + "\n" + reportNoStore, nil
	}
	return line + "\n" + reportStoreCopied, nil
}

// reportPRs is gh pr list's JSON of the open PRs, or why it is missing.
func reportPRs(d ReportDeps) (prs, why string) {
	ctx, cancel := context.WithTimeout(context.Background(), d.Bound)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "list", "--state", "open", "--limit", "200", "--json", "number,title,headRefName,isDraft,url")
	if res.Exit != 0 {
		return "", fmt.Sprintf(reportGhFailed, d.Project)
	}
	return strings.TrimRight(string(res.Stdout), "\n"), ""
}

// reportAgents is herdr agent list's JSON, or why it is missing: herdr is asked only inside a pane.
func reportAgents(d ReportDeps) (agents, why string) {
	if d.HerdrEnv != "1" {
		return "", reportNoHerdr
	}
	list, err := d.Agents.Agents(d.Bound)
	if err != nil {
		return "", reportHerdrFailed
	}
	return strings.TrimRight(string(list), "\n"), ""
}

// reportGit runs git -C dir args with env, bounded by d.Bound, and gives its stdout as $( ) keeps it,
// every newline at its end taken off, and whether it exited 0. loud sends its stderr to d.Stderr.
func reportGit(d ReportDeps, dir string, loud bool, env []string, args ...string) (string, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Env: env, Bound: d.Bound, Args: args})
	if loud {
		_, _ = io.WriteString(d.Stderr, res.Stderr)
	}
	return strings.TrimRight(res.Stdout, "\n"), err == nil && !res.TimedOut && res.Code == 0
}

// reportGitRaw is reportGit for a call whose stdout goes to a file, so it is kept as git wrote it.
// Its stderr goes to d.Stderr.
func reportGitRaw(d ReportDeps, dir string, env, args []string) (string, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Env: env, Bound: d.Bound, Args: args})
	_, _ = io.WriteString(d.Stderr, res.Stderr)
	return res.Stdout, err == nil && !res.TimedOut && res.Code == 0
}
