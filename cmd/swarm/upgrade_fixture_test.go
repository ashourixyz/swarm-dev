package main

// The project swarm.sh upgrade's tests run on (upgradeEntryTestSetup): epic e, its conductor and builders b1
// and b2, and beside them x1 of another epic and review-b1, in a project whose path holds a space, with
// herdr, claude and gh stubs on PATH. A test's setup changes it through the methods here.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// upgradeFixtureOld is the version the fixture's agents run.
const upgradeFixtureOld = "0.21.0"

// upgradeFixtureHerdr is herdr, after the line that sets H to the fixture's root. It logs every call in
// H/herdr.log, each line in one write: moved_reports_upgrade_test.go's window ends at the first line that
// begins "agent list", and a line split by a shim's "proc" line would not.
//   - agent list reads H/agents ("<name> <pane> <session>" lines, - for no session) and gives each agent the
//     status in H/status, idle with none. With H/listhang it hangs once for 40 seconds, then logs
//     "agent list woke", unless killed first. agent read hangs so each time while H/readhang is there.
//   - pane process-info shows the argv in H/argv-<pane> (a JSON list), in folder "H/wt <pane>", with the
//     shell_pid in H/shell-<pane>, else H/shell-idle, else none, until one send-keys sends ctrl+c twice.
//   - pane run keeps the launch file it runs as H/launch-<pane>.
//   - agent start reads a line of its stdin, as a real command may, brings claude back and runs
//     H/onstart-<name> if there is one. It waits while H/slowstart is there, a minute at most, and while
//     H/hangstart is, two at most, ignoring a TERM. A prompt that tells a conductor the upgrade stopped
//     before it moved it does the same while H/hangprompt is.
//   - agent prompt writes the handover file it asks for.
const upgradeFixtureHerdr = `[ "$1" = --version ] && { echo "herdr 0.9.5"; exit 0; }
ln=""; for a in "$@"; do ln="$ln$a "; done; printf '%s\n' "$ln" >> "$H/herdr.log"
hang() { trap '' TERM; i=0; while [ -e "$H/$1" ] && [ "$i" -lt 1200 ]; do sleep 0.1; i=$((i + 1)); done; }
case "$1 $2" in
  "agent list") [ ! -e "$H/listhang" ] || { rm -f "$H/listhang"; sleep 40; echo "agent list woke" >> "$H/herdr.log"; }
    st="$(cat "$H/status" 2>/dev/null)" || st=idle
    awk -v st="$st" 'BEGIN { printf "{\"result\":{\"agents\":[" }
      { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"%s}", (NR > 1 ? "," : ""), $1, $2, st, ($3 == "-" ? "" : ",\"agent_session\":{\"value\":\"" $3 "\"}") }
      END { print "]}}" }' "$H/agents" ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent read") [ ! -e "$H/readhang" ] || { sleep 40; echo "agent read woke" >> "$H/herdr.log"; } ;;
  "pane process-info") p="$4"
    if [ -e "$H/exited-$p" ]; then echo '{"result":{"process_info":{"foreground_processes":[{"argv":["zsh"]}]}}}'
    else s="$(cat "$H/shell-$p" 2>/dev/null || cat "$H/shell-idle" 2>/dev/null)" || s=""
      [ -z "$s" ] || s=",\"shell_pid\":$s"
      printf '{"result":{"process_info":{"foreground_processes":[{"argv":%s,"cwd":"%s"}]%s}}}\n' "$(cat "$H/argv-$p")" "$H/wt $p" "$s"; fi ;;
  "pane send-keys") p="$3"; n=0; shift 3; for k in "$@"; do [ "$k" = ctrl+c ] && n=$((n + 1)); done
    [ "$n" -lt 2 ] || touch "$H/exited-$p" ;;
  "pane run") p="$3"; eval "set -- $4"; for f; do :; done; cp "$f" "$H/launch-$p" ;;
  "agent start") read -r -t 1 _ 2>/dev/null || true
    i=0; while [ -e "$H/slowstart" ] && [ "$i" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done
    [ ! -e "$H/hangstart" ] || hang hangstart
    n="$3"; shift 2; while [ "$1" != --pane ]; do shift; done; rm -f "$H/exited-$2"
    [ ! -x "$H/onstart-$n" ] || "$H/onstart-$n" ;;
  "agent prompt") case "$4" in *"before it moved you"*) [ ! -e "$H/hangprompt" ] || hang hangprompt ;; esac
    f="$(printf '%s' "$4" | grep -o '/[^:]*/\.swarm/handover-[^ :]*\.md' | head -1)"
    case "$4" in *"Write a handover"*) [ -z "$f" ] || echo "PRs and rounds" > "$f" ;; esac
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
esac
exit 0
`

// upgradeFixtureClaude is claude, after the line that sets H: agents --json logs "claude <n>" in H/herdr.log
// and prints H/claude.json. Its call numbered in H/claudehang hangs for 40 seconds, then logs
// "claude <n> woke", unless killed first. With H/flip ("<n> <sed expression>") the calls after the n-th
// print it through the expression.
const upgradeFixtureClaude = `[ "$*" = "agents --json" ] || { echo "claude stub: unexpected call: $*" >&2; exit 1; }
n=$(($(cat "$H/claude.count" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/claude.count"
echo "claude $n" >> "$H/herdr.log"
[ "$n" != "$(cat "$H/claudehang" 2>/dev/null)" ] || { sleep 40; echo "claude $n woke" >> "$H/herdr.log"; }
if [ -e "$H/flip" ] && [ "$n" -gt "$(cut -d' ' -f1 "$H/flip")" ]; then sed "$(cut -d' ' -f2- "$H/flip")" "$H/claude.json"; else cat "$H/claude.json"; fi
`

// upgradeFixtureGh is gh, after the line that sets H: it prints H/gh/tags for a repo's tags and
// H/gh/pulls-<sha> for a commit's PRs. With no such file, or on any other call, it fails, as gh does with no
// network.
const upgradeFixtureGh = `for a in "$@"; do
  case "$a" in
    repos/*/tags\?*) f="$H/gh/tags" ;;
    repos/*/commits/*/pulls) f="${a%/pulls}"; f="$H/gh/pulls-${f##*/}" ;;
  esac
done
[ -n "${f:-}" ] && [ -f "$f" ] || { echo "gh stub: no answer for: $*" >&2; exit 1; }
cat "$f"
`

// upgradeFixtureBuild makes the fixture's project, its agents' records and its stubs under f.h.
func upgradeFixtureBuild(t *testing.T, f *upgradeEntryTestFx) {
	t.Helper()
	f.programs(t)
	f.put(t, "my proj/docs/epics/e.md", "---\nstatus: active\n---\n\n# e\n")
	f.story(t, "b1", "epic: e\n")
	f.story(t, "b2", "epic: e\n")
	f.story(t, "x1", "epic: other\n")
	movedReportsGit(t, f.p, "init", "-q")
	movedReportsGit(t, f.p, "add", "-A")
	movedReportsGit(t, f.p, "commit", "-qm", "init")
	f.put(t, "my proj/.claude/swarm/config", "agent_env = PROVIDER_KEY\n") // untracked, as a project's is

	// b1's worktree has a commit, an uncommitted change and an untracked file.
	wt := f.p + "-wt/b1"
	movedReportsGit(t, f.p, "worktree", "add", "-q", "-b", "story/b1", wt)
	tellWrite(t, wt+"/f", "work\n")
	movedReportsGit(t, wt, "add", "f")
	movedReportsGit(t, wt, "commit", "-qm", "b1")
	tellWrite(t, wt+"/f", "work\ndirty\n")
	tellWrite(t, wt+"/untracked", "new\n")

	f.put(t, "claude.json", `[{"sessionId":"s0","status":"idle"}]`+"\n")
	f.agent(t, "e", "conduct", "conduct-e", "w:c", "sc")
	f.agent(t, "e", "code", "b1", "w:b1", "s1")
	f.agent(t, "e", "code", "b2", "w:b2", "s2")
	f.agent(t, "e", "code", "x1", "w:x1", "sx")
	f.edit(t, "my proj/.swarm/agents.tsv", "\ts1\n", "\ts0\n") // b1's session before a /clear: herdr has s1 in its pane now
	// b2 is an npm install's claude, brought back by herdr once already.
	f.edit(t, "argv-w:b2", `"claude"`, `"node","/usr/local/lib/node_modules/@anthropic-ai/claude-code/cli.js"`)
	f.edit(t, "argv-w:b2", "--session-id", "--resume")
	// review-b1 is codex now, with no session.
	f.add(t, "my proj/.swarm/state/e", "w:r review-b1\n")
	f.add(t, "my proj/.swarm/agents.tsv", "2026-10-20\treview\treview-b1\tclaude\tsonnet\thigh\tsr\n2026-10-21\treview\treview-b1\tcodex\tdefault\thigh\t-\n")
	f.add(t, "agents", "review-b1 w:r -\n")
}

// programs writes the stubs and two older versions' roots, the second as the plugin cache holds one, with its
// binary beside bin/, and a shared folder that holds a swarm.sh among other tools. All go on the run's PATH.
func (f *upgradeEntryTestFx) programs(t *testing.T) {
	t.Helper()
	const old, pre = "old/" + upgradeFixtureOld, "cache/swarm-dev-pre/swarm-dev/0.22.0"
	f.put(t, old+"/.claude-plugin/plugin.json", `{"version":"`+upgradeFixtureOld+`"}`)
	f.put(t, pre+"/.claude-plugin/plugin.json", `{"version":"0.22.0"}`)
	for name, body := range map[string]string{"bin/herdr": upgradeFixtureHerdr, "bin/claude": upgradeFixtureClaude, "bin/gh": upgradeFixtureGh,
		old + "/bin/swarm.sh": "", pre + "/bin/swarm.sh": "", pre + "/swarm": "", "shared/swarm.sh": ""} {
		f.stub(t, name, body)
	}
	f.path = os.Getenv("PATH")
	for _, d := range []string{"shared", pre + "/bin", old + "/bin", "bin"} {
		f.pathFirst(d)
	}
}

// put writes name, under the fixture's root, making its folder.
func (f *upgradeEntryTestFx) put(t *testing.T, name, body string) {
	t.Helper()
	tellWrite(t, filepath.Join(f.h, name), body)
}

// add adds text to the end of name, under the fixture's root.
func (f *upgradeEntryTestFx) add(t *testing.T, name, text string) {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(f.h, name))
	f.put(t, name, string(b)+text)
}

// edit changes the first old in name, under the fixture's root, to text. It stops the test when there is none.
func (f *upgradeEntryTestFx) edit(t *testing.T, name, old, text string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.h, name))
	tellMust(t, err)
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s holds no %q:\n%s", name, old, b)
	}
	f.put(t, name, strings.Replace(string(b), old, text, 1))
}

// stub writes the sh program name, under the fixture's root: body after the line that sets H to that root.
func (f *upgradeEntryTestFx) stub(t *testing.T, name, body string) {
	t.Helper()
	path := filepath.Join(f.h, name)
	tellMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	writeExecutable(t, path, "#!/bin/sh\nH=\""+f.h+"\"\n"+body)
}

// pathFirst puts dir, under the fixture's root, first on the run's PATH.
func (f *upgradeEntryTestFx) pathFirst(dir string) {
	f.path = filepath.Join(f.h, dir) + ":" + f.path
	f.env = append(f.env, "PATH="+f.path)
}

// story writes slug's story, with epic, a front matter line or nothing.
func (f *upgradeEntryTestFx) story(t *testing.T, slug, epic string) {
	t.Helper()
	f.put(t, "my proj/docs/stories/"+slug+".md", "---\nkind: code\nstatus: ready\n"+epic+"---\n\n# "+slug+"\n")
}

// versions says each of names runs version v.
func (f *upgradeEntryTestFx) versions(t *testing.T, v string, names ...string) {
	t.Helper()
	for _, n := range names {
		f.put(t, "my proj/.swarm/versions/"+n, v+"\n")
	}
}

// agent adds a live Claude agent on the old version, idle in pane. Its line in scope's state file reads
// conductor for a conductor, as the conduct entry's start writes it.
func (f *upgradeEntryTestFx) agent(t *testing.T, scope, role, name, pane, session string) {
	t.Helper()
	model, record := "sonnet", name
	if role == "conduct" {
		model, record = "opus", "conductor"
	}
	f.add(t, "my proj/.swarm/state/"+scope, pane+" "+record+"\n")
	f.add(t, "my proj/.swarm/agents.tsv", strings.Join([]string{"2026-10-20", role, name, "claude", model, "high", session}, "\t")+"\n")
	f.add(t, "agents", name+" "+pane+" "+session+"\n")
	f.versions(t, upgradeFixtureOld, name)
	f.edit(t, "claude.json", "}]", `},{"sessionId":"`+session+`","status":"idle"}]`)
	argv, err := json.Marshal([]string{"claude", "--model", model, "--effort", "high", "--session-id", session, "--permission-mode", "auto",
		"--disallowedTools", "Bash(gh pr merge:*)", "--settings", `{"env":{"SWARM_AGENT":"` + name + `"}}`})
	tellMust(t, err)
	f.put(t, "argv-"+pane, string(argv)+"\n")
}

// session changes an idle session's status in Claude Code's list.
func (f *upgradeEntryTestFx) session(t *testing.T, session, status string) {
	t.Helper()
	f.edit(t, "claude.json", `"`+session+`","status":"idle"`, `"`+session+`","status":"`+status+`"`)
}
