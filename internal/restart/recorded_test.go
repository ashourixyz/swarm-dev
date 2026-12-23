package restart

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If RecordedCurrent stopped following a /clear's move, gave nothing for a recorded session whose
// resume command is missing or misshapen, or gave a session where none is recorded, a case here would
// go red. Each want is what bash's recorded_current printed for the same agents.tsv and resume folder
// on macOS's bash 3.2.
func TestRecordedCurrent(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "agents.tsv")
	recordedWrite(t, log, "2026-12-01\tbuild\tb-clear\tclaude\topus\thigh\ts0\n"+
		"2026-12-01\tbuild\tb-bad\tclaude\topus\thigh\ts2\n"+
		"2026-12-01\tbuild\tb-gone\tclaude\topus\thigh\ts3\n"+
		"2026-12-01\tbuild\tb-none\tclaude\topus\thigh\t-\n"+
		"2026-12-01\tbuild\tb-codex\tcodex\tgpt\thigh\ts4\n")
	recordedWrite(t, filepath.Join(dir, "s0.argv"), "python3\n-I\n"+dir+"/s0.py\nclaude\n--resume\ns1\n--model\nsonnet\n")
	recordedWrite(t, filepath.Join(dir, "s2.argv"), "python3\n-I\n/elsewhere/s2.py\nclaude\n--resume\ns5\n")
	for _, c := range []struct{ name, agent, want string }{
		{"after a /clear", "b-clear", "s1"},
		{"a misshapen argv", "b-bad", "s2"},
		{"no argv", "b-gone", "s3"},
		{"none recorded", "b-none", ""},
		{"a codex agent", "b-codex", ""},
		{"no line", "b-missing", ""},
	} {
		if got := RecordedCurrent(store.Files{}, log, dir, c.agent); got != c.want {
			t.Errorf("%s: RecordedCurrent(%s) = %q, want %q", c.name, c.agent, got, c.want)
		}
	}
}

// recordedWrite writes data as path.
func recordedWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
