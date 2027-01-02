package main

// The check that a command which only reads leaves the store alone: each name readOnlyNames gives runs as a
// process beside a store and with none, in a .swarm/ it can write and in one it cannot, and beside a damaged store.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const (
	// movedStoreReadsRows is the folder of the rows, one file per command, named after it. A line is a # comment or
	// `<key>: <value>`. A row has one safe and one args, and any number of each other key:
	//   - safe: what keeps the run harmless
	//   - args: what follows the command's name, which may be nothing; "" is an empty argument
	//   - stdin: a line on its stdin
	//   - env: one NAME=value of its environment
	//   - setup: a line of sh run in the project first
	//   - gh, herdr, claude: an arm of a sh `case "$*" in`, tried before the stub's own
	//   - makes: a file the command is there to write, by its path under ${R}, which it may make though .swarm/ is
	//     read-only; a store file never passes as one
	// Each may name ${P}, the project, ${W}, story s's worktree, ${R}, the folder that holds both, ${SHA}, origin's
	// main, and ${HEAD}, story s's commit; args, stdin and env also ${PPID}, this test's pid.
	movedStoreReadsRows = "testdata/store_reads"

	// movedStoreReadsGarbage is what a damaged store holds: nothing SQLite knows.
	movedStoreReadsGarbage = "this is no SQLite file, and a command that needs nothing from the store never looks"

	movedStoreReadsAtOnce = 4               // how many commands run at once
	movedStoreReadsBound  = 2 * time.Minute // how long one may run before it is killed and named
)

// movedStoreReadsKeys are the keys a row may hold.
var movedStoreReadsKeys = []string{"safe", "args", "stdin", "env", "setup", "gh", "herdr", "claude", "makes"}

// movedStoreReadsTools are the real programs on a command's PATH, beside the stubs: git over local folders, and what the
// shells, the stubs and the commands need to read a file or wait.
var movedStoreReadsTools = []string{"git", "bash", "sh", "env", "cat", "jq", "sleep", "date", "mkdir", "rm", "mv", "touch", "uptime", "getconf", "tty", "dirname", "uname"}

// movedStoreReadsStubs are the programs of the same name a command gets in place of the real ones. Each tries its row's
// arms first. ps answers for a pid it is asked of, and lists nothing else this machine runs.
var movedStoreReadsStubs = map[string]string{
	"gh": `
q=.; i=; prev=
for a in "$@"; do
  case "$prev" in -q|--jq) q="$a" ;; esac
  case "$a" in -i|--include) i=1 ;; esac
  prev="$a"
done
say() { [ -z "$i" ] || printf 'HTTP/2.0 200 OK\r\n\r\n'; printf '%s' "$1" | jq -r "$q"; exit; }
pr="{\"number\":5,\"state\":\"OPEN\",\"isDraft\":false,\"mergeable\":\"MERGEABLE\",\"url\":\"https://github.com/o/proj/pull/5\",\"title\":\"Work\",\"body\":\"\",
  \"headRefOid\":\"$HEAD\",\"headRefName\":\"story/s\",\"baseRefName\":\"main\",\"changedFiles\":1,\"files\":[{\"path\":\"a.go\"}],\"commits\":[{\"oid\":\"$HEAD\"}],
  \"createdAt\":\"2026-12-02T00:00:00Z\",\"updatedAt\":\"2026-12-02T00:00:00Z\",\"mergedAt\":null,\"mergeCommit\":null,\"autoMergeRequest\":null,\"author\":{\"login\":\"t\"}}"
rest="{\"number\":5,\"state\":\"open\",\"draft\":false,\"merged\":false,\"mergeable\":true,\"html_url\":\"https://github.com/o/proj/pull/5\",\"title\":\"Work\",\"body\":\"\",\"changed_files\":1,
  \"head\":{\"ref\":\"story/s\",\"sha\":\"$HEAD\"},\"base\":{\"ref\":\"main\",\"sha\":\"$SHA\"},\"created_at\":\"2026-12-02T00:00:00Z\",\"updated_at\":\"2026-12-02T00:00:00Z\",\"merged_at\":null}"
case "$*" in
  "api graphql "*) echo "stub: no GraphQL" >&2; exit 1 ;; # each command then reads by REST
  "repo view"*) say '{"nameWithOwner":"o/proj","defaultBranchRef":{"name":"main"}}' ;;
  "pr list "*merged*|"pr list "*closed*) say '[]' ;;
  "pr list "*) say "[$pr]" ;;
  "pr view "*) say "$pr" ;;
  *rate_limit*) say '{"resources":{"core":{"limit":5000,"remaining":5000,"reset":1},"graphql":{"limit":5000,"remaining":5000,"reset":1}}}' ;;
  *"/pulls/5/commits"*) say "[{\"sha\":\"$HEAD\"}]" ;;
  *"/pulls/5/files"*) say '[{"filename":"a.go","status":"added","patch":"@@ -0,0 +1 @@\n+package a"}]' ;;
  *"/pulls/5/"*|*"/issues/5/"*) say '[]' ;;
  *"/pulls/5"*) say "$rest" ;;
  *"/pulls?"*) say "[$rest]" ;;
  *"/check-runs"*) say '{"total_count":1,"check_runs":[{"id":1,"name":"test","status":"completed","conclusion":"success","started_at":"2026-12-02T00:00:00Z","completed_at":"2026-12-02T00:01:00Z"}]}' ;;
  *"/status"*) say '{"total_count":0,"state":"success","statuses":[]}' ;;
  *"/actions/runs"*) say '{"total_count":0,"workflow_runs":[]}' ;;
  *"/commits/refs/pull/5/merge"*) say "{\"sha\":\"$HEAD\",\"parents\":[{\"sha\":\"$SHA\"},{\"sha\":\"$HEAD\"}]}" ;;
  "pr diff "*) printf 'diff --git a/a.go b/a.go\nnew file mode 100644\n--- /dev/null\n+++ b/a.go\n@@ -0,0 +1 @@\n+package a\n' ;;
  *"/contents/.github/workflows"*) say '[]' ;;
  *"/commits/main"*) say "{\"sha\":\"$SHA\"}" ;;
  *) echo "stub: no answer for gh $*" >&2; exit 1 ;;
esac`,
	"herdr": `
[ "$*" != "agent list" ] || [ ! -f "$STORE_READS_ARMS/closed" ] || { echo '{"result":{"agents":[]}}'; exit; }
case "$*" in
  --version) echo "herdr 0.9.5" ;;
  "agent list") echo '{"result":{"agents":[{"name":"s","agent_status":"idle","pane_id":"w:1","tab_id":"w:t1","workspace_id":"w"}]}}' ;;
  "pane list"*) echo '{"result":{"panes":[{"pane_id":"w:1","tab_id":"w:t1","workspace_id":"w"}]}}' ;;
  "tab list"*) echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"s","workspace_id":"w"}]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w","label":"swarm-lead · proj"}]}}' ;;
  "pane close "*|"tab close "*) : > "$STORE_READS_ARMS/closed"; echo '{}' ;;
  "agent start "*) rm -f "$STORE_READS_ARMS/closed"; echo '{}' ;;
  "pane send-"*|"pane run "*|"pane rename "*|"pane report-agent "*|"agent rename "*) echo '{}' ;;
  "agent prompt "*|"agent send "*) echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get "*|"agent wait "*) echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "tab create"*|"pane split"*) echo '{"result":{"root_pane":{"pane_id":"w:9"},"pane":{"pane_id":"w:9"}}}' ;;
  "agent read "*) echo "- working" ;;
  "pane wait-output "*) echo '{}' ;;
  "pane process-info "*) echo '{"result":{"process_info":{"foreground_processes":[]}}}' ;;
  *) echo "stub: no answer for herdr $*" >&2; exit 1 ;;
esac`,
	"claude": `
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") echo '[{"sessionId":"sess-s","status":"idle"}]' ;;
  *) echo "stub: no answer for claude $*" >&2; exit 1 ;;
esac`,
	"ps":    "\n" + `case " $* " in *" -p "*) exec /bin/ps "$@" ;; esac`,
	"codex": "\nexit 1",
	"gpg":   "\nexit 1",
	"lsof":  "\nexit 1",
}

// movedStoreReadsProject makes, in ${R}, a project whose origin is the folder beside it: HLD h, epic e, its stories s
// (started, with a worktree, a pushed branch and an agent) and b, which waits on s.
const movedStoreReadsProject = `set -eu
git init -q --bare --template= o/proj.git
git init -q --template= proj
git -C proj remote add origin "${R}/o/proj.git"
cd proj
mkdir -p docs/hld docs/epics docs/stories .claude/swarm .swarm/state .swarm/reviews .swarm/briefs "${R}/home" "${R}/tmp" "${R}/projects/p" "${R}/claude"
printf '.swarm/\n' > .gitignore
printf 'base_branches = main\n' > .claude/swarm/config
printf 'Sign nothing.\n' > .claude/swarm/brief.md
printf 'check:\n\ttrue\n' > Makefile
printf -- '---\ntitle: H\ndate: 2026-12-01\nstatus: agreed\ngrants: [stories]\nplanned: 2026-12-02\n---\n\n# H\n' > docs/hld/2026-12-01-h.md
printf -- '---\nstatus: active\nhld: 2026-12-01-h\n---\n\n# E\n\n**Done when:**\n\n1. It holds.\n' > docs/epics/e.md
printf -- '---\nkind: code\nstatus: ready\nepic: e\ntouches: ["a.go"]\n---\n\n# S\n\n**Done when:**\n\n1. It holds.\n' > docs/stories/s.md
printf -- '---\nkind: code\nstatus: blocked\nepic: e\ndepends_on: [s]\ntouches: ["a.go"]\n---\n\n# B\n\n**Done when:**\n\n1. It holds.\n' > docs/stories/b.md
git add -A; git commit -qm init; git tag v1.0.0; git push -q -u origin main v1.0.0
git fetch -q origin; git remote set-head origin main
git worktree add -q --no-track -b story/s "${R}/proj-wt/s" origin/main
cd "${R}/proj-wt/s"; printf 'package a\n' > a.go; git add -A; git commit -qm work; git push -q origin story/s story/s:refs/pull/5/head
cd "${R}/proj"
printf '2026-12-02T00:00:00\tcode-sonnet\ts\tclaude\tsonnet\thigh\tsess-s\n' > .swarm/agents.tsv
printf '2026-12-02T00:00:00\tstory\ts\t0.57.0\tok\n' > .swarm/events.tsv
printf 'w:1 s\n' > .swarm/state/s
`

// movedStoreReadsRow is one file of movedStoreReadsRows: each key's values, in order.
type movedStoreReadsRow map[string][]string

// movedStoreReadsParse reads the row of the command name.
func movedStoreReadsParse(name string) (movedStoreReadsRow, error) {
	data, err := os.ReadFile(filepath.Join(movedStoreReadsRows, name))
	if err != nil {
		return nil, err
	}
	row := movedStoreReadsRow{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || !slices.Contains(movedStoreReadsKeys, key) {
			return nil, fmt.Errorf("the line %q is not `<key>: <value>` with a key of %q", line, movedStoreReadsKeys)
		}
		row[key] = append(row[key], strings.TrimSpace(value))
	}
	if len(row["args"]) != 1 || len(row["safe"]) != 1 || row["safe"][0] == "" {
		return nil, errors.New("it needs one args: line, and one safe: line that says what keeps the run harmless")
	}
	return row, nil
}

// movedStoreReadsFix is what every run shares: the project each starts from a copy of, whose .swarm/ holds no store, a
// store's bytes, and the programs on PATH.
type movedStoreReadsFix struct {
	template, bin string
	store         []byte
	sha, head     string // origin's main, and story s's commit
	slots         chan struct{}
}

// movedStoreReadsNew makes them.
func movedStoreReadsNew(t *testing.T) movedStoreReadsFix {
	t.Helper()
	f := movedStoreReadsFix{template: movedReportsRoot(t), bin: t.TempDir(), slots: make(chan struct{}, movedStoreReadsAtOnce)}
	for _, tool := range movedStoreReadsTools {
		path, err := exec.LookPath(tool)
		tellMust(t, err)
		tellMust(t, os.Symlink(path, filepath.Join(f.bin, tool)))
	}
	for name, body := range movedStoreReadsStubs {
		writeExecutable(t, filepath.Join(f.bin, name), "#!/bin/sh\n[ ! -f \"${STORE_READS_ARMS:?}/"+name+"\" ] || . \"${STORE_READS_ARMS}/"+name+"\"\n"+strings.TrimPrefix(body, "\n")+"\n")
	}
	movedStoreReadsSh(t, f.env(f.template), f.template, movedStoreReadsProject)
	f.sha = movedReportsGit(t, f.template+"/proj", "rev-parse", "origin/main")
	f.head = movedReportsGit(t, f.template+"/proj", "rev-parse", "story/s")

	// Its tables are at number 0, which every binary knows: a higher one could be a newer version's.
	made := filepath.Join(t.TempDir(), filepath.Base(sqlite.File))
	db, err := sql.Open("sqlite", made) // the driver cmd/swarm links, as a writer uses it
	tellMust(t, err)
	_, err = db.Exec("CREATE TABLE rows (v TEXT); INSERT INTO rows VALUES ('one')")
	tellMust(t, errors.Join(err, db.Close()))
	f.store, err = os.ReadFile(made)
	tellMust(t, err)
	return f
}

// movedStoreReadsSh runs script in dir.
func movedStoreReadsSh(t *testing.T, env []string, dir, script string) {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir, cmd.Env = dir, env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", script, err, out)
	}
}

// env is the whole environment of a run on the copy at root. It takes nothing from this process but the checkout
// swarm.sh must refuse, so no login and no real program reaches the run.
func (f movedStoreReadsFix) env(root string) []string {
	return []string{"R=" + root, "P=" + root + "/proj", "W=" + root + "/proj-wt/s", "SHA=" + f.sha, "HEAD=" + f.head,
		"PATH=" + f.bin, "HOME=" + root + "/home", "TMPDIR=" + root + "/tmp", "TZ=UTC",
		"STORE_READS_ARMS=" + root + "/arms", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_AUTHOR_DATE=2026-12-02T00:00:00Z", "GIT_COMMITTER_DATE=2026-12-02T00:00:00Z",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=init.defaultBranch", "GIT_CONFIG_VALUE_0=main",
		"CLAUDE_CONFIG_DIR=" + root + "/claude", "CLAUDE_PROJECTS_DIR=" + root + "/projects",
		"HERDR_ENV=1", "HERDR_WORKSPACE_ID=w", "HERDR_PANE_ID=w:me", "HERDR_SOCKET_PATH=",
		"SWARM_FORBID_PROJECT=" + os.Getenv("SWARM_FORBID_PROJECT"), "SWARM_NOTIFY=off", "SWARM_SLEEP_SCALE=0.01",
		mainWorkflowCacheVar + "=", ghEnvSharedCache + "=", reportBudgetEnv + "=" + reportBudgetOff,
		tellWakeVar + "=1", "SWARM_WAIT_PR_GRACE=0"}
}

// movedStoreReadsCopy makes a copy of the template for one run, with row's setup and arms, and gives its root.
func (f movedStoreReadsFix) copy(t *testing.T, row movedStoreReadsRow) string {
	t.Helper()
	root := movedReportsRoot(t)
	tellMust(t, os.CopyFS(root, os.DirFS(f.template)))
	// The paths git keeps in full name the template.
	for _, path := range []string{"proj/.git/config", "proj/.git/worktrees/s/gitdir", "proj-wt/s/.git"} {
		data, err := os.ReadFile(filepath.Join(root, path))
		tellMust(t, err)
		tellMust(t, os.WriteFile(filepath.Join(root, path), bytes.ReplaceAll(data, []byte(f.template), []byte(root)), 0o644))
	}
	tellMust(t, os.Mkdir(filepath.Join(root, "arms"), 0o755))
	for name := range movedStoreReadsStubs {
		if arms := row[name]; len(arms) > 0 {
			tellWrite(t, filepath.Join(root, "arms", name), "case \"$*\" in\n"+strings.Join(arms, "\n")+"\nesac\n")
		}
	}
	if setup := row["setup"]; len(setup) > 0 {
		movedStoreReadsSh(t, f.env(root), root+"/proj", "set -eu\n"+strings.Join(setup, "\n"))
	}
	return root
}

// movedStoreReadsBeside is the store a command runs beside.
type movedStoreReadsBeside string

const (
	movedStoreReadsNone    movedStoreReadsBeside = "no store"
	movedStoreReadsHealthy movedStoreReadsBeside = "a store"
	movedStoreReadsDamaged movedStoreReadsBeside = "a garbage store"
)

// movedStoreReadsRun is one of a command's runs.
type movedStoreReadsRun struct {
	readOnly bool
	beside   movedStoreReadsBeside
}

func (r movedStoreReadsRun) String() string {
	return map[bool]string{false: "writable", true: "read-only"}[r.readOnly] + ", beside " + string(r.beside)
}

// movedStoreReadsGot is how a run ended, and each way it broke the rule.
type movedStoreReadsGot struct {
	code  int
	said  string // its stdout, then its stderr
	wrong []string
}

// run runs the command name once, in a copy of its own.
func (f movedStoreReadsFix) run(t *testing.T, name string, row movedStoreReadsRow, r movedStoreReadsRun) movedStoreReadsGot {
	t.Helper()
	f.slots <- struct{}{}
	defer func() { <-f.slots }()
	root := f.copy(t, row)
	swarm := root + "/proj/.swarm"
	if r.beside != movedStoreReadsNone {
		data := f.store
		if r.beside == movedStoreReadsDamaged {
			data = []byte(movedStoreReadsGarbage)
		}
		path := filepath.Join(root, "proj", sqlite.File)
		tellMust(t, os.WriteFile(path, data, 0o600))
		old := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) // so a write of the same bytes shows
		tellMust(t, os.Chtimes(path, old, old))
	}
	if r.readOnly {
		movedStoreReadsChmod(t, swarm, func(m fs.FileMode) fs.FileMode { return m &^ 0o222 })
		defer movedStoreReadsChmod(t, swarm, func(m fs.FileMode) fs.FileMode { return m | 0o200 }) // or TempDir cannot remove it
	}
	before := movedStoreReadsFiles(t, root)
	got := f.start(t, root, name, row)
	after := movedStoreReadsFiles(t, root)
	for path, now := range after {
		was, there := before[path]
		isStore := strings.HasPrefix(path, "proj/"+sqlite.File)
		switch {
		case !there && (isStore || r.readOnly && !slices.Contains(row["makes"], path)):
			got.wrong = append(got.wrong, "it made "+path)
		case there && isStore && now != was:
			got.wrong = append(got.wrong, "it changed "+path+" from "+was+" to "+now)
		}
	}
	for path := range before {
		if _, there := after[path]; !there && strings.HasPrefix(path, "proj/"+sqlite.File) {
			got.wrong = append(got.wrong, "it removed "+path)
		}
	}
	slices.Sort(got.wrong)
	return got
}

// start runs the command and waits for it and for every process it started, the detached ones too: each holds the
// pipe open as its descriptor 3. A start through bridgeStart keeps it: Go marks only the descriptors it opened itself
// close-on-exec, and sh and bash close none they were given.
func (f movedStoreReadsFix) start(t *testing.T, root, name string, row movedStoreReadsRow) movedStoreReadsGot {
	t.Helper()
	env := f.env(root)
	expand := func(text string) string {
		return os.Expand(text, func(key string) string {
			if key == "PPID" {
				return strconv.Itoa(os.Getpid())
			}
			for _, kv := range env {
				if k, v, _ := strings.Cut(kv, "="); k == key {
					return v
				}
			}
			t.Fatalf("its row names ${%s}, which the test does not know", key)
			return ""
		})
	}
	args := []string{name}
	for _, a := range strings.Fields(row["args"][0]) {
		if a == `""` {
			a = ""
		}
		args = append(args, expand(a))
	}
	ctx, cancel := context.WithTimeout(context.Background(), movedStoreReadsBound)
	defer cancel()
	// A sh leads a group of the run's own, so one that kills a group kills no test, and the bound's end kills all in it.
	// The command leads no group: _upgrade-guard KILLs the one it leads and exits 0 at once, and either could come first.
	cmd := exec.CommandContext(ctx, "sh", append([]string{"-c", `"$@"; exit $?`, "sh", os.Args[0]}, args...)...)
	cmd.Dir = root + "/proj"
	cmd.Env = append(env, runMainEnv+"=1", "SWARMDEV_BIN="+os.Args[0], envHome+"="+tellRepo(t), envDispatched+"=1", "SWARM_PROJECT="+root+"/proj")
	for _, kv := range row["env"] {
		cmd.Env = append(cmd.Env, expand(kv))
	}
	cmd.Stdin = strings.NewReader(expand(strings.Join(append(row["stdin"], ""), "\n")))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	held, hold, err := os.Pipe()
	tellMust(t, err)
	defer func() { _ = held.Close() }()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = &stdout, &stderr, []*os.File{hold}
	err = cmd.Run()
	_ = hold.Close()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	got := movedStoreReadsGot{code: cmd.ProcessState.ExitCode(), said: stdout.String() + stderr.String()}
	if ctx.Err() != nil {
		got.wrong = append(got.wrong, "it still ran after "+movedStoreReadsBound.String())
	}
	if got.code == 126 || got.code == 127 { // sh's own, for a program it could not start
		got.wrong = append(got.wrong, "it never started: "+got.said)
	}
	_ = held.SetReadDeadline(time.Now().Add(movedStoreReadsBound))
	if _, err := io.Copy(io.Discard, held); err != nil {
		got.wrong = append(got.wrong, "a process it started still ran "+movedStoreReadsBound.String()+" after it ended")
	}
	return got
}

// movedStoreReadsChmod gives dir and all in it the mode to makes of its own.
func movedStoreReadsChmod(t *testing.T, dir string, to func(fs.FileMode) fs.FileMode) {
	t.Helper()
	tellMust(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.Chmod(path, to(info.Mode().Perm()))
	}))
}

// movedStoreReadsFiles is each file under root by its path there, as its mode, its time and a sum of its bytes.
func movedStoreReadsFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	tellMust(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == filepath.Join(root, "arms") { // the stubs' own
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		sum := ""
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum = fmt.Sprintf("%x", sha256.Sum256(data))[:12]
		}
		rel, err := filepath.Rel(root, path)
		files[rel] = fmt.Sprintf("%s %s %s", info.Mode(), info.ModTime().UTC().Format(time.RFC3339Nano), sum)
		return err
	}))
	return files
}

// movedStoreReadsUsage matches the line a command says when its arguments stop it before its work.
var movedStoreReadsUsage = regexp.MustCompile(`(?m)^swarm: (\S+: )?(usage: |.*\btakes\b.*|.*was given .*|\d+: \w+$)|^usage: `)

// TestMovedStoreReadsChangeNothing runs every command readOnlyNames gives five times: with .swarm/ writable and with
// no write bit in it, each beside no store and beside one, and beside a garbage store in the writable one. If a run
// made, changed or removed a store file, if one in the read-only folder made any file, if a store beside it changed its
// exit code (but doctor's beside the garbage), or if its arguments stopped it at its usage line, this goes red and names
// the command. So does a command with no row, and a row with no command.
func TestMovedStoreReadsChangeNothing(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder with no write bit")
	}
	names := readOnlyNames(store.Files{}, readOnlyHome)
	rows, err := os.ReadDir(movedStoreReadsRows)
	tellMust(t, err)
	for _, r := range rows {
		if !slices.Contains(names, r.Name()) {
			t.Errorf("%s/%s names no read-only command", movedStoreReadsRows, r.Name())
		}
	}
	f := movedStoreReadsNew(t)
	var mu sync.Mutex
	var ran int
	var usage, two []string // the commands stopped at their usage line, and the others that exited 2
	t.Run("commands", func(t *testing.T) {
		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				row, err := movedStoreReadsParse(name)
				if err != nil {
					t.Fatalf("%s has no row this test can run: %v. Give it a file in cmd/swarm/%s", name, err, movedStoreReadsRows)
				}
				stopped, exitTwo := false, false
				none := map[bool]int{} // the exit code beside no store, by readOnly
				for _, r := range []movedStoreReadsRun{{false, movedStoreReadsNone}, {false, movedStoreReadsHealthy}, {false, movedStoreReadsDamaged},
					{true, movedStoreReadsNone}, {true, movedStoreReadsHealthy}} {
					got := f.run(t, name, row, r)
					t.Logf("%s: exit %d: %.300q", r, got.code, got.said)
					for _, w := range got.wrong {
						t.Errorf("%s, %s: %s", name, r, w)
					}
					stopped = stopped || got.code != 0 && movedStoreReadsUsage.MatchString(got.said)
					exitTwo = exitTwo || got.code == exitUsage
					if r.beside == movedStoreReadsNone {
						none[r.readOnly] = got.code
					}
					// doctor alone says what the store is, and fails on a damaged one.
					if want := none[r.readOnly]; got.code != want && (name != "doctor" || r.beside != movedStoreReadsDamaged) {
						t.Errorf("%s, %s: exit %d, want the %d it gives with no store:\n%s", name, r, got.code, want, got.said)
					}
				}
				mu.Lock()
				defer mu.Unlock()
				ran++
				switch {
				case stopped:
					usage = append(usage, name)
					t.Errorf("%s stopped at its usage line: its row must take it past that", name)
				case exitTwo:
					two = append(two, name)
				}
			})
		}
	})
	t.Logf("%d of the %d read-only commands ran, and %d of them exited 2 with the usage line; exited 2 for another reason: %q",
		ran, len(names), len(usage), two)
}
