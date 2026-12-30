package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentEnvHerdr is a herdr whose pane run runs the typed line as a pane does, in the server's environment,
// and types env into the shell the line leaves. An agent's start keeps its pane's environment under its name.
const agentEnvHerdr = `#!/bin/sh
case "$1 $2" in
  "--version "*) echo "herdr 9.9.9" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"w:t0"},"root_pane":{"pane_id":"w:p0"}}}' ;;
  "tab create") echo '{"result":{"tab":{"tab_id":"w:t1"},"root_pane":{"pane_id":"w:p1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:p1"}}}' ;;
  "pane run") echo "env > '$HOME/pane'" | env -i PATH=/usr/bin:/bin FAKE_SECRET=server HERDR_ENV=1 HERDR_PANE_ID="$3" /bin/sh -c "$4" ;;
  "agent start") cp "$HOME/pane" "$HOME/env-$3" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
esac
`

// If a start left out the names its story's env: gives, for the builder or for its epic's conductor, or
// passed on another of the lead's secrets, this goes red.
func TestAgentEnvGivesTheStorysNames(t *testing.T) {
	t.Parallel()
	root := mainFixture(t)
	for path, text := range map[string]string{
		"boards/epics/e.md":       "---\nstatus: active\n---\n\n# e\n",
		"boards/stories/s-env.md": "---\nkind: code\nstatus: ready\nepic: e\nenv: [FAKE_SECRET]\n---\n\n# s-env\n",
		"brief.md":                "brief\n",
	} {
		tellMust(t, os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755))
		tellMust(t, os.WriteFile(filepath.Join(root, path), []byte(text), 0o644))
	}
	tellMust(t, os.Mkdir(filepath.Join(root, "bin"), 0o755))
	writeExecutable(t, filepath.Join(root, "bin", "herdr"), agentEnvHerdr)
	writeExecutable(t, filepath.Join(root, "bin", "claude"), "#!/bin/sh\necho 9.9.9\n")
	writeExecutable(t, filepath.Join(root, "bin", "gh"), "#!/bin/sh\necho '[]'\n")
	plain := filepath.Join(root, "plain")
	env := mainEnv(root, envHome+"=/plugin", agentHerdrEnv+"=1", cleanEnvShellVar+"=/bin/sh", "PATH="+root+"/bin:"+os.Getenv("PATH"),
		"FAKE_SECRET=lead", "OTHER_SECRET=lead")
	for name, args := range map[string][]string{
		"s-env":     {"agent", "e", "s-env", plain, "code", filepath.Join(root, "brief.md")},
		"conduct-e": {conductEntry, "e"},
	} {
		said := mainRunIn(t, plain, env, append([]string{os.Args[0]}, args...)...)
		got, err := os.ReadFile(filepath.Join(root, "env-"+name))
		if err != nil {
			t.Errorf("%q started no %s: %v\n%s", args, name, err, said)
			continue
		}
		if text := "\n" + string(got); !strings.Contains(text, "\nFAKE_SECRET=lead\n") || strings.Contains(text, "OTHER_SECRET") {
			t.Errorf("%s started with%swant the lead's FAKE_SECRET, and no OTHER_SECRET", name, text)
		}
	}
}
