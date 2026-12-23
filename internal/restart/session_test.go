package restart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If Session took an argv of another shape, dropped a check of one of its words, or read its lines
// otherwise than bash's read loop did, a case here would go red. Each want is what bash's
// restart_session printed for the same file on macOS's bash 3.2 ({dir} the resume folder), and ok
// its exit status 0.
func TestSession(t *testing.T) {
	for _, c := range []struct {
		name, argv, want string
		ok               bool
	}{
		{"resume_file's shape", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns1\n--model\nsonnet\n", "s1", true},
		{"six lines", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\nab-12-CD\n", "ab-12-CD", true},
		// Recorded on macOS's bash 3.2 but this one: 3.2's read cut the line at the NUL (s), where bash 5's
		// drops it, and Session, as upgradeclosed's read of the same file, follows bash 5.
		{"a NUL dropped", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns\x00x\n", "sx", true},
		{"too short", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\n", "", false},
		{"another program", "python3\n-E\n{dir}/s0.py\nclaude\n--resume\ns1\n", "", false},
		{"another .py", "python3\n-I\n/elsewhere/s0.py\nclaude\n--resume\ns1\n", "", false},
		{"another command", "python3\n-I\n{dir}/s0.py\nclaude\n--continue\ns1\n", "", false},
		{"an id with a slash", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns/1\n", "", false},
		{"an empty id", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\n\n", "", false},
		{"no last newline", "python3\n-I\n{dir}/s0.py\nclaude\n--resume\ns1", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			sessionWrite(t, dir, strings.ReplaceAll(c.argv, "{dir}", dir))
			if got, ok := Session(store.Files{}, dir, "s0"); got != c.want || ok != c.ok {
				t.Errorf("Session = %q, %v, want %q, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

// If Session read a missing argv as a resume command, or cleaned the .py's path before it compared it,
// a case here would go red: a resume folder that ends in a slash gives a // that resume_file writes too.
func TestSessionPaths(t *testing.T) {
	dir := t.TempDir()
	if got, ok := Session(store.Files{}, dir, "s0"); ok {
		t.Errorf("Session with no argv = %q, true, want false", got)
	}
	sessionWrite(t, dir, "python3\n-I\n"+dir+"//s0.py\nclaude\n--resume\ns1\n")
	if got, ok := Session(store.Files{}, dir+"/", "s0"); got != "s1" || !ok {
		t.Errorf("Session of a folder that ends in a slash = %q, %v, want s1, true", got, ok)
	}
	if got, ok := Session(store.Files{}, dir, "s0"); ok {
		t.Errorf("Session of a // the folder's spelling does not give = %q, true, want false", got)
	}
}

// sessionWrite writes argv as dir's s0.argv.
func sessionWrite(t *testing.T, dir, argv string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "s0.argv"), []byte(argv), 0o600); err != nil {
		t.Fatal(err)
	}
}
