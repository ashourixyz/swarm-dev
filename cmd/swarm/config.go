package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/config"
)

// configTableFlag is the first argument that asks `config` for the settings table.
const configTableFlag = "--table"

// configProjectKey is the name `config project` takes: the project's folder, which is no setting.
const configProjectKey = "project"

// configSettingsDir is the folder of setting files under the plugin's home, as bin/swarm.sh's
// SETTINGS_DIR names it.
const configSettingsDir = "bin/settings"

// configTableHeader is the first two lines of `config --table`.
var configTableHeader = []string{"| Key | Default | What it does |", "|---|---|---|"}

// configLinesPerKey is how many lines config.ReadSettings gives for one setting: its key, its
// default, its check and its row.
const configLinesPerKey = 4

// configDieExit is the exit code of a key that is not a setting, die()'s code.
const configDieExit = 1

func init() {
	// bin/swarm.sh's dispatch runs it in place of show_config.
	register("config", entry{needsFrame: true, run: configShow})
}

// configShow is the config entry. With no argument it prints `project = <dir>`, then
// `<key> = <value>    (<source>)` for each setting, in the order of the files in bin/settings/.
// With `--table` it prints the settings table: a header, then each setting's row. With one key it
// prints that key's value, or the project's folder for `project`. A key that is none of them stops
// it with `unknown key '<k>' (known: project <keys>)` and exit configDieExit. The values come from the
// frame, which bin/swarm.sh resolved: board_dir and repos_dir are already the paths show_config showed.
// The keys and rows come from the setting files on disk, as load_settings read them, so a setting
// added to a copy of the plugin shows here as it shows in the frame. An argument after the first is
// ignored, as show_config ignored it.
func configShow(c *call) int {
	keys, rows, err := configSettingFiles(c)
	if err != nil {
		return c.die(configDieExit, err.Error())
	}
	byKey := make(map[string]setting, len(c.frame.settings))
	for _, s := range c.frame.settings {
		byKey[s.key] = s
	}
	first := ""
	if len(c.args) > 0 {
		first = c.args[0]
	}
	var out strings.Builder
	switch {
	case first == configTableFlag:
		out.WriteString(strings.Join(append(append([]string{}, configTableHeader...), rows...), "\n") + "\n")
	case first == configProjectKey:
		out.WriteString(c.frame.project + "\n")
	case first != "":
		if !slices.Contains(keys, first) {
			return c.die(configDieExit, "unknown key '"+first+"' (known: "+configProjectKey+" "+strings.Join(keys, " ")+")")
		}
		out.WriteString(byKey[first].value + "\n")
	default:
		out.WriteString(configProjectKey + " = " + c.frame.project + "\n")
		for _, k := range keys {
			s := byKey[k]
			out.WriteString(k + " = " + s.value + "    (" + s.source + ")\n")
		}
	}
	// A stdout that fails to take the text cannot change the run's exit, as echo's did not.
	_, _ = c.stdout.Write([]byte(out.String()))
	return 0
}

// configSettingFiles reads the setting files under the frame's home and returns each setting's key
// and its table row, in the files' name order, which is CONFIG_KEYS' order. With no home in the frame
// it takes the built-in keys, which have no rows to give.
func configSettingFiles(c *call) (keys, rows []string, err error) {
	if c.frame.home == "" {
		return config.Keys(), nil, nil
	}
	text, err := config.ReadSettings(c.store, filepath.Join(c.frame.home, configSettingsDir))
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i := 0; i+configLinesPerKey <= len(lines); i += configLinesPerKey {
		keys = append(keys, lines[i])
		rows = append(rows, lines[i+configLinesPerKey-1])
	}
	return keys, rows, nil
}
