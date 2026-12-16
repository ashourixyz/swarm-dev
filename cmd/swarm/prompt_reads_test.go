package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// promptReadsHerdr records the prompt it is sent and answers each agent get with get.
type promptReadsHerdr struct {
	target, text string
	timeout      time.Duration
	get          string
	gets         int
}

func (h *promptReadsHerdr) AgentPrompt(target, text string, timeout time.Duration) iface.HerdrCall {
	h.target, h.text, h.timeout = target, text, timeout
	return iface.HerdrCall{Stdout: `{"result":{"agent":{"agent_status":"working"}}}`}
}

func (h *promptReadsHerdr) AgentGet(string) iface.HerdrCall {
	h.gets++
	return iface.HerdrCall{Stdout: h.get}
}

// promptReadsRun runs one entry with h, a listing that says listing, and frame f, and gives its exit
// and what it printed.
func promptReadsRun(run func(*call, promptReadsDeps) int, h *promptReadsHerdr, f frame, listing string, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, frame: f}
	deps := promptReadsDeps{agents: h, nap: func(float64) error { return nil }, claude: func() []byte { return []byte(listing) }}
	return run(c, deps), out.String(), errs.String()
}

// If _prompt-once sent another text than $(cat) gives, another timeout than it was given, or printed
// anything but Once's verdict, this goes red.
func TestPromptReadsOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(file, []byte("Build it.\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &promptReadsHerdr{}
	code, out, _ := promptReadsRun(promptReadsOnce, h, frame{}, "", "w1-2", file, "15000")
	if code != 0 || out != "working\n" || h.target != "w1-2" || h.text != "Build it." || h.timeout != 15*time.Second {
		t.Errorf("_prompt-once = %d %q, sent %q %q for %s; want working, Build it. to w1-2 for 15s", code, out, h.target, h.text, h.timeout)
	}
	for _, args := range [][]string{{"w1-2", file}, {"w1-2", file, "soon"}, {"w1-2", file, "0"}} {
		if code, _, errs := promptReadsRun(promptReadsOnce, h, frame{}, "", args...); code != exitUsage || errs == "" {
			t.Errorf("_prompt-once %q = %d, stderr %q; want %d and a line", args, code, errs, exitUsage)
		}
	}
	if code, out, _ := promptReadsRun(promptReadsOnce, &promptReadsHerdr{}, frame{}, "", "w1-2", file+".none", "15000"); code != 1 || out != "" {
		t.Errorf("_prompt-once over a missing file = %d %q; want 1 and nothing on stdout", code, out)
	}
}

// If _prompt-settle dropped the session's say (a listing that reads the session busy, or with logonly
// the log alone), read without its <reads>, or _agent-info printed another line, a row goes red.
func TestPromptReadsSettleAndInfo(t *testing.T) {
	agents, projects, _ := tookProject(t, `{"type":"user","message":{"content":"Build it."}}`+"\n")
	f := frame{agentsLog: agents, claudeProjects: projects}
	busy := `[{"sessionId":"s1","status":"busy"}]`
	idle := `{"result":{"agent":{"agent_status":"idle"}}}`
	for _, c := range []struct {
		name, listing string
		args          []string
		want          string
		gets          int
	}{
		{"no session", busy, []string{"w1-2", "idle", "-", "2"}, "again idle\n", 2},
		{"a busy listing", busy, []string{"w1-2", "idle", "-", "2", "a", "999", "nothing", ""}, "taken\n", 1},
		{"logonly reads no listing", busy, []string{"w1-2", "idle", "-", "2", "a", "999", "nothing", "logonly"}, "again idle\n", 2},
		{"the log past the mark", "", []string{"w1-2", "idle", "-", "2", "a", "0", "Build it.", "logonly"}, "taken\n", 1},
	} {
		h := &promptReadsHerdr{get: idle}
		code, out, _ := promptReadsRun(promptReadsSettle, h, f, c.listing, c.args...)
		if code != 0 || out != c.want || h.gets != c.gets {
			t.Errorf("%s: _prompt-settle = %d %q after %d reads; want %q after %d", c.name, code, out, h.gets, c.want, c.gets)
		}
	}
	for _, args := range [][]string{{"w1-2", "idle", "-"}, {"w1-2", "idle", "-", "x"}, {"w1-2", "idle", "-", "2", "a", "0", "l", "logonly", "more"}} {
		if code, _, errs := promptReadsRun(promptReadsSettle, &promptReadsHerdr{}, f, "", args...); code != exitUsage || errs == "" {
			t.Errorf("_prompt-settle %q = %d, stderr %q; want %d and a line", args, code, errs, exitUsage)
		}
	}
	h := &promptReadsHerdr{get: `{"result":{"agent":{"agent_status":"done","completion_seq":7}}}`}
	if code, out, _ := promptReadsRun(promptReadsInfo, h, f, "", "w1-2"); code != 0 || out != "done 7\n" {
		t.Errorf("_agent-info = %d %q; want done 7", code, out)
	}
	if code, _, errs := promptReadsRun(promptReadsInfo, h, f, ""); code != exitUsage || errs == "" {
		t.Errorf("_agent-info with no target = %d, stderr %q; want %d and a line", code, errs, exitUsage)
	}
}

// promptReadsChildEnv, set to 1, makes TestPromptReadsKeepBackgroundChild the child its parent test
// runs: it calls signalsKeepBackground, then prints SIGINT's and SIGQUIT's state in a perl it starts,
// as tests/diff_run.sh's shim reads them.
const promptReadsChildEnv = "SWARMDEV_PROMPT_READS_CHILD"

func TestPromptReadsKeepBackgroundChild(t *testing.T) {
	if os.Getenv(promptReadsChildEnv) != "1" {
		t.Skip("run by TestPromptReadsKeepsBackground")
	}
	signalsKeepBackground()
	out, err := exec.Command("perl", "-e", `print(($SIG{INT} // "") . " " . ($SIG{QUIT} // ""))`).Output()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = os.Stdout.WriteString("\nstate=" + string(out) + "\n")
}

// If the prompt entries left Go's SIGQUIT handler in place in a binary a bash `&` job started (a resume
// tell), the herdr they start would begin with SIGQUIT at its default, and tests/diff_run.sh would read
// the whole job's calls as foreground calls made after the command exited. A binary started in the
// foreground must leave both as they were. perl sets the child's start state, as tests/diff_run.sh
// does, since a shell cannot reset a signal it started with ignored and go test may run so (CI does).
func TestPromptReadsKeepsBackground(t *testing.T) {
	for _, c := range []struct{ name, state, want string }{
		{"a background job", "IGNORE", "state=IGNORE IGNORE"},
		{"the foreground", "DEFAULT", "state= "},
	} {
		cmd := exec.Command("perl", "-e", `$SIG{INT} = $SIG{QUIT} = shift; exec { $ARGV[0] } @ARGV or exit 127`,
			c.state, os.Args[0], "-test.run=^TestPromptReadsKeepBackgroundChild$", "-test.v")
		cmd.Env = append(os.Environ(), promptReadsChildEnv+"=1")
		out, err := cmd.Output()
		if err != nil || !strings.Contains(string(out), c.want+"\n") {
			t.Errorf("%s: the child printed %q, %v; want a line %q", c.name, out, err, c.want)
		}
	}
}
