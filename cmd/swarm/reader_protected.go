package main

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// The protected-path forms' names, and the words they take after the name.
const (
	readerProtectedName     = "protected"
	readerProtectedOwnRepo  = "own-repo"
	readerProtectedOwnDir   = "own-dir"
	readerProtectedUnlifted = "unlifted"
	readerProtectedAnyCase  = "any-case"
	readerProtectedList     = "--list"
)

// own-repo's exit codes, own_repo's: the repo is this plugin's own, it is another, or plugin_repo
// cannot answer. The last is exitUsage too, so a call own-repo refuses reads as one it cannot answer.
const (
	readerProtectedExitOwn     = 0
	readerProtectedExitNotOwn  = 1
	readerProtectedExitUnknown = 2
)

func init() {
	registerReader(readerProtectedName, readerForm{run: readerProtected})
	registerReader(readerProtectedOwnRepo, readerForm{run: readerProtectedOwn})
	registerReader(readerProtectedOwnDir, readerForm{run: readerProtectedDir})
	registerReader(readerProtectedUnlifted, readerForm{run: readerProtectedLift})
}

// readerProtected is `_reader protected <owner/repo> [any-case]`, which bash's protected_paths
// (bin/lib/board.sh) runs: the paths on stdin, one a line, that only the user changes in <owner/repo>
// (merge.Protected), in the order given, each with a LF, exiting 0. Whether <owner/repo> is this
// plugin's own repo is read from plugin.json under the frame's home (readerProtectedState). With
// any-case it matches in any case of letters. It writes nothing. Any other arguments, or a frame with
// no home, exit exitUsage with one line, and a stdin it cannot read or a stdout that fails to take the
// lines exits 1: either way bash's callers hold the PR (they fail closed).
func readerProtected(c *call) int {
	n := len(c.args)
	if n < 1 || n > 2 || n == 2 && c.args[1] != readerProtectedAnyCase {
		return c.die(exitUsage, "_reader protected takes an owner/repo, then any-case or nothing, and was given "+readerProtectedArgs(c.args))
	}
	if c.frame.home == "" {
		return c.die(exitUsage, "_reader protected needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under")
	}
	paths, err := readerProtectedStdin(c)
	if err != nil {
		return c.die(1, "_reader protected: cannot read the paths on stdin: "+err.Error())
	}
	return readerProtectedPrint(c, readerProtectedName, merge.Protected(paths, readerProtectedState(c, c.args[0]), n == 2))
}

// readerProtectedOwn is `_reader own-repo <owner/repo>`, which bash's own_repo (bin/lib/board.sh)
// runs: it prints nothing and exits readerProtectedExitOwn when <owner/repo> is this plugin's own repo,
// in any case of letters, readerProtectedExitNotOwn when it is another, and readerProtectedExitUnknown
// when plugin_repo cannot answer (readerProtectedState). It writes nothing. Any other number of
// arguments, or a frame with no home, exits exitUsage, which is the unknown answer's code.
func readerProtectedOwn(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader own-repo takes one owner/repo, and was given "+readerProtectedArgs(c.args))
	}
	if c.frame.home == "" {
		return c.die(exitUsage, "_reader own-repo needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under")
	}
	switch readerProtectedState(c, c.args[0]) {
	case merge.Own:
		return readerProtectedExitOwn
	case merge.NotOwn:
		return readerProtectedExitNotOwn
	}
	return readerProtectedExitUnknown
}

// readerProtectedDir is `_reader own-dir`, which bash's own_unknown (bin/lib/merge.sh) runs: the
// paths on stdin, one a line, that are under one of this plugin's own-repo directories (merge.OwnDir),
// in any case of letters, in the order given, each with a LF. `_reader own-dir --list` reads no stdin
// and prints the directories themselves (merge.OwnList), each with its trailing slash. The doc check
// (docs_text_test.go) calls merge.OwnList itself. Either exits 0 and writes nothing. Any other argument exits exitUsage with
// one line; a stdin it cannot read or a stdout that fails to take the lines exits 1.
func readerProtectedDir(c *call) int {
	if len(c.args) == 1 && c.args[0] == readerProtectedList {
		return readerProtectedPrint(c, readerProtectedOwnDir, merge.OwnList())
	}
	if len(c.args) != 0 {
		return c.die(exitUsage, "_reader own-dir takes --list or nothing, and was given "+readerProtectedArgs(c.args))
	}
	paths, err := readerProtectedStdin(c)
	if err != nil {
		return c.die(1, "_reader own-dir: cannot read the paths on stdin: "+err.Error())
	}
	var under []string
	for _, p := range paths {
		if merge.OwnDir(p, true) {
			under = append(under, p)
		}
	}
	return readerProtectedPrint(c, readerProtectedOwnDir, under)
}

// readerProtectedLift is `_reader unlifted`, which bash's protected_unlifted (bin/lib/board.sh) runs:
// the protected paths on stdin, one a line, that the frame's merge_protected setting does not lift
// (merge.Unlifted), in the order given, each with a LF, exiting 0. It reads the whole of stdin first
// under every setting, on included, so the protected_paths that writes into its pipe never fails on a
// closed one. It writes nothing. Any argument exits exitUsage with one line; a stdin it cannot read or
// a stdout that fails to take the lines exits 1, and bash's callers hold the PR.
func readerProtectedLift(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_reader unlifted takes no arguments, and was given "+readerProtectedArgs(c.args))
	}
	paths, err := readerProtectedStdin(c)
	if err != nil {
		return c.die(1, "_reader unlifted: cannot read the paths on stdin: "+err.Error())
	}
	return readerProtectedPrint(c, readerProtectedUnlifted, merge.Unlifted(paths, c.frame.setting(mergeProtKey)))
}

// readerProtectedState is merge.OwnRepo's answer for repo, given plugin_repo's: plugin.Repo over
// plugin.json under the frame's home, read through the store. A plugin.json that cannot be read, or
// that names no GitHub repo, is plugin_repo's "cannot answer", so the state is merge.OwnUnknown. The
// caller has checked that the frame has a home.
func readerProtectedState(c *call, repo string) merge.OwnState {
	data, err := c.store.ReadFile(filepath.Join(c.frame.home, readerPluginJSON))
	if err != nil {
		return merge.OwnUnknown
	}
	own, ok := plugin.Repo(data)
	return merge.OwnRepo(repo, own, ok)
}

// readerProtectedStdin is stdin's lines, as grep reads them: split at each LF, the last line counted
// though it has no LF, and nothing for an empty stdin. So "a\n\n" is "a" and an empty line.
func readerProtectedStdin(c *call) ([]string, error) {
	b, err := io.ReadAll(c.stdin)
	if err != nil || len(b) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n"), nil
}

// readerProtectedPrint writes each line and a LF to stdout in one write, and exits 0; a stdout that
// fails to take them exits 1, naming form.
func readerProtectedPrint(c *call, form string, lines []string) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return 0
}

// readerProtectedArgs is how a refusal names the arguments it was given: their count, then each one
// quoted, so an empty argument shows.
func readerProtectedArgs(args []string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = strconv.Quote(a)
	}
	if len(q) == 0 {
		return "none"
	}
	return strconv.Itoa(len(q)) + ": " + strings.Join(q, " ")
}
