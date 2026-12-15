package oldversion

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// oldversionTestInstalled is the installed version every case's plugin.json gives.
const oldversionTestInstalled = "0.47.2"

// oldversionTestInput writes a project with one agent, b1 in pane w1:p1, whose events.tsv holds
// events, and returns Lines' input over it.
func oldversionTestInput(t *testing.T, events []string) Input {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"home/.claude-plugin/plugin.json": `{"name":"swarm-dev","version":"` + oldversionTestInstalled + `"}`,
		"state/t1":                        "w1:p1 b1\n",
		"events.tsv":                      strings.Join(events, "\n") + "\n",
	}
	for name, data := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Input{State: filepath.Join(root, "state"), Events: filepath.Join(root, "events.tsv"),
		Home: filepath.Join(root, "home"), Agents: `{"result":{"agents":[{"name":"b1","pane_id":"w1:p1"}]}}`,
		Log: filepath.Join(root, "agents.tsv")}
}

// oldversionTestLine is an events.tsv line from pane w1:p1 with the given command, target, outcome
// and version.
func oldversionTestLine(command, target, outcome, version string) string {
	return strings.Join([]string{"2026-12-15T10:00:00Z", command, target, "w1:p1",
		outcome + " ~~ slug=b1 version=" + version}, "\t")
}

// TestLinesHookVersion pins that an agent's version comes from the lines swarm.sh wrote, not the
// hooks' (issue 2139). b1 started on the installed 0.47.2; a second install's guard and Stop hook then
// wrote from its pane on 0.32.0. If lastVersions takes the last line of any writer again, the first
// case gets `old version: b1 on 0.32.0 (installed 0.47.2)` back and goes red. An incident swarm.sh
// wrote itself (a record_incident on b1) still counts as b1's own, so the second case names it old.
// An agent whose own start line is older is named as before, with no hooks line while the hooks agree.
func TestLinesHookVersion(t *testing.T) {
	start := oldversionTestLine("start", "b1", "ok", oldversionTestInstalled)
	guard := oldversionTestLine("incident", "-", "guard-blocked: pkill", "0.32.0")
	merge := oldversionTestLine("incident", "-", "merge-blocked: gh pr merge", "0.32.0")
	stop := oldversionTestLine("lead-stop", "-", "allowed", "0.32.0")
	cases := []struct {
		name   string
		events []string
		want   []string
	}{
		{"hooks on another install", []string{start, guard, merge, stop},
			[]string{"hooks on 0.32.0, swarm.sh on 0.47.2: more than one swarm-dev install may be enabled (claude plugin list)"}},
		{"swarm.sh's own incident counts", []string{start, oldversionTestLine("incident", "b1", "stalled", "0.32.0")},
			[]string{"old version: b1 on 0.32.0 (installed 0.47.2), exit: swarm.sh upgrade"}},
		{"own start line older", []string{oldversionTestLine("start", "b1", "ok", "0.40.0"),
			oldversionTestLine("incident", "-", "guard-blocked: pkill", "0.40.0")},
			[]string{"old version: b1 on 0.40.0 (installed 0.47.2), exit: swarm.sh upgrade"}},
		{"only hook lines", []string{guard}, []string{}},
	}
	for _, c := range cases {
		got, err := Lines(store.Files{}, oldversionTestInput(t, c.events))
		if err != nil {
			t.Fatalf("%s: Lines: %v", c.name, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Lines = %q; want %q", c.name, got, c.want)
		}
	}
}
