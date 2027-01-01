package initproject

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Repo is init's git and CI steps, rule for rule from bin/lib/lifecycle.sh: init_check, origin_head,
// init_ci, init_gate, init_hook and init_commit_step. Git runs through Git in Dir, each local read
// bounded by LocalBound (INIT_WAIT) and origin's ls-remote by AskBound (ORIGIN_ASK_SECONDS). Files are
// read through Store and written through Write, which makes path hold data with perm before the
// umask, as a shell redirect (0666) or one followed by chmod +x (0777) leaves it. A path a step names
// is relative to Dir, as bash names it from its cwd. Templates are read from <Home>/templates at run
// time, as bash reads them. MakeCheck reports whether make -n check exits 0, and SSHCommand is the
// caller's GIT_SSH_COMMAND. Each step gives the lines bash printed, each ending in a newline.
type Repo struct {
	Git        iface.Repo
	Store      iface.Store
	Write      func(path string, data []byte, perm fs.FileMode) error
	MakeCheck  func() bool
	Dir        string
	Home       string
	SSHCommand string
	LocalBound time.Duration
	AskBound   time.Duration
}

// repoCIMark is CI_MARK, the line that names a workflow init wrote.
const repoCIMark = "# swarm-dev wrote this file with swarm.sh init"

// The paths init_ci writes, from the project's root, and the folder whose workflows it looks at.
const (
	repoWorkflows = ".github/workflows"
	repoCIPath    = ".github/workflows/ci.yml"
	repoGatePath  = ".github/swarm-board-only.sh"
)

// repoOutside is the board init_ci, init_hook and init_commit_step are given for a board outside the
// repo, which no repo path starts with.
const repoOutside = "/"

// The templates under <Home>/templates and the placeholders each fills.
const (
	repoCITemplate   = "templates/ci/ci.yml"
	repoGateTemplate = "templates/ci/board-only.sh"
	repoHookTemplate = "templates/pre-commit"
	repoBranchMark   = "@BRANCH@"
	repoBoardMark    = "@BOARD@"
)

// The modes Write is given: a redirect's, and the one chmod +x leaves on a new file.
const (
	repoFilePerm = 0o666
	repoExecPerm = 0o777
)

// The steps init prints for a workflow it did not write, the gate and the refusal of files under
// .swarm/: the template's lines from the first that matches repoStepFrom up to the one before
// repoStepTo (sed -n '/from/,/to/p' | sed '$d').
const (
	repoStepFrom = `- name: Skip a board-only change`
	repoStepTo   = `- name: make check`
	// repoRefuseFrom is the refusal step, where a board outside the repo starts: it has no gate to add.
	repoRefuseFrom = `- name: Refuse files under .swarm/`
)

// The lines init_ci's sed drops from ci.yml for a board outside the repo: the gate's comment through
// its run: line, the if: it sets on make check and the deep checkout. Each is sed's regexp.
const (
	repoDropFrom  = `# swarm-dev: a change to only`
	repoDropTo    = `run: bash .github/swarm-board-only.sh`
	repoDropIf    = `if: steps.gate`
	repoDropDepth = `fetch-depth: 0`
)

var (
	repoDropFromRe  = regexp.MustCompile(repoDropFrom)
	repoDropToRe    = regexp.MustCompile(repoDropTo)
	repoDropIfRe    = regexp.MustCompile(repoDropIf)
	repoDropDepthRe = regexp.MustCompile(repoDropDepth)
)

// The exits within (bin/lib/merge.sh) gives a git that did not end on its own: 127 for one that did
// not start, 142 for one killed at its bound, and 128+N for one signal N killed.
const (
	repoNoStart = 127
	repoCut     = 142
	repoSignal  = 128
)

// repoHuskyHook is the end of a hook path under husky's generated folder, which husky rewrites: init
// names husky's own file, <folder>/pre-commit, in its place.
const repoHuskyHook = ".husky/_/pre-commit"

// repoLsRemoteHead is the line prefix ls-remote --symref gives HEAD's branch.
const repoLsRemoteHead = "ref: refs/heads/"

// Check is init_check: it refuses init anywhere but the project's git root. Its error is die's text.
func (r Repo) Check(project string) error {
	top, ok := r.git(r.LocalBound, nil, "rev-parse", "--show-toplevel")
	if !ok {
		return errors.New("init: not in a git repo; run it from your project's root")
	}
	if cwd, err := r.Store.RealPath(r.Dir); err != nil || cwd != top {
		return errors.New("init: run it from the root of the git repo, " + top)
	}
	if project != top {
		return errors.New("init: the project is " + project + "; run init there")
	}
	return nil
}

// OriginHead is origin_head: origin's default branch as origin/<branch>, from the cached origin/HEAD,
// else from the HEAD origin advertises (ls-remote --symref, which needs nothing fetched), asked once
// with GIT_TERMINAL_PROMPT=0 and, unless SSHCommand or core.sshCommand names the user's own ssh, ssh in
// BatchMode, and killed at AskBound. With AskBound not positive it asks nothing. ok is false when there
// is still no telling.
func (r Repo) OriginHead() (branch string, ok bool) {
	if out, ok := r.git(r.LocalBound, nil, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); ok {
		return out, true
	}
	env := []string{"GIT_TERMINAL_PROMPT=0"}
	if r.SSHCommand == "" {
		if own, _ := r.git(r.LocalBound, nil, "config", "core.sshCommand"); own == "" {
			env = append(env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
		}
	}
	if r.AskBound <= 0 {
		return "", false
	}
	res, err := r.Git.Run(iface.GitCall{Dir: r.Dir, Env: env, Bound: r.AskBound, Args: []string{"ls-remote", "--symref", "origin", "HEAD"}})
	if err != nil || res.TimedOut {
		return "", false
	}
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		ref, name, _ := strings.Cut(line, "\t")
		if name == "HEAD" && strings.HasPrefix(ref, repoLsRemoteHead) {
			return "origin/" + strings.TrimPrefix(ref, repoLsRemoteHead), true
		}
	}
	return "", false
}

// CI is init_ci for board, the board's path from the root with a trailing / ("" for the root), or
// repoOutside for a board outside the repo. A workflow holding repoCIMark is left, its gate written
// again if missing; with any other workflow it prints the gate step and the one that refuses files
// under .swarm/, to add (for a board outside the repo, the refusal alone, and it writes no gate); with neither it writes ci.yml for origin's default branch, and for a board in
// the repo the gate ci.yml runs. The error is a template it could not read or a write that failed,
// where bash went on with an empty text or stopped.
func (r Repo) CI(board string) (string, error) {
	var out strings.Builder
	if ours := r.repoOurs(); ours != "" {
		out.WriteString("left   " + ours + " (swarm-dev wrote it; delete it and run init again to rewrite it)\n")
		if board == repoOutside {
			return out.String(), nil
		}
		err := r.gate(&out, board)
		return out.String(), err
	}
	if info, err := r.Store.Stat(r.path(repoWorkflows)); err == nil && info.IsDir() {
		if board == repoOutside {
			tmpl, err := r.template(repoCITemplate)
			if err != nil {
				return "", err
			}
			return "left   " + repoWorkflows + " (it exists); add this step to the job that runs your checks, before them\n" + repoStep(string(tmpl), repoRefuseFrom), nil
		}
		if err := r.gate(&out, board); err != nil {
			return out.String(), err
		}
		tmpl, err := r.template(repoCITemplate)
		if err != nil {
			return out.String(), err
		}
		out.WriteString("left   " + repoWorkflows + " (it exists); add these steps to the job that runs your checks, before them (its checkout needs fetch-depth: 0), and give each of your own checks if: steps.gate.outputs.board_only != 'true'\n")
		out.WriteString(repoStep(string(tmpl), repoStepFrom))
		return out.String(), nil
	}
	branch, ok := r.OriginHead()
	if !ok {
		return "wrote no CI: cannot tell origin's default branch; set origin, or make it reachable, and run init again\n", nil
	}
	tmpl, err := r.template(repoCITemplate)
	if err != nil {
		return "", err
	}
	text := repoFill(repoTrimNL(string(tmpl)), repoBranchMark, strings.TrimPrefix(branch, "origin/"))
	if board == repoOutside {
		text = repoTrimNL(repoDropGate(text))
	} else if err := r.gate(&out, board); err != nil {
		return out.String(), err
	}
	if err := r.writeIn(repoCIPath, text+"\n", repoFilePerm); err != nil {
		return out.String(), err
	}
	out.WriteString("wrote  " + repoCIPath + " (it runs make check" + repoUnless(board, "change") + ")\n")
	return out.String(), nil
}

// gate is init_gate: the board-only gate at repoGatePath, its template with @BOARD@ filled and a
// newline, unless a file is there.
func (r Repo) gate(out *strings.Builder, board string) error {
	if _, err := r.Store.Stat(r.path(repoGatePath)); err == nil {
		return nil
	}
	tmpl, err := r.template(repoGateTemplate)
	if err != nil {
		return err
	}
	if err := r.writeIn(repoGatePath, repoFill(repoTrimNL(string(tmpl)), repoBoardMark, board)+"\n", repoFilePerm); err != nil {
		return err
	}
	out.WriteString("wrote  " + repoGatePath + " (CI's board-only gate)\n")
	return nil
}

// Hook is init_hook for board, as CI takes it: the pre-commit hook from the template, left when one
// exists, and never written while core.hooksPath is set or cannot be read; then the no-check-target
// line when MakeCheck is false. The error is a template it could not read, a hook path git did not
// give (where bash's set -e stopped) or a write that failed.
func (r Repo) Hook(board string) (string, error) {
	tmpl, err := r.template(repoHookTemplate)
	if err != nil {
		return "", err
	}
	text := repoFill(repoTrimNL(string(tmpl)), repoBoardMark, board)
	hook, ok := r.git(r.LocalBound, nil, "rev-parse", "--git-path", "hooks/pre-commit")
	if !ok {
		return "", errors.New("init: git rev-parse --git-path hooks/pre-commit failed")
	}
	var out strings.Builder
	hooksPath, rc := r.gitRC(r.LocalBound, "config", "core.hooksPath")
	switch {
	case rc > 1:
		out.WriteString("wrote no hook: cannot read core.hooksPath (git config exited " + strconv.Itoa(rc) + "); run init again\n")
	case hooksPath != "" && r.gitOut("config", "--local", "core.hooksPath") == "":
		out.WriteString("left   " + hook + " (core.hooksPath is " + hooksPath + ", set outside this repo): wrote no hook, since one there runs in every repo; this repo's checks belong in none of them\n")
	case hooksPath == "" && r.Store.IsFile(r.path(hook)) && r.repoSame(hook, text):
		out.WriteString("left   " + hook + " (swarm-dev wrote it)\n")
	case hooksPath != "" || r.exists(hook):
		why := "it exists"
		if hooksPath != "" {
			why = "core.hooksPath is " + hooksPath
		}
		if strings.HasSuffix(hook, repoHuskyHook) {
			hook = strings.TrimSuffix(hook, "_/pre-commit") + "pre-commit"
		}
		out.WriteString("left   " + hook + " (" + why + "); add these lines to it, before any exec (a line after one never runs):\n")
		if _, rest, found := strings.Cut(text, "\n"); found {
			out.WriteString(rest + "\n")
		}
	default:
		if err := r.writeIn(hook, text+"\n", repoExecPerm); err != nil {
			return out.String(), err
		}
		out.WriteString("wrote  " + hook + " (it runs make check" + repoUnless(board, "commit") + ")\n")
	}
	if !r.MakeCheck() {
		out.WriteString("make has no check target: add one to the Makefile; until then CI fails every change that is not board-only, and the hook checks nothing\n")
	}
	return out.String(), nil
}

// CommitStep is init_commit_step for board, as CI takes it: the line saying to commit each file init
// names (its own four, and for a board in the repo each of templates, the board's template files
// relative to the board) that exists and that git does not track or has changed against HEAD, read
// from the index and HEAD so no status setting can hide it. CI runs only once its workflow is
// committed. It gives "" when there is none.
func (r Repo) CommitStep(board string, templates []string) string {
	wrote := []string{".gitignore", ".claude/swarm/config", repoCIPath, repoGatePath}
	if board != repoOutside {
		for _, f := range templates {
			wrote = append(wrote, board+f)
		}
	}
	var list string
	for _, f := range wrote {
		if !r.exists(f) {
			continue
		}
		if _, ok := r.git(r.LocalBound, nil, "ls-files", "--error-unmatch", "--", f); !ok {
			list += " " + f
		} else if _, ok := r.git(r.LocalBound, nil, "diff", "--quiet", "HEAD", "--", f); !ok {
			list += " " + f
		}
	}
	if list == "" {
		return ""
	}
	return "Commit what init wrote, so CI runs and the config travels with the repo:" + list + "\n"
}

// repoOurs is the first workflow, as the shell's glob lists them, that holds repoCIMark, or "".
func (r Repo) repoOurs() string {
	paths, err := r.Store.Glob(r.path(repoWorkflows), "*")
	if err != nil {
		return ""
	}
	for _, p := range paths {
		if b, err := r.Store.ReadFile(p); err == nil && bytes.Contains(b, []byte(repoCIMark)) {
			return repoWorkflows + "/" + filepath.Base(p)
		}
	}
	return ""
}

// repoSame reports whether the hook at path holds text, its last newlines aside, as bash's
// "$(cat hook)" == text compares them.
func (r Repo) repoSame(path, text string) bool {
	b, err := r.Store.ReadFile(r.path(path))
	return err == nil && repoTrimNL(string(b)) == text
}

// exists is bash's -e on path, its symlinks followed.
func (r Repo) exists(path string) bool {
	_, err := r.Store.Stat(r.path(path))
	return err == nil
}

// template reads <Home>/<name>.
func (r Repo) template(name string) ([]byte, error) {
	b, err := r.Store.ReadFile(filepath.Join(r.Home, name))
	if err != nil {
		return nil, errors.New("init: cannot read " + name + " from " + r.Home)
	}
	return b, nil
}

// writeIn makes the folders above path, as mkdir -p does, then writes data there with perm.
func (r Repo) writeIn(p, data string, perm fs.FileMode) error {
	if err := r.Store.MkdirAll(filepath.Dir(r.path(p))); err != nil {
		return err
	}
	return r.Write(r.path(p), []byte(data), perm)
}

// path is p from Dir, or p itself when it is absolute, as bash names a path from its cwd.
func (r Repo) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.Dir, p)
}

// git runs git args in Dir within bound, with env added, and gives its stdout less its last newlines,
// as $( ) keeps it, and whether it exited 0 within the bound.
func (r Repo) git(bound time.Duration, env []string, args ...string) (string, bool) {
	res, err := r.Git.Run(iface.GitCall{Dir: r.Dir, Env: env, Bound: bound, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return repoTrimNL(res.Stdout), true
}

// gitOut is git's stdout, as git gives it, whatever its exit.
func (r Repo) gitOut(args ...string) string {
	out, _ := r.gitRC(r.LocalBound, args...)
	return out
}

// gitRC is git's stdout, as git gives it, and the exit within gives it.
func (r Repo) gitRC(bound time.Duration, args ...string) (string, int) {
	res, err := r.Git.Run(iface.GitCall{Dir: r.Dir, Bound: bound, Args: args})
	switch {
	case err != nil:
		return "", repoNoStart
	case res.TimedOut:
		return repoTrimNL(res.Stdout), repoCut
	case res.Code < 0:
		return repoTrimNL(res.Stdout), repoSignal - res.Code
	}
	return repoTrimNL(res.Stdout), res.Code
}

// repoStep is the steps from the first line holding from to the one before make check in ci.yml's
// text: sed -n '/from/,/repoStepTo/p' | sed '$d'.
func repoStep(text, from string) string {
	var kept []string
	in := false
	for _, line := range repoLines(text) {
		switch {
		case in:
			kept = append(kept, line)
			in = !strings.Contains(line, repoStepTo)
		case strings.Contains(line, from):
			kept = append(kept, line)
			in = true
		}
	}
	if len(kept) < 2 {
		return ""
	}
	return strings.Join(kept[:len(kept)-1], "\n") + "\n"
}

// repoDropGate is ci.yml's text for a board outside the repo, as init_ci's sed leaves it: the lines
// from each that matches repoDropFrom to the next that matches repoDropTo, and every line that matches
// repoDropIf or repoDropDepth, dropped.
func repoDropGate(text string) string {
	var out strings.Builder
	in := false
	for _, line := range repoLines(text) {
		switch {
		case in:
			in = !repoDropToRe.MatchString(line)
		case repoDropFromRe.MatchString(line):
			in = true
		case repoDropIfRe.MatchString(line), repoDropDepthRe.MatchString(line):
		default:
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

// repoLines is text's lines, as sed reads them: a last line with no newline is a line too.
func repoLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// repoFill is bash's fill: text with its first mark replaced by value. Text with no mark gives text,
// value and text again, as ${1%%"$2"*}$3${1#*"$2"} does.
func repoFill(text, mark, value string) string {
	before, after, found := strings.Cut(text, mark)
	if !found {
		return text + value + text
	}
	return before + value + after
}

// repoTrimNL is s less its last newlines, as $( ) gives a command's output.
func repoTrimNL(s string) string { return strings.TrimRight(s, "\n") }

// repoUnless is the end of CI's and the hook's wrote line: for a board in the repo, that a board-only
// change (or commit) skips the check.
func repoUnless(board, what string) string {
	if board == repoOutside {
		return ""
	}
	return ", unless a " + what + " is board-only"
}
