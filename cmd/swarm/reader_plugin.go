package main

import (
	"io"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// readerPluginRepo is the form's name.
const readerPluginRepo = "plugin-repo"

// readerPluginJSON is plugin.json's path under the plugin's home, the frame's SWARMDEV_HOME.
var readerPluginJSON = filepath.Join(".claude-plugin", "plugin.json")

func init() {
	registerReader(readerPluginRepo, readerForm{run: readerPlugin})
}

// readerPlugin is `_reader plugin-repo`, which bash's plugin_repo (bin/lib/merge.sh) runs: it reads
// plugin.json under the frame's home, through the store, and prints plugin.Repo's owner/name and a
// LF, exiting 0. When the file cannot be read or names no GitHub repo, it prints nothing and exits 1,
// as plugin_repo's Python did, so bash's callers take it as "cannot answer". It writes nothing. Any
// argument after the form, or a frame with no home (which would read a plugin.json from the cwd),
// exits exitUsage with one line; a stdout that fails to take the line exits 1.
func readerPlugin(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_reader plugin-repo takes no arguments, and was given "+strconv.Itoa(len(c.args)))
	}
	if c.frame.home == "" {
		return c.die(exitUsage, "_reader plugin-repo needs the frame's home (SWARMDEV_HOME), the plugin root plugin.json is under")
	}
	data, err := c.store.ReadFile(filepath.Join(c.frame.home, readerPluginJSON))
	if err != nil {
		return 1
	}
	repo, ok := plugin.Repo(data)
	if !ok {
		return 1
	}
	if _, err := io.WriteString(c.stdout, repo+"\n"); err != nil {
		return c.die(1, "_reader plugin-repo: cannot print: "+err.Error())
	}
	return 0
}
