package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// startRefusalsHerdr is the herdr stub: it logs each call to herdr.log beside it, says its version and
// lists no agent and no workspace, and fails every other call, so a start that goes on ends soon.
const startRefusalsHerdr = `#!/bin/sh
echo "$*" >> "$(dirname "$0")/herdr.log"
case "$1 $2" in
  "--version ") echo "herdr 9.9.9" ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  *) exit 1 ;;
esac
`

// startRefusalsReport is what an earlier run of the conductor left as its report.
const startRefusalsReport = "an earlier report\n"

// startRefusalsRun runs entry with args over the frame swarm.sh would build for project, inside herdr,
// and gives its exit code and stderr.
func startRefusalsRun(t *testing.T, project string, args []string) (int, string) {
	t.Helper()
	home, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	environ := []string{"HOME=" + filepath.Dir(project), "PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Dir(project),
		conductConfigVar + "=" + os.Getenv(conductConfigVar), agentHerdrEnv + "=1"}
	var stdout, stderr bytes.Buffer
	c := &call{args: args[1:], stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, store: store.Files{},
		frame: readFrame(append(environ, envHome+"="+home, "SWARM_PROJECT="+project))}
	if code := mainFrame(entries, args, c); code != 0 {
		t.Fatalf("no frame for %q: %s", args, stderr.String())
	}
	var code int
	switch args[0] {
	case storyEntry:
		code = storyRun(c, environ)
	case agentEntry:
		code = agentCmd(c, environ)
	case conductEntry:
		code = conductRun(c, environ, func(int) {})
	default:
		t.Fatalf("no start is called %q", args[0])
	}
	t.Logf("%q: exit %d\nstdout:\n%s\nstderr:\n%s", args, code, stdout.String(), stderr.String())
	return code, stderr.String()
}

// TestStartRefusalsOpenNothing: a story, an agent and a conductor each refuse to start, with exit 1 and
// the reason, on a repo Claude Code does not trust or a Claude Code too old to run them (or, with goal =
// N, to take /goal), before a worktree is made or herdr opens a tab, a pane or a workspace. A refused
// conductor leaves the last one's report. If a start's wiring dropped its trust or version check, the
// agent would stall on a prompt or run unseen in a pane already open: that start's row goes red. claude,
// gh and herdr are stubs on PATH, and git is real.
func TestStartRefusalsOpenNothing(t *testing.T) {
	b := baseSetup(t)
	root, err := filepath.EvalSymlinks(b.root)
	if err != nil {
		t.Fatal(err)
	}
	project, repo, bin := root+"/board", root+"/repos/svc", root+"/bin"
	prompt, report := root+"/brief.md", project+"/.swarm/conduct-e.report.md"
	nextTestWrite(t, prompt, "brief\n")
	nextTestWrite(t, project+"/docs/epics/e.md", "---\nstatus: active\n---\n\n# e\n")
	nextTestWrite(t, report, startRefusalsReport)
	closeTestWrite(t, bin+"/herdr", startRefusalsHerdr)
	closeTestWrite(t, bin+"/gh", "#!/bin/sh\necho 'HTTP/2.0 200 OK'\n") // a login that is fine, so story gets to its other checks
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(agentHerdrEnv, "1")
	t.Setenv(startcheckPaneVar, "") // the lead's own pane is not this run's

	const minimum = "swarm.sh needs Claude Code 2.1.145 or later, and claude --version says '2.1.144 (Claude Code)'"
	for i, tc := range []struct {
		name, claude, goal, trust string
		args                      []string // "story" alone takes the row's own story
		want                      string
	}{
		{"story in a repo Claude Code does not trust", "9.9.9", "off", `{"projects": {}}`, []string{storyEntry},
			"Claude Code does not trust " + repo + " yet"},
		{"story below the minimum Claude Code", "2.1.144", "off", "", []string{storyEntry}, minimum},
		{"agent below the minimum Claude Code", "2.1.144", "off", "", []string{agentEntry, "tab", "helper", repo, "code", prompt}, minimum},
		{"conduct below the minimum Claude Code", "2.1.144", "off", "", []string{conductEntry, "e"}, minimum},
		{"story with goal = 5 below /goal's Claude Code", "2.1.268", "5", "", []string{storyEntry},
			"swarm.sh needs Claude Code 2.1.269 or later, and claude --version says '2.1.268 (Claude Code)'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slug := "s" + string(rune('0'+i)) // its own story, so a row that starts one changes no other row
			nextTestWrite(t, project+"/docs/stories/"+slug+".md", "---\nstatus: ready\nkind: code\nrepo: svc\n---\n\n# "+slug+"\n\n**Done when:**\n- it holds\n")
			nextTestWrite(t, project+"/.claude/swarm/config", "repos_dir = ../repos\ngoal = "+tc.goal+"\n")
			closeTestWrite(t, bin+"/claude", "#!/bin/sh\n[ \"$*\" = --version ] || exit 1\necho '"+tc.claude+" (Claude Code)'\n")
			t.Setenv(conductConfigVar, t.TempDir())
			if tc.trust != "" {
				nextTestWrite(t, os.Getenv(conductConfigVar)+"/.claude.json", tc.trust)
			}
			args := tc.args
			if args[0] == storyEntry {
				args = []string{storyEntry, slug}
			}
			log := bin + "/herdr.log"
			nextTestWrite(t, log, "")

			code, said := startRefusalsRun(t, project, args)
			if code != 1 || !strings.Contains(said, tc.want) {
				t.Errorf("exit %d, stderr %q; want 1 and %q", code, said, tc.want)
			}
			if _, err := os.Stat(repo + "-wt/" + slug); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the refused start left a worktree at %s-wt/%s (%v)", repo, slug, err)
			}
			calls, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range strings.Split(string(calls), "\n") {
				for _, opens := range []string{"tab create", "pane split", "workspace create"} {
					if strings.HasPrefix(l, opens) {
						t.Errorf("the refused start ran herdr %s; want nothing opened", l)
					}
				}
			}
			if got, err := os.ReadFile(report); err != nil || string(got) != startRefusalsReport {
				t.Errorf("the earlier conductor's report reads %q, %v; want it as it was", got, err)
			}
		})
	}
}
