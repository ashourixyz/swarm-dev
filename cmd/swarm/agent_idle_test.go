package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// agentIdleResume writes a resume file whose pane session is sess-1 and returns its path.
func agentIdleResume(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent.argv")
	if err := os.WriteFile(path, []byte("claude\n--resume\nsess-1\n--name\nbuild one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// agentIdleReader is a stdin that notes the real clock when it is first read, after a pause, so a
// seq taken after the read is later than readAt.
type agentIdleReader struct {
	data   io.Reader
	readAt time.Time
}

func (r *agentIdleReader) Read(p []byte) (int, error) {
	if r.readAt.IsZero() {
		clock.Sleep(2 * time.Millisecond)
		r.readAt = clock.Real()
	}
	return r.data.Read(p)
}

// If the entry stops printing Report's args one a line, drops the end line, prints sh for anything
// but the sh path, prints anything for no report, or writes a file, a row goes red. The seq is
// checked apart, below, since it is the clock's.
func TestAgentIdlePrints(t *testing.T) {
	resume := agentIdleResume(t)
	for _, c := range []struct {
		name, state, input, want string
	}{
		{"a Stop in the pane's session", "idle", `{"session_id": "sess-1", "hook_event_name": "Stop"}`,
			"report-agent\n--source\nswarm\n--agent\nclaude\n--state\nidle\n--seq\nSEQ\n--agent-session-id\nsess-1\npane-7\n--\n" +
				"claude\n--resume\nsess-1\n--name\nbuild one\nend\n"},
		{"a SessionStart clear", "idle", `{"session_id": "new-2", "hook_event_name": "SessionStart", "source": "clear"}`, "sh\n"},
		{"a nested session", "idle", `{"session_id": "nested-9", "hook_event_name": "Stop"}`, ""},
	} {
		got := runFixture(t, nil, c.input, "_agent-idle", c.state, resume, "pane-7")
		stdout := got.stdout
		if lines := strings.Split(stdout, "\n"); len(lines) > 9 && lines[7] == "--seq" {
			lines[8] = "SEQ"
			stdout = strings.Join(lines, "\n")
		}
		if got.code != 0 || stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q only",
				c.name, got.code, got.stdout, got.stderr, got.writes, c.want)
		}
	}
}

// If the entry reads stdin before it takes the seq, the seq is later than the read and this goes
// red; if it takes the seq from anything but the real clock in nanoseconds, it falls outside the run.
func TestAgentIdleSeqBeforeStdin(t *testing.T) {
	in := &agentIdleReader{data: strings.NewReader(`{"session_id": "sess-1", "hook_event_name": "Stop"}`)}
	var stdout, stderr bytes.Buffer
	before := clock.Real().UnixNano()
	c := &call{args: []string{"idle", agentIdleResume(t), "pane-7"}, stdin: in, stdout: &stdout, stderr: &stderr, store: &recordingStore{}}
	if code := agentIdle(c); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	lines := strings.Split(stdout.String(), "\n")
	if len(lines) < 9 || lines[7] != "--seq" {
		t.Fatalf("no --seq in %q", stdout.String())
	}
	seq, err := strconv.ParseInt(lines[8], 10, 64)
	if err != nil || seq < before || seq >= in.readAt.UnixNano() {
		t.Errorf("seq %q: want a nanosecond time from %d, before stdin's read at %d", lines[8], before, in.readAt.UnixNano())
	}
}

// If the entry guesses on a wrong number of arguments, or reports from a resume file it cannot read,
// it could print an end line the hook would act on; each must fail in one line, with no end.
func TestAgentIdleFails(t *testing.T) {
	resume := agentIdleResume(t)
	stop := `{"session_id": "sess-1", "hook_event_name": "Stop"}`
	for _, c := range []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"no arguments", nil, exitUsage, "swarm: _agent-idle takes <state> <resume file> <pane>, and was given 0 argument(s)\n"},
		{"one too many", []string{"idle", resume, "pane-7", "x"}, exitUsage,
			"swarm: _agent-idle takes <state> <resume file> <pane>, and was given 4 argument(s)\n"},
		{"no resume file", []string{"idle", filepath.Join(t.TempDir(), "none"), "pane-7"}, 1, ""},
	} {
		got := runFixture(t, nil, stop, append([]string{"_agent-idle"}, c.args...)...)
		if got.code != c.code || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: _agent-idle") ||
			c.stderr != "" && got.stderr != c.stderr || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line %q",
				c.name, got.code, got.stdout, got.stderr, c.code, c.stderr)
		}
	}
}
