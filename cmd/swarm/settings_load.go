package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/config"
)

// settingsLoadArgs is how many arguments _settings-load takes: <settings dir>.
const settingsLoadArgs = 1

// settingsLoadExit is the exit code of a setting file load_settings refuses, die()'s code.
const settingsLoadExit = 1

func init() {
	// bash's load_settings runs it before the frame exists: the settings are part of the frame.
	register("_settings-load", entry{needsFrame: false, run: settingsLoad})
}

// settingsLoad is the _settings-load entry, which bash's load_settings (bin/lib/config.sh) runs as
// `<binary> _settings-load <settings dir>`. It reads every <NNN>-<key> file in the folder through the
// store and prints four lines a setting, in name order: its key, its default, its check and its row,
// which load_settings sets as CONFIG_KEYS and CFG_, SRC_, CHECK_ and ROW_. On a bad file it prints
// nothing on stdout, one `swarm: ` line on stderr naming the file, and exits 1. With any other number
// of arguments it exits exitUsage with one line.
func settingsLoad(c *call) int {
	if len(c.args) != settingsLoadArgs {
		return c.die(exitUsage, "_settings-load takes <settings dir>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	out, err := config.ReadSettings(c.store, c.args[0])
	if err != nil {
		return c.die(settingsLoadExit, err.Error())
	}
	if _, err := c.stdout.Write([]byte(out)); err != nil {
		return c.die(settingsLoadExit, "_settings-load: "+err.Error())
	}
	return 0
}
