package main

// These tests run wait --lead's polls in-process (leadWaitRun) over lead_wait_test.go's stub project, with
// gh, herdr, ps and claude stubs whose answers are files under the fixture's root. They hold what
// lead_ps_bounds, pid_lock_mixed, unsent_brief, wait_lead_heads, unmerged_conflict and stuck_work_watch
// held as bash tests under tests/. Each check's name says the rule, and its failure prints what the poll
// said. A poll reads the queue once (timeout 0) unless a test says otherwise.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadwait"
)

// movedLeadQueueGh is gh. repo view names the owner/repo its URL holds, failing while repo.fail exists. The
// open-PR list is prs.<repo>.json, else none: it fails while pr-list.fail exists and hangs while
// pr-list.hang does. A PR's head is the file head, else leadWaitTestHead, and pr view fails while view.fail
// exists. No review thread is open. A head's check runs are <sha>.checks, else one passed run, their read hanging
// while checks.hang exists, its statuses <sha>.status, else none, and its workflow runs <sha>.runs, else none. No PR has a merge ref, and no head a workflow file. A branch exists, with
// the head base.<branch>, while that file does; a fix-main run reads base.<branch>.run first. The default
// branch is the file default, and a base's rules the file rules, whose read fails without it. Each call is
// logged to gh.log.
const movedLeadQueueGh = `#!/bin/sh
R="$LEADWAIT_ROOT"
echo "$*" >> "$R/gh.log"
for a in "$@"; do path="$a"; done
head="$(cat "$R/head" 2>/dev/null || echo ` + leadWaitTestHead + `)"
case "$1 $2" in
  "repo view") [ ! -e "$R/repo.fail" ] || exit 1; n="${3%.git}"; echo "${n#*github.com?}" ;;
  "pr list") case "$*" in *"--json url,headRefName,headRefOid,"*) ;; *) echo '[]'; exit 0 ;; esac
             [ ! -e "$R/pr-list.fail" ] || exit 1
             [ ! -e "$R/pr-list.hang" ] || exec /bin/sleep 60
             cat "$R/prs.${4#*/}.json" 2>/dev/null || echo '[]' ;;
  "pr view") [ ! -e "$R/view.fail" ] || exit 1; echo "$head OPEN main 1" ;;
  "run view") case "$*" in *--log-failed*) printf 'test\tstep\t2026-10-29T00:00:00.0000000Z FAIL TestRed\n' ;; *) echo completed ;; esac ;;
  api*) sha="${path#*/commits/}"; sha="${sha%%/*}"
    case "$*" in
      *reviewThreads*) echo '{"data":{"repository":{"pullRequest":{"headRefOid":"'"$head"'","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}' ;;
      *check-runs*) [ ! -e "$R/checks.hang" ] || exec /bin/sleep 60
        cat "$R/$sha.checks" 2>/dev/null || echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"}]}' ;;
      */status*) cat "$R/$sha.status" 2>/dev/null || echo '{"total_count":0,"statuses":[]}' ;;
      */git/matching-refs/heads/*) b="${path#*/matching-refs/heads/}"; [ ! -e "$R/base.$b" ] || echo "refs/heads/$b" ;;
      *"--jq .default_branch"*) cat "$R/default" ;;
      *"--jq .sha "*/commits/*) if [ -n "${SWARM_FIX_MAIN_LOG_SECONDS:-}" ] && [ -e "$R/base.$sha.run" ]; then cat "$R/base.$sha.run"; else cat "$R/base.$sha"; fi ;;
      */commits/refs/pull/*) echo 'gh: No commit found for SHA (HTTP 422)' >&2; exit 1 ;;
      *"contents/.github/workflows?ref="*) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
      */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
      */compare/main...*) echo '{"files":[{"filename":"bin/x","status":"modified"}]}' ;;
      */compare/*) echo '{"behind_by":0}' ;;
      */actions/runs*) s="${path#*head_sha=}"; cat "$R/${s%%&*}.runs" 2>/dev/null || echo '{"total_count":0,"workflow_runs":[]}' ;;
      */rules/branches/*) cat "$R/rules" ;;
      */protection) echo 'Branch not protected (HTTP 404)' >&2; exit 1 ;;
      *) echo "stub: gh $*" >&2; exit 1 ;;
    esac ;;
  *) echo "stub: gh $*" >&2; exit 1 ;;
esac
`

// movedLeadQueueHerdr is herdr. Its agent list is the file agents, else none; it fails while list.fail
// exists, and hangs while list.hang does, its pid in list.hung. A read of pane <p> prints pane.<p>; it fails
// without it, or once while read.fail exists, and waits first while hang.<p> does. It adds read.ev to
// events.tsv and read.ps to ps, once each: a tell that logged its line, or started, while the pane was read.
// send-keys fails once while keys.fail exists. A pane's process info is the file pi. Each call is logged to
// herdr.log.
const movedLeadQueueHerdr = `#!/bin/sh
R="$LEADWAIT_ROOT"
echo "$*" >> "$R/herdr.log"
case "$1 $2" in
  "agent list") [ ! -e "$R/list.fail" ] || exit 1
                [ ! -e "$R/list.hang" ] || { echo $$ > "$R/list.hung"; exec /bin/sleep 60; }
                cat "$R/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  "agent read") if [ -e "$R/read.fail" ]; then rm "$R/read.fail"; exit 1; fi
                if [ -e "$R/read.ev" ]; then cat "$R/read.ev" >> "$R/proj/.swarm/events.tsv"; rm "$R/read.ev"; fi
                if [ -e "$R/read.ps" ]; then cat "$R/read.ps" >> "$R/ps"; rm "$R/read.ps"; fi
                [ ! -e "$R/hang.$3" ] || exec /bin/sleep "$(cat "$R/hang.$3")"
                cat "$R/pane.$3" 2>/dev/null ;;
  "pane send-keys") if [ -e "$R/keys.fail" ]; then rm "$R/keys.fail"; exit 1; fi ;;
  "--version ") echo "herdr 0.9.5" ;;
  "pane process-info") cat "$R/pi" 2>/dev/null || echo '{"result":{}}' ;;
  *) echo '{"result":{}}' ;;
esac
`

// movedLeadQueuePs is ps: the lines of the file ps, "<pid> <command>" each, and the real fix-main and wait
// --lead runs, so no other process on the machine reaches a poll. It fails while ps.fail exists, and a read of
// the columns ps.hang names hangs, once logged to ps.cut. Each call is logged to ps-calls.log.
const movedLeadQueuePs = `#!/bin/sh
R="$LEADWAIT_ROOT"
echo "$*" >> "$R/ps-calls.log"
[ ! -e "$R/ps.fail" ] || exit 1
if [ "$(cat "$R/ps.hang" 2>/dev/null)" = "$*" ]; then echo "$*" >> "$R/ps.cut"; exec /bin/sleep 60; fi
case "$*" in
  "-A -ww -o command=") sed 's/^[0-9]* //' "$R/ps" 2>/dev/null; exit 0 ;;
  "-A -ww -o pid=,command=") cat "$R/ps" 2>/dev/null; /bin/ps "$@" | grep -F -e 'swarm.sh _fix-main ' -e 'swarm.sh wait --lead'; exit 0 ;;
esac
exec /bin/ps "$@"
`

// movedLeadQueueClaude is claude: its agent list is the file claude.json, else none.
const movedLeadQueueClaude = `#!/bin/sh
[ "$*" = "agents --json" ] || exit 1
cat "$LEADWAIT_ROOT/claude.json" 2>/dev/null || echo '[]'
`

// movedLeadQueueSession is the session every fixture agent has on record, whose log is under sessionLog.
const movedLeadQueueSession = "11111111-2222-3333-4444-555555555555"

// movedLeadQueue is one project and what its last poll said: stdout then stderr, and its exit code.
type movedLeadQueue struct {
	*leadWaitTestFix
	t    *testing.T
	env  []string // settings and variables every poll gets
	out  string
	code int

	lockQuick bool // the pid file's waits, 50 pauses each, do not pause
	promptOff bool // the prompt: pass, which reads ps itself for 10 s, is left out
}

// movedLeadQueueLockMax is how long a poll may try for the pid file: a takeover's own waits come to 15 s.
const movedLeadQueueLockMax = time.Minute

// movedLeadQueueBin is a folder of the stubs, made once for the package's run, as macOS checks each new
// program for seconds the first time it runs. It sits beside the test binary, in the folder go test removes.
var movedLeadQueueBin = sync.OnceValues(func() (string, error) {
	bin, err := os.MkdirTemp(filepath.Dir(os.Args[0]), "moved-lead-queue-")
	if err != nil {
		return "", err
	}
	for name, body := range map[string]string{"gh": movedLeadQueueGh, "herdr": movedLeadQueueHerdr, "ps": movedLeadQueuePs, "claude": movedLeadQueueClaude} {
		syscall.ForkLock.RLock() // as writeExecutable holds it
		err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755)
		syscall.ForkLock.RUnlock()
		if err != nil {
			return "", err
		}
	}
	return bin, nil
})

// movedLeadQueueNew is a project whose board is empty and whose lead has read an empty queue, inside herdr, with
// cfg's `key=value` settings.
func movedLeadQueueNew(t *testing.T, cfg ...string) *movedLeadQueue {
	t.Helper()
	bin, err := movedLeadQueueBin()
	if err != nil {
		t.Fatal(err)
	}
	m := &movedLeadQueue{leadWaitTestFix: newLeadWaitTestFix(t), t: t, env: []string{"HERDR_ENV=1", "PATH=" + bin + ":/usr/bin:/bin",
		// swarm.sh's own start times (internal/framefields), which say how long before its line a delivery began.
		frameEnvPromptTimeoutMs + "=60000", frameEnvSlowPromptTimeoutMs + "=300000", frameEnvEnvReadyMs + "=60000", frameEnvHerdrStartMs + "=60000",
		frameEnvBoardPaths + "=docs/stories/\ndocs/epics/"}}
	for _, kv := range cfg {
		m.env = append(m.env, envCfgPrefix+kv)
	}
	m.put(".swarm/lead/seen", "")
	m.put(".swarm/state/tab", "")
	return m
}

// movedLeadQueueLocal is movedLeadQueueNew with no origin, so no poll reads GitHub.
func movedLeadQueueLocal(t *testing.T, cfg ...string) *movedLeadQueue {
	t.Helper()
	m := movedLeadQueueNew(t, cfg...)
	m.put(".git/config", "[core]\n\trepositoryformatversion = 0\n\tbare = false\n")
	return m
}

// commands makes the stub project's swarm.sh run this test binary as the command, which reads its settings,
// cfg's, from the project's config.
func (m *movedLeadQueue) commands(cfg ...string) {
	m.t.Helper()
	m.put(".claude/swarm/config", strings.ReplaceAll(strings.Join(cfg, "\n"), "=", " = ")+"\n")
	writeExecutable(m.t, filepath.Join(m.home, "bin", "swarm.sh"), "#!/bin/bash\nunset ${!SWARMDEV_*}\nexport "+envHome+"='"+m.home+"' "+runMainEnv+
		"=1\nexec -a swarm.sh '"+os.Args[0]+"' \"$@\"\n")
}

// poll runs wait --lead 0 with extra, names of the frame's or variables, set for this poll alone.
func (m *movedLeadQueue) poll(extra ...string) {
	m.t.Helper()
	m.polls(1, extra...)
}

// polls runs one wait --lead for n polls, ending it with a TERM as poll n reads the queue; one poll is wait
// --lead 0.
func (m *movedLeadQueue) polls(n int, extra ...string) {
	m.t.Helper()
	m.pollsWith(n, nil, extra...)
}

// pollsWith is polls with wrap, when it is there, changing the run's steps first.
func (m *movedLeadQueue) pollsWith(n int, wrap func(*leadwait.Deps), extra ...string) {
	m.t.Helper()
	all := append(slices.Clone(m.env), extra...)
	for _, kv := range all {
		if k, v, _ := strings.Cut(kv, "="); !strings.HasPrefix(k, "SWARMDEV_") {
			old, had := os.LookupEnv(k)
			m.t.Setenv(k, v) // the test's end puts back what was there before its first poll
			defer func() {
				if !had {
					_ = os.Unsetenv(k)
				} else {
					_ = os.Setenv(k, old)
				}
			}()
		}
	}
	sigs := make(chan leadwait.Signal, 1)
	w, d, out, errs := m.deps(m.t, sigs, all...)
	m.t.Setenv("HERDR_PANE_ID", "w:lead")
	m.t.Setenv(promptLinesBedrock, "")
	holder, end := w.pid.Command, time.Now().Add(movedLeadQueueLockMax)
	w.pid.Command = func(pid int) (string, error) {
		if time.Now().After(end) {
			m.t.Fatal("FAIL the run takes the pid file or gives it up, and does not try for ever")
		}
		return holder(pid)
	}
	if m.lockQuick {
		w.pid.Sleep = func(time.Duration) {}
	}
	if m.promptOff {
		d.Prompt = func(leadwait.Reads, *leadwait.Procs) string { return "" }
	}
	if wrap != nil {
		wrap(&d)
	}
	s := w.env.settings
	s.Timeout, s.UsageWarn = "0", w.c.frame.setting(leadWaitUsageKey)
	if n > 1 {
		s.Timeout = "120000"
		queue, at := d.Queue, 0
		d.Queue = func(prsAt int64) (string, int) {
			if at++; at == n {
				sigs <- leadwait.SigTERM
			}
			return queue(prsAt)
		}
	}
	m.code = leadwait.Run(s, d)
	w.sleepsEnd()
	m.out = out.String() + errs.String()
}

// check fails the test, naming the rule and what the last poll said, when ok is false.
func (m *movedLeadQueue) check(rule string, ok bool) {
	m.t.Helper()
	if !ok {
		m.t.Errorf("FAIL %s\nthe poll: exit %d, said %q", rule, m.code, m.out)
	}
}

// is checks got against want.
func (m *movedLeadQueue) is(rule string, got, want any) {
	m.t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		m.t.Errorf("FAIL %s\n got %q\nwant %q\nthe poll: exit %d, said %q", rule, g, w, m.code, m.out)
	}
}

// says checks the last poll's exit code and all it printed.
func (m *movedLeadQueue) says(rule string, code int, lines ...string) {
	m.t.Helper()
	want := ""
	if len(lines) > 0 {
		want = strings.Join(lines, "\n") + "\n"
	}
	m.is(rule, fmt.Sprintf("%d %s", m.code, m.out), fmt.Sprintf("%d %s", code, want))
}

// silent checks that the last poll printed nothing and woke no one.
func (m *movedLeadQueue) silent(rule string) { m.t.Helper(); m.says(rule, 1) }

// has is whether line is one whole line of text.
func movedLeadQueueHas(text, line string) bool {
	return slices.Contains(strings.Split(text, "\n"), line)
}

// put makes rel under the project hold text.
func (m *movedLeadQueue) put(rel, text string) { m.t.Helper(); nextTestWrite(m.t, m.path(rel), text) }

// set makes rel under the fixture's root, a stub's answer or lever, hold text.
func (m *movedLeadQueue) set(rel, text string) { m.t.Helper(); m.write(m.t, rel, text) }

// unset removes rels from the fixture's root.
func (m *movedLeadQueue) unset(rels ...string) {
	m.t.Helper()
	for _, rel := range rels {
		if err := os.RemoveAll(filepath.Join(m.root, rel)); err != nil {
			m.t.Fatal(err)
		}
	}
}

// add appends text to rel under the project.
func (m *movedLeadQueue) add(rel, text string) { m.t.Helper(); m.put(rel, m.read(rel)+text) }

// there is whether rel is in the project.
func (m *movedLeadQueue) there(rel string) bool { _, err := os.Lstat(m.path(rel)); return err == nil }

// logged is how many lines of the stub's log name start with text; relog empties the log.
func (m *movedLeadQueue) logged(name, text string) int {
	return strings.Count("\n"+leadWaitTestLog(m.root, name+".log"), "\n"+text)
}
func (m *movedLeadQueue) relog(name string) { m.t.Helper(); m.unset(name + ".log") }

// item writes a story file of these front matter lines.
func (m *movedLeadQueue) item(slug string, lines ...string) {
	m.t.Helper()
	m.put("docs/stories/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
}

// movedLeadQueueAgo is the time ago before now, as events.tsv writes it.
func movedLeadQueueAgo(ago time.Duration) string {
	return clock.Real().Add(-ago).UTC().Format("2006-01-02T15:04:05Z")
}

// event logs command for target that long ago, its outcome ok or the one given.
func (m *movedLeadQueue) event(command, target string, ago time.Duration, outcome ...string) {
	m.t.Helper()
	m.add(".swarm/events.tsv", movedLeadQueueAgo(ago)+"\t"+command+"\t"+target+"\t-\t"+append(outcome, "ok")[0]+"\n")
}

// events is how many lines events.tsv has for command and target.
func (m *movedLeadQueue) events(command, target string) int {
	return strings.Count(m.read(".swarm/events.tsv"), "\t"+command+"\t"+target+"\t")
}

// listed makes herdr list each `<name>:<status>`, the nth in pane w:p<n>, which this project opened.
func (m *movedLeadQueue) listed(agents ...string) {
	m.t.Helper()
	var list, panes []string
	for i, a := range agents {
		name, status, _ := strings.Cut(a, ":")
		pane := "w:p" + strconv.Itoa(i+1)
		list = append(list, fmt.Sprintf(`{"name":%q,"agent_status":%q,"pane_id":%q}`, name, status, pane))
		panes = append(panes, pane+" "+name+"\n")
	}
	m.set("agents", `{"result":{"agents":[`+strings.Join(list, ",")+`]}}`)
	m.put(".swarm/state/tab", strings.Join(panes, ""))
}

// recorded puts name's session on record in agents.tsv, with role.
func (m *movedLeadQueue) recorded(role, name, session string) {
	m.t.Helper()
	m.add(".swarm/agents.tsv", "2026-10-26\t"+role+"\t"+name+"\tclaude\topus\thigh\t"+session+"\n")
}

// sessionLog writes session's log.
func (m *movedLeadQueue) sessionLog(session, text string) {
	m.t.Helper()
	m.set("claude/proj/"+session+".jsonl", text)
}
