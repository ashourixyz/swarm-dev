package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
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

// agentIdleMasked is stdout with the line after each --seq line shown as SEQ, since the seq is the
// clock's and is checked apart, below.
func agentIdleMasked(stdout string) string {
	lines := strings.Split(stdout, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i-1] == "--seq" {
			lines[i] = "SEQ"
		}
	}
	return strings.Join(lines, "\n")
}

// If the entry stops printing Decide's args one a line, drops the end line, prints sh for any event
// (release and both /clear events included), prints anything for no report or a state it does not know,
// reads a field with its padding, or leaves the /clear marker and move to anyone else, a row goes red. Each row has a resume file of its own, a marker
// written fresh when it has one, and the resume file and marker as they are after the run.
func TestAgentIdlePrints(t *testing.T) {
	const orig = "claude\n--resume\nsess-1\n--name\nbuild one\n"
	const release = "release-agent\n--source\nswarm\n--agent\nclaude\n--seq\nSEQ\npane-7\nend\n"
	report := func(state, id, argv string) string {
		return "report-agent\n--source\nswarm\n--agent\nclaude\n--state\n" + state + "\n--seq\nSEQ\n" +
			"--agent-session-id\n" + id + "\npane-7\n--\n" + argv + "end\n"
	}
	for _, c := range []struct {
		name, state, input, marker, want, argv, left string
	}{
		{"a Stop in the pane's session", "idle", `{"session_id": "sess-1", "hook_event_name": "Stop"}`, "",
			report("idle", "sess-1", orig), orig, ""},
		{"a nested session", "idle", `{"session_id": "nested-9", "hook_event_name": "Stop"}`, "", "", orig, ""},
		{"release on logout", "release", `{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "logout"}`, "",
			release, orig, ""},
		{"release on another reason", "release", `{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "other"}`, "",
			"", orig, ""},
		{"the pane's SessionEnd clear", "release", `{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "clear"}`, "",
			"", orig, "sess-1\n"},
		{"a SessionStart clear with the marker", "idle", `{"session_id": "new-2", "hook_event_name": "SessionStart", "source": "clear"}`,
			"sess-1\n", report("idle", "new-2", "claude\n--resume\nnew-2\n--name\nbuild one\n"),
			"claude\n--resume\nnew-2\n--name\nbuild one\n", ""},
		{"a SessionStart clear with no marker", "idle", `{"session_id": "new-2", "hook_event_name": "SessionStart", "source": "clear"}`, "",
			"", orig, ""},
		{"an empty stdin", "release", "", "", "", orig, ""},
		{"a state word it does not know", "bogus", `{"session_id": "sess-1", "hook_event_name": "Stop"}`, "", "", orig, ""},
		{"a padded session id", "release", `{"session_id": " sess-1 ", "hook_event_name": "SessionEnd", "reason": "logout"}`, "",
			release, orig, ""},
		{"a padded event", "release", `{"session_id": "sess-1", "hook_event_name": "\tSessionEnd\t", "reason": "clear"}`, "",
			"", orig, "sess-1\n"},
		{"a padded source", "idle", `{"session_id": "new-2", "hook_event_name": "SessionStart", "source": "\tclear\t"}`,
			"sess-1\n", report("idle", "new-2", "claude\n--resume\nnew-2\n--name\nbuild one\n"),
			"claude\n--resume\nnew-2\n--name\nbuild one\n", ""},
		{"a padded reason", "release", `{"session_id": "sess-1", "hook_event_name": "SessionEnd", "reason": "\tlogout\t"}`, "",
			release, orig, ""},
	} {
		dir := t.TempDir()
		resume, marker := filepath.Join(dir, "agent.argv"), filepath.Join(dir, "agent.clearing")
		if err := os.WriteFile(resume, []byte(orig), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.marker != "" {
			if err := os.WriteFile(marker, []byte(c.marker), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got := runFixture(t, nil, c.input, "_agent-idle", c.state, resume, "pane-7")
		if stdout := agentIdleMasked(got.stdout); got.code != 0 || stdout != c.want || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, writes %v; want 0 and %q only",
				c.name, got.code, stdout, got.stderr, got.writes, c.want)
		}
		if argv, err := os.ReadFile(resume); err != nil || string(argv) != c.argv {
			t.Errorf("%s: the resume file is %q (%v), want %q", c.name, argv, err, c.argv)
		}
		left, err := os.ReadFile(marker)
		info, serr := os.Stat(marker)
		switch {
		case c.left == "" && !errors.Is(err, fs.ErrNotExist):
			t.Errorf("%s: a marker is left (%q, %v), want none", c.name, left, err)
		case c.left != "" && (err != nil || string(left) != c.left || serr != nil || info.Mode().Perm() != 0o600):
			t.Errorf("%s: the marker is %q (%v, %v), want %q at 0600", c.name, left, err, info, c.left)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) > 2 {
			t.Errorf("%s: the resume file's folder holds %v (%v), want no temp file left", c.name, files, err)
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
