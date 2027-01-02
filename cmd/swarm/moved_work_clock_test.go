package main

// No command an agent can run makes a story look as if it moved, but for the ones that do move it. Each entry
// of the binary's table has a file in testdata/work_clock that says how to run it on story s, what shows that
// it ran, and whether swarm.sh work's last movement of s is then the same. The rule for what counts is
// internal/work/moved.go's.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/work"
)

const (
	movedWorkClockRows      = "testdata/work_clock"
	movedWorkClockUnchanged = "unchanged"
	// movedWorkClockBack starts the moves: of a command that gives s's builder a new session: work reads the
	// newest session alone, so the old one's activity stops counting and an older event shows.
	movedWorkClockBack   = "back to "
	movedWorkClockAtOnce = 4 // how many rows run at once, so the test takes 4 CPUs at most
	movedWorkClockEnd    = 90 * time.Second
)

// movedWorkClockNoLog are the two commands bin/swarm.sh runs itself, before events.tsv is known.
var movedWorkClockNoLog = []string{"version", "update"}

// movedWorkClockMoves are the events a command can make of itself; GitHub and the builder make the others.
var movedWorkClockMoves = []string{work.MovedMerge, work.MovedReview, work.MovedBoard}

// movedWorkClockGh is gh: it answers each list of PRs and work's reads from pr.json, PR 7, and hands every
// other call to the hub's gh. A comment or any other write to a PR moves its updatedAt, as on GitHub, and a
// merge ends it.
const movedWorkClockGh = `#!/bin/bash
R="${MOVED_AGENTS_ROOT:?}" all=" ${*//$'\n'/ } " now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
read -r at < "$R/updated"
pr="$(< "$R/pr.json")"; pr="${pr//UPDATED/$at}"; [ ! -e "$R/merged" ] || pr=""
case "$all" in *" --head story/s "*) ;; *" --head "*) pr="" ;; *" repos/o/r/pulls/7 "*) echo "$pr"; exit ;; esac
[ ! -e "$R/pr8.json" ] || pr="${pr:+$pr,}$(< "$R/pr8.json")"
list() { # the PRs, through the call's --jq, after the headers -i asks for
  case "$all" in *" -i "*) printf 'HTTP/2.0 200 OK\n\n' ;; esac
  while [ $# -gt 0 ]; do case "$1" in --jq|-q) exec jq -r "$2" <<< "[$pr]" ;; esac; shift; done
  echo "[$pr]"
}
case "$all" in
  *"rate_limit"*) echo '{"resources":{"core":{"limit":5000,"remaining":5000,"reset":1},"graphql":{"limit":5000,"remaining":5000,"reset":1}}}'; exit ;;
  *"pullRequests(states: OPEN"*"reviews(last: 100)"*)
    echo '{"data":{"repository":{"nameWithOwner":"o/r","pullRequests":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":['"$pr"']}}}}'; exit ;;
  *"pullRequests(states: OPEN"*"rateLimit {"*|*"rateLimit {"*"pullRequests(states: OPEN"*)
    echo '{"data":{"rateLimit":{"remaining":4999,"limit":5000,"resetAt":"2099-01-01T00:00:00Z"},"repository":{"pullRequests":{"totalCount":1,"nodes":['"$pr"']}}}}'; exit ;;
  *" p7: pullRequest("*|*" p8: pullRequest("*) echo '{"data":{"repository":{"p7":{"state":"MERGED","mergedAt":"'"$(cat "$R/merged" 2>/dev/null)"'"},"p8":{"state":"OPEN","mergedAt":null}}}}'; exit ;;
  *" auth status "*) exit ;;
  *"/rulesets?"*) echo "[]"; exit ;;
  *" pr list "*|*"/pulls?"*) list "$@"; exit ;;
  *"/pulls/7/reviews"*) pr="$(< "$R/reviews.json")"; list "$@"; exit ;;
  *" pr create "*) echo "https://github.com/o/r/pull/9"; exit ;;
  *" pr comment "*|*" pr edit "*|*" pr ready "*|*" pr close "*|*"mutation("*|*"/comments"*) echo "$now" > "$R/updated" ;;
esac
case "$all" in *" pr comment "*|*" pr edit "*|*" pr close "*) exit ;; esac
"$R/hub/real" "$@" || exit
case "$all" in *-auto*) ;; *" pr merge "*) echo "$now" > "$R/merged" ;; esac
`

// movedWorkClockProject puts story s in review of its PR, 7, as the rig left it but for the times: the board is
// ten days old, s's commit five hours, its PR four, its check three, its builder's last work two and main's
// tip one. Its builder, its review agent and its epic's conductor are idle. Story n is ready, and no build of it
// has started.
const movedWorkClockProject = `
ago() { date -u -r $(($(date +%s) - $1 * 3600)) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "$1 hours ago" +%Y-%m-%dT%H:%M:%SZ; }
at() { export GIT_COMMITTER_DATE="$(ago "$1")"; }
g -C "$P" worktree remove --force "$W"
mkdir -p "$P/docs/epics" "$P/docs/hld" "$P/.swarm/briefs" "$R/hub" "$R/github.com/o" "$R/claude" "$P/.claude/swarm"
printf -- '---\nstatus: active\n---\n\n# e\n' > "$P/docs/epics/e.md"
story s "kind: code" "epic: e" "touches: [\"work.txt\"]"; story n "kind: code" "epic: e" "touches: [\"n.txt\"]"
at 240; g -C "$P" add -A docs; g -C "$P" commit -q --amend -m board
g -C "$P" worktree add -q --no-track -B story/s "$W" main
echo work > "$W/work.txt"; g -C "$W" add work.txt; at 5; g -C "$W" commit -qm work
echo base > "$P/base.txt"; g -C "$P" add base.txt; at 1; g -C "$P" commit -qm base
g -C "$P" push -q -f origin main story/s; H="$(git -C "$W" rev-parse HEAD)"; g -C "$P" push -q origin "$H:refs/pull/7/head"
mv "$R/origin.git" "$R/github.com/o/r.git"; g -C "$P" remote set-url origin "$R/github.com/o/r.git"; g -C "$P" fetch -q
echo '{"result":{"process_info":{"shell_pid":99999999}}}' | tee "$R/info-w:1" "$R/info-w:2" "$R/info-w:3" "$R/info-w:11" > "$R/info-w:12"
printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus","stop_reason":"end_turn","content":[{"type":"text","text":"x"}]}}\n' "$(ago 2)" > "$R/projects/p/sess-s.jsonl"
printf '%s\tconduct\te\tw:me\tok\n%s\tstory\ts\tw:2\tok\n' "$(ago 200)" "$(ago 199)" > "$P/.swarm/events.tsv"
printf '2026-10-01\tconduct\tconduct-e\tclaude\topus\thigh\tsess-c\n' >> "$P/.swarm/agents.tsv"
printf '2026-10-01\treview\treview-s\tclaude\topus\thigh\tsess-r\n' >> "$P/.swarm/agents.tsv"
printf '%s\n' "conduct-e w:2 idle" "review-s w:3 idle" >> "$R/agents"; echo > "$R/pane-w:2"; echo > "$R/pane-w:3"
echo "w:2 conduct-e" > "$P/.swarm/state/conduct-e"; echo "w:3 review-s" > "$P/.swarm/state/review-s"
mkdir -p "$P/.swarm/reviews"; echo "$H" > "$P/.swarm/reviews/s.head"; echo "a note" > "$R/note.md"
printf '[url "%s/github.com/"]\n\tinsteadOf = https://github.com/\n[user]\n\tname = t\n\temail = t@t\n\tuseConfigOnly = true\n' "$R" > "$R/gitconfig"
ago 3 > "$R/updated"
cat > "$R/pr.json" << END
{"url":"$PR","number":7,"title":"s","body":"","state":"OPEN","isDraft":false,"draft":false,"isCrossRepository":false,"mergeable":"MERGEABLE",
"headRefName":"story/s","headRefOid":"$H","baseRefName":"main","mergedAt":null,"mergeCommit":null,"autoMergeRequest":null,"author":{"login":"me"},
"createdAt":"$(ago 4)","updatedAt":"UPDATED","html_url":"$PR","updated_at":"UPDATED","created_at":"$(ago 4)","merged_at":null,"user":{"login":"me"},
"head":{"sha":"$H","ref":"story/s","repo":{"full_name":"o/r"}},"base":{"ref":"main"},
"commits":{"nodes":[{"commit":{"oid":"$H","committedDate":"$(ago 5)","statusCheckRollup":{"contexts":{"totalCount":1,"nodes":[{"__typename":"CheckRun",
"databaseId":1,"name":"test","status":"COMPLETED","conclusion":"SUCCESS","completedAt":"$(ago 3)","checkSuite":{"status":"COMPLETED"}}]}}}}]},
"reviews":{"totalCount":0,"nodes":[]}}
END
echo > "$R/reviews.json"
cat > "$R/on-agent-start" << 'END'
id="$*"; id="${id#*--session-id }"
echo "{\"type\":\"user\",\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"message\":{\"role\":\"user\",\"content\":\"its brief\"}}" > "$H/projects/p/${id%% *}.jsonl"
END
echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "$R/claude/settings.json"
echo '[{"sessionId":"sess-s","status":"idle"},{"sessionId":"sess-c","status":"idle"},{"sessionId":"sess-r","status":"idle"}]' > "$R/claude.json"
echo "$H"`

// movedWorkClockRow is one file of testdata/work_clock.
type movedWorkClockRow struct {
	before  []string // shell lines run first, as the user's or GitHub's own doing
	as      string   // the agent that runs it, "<name> <pane>"
	args    string   // the command's arguments, as the shell reads them
	exit    string   // the code it exits with, -1 when it kills itself
	logs    string   // the events.tsv line it adds: its command, target and outcome's start
	says    []string // what it prints
	refused string   // what it prints when an agent may not run it; no logs: is needed then
	moves   string   // unchanged, the counted event it makes, or back to an older one
	item    string   // the story or epic of whose row the movement is read
}

func movedWorkClockRead(t *testing.T, name string) movedWorkClockRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(movedWorkClockRows, name))
	tellMust(t, err)
	r := movedWorkClockRow{as: "s w:1", item: "story s"}
	one := map[string]*string{"as": &r.as, "args": &r.args, "exit": &r.exit, "logs": &r.logs, "refused": &r.refused, "moves": &r.moves, "item": &r.item}
	for l := range strings.Lines(string(data)) {
		key, value, ok := strings.Cut(strings.TrimSuffix(l, "\n"), ":")
		value = strings.TrimSpace(value)
		switch {
		case ok && key == "before":
			r.before = append(r.before, value)
		case ok && key == "says":
			r.says = append(r.says, value)
		case ok && one[key] != nil:
			*one[key] = value
		default:
			t.Fatalf("%s: not a line of a row: %q", name, l)
		}
	}
	return r
}

type movedWorkClockFx struct {
	*movedReviewAgentRig
	head string
}

func movedWorkClockNew(t *testing.T, bin string) *movedWorkClockFx {
	t.Helper()
	f := &movedWorkClockFx{movedReviewAgentRig: &movedReviewAgentRig{movedAgentsRig: movedAgentsNew(t, bin, "merge = agent\n", "sonnet"), hub: movedMergeGatesNew(t)}}
	lists, err := agentenv.Load()
	tellMust(t, err)
	keep := slices.Concat(lists.AgentEnv, lists.HerdrPaneEnv, []string{"HERDR_ENV", "PWD", "TZ", "MOVED_AGENTS_ROOT", "GIT_CONFIG_NOSYSTEM", runMainEnv, "SWARMDEV_BIN"})
	f.env = slices.DeleteFunc(f.env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return !slices.Contains(keep, name) && !slices.ContainsFunc(lists.AgentPrefixes, func(p string) bool { return strings.HasPrefix(name, p) })
	})
	f.env = append(f.env, "PATH="+f.root+"/hub:"+bin+":"+os.Getenv("PATH"), "R="+f.root, "P="+f.proj, "W="+f.wt, "PR="+movedMergeGatesURL, "S="+watchTestSwarm(t),
		"SWARM_NOTIFY=off", "SWARM_CLOSE_IDLE_POLL=0.1", "SWARM_LATEST_URL=http://127.0.0.1:1/",
		"SWARM_ESCALATE_MODEL=opus", "SWARM_META=", "SWARM_ROWS=", "SWARM_FINDING_REVIEWERS=codex lead", // for _outcomes-rows and _outcomes-join
		mergePollVar+"=0", mergeReadWaitVar+"=0", mergeGraceVar+"=0", mergeCISecondsVar+"=60")
	_, sock := movedWaitServe(t, func(*movedWaitServer, string, int) {})
	f.env = append(f.env, "SOCK="+sock, "GIT_CONFIG_GLOBAL="+f.root+"/gitconfig")
	f.head = f.sh(movedWorkClockProject)
	f.env = append(f.env, "HEAD="+f.head)
	real, err := os.ReadFile(f.hub.bin + "/gh")
	tellMust(t, err)
	writeExecutable(t, f.root+"/hub/real", string(real))
	writeExecutable(t, f.root+"/hub/gh", movedWorkClockGh)
	writeExecutable(t, f.root+"/hub/codex", "#!/bin/sh\necho 'review: the change holds'\n")
	f.hub.set("state.8", "OPEN", "gq", "4999 2099-01-01T00:00:00Z", "head", f.head, f.head+".checks", movedMergeGatesGreen, "workflows."+f.head, "[]")
	return f
}

// run runs script in dir as agent as, and gives its exit code and its output once every process it started
// has ended.
func (f *movedWorkClockFx) run(as, dir, script string) (int, string) {
	f.t.Helper()
	name, pane, _ := strings.Cut(as, " ")
	held, hold, err := os.Pipe()
	tellMust(f.t, err)
	defer func() { _ = held.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), movedWorkClockEnd)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", script)
	cmd.SysProcAttr, cmd.WaitDelay = &syscall.SysProcAttr{Setpgid: true}, time.Second
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir, cmd.ExtraFiles = dir, []*os.File{hold}
	cmd.Env = append(slices.Clone(f.env), "PWD="+dir, "HERDR_PANE_ID="+pane, agentenv.SwarmAgent+"="+name)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	_ = hold.Close()
	if ctx.Err() != nil {
		f.t.Fatalf("%q still ran after %s: %s", script, movedWorkClockEnd, out.String())
	}
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		f.t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(movedWorkClockEnd))
	if _, err := io.Copy(io.Discard, held); err != nil {
		f.t.Errorf("a process that %q started still runs %s after it ended: %v", script, movedWorkClockEnd, err)
	}
	return cmd.ProcessState.ExitCode(), out.String()
}

// logged reports whether a line of added is want: a command, its target and how its outcome starts, with the
// fixture's variables in it.
func (f *movedWorkClockFx) logged(added, want string) bool {
	want = os.Expand(want, func(name string) string {
		for _, kv := range slices.Backward(f.env) {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v
			}
		}
		return ""
	})
	for l := range strings.Lines(added) {
		if c := strings.Split(l, "\t"); len(c) > 4 && strings.HasPrefix(c[1]+" "+c[2]+" "+c[4], want) {
			return true
		}
	}
	return false
}

var movedWorkClockLast = regexp.MustCompile(`\((\S+Z), ([^,)]+)\)`)

// last is the time and the event of item's last movement, as work prints them with every read made.
func (f *movedWorkClockFx) last(item string) (time.Time, string) {
	f.t.Helper()
	code, out := f.run("lead w:me", f.proj, `bash "$S" work`)
	for l := range strings.Lines(out) {
		m := movedWorkClockLast.FindStringSubmatch(l)
		if code != 0 || m == nil || !strings.HasPrefix(l, "  "+item+": ") || strings.Contains(l, "not read") {
			continue
		}
		at, err := time.Parse(time.RFC3339, m[1])
		tellMust(f.t, err)
		return at, m[2]
	}
	f.t.Fatalf("work exited %d with no last movement for %s, or with a read it could not make:\n%s", code, item, out)
	return time.Time{}, ""
}

func TestMovedWorkClock(t *testing.T) {
	names := commandsNames(entries)
	files, err := os.ReadDir(movedWorkClockRows)
	tellMust(t, err)
	for _, e := range files {
		if !slices.Contains(names, e.Name()) {
			t.Errorf("%s/%s names no entry", movedWorkClockRows, e.Name())
		}
	}
	bin, slots := movedAgentsBin(t), make(chan struct{}, movedWorkClockAtOnce)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			if _, err := os.Stat(filepath.Join(movedWorkClockRows, name)); err != nil {
				t.Fatalf("no row: say in %s/%s how %s runs on story s and whether it moves it", movedWorkClockRows, name, name)
			}
			movedWorkClockCheck(t, bin, name, movedWorkClockRead(t, name))
		})
	}
}

// movedWorkClockCheck runs one row. It goes red when the command did not run on the fixture (its exit, its line in
// events.tsv or its words say so), and when the last movement afterwards is not what the row says.
func movedWorkClockCheck(t *testing.T, bin, name string, row movedWorkClockRow) {
	unlogged := slices.Contains(movedWorkClockNoLog, name)
	logged := !unlogged && !isReadOnly(store.Files{}, tellRepo(t), name)
	switch {
	case row.exit == "" || row.moves == "":
		t.Fatal("the row needs an exit: and a moves: line")
	case logged && row.logs == "" && row.refused == "":
		t.Fatalf("%s is logged, so its row needs a logs: line with the events.tsv line it adds", name)
	case unlogged && len(row.says) == 0:
		t.Fatalf("nothing logs %s, so its row needs a says: line", name)
	}
	f := movedWorkClockNew(t, bin)
	if len(row.before) > 0 {
		f.sh(strings.Join(row.before, "\n"))
	}
	wasAt, was := f.last(row.item)
	log, dir := f.read("proj/.swarm/events.tsv"), f.wt
	if !strings.HasPrefix(row.as, "s ") {
		dir = f.proj
	}
	code, out := f.run(row.as, dir, `exec bash "$S" `+name+" "+row.args)
	if strconv.Itoa(code) != row.exit || code == exitUsage {
		t.Fatalf("exit %d, want %s and never the usage exit, %d:\n%s", code, row.exit, exitUsage, out)
	}
	if row.refused != "" && (code == 0 || !strings.Contains(out, row.refused)) {
		t.Errorf("exit %d with no refusal %q:\n%s", code, row.refused, out)
	}
	for _, say := range row.says {
		if !strings.Contains(out, say) {
			t.Errorf("it did not say %q:\n%s", say, out)
		}
	}
	if added := strings.TrimPrefix(f.read("proj/.swarm/events.tsv"), log); row.logs != "" && !f.logged(added, row.logs) {
		t.Errorf("events.tsv has no new line %q, so nothing shows that it ran; new lines:\n%s%s", row.logs, added, out)
	}
	isAt, is := f.last(row.item)
	back, falls := strings.CutPrefix(row.moves, movedWorkClockBack)
	switch {
	case row.moves == movedWorkClockUnchanged:
		if !isAt.Equal(wasAt) || is != was {
			t.Errorf("it moved the last movement of %s from %s, %s, to %s, %s", row.item, movedWorkClockTime(wasAt), was, movedWorkClockTime(isAt), is)
		}
	case falls:
		if !isAt.Before(wasAt) || is != back {
			t.Errorf("the last movement of %s went from %s, %s, to %s, %s; want it back to an older %s", row.item, movedWorkClockTime(wasAt), was, movedWorkClockTime(isAt), is, back)
		}
	case !slices.Contains(movedWorkClockMoves, row.moves):
		t.Errorf("moves: %s is no movement a command makes (%s)", row.moves, strings.Join(movedWorkClockMoves, ", "))
	case !isAt.After(wasAt) || is != row.moves:
		t.Errorf("the last movement of %s went from %s, %s, to %s, %s; want a newer %s", row.item, movedWorkClockTime(wasAt), was, movedWorkClockTime(isAt), is, row.moves)
	}
}

func movedWorkClockTime(at time.Time) string { return at.Format(time.RFC3339) }
