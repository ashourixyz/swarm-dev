package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// Under merge = agent, next starts no conductor until the user's settings let swarm.sh merge run. If next
// stops asking, asks with another merge setting, or reads another settings folder than CLAUDE_CONFIG_DIR (or
// ~/.claude with it unset), a row goes red.
func TestNextRuleStop(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	settings := func(dir, rule string) string {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"permissions":{"allow":["`+rule+`"]}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	const other, allows = "Bash(git status)", "Bash(swarm.sh merge *)"
	without, with := settings(filepath.Join(home, "without"), other), settings(filepath.Join(home, "with"), allows)
	dotClaude := settings(home+"/.claude", other)
	t.Setenv("HOME", home)
	for _, c := range []struct{ name, merge, config, names string }{
		{"no rule", "agent", without, without},
		{"no rule in ~/.claude, no CLAUDE_CONFIG_DIR", "agent", "", dotClaude},
		{"the rule", "agent", with, ""},
		{"merge = human, no rule", "human", without, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("CLAUDE_CONFIG_DIR", c.config)
			w, err := newNextWire(&call{store: store.Files{}, frame: frame{project: project, board: project + "/docs",
				settings: []setting{{key: mergeKey, value: c.merge}}}}, nextMode{})
			if err != nil {
				t.Fatal(err)
			}
			line, stop := w.conduct().MergeRuleStop()
			if stop != (c.names != "") || stop && !strings.Contains(line, "swarm.sh merge in "+c.names+"/settings.json,") {
				t.Errorf("stop %v, line %q; want a stop that names %q", stop, line, c.names)
			}
		})
	}
}
