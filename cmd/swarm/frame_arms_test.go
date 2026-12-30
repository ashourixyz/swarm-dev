package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// frameArmHerdr is a herdr that logs its calls: agent s1 is in this project's pane w:1 and other in another
// project's z:9, tab t has w:1 alone, and a new tab's first pane is w:5.
const frameArmHerdr = `#!/bin/sh
echo "herdr $*" >> "$FRAME_ARM_LOG"
case "$1 $2" in
 "agent list") [ -z "${FRAME_ARM_FAIL:-}" ] || { echo "list broke" >&2; exit 3; }
   echo '{"result":{"agents":[{"name":"s1","pane_id":"w:1","agent_status":"idle"},{"name":"other","pane_id":"z:9","agent_status":"idle"}]}}' ;;
 "pane list") echo '{"result":{"panes":[{"pane_id":"w:1","tab_id":"w:t1","workspace_id":"w"}]}}' ;;
 "tab create") echo '{"result":{"tab":{"tab_id":"w:t2"},"root_pane":{"pane_id":"w:5"}}}' ;;
 "pane split") echo '{"result":{"pane":{"pane_id":"w:6"}}}' ;;
 *) echo "{}" ;;
esac
`

// frameArmNoAgent is own_target's die line for name.
func frameArmNoAgent(name string) string {
	return "swarm: " + name + ": no agent this project started holds this name now: it has exited or its pane was closed, " +
		"or another project holds the name, which is never addressed\n"
}

// frameArmWorld is one project with herdr's stub on PATH, agent s1's record and log, and a folder plain
// Claude Code trusts beside a folder it does not.
type frameArmWorld struct{ root, log string }

func newFrameArmWorld(t *testing.T) frameArmWorld {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := frameArmWorld{root: root, log: filepath.Join(root, "herdr.log")}
	for _, d := range []string{"bin", "plain", "untrusted", "proj/.swarm/state", "proj/.swarm/sessions", "projects/p"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"herdr.log":              "",
		"proj/.swarm/state/t":    "w:1 s1\n",
		"proj/.swarm/agents.tsv": "2026-12-01\tcode\ts1\tclaude\topus\thigh\tsid1\n2026-12-01\tcode\tclosed\tclaude\topus\thigh\tsid2\n",
		"projects/p/sid1.jsonl":  `{"type":"assistant","timestamp":"2026-12-01T10:00:00Z","message":{"model":"claude-opus-5-5","content":[]}}` + "\n",
		// close's copy of agent closed's log, left as plain text so that a read of it finds the work
		"proj/.swarm/sessions/2026-12-01-closed-sid2.jsonl.gz": `{"type":"assistant","timestamp":"2026-12-01T10:00:00Z","message":{"model":"claude-opus-5-5","content":[]}}` + "\n",
		".claude.json": `{"projects":{"` + root + `/plain":{"hasTrustDialogAccepted":true}}}`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeExecutable(t, filepath.Join(root, "bin", "herdr"), frameArmHerdr)
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FRAME_ARM_LOG", w.log)
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	for _, name := range []string{"HERDR_ENV", "HERDR_SOCKET_PATH", "HERDR_WORKSPACE_ID"} {
		t.Setenv(name, "")
	}
	return w
}

// call is a run with args over the world's frame, boardRel its board's path and env over the frame's own.
func (w frameArmWorld) call(boardRel string, env map[string]string, args ...string) (*call, *bytes.Buffer, *bytes.Buffer) {
	p := filepath.Join(w.root, "proj")
	all := map[string]string{frameEnvStateDir: p + "/.swarm/state", frameEnvLeadDir: p + "/.swarm/lead",
		frameEnvPanesPerTab: "4", frameEnvClaudeJSON: filepath.Join(w.root, ".claude.json")}
	for k, v := range env {
		all[k] = v
	}
	out, errs := &bytes.Buffer{}, &bytes.Buffer{}
	return &call{args: args, stdin: strings.NewReader(""), stdout: out, stderr: errs, store: store.Files{}, frame: frame{
		project: p, board: p + "/docs", boardRel: boardRel, agentsLog: p + "/.swarm/agents.tsv",
		claudeProjects: filepath.Join(w.root, "projects"), agentNameMax: "32", env: all}}, out, errs
}

// Each entry gives the stdout, stderr and exit code its bash arm gave, recorded from bin/swarm.sh at
// ee869ebeb by running each row there. A missing argument's line alone differs: bash began it with the
// script's path and line number, and the entry begins it with "swarm: ". The row of close's copy came
// later, and no bash run was kept for it. An entry that loses its refusal, its argument check, its cut
// or its frame field turns its row red.
func TestFrameArms(t *testing.T) {
	const noHerdr = "swarm: not running inside a herdr pane (HERDR_ENV != 1)\n"
	inHerdr := map[string]string{waitHerdrEnv: "1"}
	long := strings.Repeat("a", 44)
	w := newFrameArmWorld(t)
	plain, untrusted, nowhere := w.root+"/plain", w.root+"/untrusted", w.root+"/nowhere"
	for _, tc := range []struct {
		name, boardRel string
		env            map[string]string
		args           []string
		code           int
		stdout, stderr string
	}{
		{"a slug", "", nil, []string{"_name", "Some Slug!"}, 0, "some-slug-\n", ""},
		{"a slug that starts with a digit", "", nil, []string{"_name", "9abc"}, 0, "s9abc\n", ""},
		{"a slug past the limit, and an argument more", "", nil, []string{"_name", long, "extra"}, 0, long[:32] + "\n", ""},
		{"no slug", "", nil, []string{"_name"}, 1, "", "swarm: 1: slug\n"},
		{"an empty slug", "", nil, []string{"_name", ""}, 1, "", "swarm: 1: slug\n"},

		{"a board under the project", "docs/", nil, []string{"_board-rel"}, 0, "docs/\n", ""},
		{"a board at the root", "", nil, []string{"_board-rel"}, 0, "", ""},
		{"a board outside it, and an argument more", "/vault/", nil, []string{"_board-rel", "x"}, 0, "/vault/\n", ""},

		{"this project's agent", "", nil, []string{"_target", "s1"}, 0, "w:1\n", ""},
		{"its name before the cut", "", nil, []string{"_target", "S1", "more"}, 0, "w:1\n", ""},
		{"another project's agent", "", nil, []string{"_target", "other"}, 1, "", frameArmNoAgent("other")},
		{"no such agent", "", nil, []string{"_target", "gone"}, 1, "", frameArmNoAgent("gone")},
		{"no agent name", "", nil, []string{"_target"}, 1, "", "swarm: 1: name\n" + frameArmNoAgent("")},
		{"an empty agent name", "", nil, []string{"_target", ""}, 1, "", "swarm: 1: name\n" + frameArmNoAgent("")},

		{"an agent with a log", "", nil, []string{"_mtime", "s1", "x"}, 0, "1796119200\n", ""},
		{"an agent with none", "", nil, []string{"_mtime", "nobody"}, 0, "\n", ""},
		{"an agent whose log only close's copy holds", "", nil, []string{"_mtime", "closed"}, 0, "\n", ""},
		{"no name to read", "", nil, []string{"_mtime"}, 1, "", "swarm: 1: name\n"},

		{"a trusted folder", "", nil, []string{"_trusted", plain, "x"}, 0, "trusted\n", ""},
		{"an untrusted folder", "", nil, []string{"_trusted", untrusted}, 1, "", "swarm: " + trustedRefusal(untrusted) + "\n"},
		{"no folder there", "", nil, []string{"_trusted", nowhere}, 1, "", "swarm: cannot find the folder Claude Code would trust for " +
			nowhere + ": " + nowhere + ": not a folder\n"},
		{"no folder", "", nil, []string{"_trusted"}, 1, "", "swarm: 1: cwd\n"},

		{"a pane in a tab with room", "", inHerdr, []string{"_pane", "t", plain}, 0, "w:6\n", ""},
		{"a pane in a new tab", "", inHerdr, []string{"_pane", "newtab", plain, "nm"}, 0, "w:5\n", ""},
		{"no tab", "", inHerdr, []string{"_pane"}, 1, "", "swarm: 1: tab\n"},
		{"no cwd", "", inHerdr, []string{"_pane", "t"}, 1, "", "swarm: 2: cwd\n"},
		{"outside herdr", "", nil, []string{"_pane", "t", plain}, 1, "", noHerdr},
		{"outside herdr, before the arguments", "", nil, []string{"_pane"}, 1, "", noHerdr},
	} {
		t.Run(strings.Join(tc.args[:1], "")+": "+tc.name, func(t *testing.T) {
			e, ok := entries[tc.args[0]]
			if !ok || !e.needsFrame {
				t.Fatalf("%s: in the table %v, needsFrame %v; want an entry with a frame", tc.args[0], ok, e.needsFrame)
			}
			c, out, errs := w.call(tc.boardRel, tc.env, tc.args[1:]...)
			if code := e.run(c); code != tc.code || out.String() != tc.stdout || errs.String() != tc.stderr {
				t.Errorf("%q: exit %d, stdout %q, stderr %q; want %d, %q, %q", tc.args, code, out, errs, tc.code, tc.stdout, tc.stderr)
			}
		})
	}
	records, err := os.ReadFile(filepath.Join(w.root, "proj/.swarm/state/newtab"))
	if err != nil || string(records) != "w:5 nm\n" {
		t.Errorf("newtab's record: %q, %v; want the pane under the name given", records, err)
	}
}

// A herdr list that fails holds no pane, so _target refuses, as bash's `|| true` had it. If its error
// passed for a pane or another line, this goes red.
func TestFrameArmTargetListFails(t *testing.T) {
	w := newFrameArmWorld(t)
	t.Setenv("FRAME_ARM_FAIL", "1")
	c, out, errs := w.call("", nil, "s1")
	if code := frameArmTarget(c, herdr.Runner{}); code != 1 || out.Len() != 0 || errs.String() != frameArmNoAgent("s1") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1 and %q", code, out, errs, frameArmNoAgent("s1"))
	}
	if calls, err := os.ReadFile(w.log); err != nil || string(calls) != "herdr agent list\n" {
		t.Errorf("herdr calls %q, %v; want one agent list", calls, err)
	}
}

// A run with no frame value it needs says so and exits exitUsage, never with an answer worked out from an
// empty one. With a check dropped, its row goes red.
func TestFrameArmsNoFrame(t *testing.T) {
	w := newFrameArmWorld(t)
	for name, run := range map[string]func(*call) int{
		"_name":    frameArmName,
		"_target":  func(c *call) int { return frameArmTarget(c, herdr.Runner{}) },
		"_trusted": func(c *call) int { return frameArmTrust(c, git.Repo{}) },
		"_pane":    func(c *call) int { return frameArmPane(c, herdr.Runner{}, git.Repo{}) },
	} {
		c, out, errs := w.call("", nil, "s1", w.root+"/plain")
		c.frame.agentNameMax, c.frame.env = "", map[string]string{waitHerdrEnv: "1"}
		if code := run(c); code != exitUsage || out.Len() != 0 || strings.Count(errs.String(), "\n") != 1 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %d and one line", name, code, out, errs, exitUsage)
		}
	}
}
