package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/base"
)

// readerRepoDir is the form's name.
const readerRepoDir = "repo-dir"

func init() {
	registerReader(readerRepoDir, readerForm{run: readerRepoDirForm})
}

// readerRepoDirForm is `_reader repo-dir <name>`, which bash's repo_dir (bin/swarm.sh) runs for each
// of its callers across bin/: the folder base.RepoDir finds for a story's repo: <name>, from the
// frame's project and repos_dir, and a LF, exiting 0. An empty <name> is the project. When there is
// no such repo it prints RepoDir's line saying why on stdout, not stderr, and exits 1, as repo_dir
// did, so a caller's `src="$(repo_dir ...)" || die "${src}"` still dies with it. It writes nothing.
// Any number of arguments but one exits exitUsage with one line on stderr.
func readerRepoDirForm(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader repo-dir takes one repo name, empty for the project, and was given "+strconv.Itoa(len(c.args)))
	}
	dir, err := base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), c.args[0])
	code := 0
	if err != nil {
		dir, code = err.Error(), 1
	}
	if _, err := io.WriteString(c.stdout, dir+"\n"); err != nil {
		return c.die(1, "_reader repo-dir: cannot print: "+err.Error())
	}
	return code
}
