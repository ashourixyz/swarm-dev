package agentnames

import "testing"

// hookMax is the length the lead-stop hook's name() cuts to, and bash's AGENT_NAME_MAX.
const hookMax = 32

// TestCut holds names recorded from bash's agent_name in bin/swarm.sh, run with LC_ALL=C and
// AGENT_NAME_MAX=32, so tr works per byte as GNU tr does on Linux.
// If Cut works per code point, or lowers a byte outside ASCII, the é and É rows go red.
// If it cuts before the s goes first, the digit row that is cut goes red.
func TestCut(t *testing.T) {
	rows := []struct{ name, want string }{
		{"agent-name-cut-go", "agent-name-cut-go"},
		{"abcdefghijklmnopqrstuvwxyz012345", "abcdefghijklmnopqrstuvwxyz012345"},
		{"abcdefghijklmnopqrstuvwxyz0123456789", "abcdefghijklmnopqrstuvwxyz012345"},
		{"Agent-Name", "agent-name"},
		{"café", "caf--"},
		{"É", "s--"},
		{"1fix", "s1fix"},
		{"9abcdefghijklmnopqrstuvwxyz012345", "s9abcdefghijklmnopqrstuvwxyz0123"},
		{"_x", "s_x"},
		{"a b.c", "a-b-c"},
		{"", "s"},
	}
	for _, r := range rows {
		if got := Cut(r.name, hookMax); got != r.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", r.name, hookMax, got, r.want)
		}
	}
}

// TestCutLimit checks the limit is Cut's own, not a fixed 32: if Cut ignores it, these go red.
func TestCutLimit(t *testing.T) {
	rows := []struct {
		name  string
		limit int
		want  string
	}{
		{"agent-name", 5, "agent"},
		{"1fix", 2, "s1"},
		{"agent", 0, ""},
		{"agent", -1, ""},
	}
	for _, r := range rows {
		if got := Cut(r.name, r.limit); got != r.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", r.name, r.limit, got, r.want)
		}
	}
}
