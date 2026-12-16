package main

import (
	"io"
	"strconv"
)

// readerPluginOwnForm is the form's name.
const readerPluginOwnForm = "plugin-own"

// readerPluginOwnArgs is how many arguments the form takes after the release head: <owner/repo>.
const readerPluginOwnArgs = 1

// The form's two answers.
const (
	readerPluginOwnOwn     = "own"
	readerPluginOwnForeign = "foreign"
)

func init() {
	registerReader(readerPluginOwnForm, readerForm{run: readerPluginOwn})
}

// readerPluginOwn is `_reader plugin-own <release head> <owner/repo> -- <excludes>`, which bash's
// plugin_own (bin/lib/merge.sh) runs through release_reader: release.Deps.Own over plugin.json under
// the frame's home. It prints own and a LF when <owner/repo>, lower-cased, is this plugin's own repo,
// and foreign and a LF for any other repo and when PluginRepo cannot answer, exiting 0 either way. It
// writes nothing. A release head that does not read, or another number of arguments, exits exitUsage
// with one line on stderr and nothing on stdout, which plugin_own reads as foreign; a stdout that
// fails to take the line exits 1.
func readerPluginOwn(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerPluginOwnForm+": "+err.Error())
	}
	if len(args) != readerPluginOwnArgs {
		return c.die(exitUsage, "_reader "+readerPluginOwnForm+" takes <owner/repo> after the release head, and was given "+strconv.Itoa(len(args))+" argument(s)")
	}
	answer := readerPluginOwnForeign
	if d.Own(args[0]) {
		answer = readerPluginOwnOwn
	}
	if _, err := io.WriteString(c.stdout, answer+"\n"); err != nil {
		return c.die(1, "_reader "+readerPluginOwnForm+": cannot print: "+err.Error())
	}
	return 0
}
