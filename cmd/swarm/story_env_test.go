package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// storyEnvTestEnviron is the session's environment the _story-env cases run with.
var storyEnvTestEnviron = []string{"PATH=/bin", "FX_A=a", "FX_B=", "CLAUDE_CODE_X=1"}

// Each refusal after a story's path, as bash's story_env printed it.
const (
	storyEnvTestNotList  = ": env: is not a one-line list; write it as env: [NAME, ...]\n"
	storyEnvTestReserved = " is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code, so a story cannot name it\n"
	storyEnvTestNotSet   = " is not set here, so its builder would start without it. Export it in the session that runs swarm.sh, then try again. " +
		"A conductor has only the names its stories had when it started: if one runs this, the lead restarts it with `swarm.sh conduct "
)

// TestStoryEnvFiles: `_story-env <story>` over story files, each with the stdout and exit bash's
// story_env gave for it on main (2685741f): the env: read inside the front matter only, a block list
// at any indent refused (and one a blank line parts from its env: read as no names), a list over two
// lines, quotes, a lowercase name, a reserved name, and a missing name in an epic story, a backlog one
// and one whose epic: is in its body. Names print with no newline, a refusal with one. A story that is
// gone has no names; one that cannot be read is refused. If the block scan reads a block list as empty,
// the three block cases go red.
func TestStoryEnvFiles(t *testing.T) {
	dir := t.TempDir()
	board := filepath.Join(dir, "docs")
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		text string
		out  string // after the story's path for a refusal; the names for a pass
		code int
	}{
		{"block2", "---\nepic: e\nenv:\n  - FX_A\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"block0", "---\nepic: e\nenv:\n- FX_A\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"blockcomment", "---\nepic: e\nenv: # names\n\t- FX_A\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"blockgap", "---\nepic: e\nenv:\n\n  - FX_A\n---\n\n# s\n", "", 0},
		{"blockbody", "---\nepic: e\nenv:\n---\nenv:\n- FX_A\n", "", 0},
		{"twolines", "---\nepic: e\nenv: [FX_A,\n  FX_B]\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"quoted", "---\nepic: e\nenv: [\"FX_A\", 'FX_B']\n---\n\n# s\n", "FX_A FX_B", 0},
		{"lower", "---\nepic: e\nenv: [fx_a]\n---\n\n# s\n", ": env: 'fx_a' is not a variable name ([A-Z_][A-Z0-9_]*)\n", 1},
		{"glob", "---\nepic: e\nenv: [FX_*]\n---\n\n# s\n", ": env: 'FX_*' is not a variable name ([A-Z_][A-Z0-9_]*)\n", 1},
		{"cr", "---\nepic: e\nenv: [FX_A,\rFX_B]\n---\n", ": env: '\rFX_B' is not a variable name ([A-Z_][A-Z0-9_]*)\n", 1},
		{"reserved", "---\nepic: e\nenv: [FX_A, CLAUDE_CODE_X]\n---\n\n# s\n", ": env: CLAUDE_CODE_X" + storyEnvTestReserved, 1},
		{"dyld", "---\nepic: e\nenv: [DYLD_INSERT_LIBRARIES]\n---\n\n# s\n", ": env: DYLD_INSERT_LIBRARIES" + storyEnvTestReserved, 1},
		{"missing", "---\nepic: e\nenv: [FX_A, FX_GONE]\n---\n\n# s\n", ": env: FX_GONE" + storyEnvTestNotSet + "e` so it picks the name up\n", 1},
		{"backlog", "---\nstatus: ready\nenv: [FX_GONE]\n---\n\n# s\n", ": env: FX_GONE" + storyEnvTestNotSet + "--backlog` so it picks the name up\n", 1},
		{"bodyepic", "---\nstatus: ready\nenv: [FX_GONE]\n---\n\n# s\n\nepic: body-e\n", ": env: FX_GONE" + storyEnvTestNotSet + "body-e` so it picks the name up\n", 1},
		{"order", "---\nepic: e\nenv: [FX_GONE, lower]\n---\n\n# s\n", ": env: FX_GONE" + storyEnvTestNotSet + "e` so it picks the name up\n", 1},
		{"none", "---\nepic: e\n---\n\n# s\n", "", 0},
		{"outside", "env: [FX_GONE]\n---\nepic: e\n---\n\n# s\n", "", 0},
		{"tabvalue", "---\nepic: e\nenv:\t[FX_A]\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"bracket", "---\nepic: e\nenv: [FX_A, [FX_B]]\n---\n", storyEnvTestNotList, 1},
		{"bare", "---\nepic: e\nenv: FX_A\n---\n\n# s\n", storyEnvTestNotList, 1},
		{"comment", "---\nepic: e\nenv: [FX_A]   # why\n---\n\n# s\n", "FX_A", 0},
		{"ws", "---\nepic: e\nenv: [FX_A] \t\v\f\r\n---\n", "FX_A", 0},
		{"dup", "---\nepic: e\nenv: [FX_A, FX_A]\n---\n\n# s\n", "FX_A FX_A", 0},
		{"tab", "---\nepic: e\nenv: [FX_A,\tFX_B]\n---\n\n# s\n", "FX_A FX_B", 0},
		{"emptylist", "---\nepic: e\nenv: []\n---\n\n# s\n", "", 0},
	} {
		f := filepath.Join(board, "stories", c.name+".md")
		if err := os.WriteFile(f, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		want := c.out
		if c.code != 0 {
			want = f + c.out
		}
		if out, _, code := storyEnvTestRun(dir, f); out != want || code != c.code {
			t.Errorf("%s: stdout %q, exit %d; want %q, %d", c.name, out, code, want, c.code)
		}
	}
	gone := filepath.Join(board, "stories", "gone.md")
	if out, errOut, code := storyEnvTestRun(dir, gone); out != "" || errOut != "" || code != 0 {
		t.Errorf("a story that is gone: stdout %q, stderr %q, exit %d; want nothing and 0", out, errOut, code)
	}
	locked := filepath.Join(board, "stories", "locked.md")
	if err := os.WriteFile(locked, []byte("---\nenv: [FX_GONE]\n---\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if out, _, code := storyEnvTestRun(dir, locked); !strings.HasPrefix(out, locked+": env: could not be read: ") || code != 1 {
		t.Errorf("a story that cannot be read: stdout %q, exit %d; want the read's refusal and 1", out, code)
	}
}

// storyEnvTestRun runs `_story-env <file>` in project dir, its board dir/docs, over the real files, with
// storyEnvTestEnviron, and gives its stdout, stderr and exit.
func storyEnvTestRun(dir, file string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	c := &call{args: []string{file}, stdout: &stdout, stderr: &stderr, store: store.Files{},
		frame: readFrame([]string{"SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs"})}
	code := storyEnvCmd(c, storyEnvTestEnviron)
	return stdout.String(), stderr.String(), code
}

// TestStoryEnvReservedEntry: `_reserved-env <name>...` prints the first reserved name and exits 1, or
// prints nothing and exits 0, none given included, as bin/swarm.sh's check of agent_env reads it.
func TestStoryEnvReservedEntry(t *testing.T) {
	for _, c := range []struct {
		args []string
		out  string
		code int
	}{
		{[]string{"FX_A", "DYLD_X", "LD_Y"}, "DYLD_X\n", 1},
		{[]string{"CLAUDECODE"}, "CLAUDECODE\n", 1},
		{[]string{"FX_A", "AWS_BEARER_TOKEN_BEDROCK"}, "", 0},
		{nil, "", 0},
	} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_reserved-env"}, c.args...)...)
		if got.stdout != c.out || got.code != c.code || got.stderr != "" {
			t.Errorf("_reserved-env %q: stdout %q, stderr %q, exit %d; want %q, nothing, %d", c.args, got.stdout, got.stderr, got.code, c.out, c.code)
		}
	}
}

// TestStoryEnvAgentNamesEntry: `_agent-env-names` reads agent_env from the frame's settings, prints the
// names the session has with no newline, and warns on stderr, as agent_env_names did, of each it lacks.
func TestStoryEnvAgentNamesEntry(t *testing.T) {
	var stdout, stderr bytes.Buffer
	c := &call{stdout: &stdout, stderr: &stderr, store: &recordingStore{},
		frame: readFrame(append(handoff("", ""), "SWARMDEV_CFG_agent_env=FX_A FX_GONE", "SWARMDEV_SRC_agent_env=config"))}
	code := storyEnvAgentNames(c, []string{"FX_A=a", "AWS_BEARER_TOKEN_BEDROCK=b"})
	want := "swarm: warning: agent_env: FX_GONE is not set here, so the agent starts without it\n"
	if stdout.String() != "FX_A" || stderr.String() != want || code != 0 {
		t.Errorf("_agent-env-names: stdout %q, stderr %q, exit %d; want %q, %q, 0", stdout.String(), stderr.String(), code, "FX_A", want)
	}
}
