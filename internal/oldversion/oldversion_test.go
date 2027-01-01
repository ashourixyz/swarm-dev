package oldversion

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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

// If a line were matched to an agent by the name it holds and not by its pane, the lead's line about c1
// would give c1 a version it never ran: the first case goes red. If every agent were named once one is
// old, or an old line outlived a newer one, so do the others. b1 is in pane w1:p1, a1 in w1:p2 and c1 in
// w1:p3.
func TestLinesByPane(t *testing.T) {
	line := func(pane, slug, version string) string {
		return strings.Join([]string{"2026-12-15T10:00:00Z", "story", slug, pane, "ok ~~ slug=" + slug + " version=" + version}, "\t")
	}
	const older = "0.40.0"
	fromLead := line("w9:p1", "c1", older)
	current := line("w1:p2", "a1", oldversionTestInstalled)
	cases := []struct {
		name   string
		events []string
		want   []string
	}{
		{"named only by a line from another pane", []string{fromLead}, []string{}},
		{"only the old one of several", []string{line("w1:p1", "b1", oldversionTestInstalled), current, fromLead, line("w1:p1", "b1", older)},
			[]string{"old version: b1 on 0.40.0 (installed 0.47.2), exit: swarm.sh upgrade"}},
		{"none when all are current", []string{line("w1:p1", "b1", older), current, fromLead, line("w1:p1", "b1", oldversionTestInstalled)}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := oldversionTestInput(t, c.events)
			if err := os.WriteFile(filepath.Join(in.State, "t1"), []byte("w1:p1 b1\nw1:p2 a1\nw1:p3 c1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			in.Agents = `{"result":{"agents":[{"name":"b1","pane_id":"w1:p1"},{"name":"a1","pane_id":"w1:p2"},{"name":"c1","pane_id":"w1:p3"}]}}`
			got, err := Lines(store.Files{}, in)
			if err != nil {
				t.Fatalf("Lines: %v", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Lines = %q; want %q", got, c.want)
			}
		})
	}
}

// If Lines read an agent's version from its last line alone, an agent swarm.sh upgrade moved would read as
// old until it ran a command: the first case goes red. If the record won over every line, an agent that
// runs an older swarm.sh after it would go unnamed: the second does. If a hook line from before the move
// were still compared, the move itself would read as two installs: the last but one does. The record of b1
// is written at 10:00:00.5, its lines at the times each case gives.
func TestLinesRecordedVersion(t *testing.T) {
	const older = "0.40.0"
	at := func(clock, line string) string { return "2026-12-15T" + clock + "Z" + line[strings.Index(line, "\t"):] }
	own := func(clock, version string) string { return at(clock, oldversionTestLine("story", "b1", "ok", version)) }
	hook := func(clock, version string) string {
		return at(clock, oldversionTestLine("lead-stop", "-", "allowed", version))
	}
	named := "old version: b1 on 0.40.0 (installed 0.47.2), exit: swarm.sh upgrade"
	cases := []struct {
		name, record string
		events, want []string
	}{
		{"moved after its last line", oldversionTestInstalled, []string{own("09:00:00", older)}, []string{}},
		{"an older line after the record", oldversionTestInstalled, []string{own("09:00:00", older), own("10:00:01", older)}, []string{named}},
		{"a line in the record's second", oldversionTestInstalled, []string{own("10:00:00", older)}, []string{}},
		{"a record that is itself old", older, []string{own("09:00:00", "0.39.0")}, []string{named}},
		{"an empty record", "", []string{own("09:00:00", older)}, []string{named}},
		{"a hook line from before the move", oldversionTestInstalled, []string{own("09:00:00", older), hook("09:00:01", older)}, []string{}},
		{"a hook line after the move", oldversionTestInstalled, []string{own("09:00:00", older), hook("10:00:01", "0.32.0")},
			[]string{"hooks on 0.32.0, swarm.sh on 0.47.2: more than one swarm-dev install may be enabled (claude plugin list)"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := oldversionTestInput(t, c.events)
			in.Versions = t.TempDir()
			file := filepath.Join(in.Versions, "b1")
			if err := os.WriteFile(file, []byte(c.record+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			written := time.Date(2026, 12, 15, 10, 0, 0, int(500*time.Millisecond), time.UTC)
			if err := os.Chtimes(file, written, written); err != nil {
				t.Fatal(err)
			}
			got, err := Lines(store.Files{}, in)
			if err != nil {
				t.Fatalf("Lines: %v", err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("Lines = %q; want %q", got, c.want)
			}
		})
	}
}
