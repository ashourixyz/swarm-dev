package main

// swarm.sh close, and the close of an epic's agents at its finish. Each case runs this test binary
// as the command swarm.sh starts (movedClose.run), in a project of its own over real git and stubs of herdr,
// gh and claude, so what each case holds is the wiring from the command to herdr, git, gh and the board. The
// rules themselves have their own tests in internal/closeagent, closepanes, closebuild, clearbuild, unpushed,
// leadblock, reset and next.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// movedCloseHerdr answers each list from the <kind>.json beside it, logs each close and rename, and fails a
// call <kind> <verb> while fail-<kind>-<verb> is there. A case that needs more puts it in hook, which it runs first.
const movedCloseHerdr = `#!/bin/sh
cd "$MOVED_CLOSE_STUB" || exit 9
[ ! -e "fail-$1-$2" ] || exit 1
[ ! -e hook ] || . ./hook
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab list"|"pane list"|"agent list") cat "$1.json" ;;
  "tab close"|"pane close") echo "$3" >> closed ;;
  "agent rename") echo "$3 $4" >> renamed ;;
esac
`

// movedCloseGh logs each call and answers a PR list from prs.json, an open one from the open heads, and a PR
// view from pr-<n>. fail-gh fails every call but a Finish PR's list, which a conductor's close reads first. A
// case that needs more puts it in gh-hook, which it runs first.
const movedCloseGh = `#!/bin/sh
cd "$MOVED_CLOSE_STUB" || exit 9
echo "$*" >> gh.log
[ ! -e gh-hook ] || . ./gh-hook
case "$*" in *"--head board/finish-"*) ;; *) [ ! -e fail-gh ] || exit 1 ;; esac
case "$1 $2 $*" in
  "pr list "*"--state open"*) cat heads ;;
  "pr list "*) cat prs.json ;;
  "pr view "*) cat "pr-${3##*/}" ;;
esac
`

// movedCloseClaude logs each call and lists claude.json's sessions, failing while it is gone.
const movedCloseClaude = `#!/bin/sh
cd "$MOVED_CLOSE_STUB" || exit 9
[ "$1" != --version ] || { echo "2.1.296 (Claude Code)"; exit 0; }
echo "$*" >> claude.log
cat claude.json
`

// movedCloseTabs is herdr's tabs, <id> <label>: two share the label scope-x.
const movedCloseTabs = "w:t1 scope-x,w:t2 scope-x,w:t3 other,w:t4 _epic,w:t5 epic,w:t6 epic-x,w:t7 ce,w:t8 ce-2,w:t10 ce-foo"

const movedCloseURL = "https://github.com/o/proj/pull/"

// movedClose is one case's world: the project, its origin beside it, and what the stubs answer.
type movedClose struct {
	*testing.T
	root, proj, stub string
	env              []string
	tabs             string
	agents           []string // herdr's agents, "<name, or -> <pane> <status>"
	panes            []string // herdr's panes, "<pane> <tab>"
	prs              string   // gh's list of every PR
	herdr            bool     // mergeOrReview runs inside herdr
	out              string   // what the last run printed, ROOT for the root and DATE for a date
}

// movedCloseCase is one case.
type movedCloseCase struct {
	name string
	run  func(f *movedClose)
}

// movedCloseRun runs each case in parallel, in a copy of one project whose main is pushed.
func movedCloseRun(t *testing.T, cases []movedCloseCase) {
	t.Parallel()
	bin, tmpl := t.TempDir(), t.TempDir()
	for name, body := range map[string]string{"herdr": movedCloseHerdr, "gh": movedCloseGh, "claude": movedCloseClaude} {
		writeExecutable(t, filepath.Join(bin, name), body)
	}
	home, err := filepath.Abs("../..")
	movedCloseMust(t, err)
	f := &movedClose{T: t, root: tmpl, proj: tmpl + "/proj"}
	f.git(tmpl, "init", "-q", "--template=", "--bare", "-b", "main", "origin.git")
	f.git(tmpl, "init", "-q", "--template=", "-b", "main", "proj")
	f.git(f.proj, "commit", "-q", "--allow-empty", "-m", "init")
	f.git(f.proj, "push", "-q", "../origin.git", "main")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, err := filepath.EvalSymlinks(t.TempDir())
			movedCloseMust(t, err)
			f := &movedClose{T: t, root: root, proj: root + "/proj", stub: root + "/stub", tabs: movedCloseTabs, prs: "[]"}
			movedCloseMust(t, os.CopyFS(root, os.DirFS(tmpl)))
			f.git(f.proj, "remote", "add", "origin", root+"/origin.git")
			f.write(f.stub+"/claude.json", "[]")
			for _, d := range []string{"/proj/docs/stories", "/proj/.swarm/state", "/home", "/tmp"} {
				movedCloseMust(t, os.MkdirAll(root+d, 0o755))
			}
			f.env = append(slices.Clone(movedCloseGitEnv), "PATH="+bin+":"+os.Getenv("PATH"), "HOME="+root+"/home", "TMPDIR="+root+"/tmp",
				"CLAUDE_CONFIG_DIR="+root+"/claude", "MOVED_CLOSE_STUB="+f.stub, "HERDR_ENV=1", "HERDR_PANE_ID=w:me",
				"HERDR_WORKSPACE_ID=w", envSwarmProject+"="+f.proj, envHome+"="+home, "SWARMDEV_BIN="+os.Args[0], runMainEnv+"=1",
				envDispatched+"=1", tellWakeVar+"=0", mainWorkflowCacheVar+"=", ghEnvSharedCache+"=", "GORACE=atexit_sleep_ms=0")
			c.run(f)
		})
	}
}

// movedCloseGitEnv keeps the user's git config, and so their signing key, out of every git call.
var movedCloseGitEnv = []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t",
	"GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}

func movedCloseMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// git runs git in dir and gives what it printed.
func (f *movedClose) git(dir string, args ...string) string {
	f.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), movedCloseGitEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// write makes path hold text, its folder too.
func (f *movedClose) write(path, text string) {
	f.Helper()
	movedCloseMust(f.T, os.MkdirAll(filepath.Dir(path), 0o755))
	movedCloseMust(f.T, os.WriteFile(path, []byte(text), 0o644))
}

// read is what path holds, "" when it is not there.
func (f *movedClose) read(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// add appends a line to path.
func (f *movedClose) add(path, line string) { f.write(path, f.read(path)+line+"\n") }

// eq fails the case, going on, when got is not want.
func (f *movedClose) eq(want, got string) {
	f.Helper()
	if got != want {
		f.Errorf("got  %q\nwant %q\nthe run printed:\n%s", got, want, f.out)
	}
}

// says fails the case, going on, unless the last run printed each want once.
func (f *movedClose) says(want ...string) {
	f.Helper()
	for _, w := range want {
		if n := strings.Count(f.out, w); n != 1 {
			f.Errorf("printed %q %d times; want once in:\n%s", w, n, f.out)
		}
	}
}

// silent fails the case, going on, when the last run printed any of these.
func (f *movedClose) silent(not ...string) {
	f.Helper()
	for _, n := range not {
		if strings.Contains(f.out, n) {
			f.Errorf("printed %q; want none in:\n%s", n, f.out)
		}
	}
}

// movedCloseDate is a date, which a kept: line and a retirement carry.
var movedCloseDate = regexp.MustCompile(`20\d\d-\d\d-\d\d`)

// list is herdr's JSON list of kind: each row's fields under keys, a - left out.
func (f *movedClose) list(kind string, rows []string, keys ...string) {
	f.Helper()
	items := []map[string]string{}
	for _, row := range rows {
		item := map[string]string{}
		for i, v := range strings.Fields(row) {
			if v != "-" {
				item[keys[i]] = v
			}
		}
		items = append(items, item)
	}
	b, err := json.Marshal(map[string]any{"result": map[string]any{kind + "s": items}})
	movedCloseMust(f.T, err)
	f.write(f.stub+"/"+kind+".json", string(b))
}

// run runs swarm.sh's command args, more variables after the world's own, keeps what it printed in f.out and
// gives its exit code. Every process it started has ended (tellRunMain).
func (f *movedClose) run(more []string, args ...string) int {
	f.Helper()
	f.list("tab", strings.Split(f.tabs, ","), "tab_id", "label")
	f.list("pane", f.panes, "pane_id", "tab_id")
	f.list("agent", f.agents, "name", "pane_id", "agent_status")
	var prs []struct{ State, HeadRefName string }
	heads := ""
	if json.Unmarshal([]byte(f.prs), &prs) == nil {
		for _, p := range prs {
			if p.State == "OPEN" && p.HeadRefName != "" {
				heads += p.HeadRefName + "\n"
			}
		}
	}
	f.write(f.stub+"/prs.json", f.prs)
	f.write(f.stub+"/heads", heads)
	d, _ := tellRunMain(f.T, slices.Concat(f.env, more), args...)
	f.out = f.plain(d.stdout + d.stderr)
	return d.code
}

// plain is text with the case's root as ROOT, a date as DATE and a PR's URL as #<n>.
func (f *movedClose) plain(text string) string {
	return movedCloseDate.ReplaceAllString(strings.NewReplacer(f.root, "ROOT", movedCloseURL, "#").Replace(text), "DATE")
}

// close runs close and wants the exit code.
func (f *movedClose) close(code int, args ...string) {
	f.Helper()
	if got := f.run(nil, append([]string{"close"}, args...)...); got != code {
		f.Errorf("close %q exited %d; want %d:\n%s", args, got, code, f.out)
	}
}

// fail makes the stubs' call fail, or answer again: gh, or herdr's <kind>-<verb>.
func (f *movedClose) fail(call string, on bool) {
	if !on {
		movedCloseMust(f.T, os.Remove(f.stub+"/fail-"+call))
		return
	}
	f.write(f.stub+"/fail-"+call, "")
}

// record puts lines in tab label's record.
func (f *movedClose) record(label string, lines ...string) {
	f.write(f.proj+"/.swarm/state/"+label, strings.Join(lines, "\n")+"\n")
}

// recorded is tab label's record, its lines joined by a comma, "gone" with none.
func (f *movedClose) recorded(label string) string {
	b, err := os.ReadFile(f.proj + "/.swarm/state/" + label)
	if err != nil {
		return "gone"
	}
	return strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", ",")
}

// closed is the tabs and panes herdr was asked to close, in order.
func (f *movedClose) closed() string {
	return strings.Join(strings.Fields(f.read(f.stub+"/closed")), " ")
}

// built adds name's agents.tsv line, its role and its session sess-<name>.
func (f *movedClose) built(name, role string) {
	f.add(f.proj+"/.swarm/agents.tsv", fmt.Sprintf("2026-10-15\t%s\t%s\tclaude\topus\thigh\tsess-%s", role, name, name))
}

// item puts story slug on the board with front matter fm.
func (f *movedClose) item(slug string, fm ...string) {
	f.Helper()
	f.write(f.proj+"/docs/stories/"+slug+".md", "---\n"+strings.Join(fm, "\n")+"\n---\n\n# "+slug+"\n")
}

// fm is the story's value of key, as the board's reader gives it.
func (f *movedClose) fm(slug, key string) string {
	f.Helper()
	r := frontmatter.Reader{Store: store.Files{}, Board: f.proj + "/docs", ProjectDir: f.proj}
	v, _, err := r.GetFM(f.proj+"/docs/stories/"+slug+".md", key)
	movedCloseMust(f.T, err)
	return f.plain(strings.TrimSpace(string(v)))
}

// pane puts agent name, with status, in pane of herdr's tab, no agent for a status of "".
func (f *movedClose) pane(name, pane, tab, status string) {
	if status != "" {
		f.agents = append(f.agents, name+" "+pane+" "+status)
	}
	f.panes = append(f.panes, pane+" "+tab)
}

// events is each events.tsv line of command on target, as its outcome and fields without version=.
func (f *movedClose) events(command, target string) string {
	var lines []string
	for l := range strings.Lines(f.read(f.proj + "/.swarm/events.tsv")) {
		if c := strings.Split(strings.TrimSuffix(l, "\n"), "\t"); c[1] == command && c[2] == target {
			lines = append(lines, tellVersion.ReplaceAllString(c[4], ""))
		}
	}
	return f.plain(strings.Join(lines, "|"))
}

// archives is each archived session, "<agent and session> <mode>".
func (f *movedClose) archives() string {
	var got []string
	paths, _ := filepath.Glob(f.proj + "/.swarm/sessions/*")
	for _, p := range paths {
		st, err := os.Stat(p)
		movedCloseMust(f.T, err)
		got = append(got, movedCloseDate.ReplaceAllString(filepath.Base(p), "DATE")+" "+st.Mode().String())
	}
	return strings.Join(got, ",")
}

// If a close misses a tab that shares the label, takes another label's, archives a session twice or none, or
// logs a closed pane without its fields, a case goes red.
func TestMovedCloseTabs(t *testing.T) {
	movedCloseRun(t, []movedCloseCase{
		{"both tabs of the label close and each session is archived once", func(f *movedClose) {
			f.record("scope-x", "w:p1 lead-x")
			f.agents = []string{"lead-x w:p1 idle"}
			for _, l := range []string{"plan\tscope-x\tclaude\topus\thigh\told", "plan\tscope-x\tclaude\topus\thigh\tsx",
				"lead\tlead-x\tclaude\topus\thigh\tlx", "codex\tcodex-y\tcodex\tdefault\thigh\t-"} {
				f.add(f.proj+"/.swarm/agents.tsv", "2026-10-02\t"+l)
			}
			f.write(f.root+"/claude/projects/p/sx.jsonl", "{}\n")
			f.write(f.root+"/claude/projects/p/lx.jsonl", "{}\n")
			f.close(0, "scope-x")
			f.eq("w:t1 w:t2|gone", f.closed()+"|"+f.recorded("scope-x"))
			f.eq("DATE-lead-x-lx.jsonl.gz -rw-------,DATE-scope-x-sx.jsonl.gz -rw-------", f.archives())
			sessions := f.proj + "/.swarm/sessions/"
			sx, _ := filepath.Glob(sessions + "*-scope-x-sx.jsonl.gz")
			if len(sx) != 1 {
				f.Fatalf("%q archived for scope-x; want one", sx)
			}
			movedCloseMust(f.T, os.Rename(sx[0], sessions+"2026-01-01-scope-x-sx.jsonl.gz")) // archived another day
			f.close(0, "scope-x")
			f.close(0, "codex-y")
			f.eq("DATE-scope-x-sx.jsonl.gz -rw-------,DATE-lead-x-lx.jsonl.gz -rw-------", f.archives())
		}},
		{"the epic command's two agents share a tab no epic's slug globs", func(f *movedClose) {
			doc, err := os.ReadFile("../../commands/epic.md")
			movedCloseMust(f.T, err)
			label := regexp.MustCompile(`swarm\.sh agent (\S+) epic-<slug> `).FindSubmatch(doc)
			if label == nil {
				f.Fatal("commands/epic.md names no tab for epic-<slug>")
			}
			f.record(string(label[1]), "w:p30 epic-e", "w:p31 epic-review-e")
			f.record("epic-x", "w:p32 conduct-epic-x")
			f.close(0, "epic-e")
			f.close(0, "epic-review-e")
			f.eq("w:p30 w:t4|w:p32 conduct-epic-x", f.closed()+"|"+f.recorded("epic-x"))
		}},
		{"a working agent in the label's second tab keeps both", func(f *movedClose) {
			f.record("scope-x", "w:p80 sxa")
			f.pane("sxa", "w:p80", "w:t1", "idle")
			f.pane("sxb", "w:p81", "w:t2", "working")
			f.close(0, "scope-x")
			f.eq("", f.closed())
			f.says("kept sxb (working) in tab scope-x")
		}},
		{"a pane first of 20001 recorded with no name is found through herdr", func(f *movedClose) {
			f.write(f.proj+"/.swarm/state/aaa-big", "w:p80\n"+strings.Repeat("w:q1\n", 20000))
			f.pane("sxa", "w:p80", "w:t3", "idle")
			f.close(0, "sxa")
			f.eq("w:p80", f.closed())
		}},
		{"a last pane whose tab herdr does not list closes by itself", func(f *movedClose) {
			f.record("cz", "w:p93 cb3")
			f.pane("cb3", "w:p93", "w:t11", "idle")
			f.close(0, "cb3")
			f.eq("w:p93|gone|closed pane cb3\n", f.closed()+"|"+f.recorded("cz")+"|"+f.out)
		}},
		{"a last pane stays when herdr cannot list the tabs", func(f *movedClose) {
			f.record("ce", "w:p93 cb3")
			f.pane("cb3", "w:p93", "w:t7", "idle")
			f.fail("tab-list", true)
			f.close(0, "cb3")
			f.eq("|w:p93 cb3", f.closed()+"|"+f.recorded("ce"))
			f.says("kept pane cb3 (w:p93) in tab ce: herdr could not list")
		}},
		{"pane-closed lines", func(f *movedClose) {
			f.item("x", "status: review", "kind: code")
			long := "review-pane-closed-slug-past-the-cut"
			f.record("x", "w:p70 x", "w:p71 review-x", "w:p73 review-z", "w:p77 "+long)
			f.record("other", "w:p72 review-y")
			f.record("epic", "w:p74 sweep-a", "w:p75 sweep-b")
			for i, name := range []string{"x", "review-x", "review-y", "review-z", "sweep-a", "sweep-b", long[:32]} {
				tab, n := "w:t9", []int{70, 71, 72, 73, 74, 75, 77}[i]
				if name == "review-y" {
					tab = "w:t3"
				}
				f.pane(name, fmt.Sprint("w:p", n), tab, "idle")
				if strings.HasPrefix(name, "review") {
					f.built(name, "review")
				}
			}
			f.close(0, "review-x")
			f.close(0, "review-y")
			f.close(0, "epic")
			f.close(0, long)
			f.eq("w:p71 w:t3 w:t5 w:p77", f.closed())
			f.fail("pane-close", true)
			f.close(0, "review-z")
			f.eq("w:p70 x,w:p73 review-z", f.recorded("x"))
			for name, want := range map[string]string{"review-x": "ok ~~ pane=w:p71 slug=x role=review", "review-z": "",
				"review-y": "ok ~~ pane=w:p72 slug=y role=review", "sweep-a": "ok ~~ pane=w:p74", "sweep-b": "ok ~~ pane=w:p75",
				long: "ok ~~ pane=w:p77 slug=pane-closed-slug-past-the-cut role=review"} {
				f.eq(want, f.events("pane-closed", name))
			}
		}},
		{"a name with no pane or record is said, and only then", func(f *movedClose) {
			long := "skeptic-of-a-story-with-a-long-slug-na"
			f.record("scope-na", "w:p120 na-lead", "w:p121 skeptic-na-epic", "w:p122 "+long)
			f.agents = []string{"na-lead w:p120 idle", "skeptic-na-epic w:p121 idle", long[:32] + " w:p122 idle"}
			f.close(0, "skeptic-na")
			f.eq("swarm: close: no pane or record was found for skeptic-na, so nothing was closed; swarm.sh status lists the names\n", f.out)
			f.eq("0", fmt.Sprint(f.run(nil, "_close-agent", "skeptic-na"), f.out))
			for _, name := range []string{"skeptic-na-epic", long[:32]} {
				f.close(0, name)
				f.silent("no pane or record")
			}
			f.eq("w:p120 na-lead", f.recorded("scope-na"))
		}},
	})
}

// movedCloseConductor is one close of conductor conduct-ce, in pane w:p90 of tab ce (w:t7), with cb1, whose
// story is in review, idle in pane w:p91 of ce-2 (w:t8).
type movedCloseConductor struct {
	name   string
	set    func(f *movedClose)
	arg    string // --all, or a name in conduct-ce's place
	code   int
	closed string // what herdr closed
	out    string
}

// cb2 puts builder cb2 in the conductor's tab, status herdr's word for it, or no agent yet for "".
func (f *movedClose) cb2(status string) {
	f.record("ce", "w:p90 conductor", "w:p92 cb2")
	f.pane("cb2", "w:p92", "w:t7", status)
}

// movedCloseBecome makes agent or pane row i, 0 the conductor's and 1 cb1's, row.
func movedCloseBecome(rows []string, i int, row string) { rows[i] = row }

// If a close of a conductor took a live agent's tab, kept a finished one's, or lost what it keeps, a case
// goes red. "kept" lines name the agent, why and its tab.
func TestMovedCloseConductor(t *testing.T) {
	const (
		all     = ": --all closes it too\n"
		stray   = ": no tab record of this project has it, so it stays unrecorded\n"
		prOpen  = "kept cb1 (PR open) in tab ce-2" + all
		both    = "closed ce\nclosed ce-2\n"
		aside   = "closed ce-2\nclosed pane conduct-ce\n"
		noList  = "herdr gave no agent list, so its state is unknown"
		busyCB2 = "kept cb2 (working) in tab ce" + all + aside
	)
	open := func(f *movedClose) { f.prs = `[{"state":"OPEN","headRefName":"story/cb1"}]` }
	cb1 := func(status string) func(f *movedClose) {
		return func(f *movedClose) { movedCloseBecome(f.agents, 1, "cb1 w:p91 "+status) }
	}
	recorded := func(label, want string, set func(f *movedClose)) func(f *movedClose) {
		return func(f *movedClose) {
			set(f)
			f.Cleanup(func() { f.eq(want, f.recorded(label)) })
		}
	}
	long := "cb-a-story-whose-slug-runs-well-past-thirty-two"
	var cases []movedCloseCase
	for _, c := range []movedCloseConductor{
		{"a PR open keeps ce-2", recorded("ce-2", "w:p91 cb1", open), "", 0, "w:t7", "closed ce\n" + prOpen},
		{"--all", recorded("ce-2", "gone", open), "--all", 0, "w:t7 w:t8", both},
		{"every builder finished", func(f *movedClose) { f.cb2("idle") }, "", 0, "w:t7 w:t8", both},
		{"cb2's session busy, herdr's word idle", recorded("ce", "w:p92 cb2", func(f *movedClose) {
			f.cb2("idle")
			f.built("cb2", "code")
			f.write(f.stub+"/claude.json", `[{"sessionId":"sess-cb2","status":"busy"}]`)
		}), "", 0, "w:t8 w:p90", busyCB2},
		{"gh failing", func(f *movedClose) { f.fail("gh", true) }, "", 0, "w:t7",
			"closed ce\nkept cb1 (gh could not list its PRs) in tab ce-2" + all},
		{"Claude Code's list failing", func(f *movedClose) {
			f.cb2("idle")
			f.built("cb2", "code")
			movedCloseMust(f.T, os.Remove(f.stub+"/claude.json"))
		}, "", 0, "w:t8 w:p90", "kept cb2 (its state could not be read) in tab ce" + all + aside},
		{"cb1 working by herdr's word", cb1("working"), "", 0, "w:t7", "closed ce\nkept cb1 (working) in tab ce-2" + all},
		{"cb1 working, its session gone", func(f *movedClose) { cb1("working")(f); f.built("cb1", "code") }, "", 0, "w:t7",
			"closed ce\nkept cb1 (working) in tab ce-2" + all},
		{"cb1 idle, its session gone", func(f *movedClose) { f.built("cb1", "code") }, "", 0, "w:t7 w:t8", both},
		{"a working builder moved in by hand, its record's line moved too", recorded("ce", "w:p94 cb4", recorded("cb4", "gone", func(f *movedClose) {
			f.record("cb4", "w:p94 cb4")
			f.pane("cb4", "w:p94", "w:t7", "working")
		})), "", 0, "w:t8 w:p90", "kept cb4 (working) in tab ce" + all + aside},
		{"a working agent in no record", recorded("ce", "gone", func(f *movedClose) { f.pane("cb5", "w:p95", "w:t7", "working") }), "", 0,
			"w:t8 w:p90", "kept cb5 (working) in tab ce" + stray + aside},
		{"an idle agent with no name", func(f *movedClose) { f.pane("-", "w:p97", "w:t7", "idle") }, "", 0, "w:t7 w:t8", both},
		{"a working agent with no name", recorded("ce", "gone", func(f *movedClose) { f.pane("-", "w:p97", "w:t7", "working") }), "", 0,
			"w:t8 w:p90", "kept w:p97 (working) in tab ce" + stray + aside},
		{"herdr's pane list failing", func(f *movedClose) { open(f); f.fail("pane-list", true) }, "", 0, "w:t7", "closed ce\n" + prOpen},
		{"cb1 moved into ce, ce-2 left to an idle agent", recorded("ce", "w:p91 cb1", func(f *movedClose) {
			cb1("working")(f)
			movedCloseBecome(f.panes, 1, "w:p91 w:t7")
			f.pane("cb6", "w:p96", "w:t8", "idle")
		}), "", 0, "w:t8 w:p90", "kept cb1 (working) in tab ce" + all + aside},
		{"a long slug in no record, its PR open", recorded("ce-2", "w:p91 cb1,w:p98 "+long, func(f *movedClose) {
			f.prs = `[{"state":"OPEN","headRefName":"story/` + long + `"}]`
			f.item(long, "status: review", "kind: code", "epic: ce")
			f.built(long[:32], "code")
			f.write(f.stub+"/claude.json", `[{"sessionId":"sess-`+long[:32]+`","status":"idle"}]`)
			f.pane(long[:32], "w:p98", "w:t8", "idle")
			f.Cleanup(func() { f.eq("agents --json\n", f.read(f.stub+"/claude.log")) }) // one read for the whole close
		}), "", 0, "w:t7", "closed ce\nkept " + long + " (PR open) in tab ce-2" + all},
		{"herdr's agent list failing", func(f *movedClose) {
			f.cb2("idle")
			f.built("conduct-ce", "conduct")
			f.write(f.stub+"/claude.json", `[{"sessionId":"sess-conduct-ce","status":"idle"}]`)
			f.fail("agent-list", true)
		}, "", 0, "w:p90", "kept cb2 (" + noList + ") in tab ce" + all + "kept cb1 (" + noList + ") in tab ce-2" + all + "closed pane conduct-ce\n"},
		{"herdr's agent list failing and no record of the conductor", func(f *movedClose) {
			f.cb2("idle")
			f.record("ce", "w:p92 cb2")
			f.built("conduct-ce", "conduct")
			f.write(f.stub+"/claude.json", `[{"sessionId":"sess-conduct-ce","status":"idle"}]`)
			f.fail("agent-list", true)
		}, "", 1, "", "kept w:p90 (" + noList + ") in tab ce" + stray + "kept cb2 (" + noList + ") in tab ce" + all + "kept cb1 (" + noList + ") in tab ce-2" + all +
			"swarm: close: herdr gave no agent list and no tab record names conduct-ce's pane, so it could not be found and is still open\n"},
		{"the conductor's Claude exited to a shell", func(f *movedClose) { f.cb2("working"); f.agents = f.agents[1:] }, "", 0, "w:t8 w:p90", busyCB2},
		{"the conductor's pane listed with no name, working", func(f *movedClose) { movedCloseBecome(f.agents, 0, "- w:p90 working") }, "", 0,
			"w:t7 w:t8", both},
		{"ce's conductor pane gone, ce-foo's working", recorded("ce-foo", "w:p70 conductor", func(f *movedClose) {
			f.agents, f.panes = f.agents[1:], f.panes[1:]
			f.record("ce-foo", "w:p70 conductor")
			f.pane("conduct-ce-foo", "w:p70", "w:t10", "working")
		}), "", 0, "w:t8", "kept conductor (starting: no agent in it yet) in tab ce" + all + "closed ce-2\n"},
		{"herdr's pane close failing", recorded("ce", "w:p90 conductor,w:p92 cb2", func(f *movedClose) { f.cb2("working"); f.fail("pane-close", true) }), "", 1,
			"w:t8", "kept cb2 (working) in tab ce" + all + "closed ce-2\nswarm: could not close pane conduct-ce (w:p90): it is still open, and its tab record keeps it\n" +
				"swarm: close: conduct-ce's pane w:p90 could not be closed, so it is still open\n"},
		{"a builder's last pane closes its own tab alone", recorded("ce-2", "w:p91 cb1", recorded("ce-foo", "w:p70 conductor", func(f *movedClose) {
			f.agents, f.panes = f.agents[1:], f.panes[1:]
			f.record("ce", "w:p93 cb3")
			f.pane("cb3", "w:p93", "w:t7", "idle")
			f.record("ce-foo", "w:p70 conductor")
			f.pane("conduct-ce-foo", "w:p70", "w:t10", "idle")
		})), "cb3", 0, "w:t7", "closed ce\n"},
		{"a builder's close with herdr's agent list failing", func(f *movedClose) {
			f.record("ce", "w:p93 cb3")
			f.panes = []string{"w:p93 w:t7", "w:p91 w:t7"}
			f.fail("agent-list", true)
		}, "cb3", 0, "w:p93", "kept cb1 (" + noList + ") in tab ce" + all + "closed pane cb3\n"},
	} {
		cases = append(cases, movedCloseCase{c.name, func(f *movedClose) {
			f.item("cb1", "status: review", "kind: code", "epic: ce")
			f.record("ce", "w:p90 conductor")
			f.record("ce-2", "w:p91 cb1")
			f.pane("conduct-ce", "w:p90", "w:t7", "idle")
			f.pane("cb1", "w:p91", "w:t8", "idle")
			c.set(f)
			args := []string{"conduct-ce", c.arg}
			if !strings.HasPrefix(c.arg, "--") {
				args = []string{c.arg}
			}
			if c.arg == "" {
				args = []string{"conduct-ce"}
			}
			f.close(c.code, args...)
			f.eq(c.closed, f.closed())
			f.eq(c.out, f.out)
		}})
	}
	cases = append(cases, movedCloseCase{"--all closes a tab a kept agent joined", func(f *movedClose) {
		f.record("ce", "w:p94 cb4")
		f.pane("cb4", "w:p94", "w:t7", "working")
		f.close(0, "conduct-ce", "--all")
		f.eq("w:t7|closed ce\n", f.closed()+"|"+f.out)
	}}, movedCloseCase{"a conductor's own pane logs its name, slug and role", func(f *movedClose) {
		f.record("ce", "w:p90 conductor", "w:p96 cbw")
		f.pane("conduct-ce", "w:p90", "w:t7", "idle")
		f.pane("cbw", "w:p96", "w:t7", "working")
		f.built("conduct-ce", "conduct")
		f.close(0, "conduct-ce")
		f.eq("w:p90|ok ~~ pane=w:p90 slug=ce role=conduct", f.closed()+"|"+f.events("pane-closed", "conduct-ce"))
	}}, movedCloseCase{"the backlog conductor's tab logs it under its name", func(f *movedClose) {
		f.eq("0", fmt.Sprint(f.run(nil, "_conductor", "backlog")))
		name := strings.TrimSpace(f.out)
		f.tabs += ",w:t17 " + name
		f.record(name, "w:p98 conductor")
		f.pane(name, "w:p98", "w:t17", "idle")
		f.built(name, "conduct")
		f.close(0, name)
		f.eq("w:t17|ok ~~ pane=w:p98 role=conduct", f.closed()+"|"+f.events("pane-closed", name))
	}})
	movedCloseRun(t, cases)
}

// build puts story slug, ready and of kind code with more front matter, on the board with its build: a
// worktree on story/<slug>, pushed, that holds a file .gitignore covers, and its builder open in pane w:b.
func (f *movedClose) build(slug string, more ...string) {
	f.Helper()
	f.item(slug, append([]string{"status: ready", "kind: code"}, more...)...)
	f.start(slug)
	f.builder(slug)
}

// start adds slug's build with no builder open.
func (f *movedClose) start(slug string) {
	f.Helper()
	wt := f.worktree(slug)
	f.git(f.proj, "worktree", "add", "-q", "-b", "story/"+slug, wt)
	f.write(wt+"/.gitignore", "untracked\n")
	f.git(wt, "add", ".gitignore")
	f.git(wt, "commit", "-q", "-m", slug)
	f.git(wt, "push", "-q", "origin", "story/"+slug)
	f.write(wt+"/untracked", "")
}

func (f *movedClose) worktree(slug string) string { return f.root + "/proj-wt/" + slug }

// builder opens slug's builder in pane w:b, alone in its tab.
func (f *movedClose) builder(slug string) {
	f.record(slug, "w:b "+slug)
	f.agents = []string{slug + " w:b idle"}
}

// left is what is left of slug's build, and whether its builder's pane is recorded.
func (f *movedClose) left(slug string) string {
	got := []string{}
	if _, err := os.Stat(f.worktree(slug)); err == nil {
		got = append(got, "worktree")
	}
	for name, dir := range map[string]string{"branch": f.proj, "origin": f.root + "/origin.git"} {
		if f.git(dir, "for-each-ref", "refs/heads/story/"+slug) != "" {
			got = append(got, name)
		}
	}
	if f.recorded(slug) != "gone" {
		got = append(got, "pane")
	}
	slices.Sort(got)
	return strings.Join(got, " ")
}

// story is each key of slug that is set, as key=value.
func (f *movedClose) story(slug string) string {
	var got []string
	for _, key := range []string{"status", "kind", "attempts", "escalated_from", "held_for", "held_by", "prs", "kept"} {
		if v := f.fm(slug, key); v != "" {
			got = append(got, key+"="+v)
		}
	}
	return strings.Join(got, " ")
}

// closedPRs is each pr close gh got: the PR's number and why, up to the first comma.
func (f *movedClose) closedPRs() string {
	var got []string
	for l := range strings.Lines(f.read(f.stub + "/gh.log")) {
		if rest, ok := strings.CutPrefix(l, "pr close "+movedCloseURL); ok {
			n, why, _ := strings.Cut(rest, " --comment swarm.sh close: ")
			why, _, _ = strings.Cut(why, ",")
			got = append(got, n+" "+why)
		}
	}
	return strings.Join(got, "|")
}

// openPR makes PR 1, at head feed1, open and PR 2 closed, for every branch.
func (f *movedClose) openPR() {
	f.prs = `[{"number":1,"state":"OPEN","url":"` + movedCloseURL + `1","headRefOid":"feed1"},{"number":2,"state":"CLOSED","url":"` + movedCloseURL + `2"}]`
}

// movedCloseWhole is a build no close cleared, its builder's pane closed.
const movedCloseWhole = "branch origin worktree"

// If a close that ends a build counts it twice or never, clears what it should keep, keeps what it should
// clear, or leaves the story in the wrong state, a case goes red.
func TestMovedCloseBuild(t *testing.T) {
	merged := `[{"number":3,"state":"MERGED","url":"` + movedCloseURL + `3"}]`
	cases := []movedCloseCase{
		{"an open PR is kept in review, then --drop clears it", func(f *movedClose) {
			f.openPR()
			f.build("o1")
			f.close(0, "o1")
			f.eq("status=review kind=code prs=#1 kept=DATE close (checks not read, not reviewed)", f.story("o1"))
			f.eq(movedCloseWhole+"|", f.left("o1")+"|"+f.closedPRs())
			f.says("kept (checks not read, not reviewed): o1 is in review with its PR #1, ", "swarm.sh close o1 --drop")
			f.eq("ok (#1; checks not read, not reviewed)|", f.events("kept", "o1")+"|"+f.events("review", "o1"))
			f.run(nil, "status")
			f.says("Waiting on you\n  kept: o1 #1 (not reviewed), waiting 1 min (ready: not checked)\n")
			f.silent("awaiting your merge: o1")
			f.close(0, "o1", "--drop")
			f.eq("status=ready kind=code attempts=1||1 attempt 1 at o1 failed", f.story("o1")+"|"+f.left("o1")+"|"+f.closedPRs())
			f.silent("no pane or record") // its builder closed above, and the build it ends is what it found
		}},
		{"a kept PR that passed review, reviewed and then merged", func(f *movedClose) {
			f.openPR()
			f.build("o2")
			f.write(f.proj+"/.swarm/reviews/o2.md", "head: feed1\n\n## Findings\n\nnone\n")
			f.close(0, "o2", "stalled")
			f.eq("review", f.fm("o2", "status"))
			f.says("kept (checks not read): o2 is in review", "swarm.sh close o2 stalled --drop closes the PR")
			f.eq("0", fmt.Sprint(f.run(nil, "review", "o2", movedCloseURL+"1")))
			f.run(nil, "status")
			f.eq("", f.fm("o2", "kept"))
			f.says("Waiting on you\n  awaiting your merge: o2 #1, waiting 1 min (ready: not checked)\n")
			f.silent("kept: o2")
			f.write(f.stub+"/pr-1", `{"state":"MERGED"}`)
			f.eq("0", fmt.Sprint(f.run(nil, "reconcile")))
			f.eq("|", f.left("o2")+"|"+f.read(f.proj+"/docs/stories/o2.md"))
		}},
		{"a stacked child is held by its open parent, then --drop clears the hold", func(f *movedClose) {
			f.openPR()
			f.item("hp", "status: review", "kind: code")
			f.build("hc", "depends_on: [hp]")
			f.close(0, "hc")
			f.eq("status=blocked kind=code held_by=hp prs=#1 kept=DATE close (checks not read, not reviewed)|"+movedCloseWhole, f.story("hc")+"|"+f.left("hc"))
			f.says("held: it waits for hp to merge, ", "swarm.sh close hc --drop")
			f.close(0, "hc", "--drop")
			f.eq("status=blocked kind=code attempts=1||1 attempt 1 at hc failed", f.story("hc")+"|"+f.left("hc")+"|"+f.closedPRs())
		}},
		{"a parent that costs money is said", func(f *movedClose) {
			f.openPR()
			f.item("hp", "status: review", "kind: code", "costs: money")
			f.build("hc", "depends_on: [hp]")
			f.close(0, "hc")
			f.says("held: it waits for hp (costs money) to merge")
		}},
		{"--drop with a count that cannot be written leaves the review", func(f *movedClose) {
			f.openPR()
			f.build("rv", "attempts: x")
			f.close(0, "rv")
			f.close(0, "rv", "--drop")
			f.eq("review|#1|"+movedCloseWhole, f.fm("rv", "status")+"|"+f.fm("rv", "prs")+"|"+f.left("rv"))
			f.says("attempts must be a non-negative whole number, not 'x'")
		}},
		{"paused with a PR open is refused and logged; a pane that will not close keeps the story", func(f *movedClose) {
			f.openPR()
			f.build("o3", "attempts: 1")
			f.close(1, "o3", "paused")
			f.says("run swarm.sh close o3 paused --drop for that")
			if got := f.events("close:paused", "o3"); !strings.HasPrefix(got, "close: o3's PR ") {
				f.Errorf("events.tsv says %q of the refused close; want why", got)
			}
			f.fail("pane-close", true)
			f.close(0, "o3")
			f.says("not closed: o3's pane is still open")
			f.eq("status=ready kind=code attempts=1|branch origin pane worktree", f.story("o3")+"|"+f.left("o3"))
		}},
		{"a locked story fails the close before its builder closes", func(f *movedClose) {
			f.openPR()
			f.build("o6")
			f.write(f.proj+"/.swarm/board-state/stories/o6.lock/holder", fmt.Sprintf("%d 2026-12-08T09:08:00Z\n", os.Getpid()))
			f.eq("1", fmt.Sprint(f.run([]string{"SWARM_LOCK_WAIT=1"}, "close", "o6")))
			f.eq("status=ready kind=code|branch origin pane worktree", f.story("o6")+"|"+f.left("o6"))
			if got := f.events("close", "o6"); !strings.HasPrefix(got, "board state: ") || !strings.Contains(got, "o6 is locked") {
				f.Errorf("events.tsv says %q; want the lock", got)
			}
		}},
		{"--drop with no local branch names origin's head", func(f *movedClose) {
			f.openPR()
			f.build("o4")
			sha := f.git(f.worktree("o4"), "rev-parse", "HEAD")
			f.git(f.worktree("o4"), "checkout", "-q", "--detach")
			f.git(f.proj, "branch", "-q", "-D", "story/o4")
			f.close(0, "o4", "--drop")
			f.says("dropped: story/o4 on origin, head " + sha + "\n")
			f.silent("dropped: story/o4 in ")
		}},
		{"impossible --drop with a merged PR is refused", func(f *movedClose) {
			f.prs = merged
			f.build("o5")
			f.close(1, "o5", "impossible", "--drop")
			f.says("a PR on story/o5 merged or is merging")
			f.eq("branch origin pane worktree", f.left("o5"))
		}},
		{"--drop says what it dropped, and a second close counts nothing", func(f *movedClose) {
			f.openPR()
			f.build("s1")
			sha := f.git(f.proj, "rev-parse", "story/s1")
			f.close(0, "s1", "--drop")
			f.says("dropped: #1, closed unmerged, head feed1 ", "dropped: story/s1 in ROOT/proj, head "+sha+"\n")
			f.eq("1||1 attempt 1 at s1 failed", f.fm("s1", "attempts")+"|"+f.left("s1")+"|"+f.closedPRs())
			if list := "pr list -R " + f.root + "/origin.git --head story/s1 --state all --json number,state,url,autoMergeRequest,headRefOid\n"; !strings.Contains(f.read(f.stub+"/gh.log"), list) {
				f.Errorf("gh got %q; want %q", f.read(f.stub+"/gh.log"), list)
			}
			f.close(0, "s1")
			f.eq("1", f.fm("s1", "attempts"))
		}},
		{"a worktree deleted by hand, and a count in the body", func(f *movedClose) {
			f.build("w1")
			f.add(f.proj+"/docs/stories/w1.md", "attempts: 3")
			movedCloseMust(f.T, os.RemoveAll(f.worktree("w1")))
			f.close(0, "w1")
			f.eq("w:b|1||", f.closed()+"|"+f.fm("w1", "attempts")+"|"+f.left("w1")+"|"+f.read(f.stub+"/renamed"))
			if !strings.HasSuffix(f.read(f.proj+"/docs/stories/w1.md"), "\nattempts: 3\n") {
				f.Error("the story's body lost its line attempts: 3")
			}
		}},
		{"--drop of a story in review with no open PR", func(f *movedClose) {
			f.build("rd")
			f.item("rd", "status: review", "kind: code")
			f.close(0, "rd", "--drop")
			f.eq(movedCloseWhole, f.left("rd"))
			f.says("not dropped: rd has no build this close can drop")
		}},
		{"a repo that is not there", func(f *movedClose) {
			f.build("x2")
			f.item("x2", "status: ready", "kind: code", "repo: nosuch")
			f.close(0, "x2")
			f.eq("", f.fm("x2", "attempts"))
			f.says("x2: no repo at ROOT/nosuch")
		}},
		{"a long slug in its epic's tab is counted once", func(f *movedClose) {
			long := "a-story-whose-slug-runs-well-past-thirty-two-characters"
			f.build(long, "epic: e1")
			movedCloseMust(f.T, os.Remove(f.proj+"/.swarm/state/"+long))
			f.record("e1", "w:p19 conductor", "w:b "+long)
			f.agents = []string{long[:32] + " w:b idle"}
			for range 2 {
				f.close(0, long)
				f.eq("1||w:b|w:p19 conductor", f.fm(long, "attempts")+"|"+f.left(long)+"|"+f.closed()+"|"+f.recorded("e1"))
			}
		}},
	}
	// Each of these closes counts nothing, clears nothing, closes no PR and writes no story file.
	for _, c := range []struct {
		name, slug string
		set        func(f *movedClose)
		says       string
	}{
		{"a story in review", "r1", func(f *movedClose) { f.item("r1", "status: review", "kind: code") }, ""},
		{"a deleted story", "d1", func(f *movedClose) { movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/d1.md")) }, ""},
		{"a story whose PR merged", "m1", func(f *movedClose) { f.prs = merged }, ""},
		{"an open PR with auto-merge set", "q1", func(f *movedClose) {
			f.prs = `[{"number":5,"state":"OPEN","url":"` + movedCloseURL + `5","autoMergeRequest":{"mergeMethod":"SQUASH"}}]`
		}, ""},
		{"gh failing", "g1", func(f *movedClose) { f.fail("gh", true) }, "g1: could not list the PRs on story/g1"},
		{"no builder open", "n1", func(f *movedClose) { f.agents = nil; movedCloseMust(f.T, os.Remove(f.proj+"/.swarm/state/n1")) }, ""},
		{"its builder's pane closed by hand", "h1", func(f *movedClose) { f.agents = nil }, ""},
		{"a conductor", "conduct-x", func(f *movedClose) { movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/conduct-x.md")) }, ""},
		{"an HLD's planner", "hld-x", func(f *movedClose) { movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/hld-x.md")) }, ""},
		{"an epic's planner", "plan-x", func(f *movedClose) { movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/plan-x.md")) }, ""},
	} {
		cases = append(cases, movedCloseCase{"nothing counted: " + c.name, func(f *movedClose) {
			f.openPR()
			f.prs = strings.Replace(f.prs, "OPEN", "CLOSED", 1)
			f.build(c.slug)
			c.set(f)
			before := f.read(f.proj + "/docs/stories/" + c.slug + ".md")
			f.close(0, c.slug)
			f.eq(before, f.read(f.proj+"/docs/stories/"+c.slug+".md"))
			f.eq("|"+movedCloseWhole+"|", f.read(f.proj+"/.swarm/board-state/stories/"+c.slug)+"|"+f.left(c.slug)+"|"+f.closedPRs())
			f.says(strings.Fields(c.says + " closed")[0])
		}})
	}
	movedCloseRun(t, cases)
}

// block is the lead's block on slug, "" with none.
func (f *movedClose) block(slug string) string {
	return f.plain(f.read(f.proj + "/.swarm/escalated/" + slug))
}

// blockHas fails the case, going on, unless slug's block holds each want once.
func (f *movedClose) blockHas(slug string, want ...string) {
	f.Helper()
	for _, w := range want {
		if strings.Count(f.block(slug), w) != 1 {
			f.Errorf("the block of %s lacks %q:\n%s", slug, w, f.block(slug))
		}
	}
}

// dead closes a build of slug, whose agents.tsv line gives role, as failed.
func (f *movedClose) dead(slug, role string, args ...string) {
	f.Helper()
	f.start(slug)
	f.builder(slug)
	f.built(slug, role)
	f.close(0, append([]string{slug}, args...)...)
}

// reset runs reset and wants its exit code.
func (f *movedClose) reset(code int, args ...string) {
	f.Helper()
	if got := f.run(nil, append([]string{"reset"}, args...)...); got != code {
		f.Errorf("reset %q exited %d; want %d:\n%s", args, got, code, f.out)
	}
}

// If the close of an escalate build does not hand the story to the lead, another role's does, or reset does
// not give the story back as it was, once, a case goes red.
func TestMovedCloseEscalates(t *testing.T) {
	two := `[{"state":"CLOSED","url":"` + movedCloseURL + `7"},{"state":"OPEN","url":"` + movedCloseURL + `8"}]`
	cases := []movedCloseCase{
		{"two code builds, an escalate build, a reset, and again", func(f *movedClose) {
			f.prs = two
			f.item("e1", "status: ready", "kind: code")
			file := f.proj + "/docs/stories/e1.md"
			before := f.read(file)
			f.dead("e1", "code", "--drop")
			f.dead("e1", "code", "--drop")
			f.eq("status=ready kind=code attempts=2", f.story("e1"))
			f.dead("e1", "escalate", "--drop")
			f.eq("status=ready kind=lead attempts=3 escalated_from=code", f.story("e1"))
			f.blockHas("e1", "swarm.sh reset e1 <reason>", "swarm.sh drop e1 <reason>", "At most one reset per story", "\n- #7\n", "\n- #8\n")
			f.eq("ok (attempts 3, 2 PRs)", f.events("escalated", "e1"))
			f.reset(0, "e1", "re-scoped", "to the parser alone")
			f.eq(before+"|status=ready kind=code|ok (re-scoped to the parser alone)", f.read(file)+"|"+f.story("e1")+"|"+f.events("reset", "e1"))
			f.eq("0code", fmt.Sprint(f.run(nil, "_role", "e1"))+strings.TrimSpace(f.out))
			for range 2 {
				f.dead("e1", "code", "--drop")
			}
			f.dead("e1", "escalate", "--drop")
			f.blockHas("e1", "It was reset once already", "swarm.sh drop e1 <reason>")
			if strings.Contains(f.block("e1"), "swarm.sh reset e1") {
				f.Errorf("the block of a story reset once offers a reset:\n%s", f.block("e1"))
			}
			f.reset(1, "e1", "again")
			f.says("reset: e1 was reset already, at ")
			f.eq("lead", f.fm("e1", "kind"))
		}},
		{"a story with nothing to reset", func(f *movedClose) {
			f.item("n2", "status: ready", "kind: code")
			f.reset(1, "n2", "why")
			f.says("reset: n2 has neither attempts: nor escalated_from:")
		}},
		{"the newest role decides, not the count", func(f *movedClose) {
			f.item("c2", "status: ready", "kind: code", "attempts: 2")
			f.built("c2", "escalate")
			f.dead("c2", "code")
			f.eq("status=ready kind=code attempts=3|", f.story("c2")+"|"+f.block("c2"))
		}},
		{"a kind the lead set itself survives a reset", func(f *movedClose) {
			f.item("rk", "status: ready", "kind: code", "attempts: 2")
			f.dead("rk", "escalate")
			f.blockHas("rk", "\nNo PR was found on story/rk.\n")
			f.item("rk", "status: ready", "kind: docs", "attempts: 2")
			f.reset(0, "rk", "why")
			f.eq("status=ready kind=docs", f.story("rk"))
		}},
		{"escalated from verify", func(f *movedClose) {
			f.item("vf", "status: ready", "kind: lead", "escalated_from: verify", "attempts: 3")
			f.reset(0, "vf", "why")
			f.eq("status=ready kind=verify", f.story("vf"))
		}},
		{"gh failing counts nothing", func(f *movedClose) {
			f.item("gf", "status: ready", "kind: code", "attempts: 2")
			f.fail("gh", true)
			f.dead("gf", "escalate")
			f.eq("status=ready kind=code attempts=2|", f.story("gf")+"|"+f.block("gf"))
		}},
	}
	for from, fm := range map[string][]string{"chore": {"status: ready", "kind: chore"}, "code (default)": {"status: ready"}} {
		cases = append(cases, movedCloseCase{"escalated from " + from + " and back", func(f *movedClose) {
			f.item("ch", fm...)
			before := f.read(f.proj + "/docs/stories/ch.md")
			f.write(f.proj+"/.swarm/board-state/stories/ch", "attempts: 2\n")
			f.dead("ch", "escalate")
			f.eq("status=ready kind=lead attempts=3 escalated_from="+from, f.story("ch"))
			f.reset(0, "ch", "why")
			f.eq(before, f.read(f.proj+"/docs/stories/ch.md"))
			f.eq(strings.ReplaceAll(strings.Join(fm, " "), ": ", "="), f.story("ch"))
		}})
	}
	movedCloseRun(t, cases)
}

// movedCloseCauses is what close says of a cause it does not know.
const movedCloseCauses = "met, impossible, stalled, bound, paused or cleared-on-error"

// If a cause counts, holds or hands on a story it should not, or a refused one closes a pane, a case goes red.
func TestMovedCloseCauses(t *testing.T) {
	unlisted := "swarm.sh did not list the PRs on story/s, so look at them before you reset it: `gh pr list --head story/s --state all` in its repo.\n"
	lead := "status=ready kind=lead attempts=1 escalated_from=code"
	ready := "status=ready kind=code attempts=1"
	cases := []movedCloseCase{
		{"impossible --drop hands the story on", func(f *movedClose) {
			f.openPR()
			f.build("s", "attempts: 1")
			f.close(0, "s", "impossible", "--drop")
			f.eq(lead+"|", f.story("s")+"|"+f.left("s"))
			f.blockHas("s", "- Re-scope its **Done when**", "- Or drop it: run `swarm.sh drop s <reason>`", "\n- #1\n")
			if b := f.block("s"); strings.Contains(b, "**You:**") || strings.Contains(b, "epic/<epic>") {
				f.Errorf("the block holds a **You:** step or an epic branch:\n%s", b)
			}
		}},
		{"impossible with no builder open needs --drop", func(f *movedClose) {
			f.openPR()
			f.item("s", "status: ready", "kind: code", "attempts: 1")
			f.start("s")
			f.close(1, "s", "impossible")
			f.says("swarm.sh close s impossible --drop clears its build anyway; nothing was closed")
			f.eq(ready+"|"+movedCloseWhole, f.story("s")+"|"+f.left("s"))
			f.prs = "[]"
			f.close(0, "s", "impossible", "--drop")
			f.eq(lead+"||", f.story("s")+"|"+f.left("s")+"|"+f.closedPRs())
			f.blockHas("s", unlisted)
		}},
		{"impossible --drop with gh failing", func(f *movedClose) {
			f.build("s", "attempts: 1")
			f.fail("gh", true)
			f.close(0, "s", "impossible", "--drop")
			f.eq(lead+"|", f.story("s")+"|"+f.left("s"))
			f.says("s: could not list the PRs on story/s")
			f.blockHas("s", unlisted)
		}},
		{"impossible with no PR", func(f *movedClose) {
			f.build("s", "attempts: 1")
			f.close(0, "s", "impossible")
			f.eq(lead, f.story("s"))
			f.blockHas("s", "\nNo PR was found on story/s.\n")
		}},
		{"impossible after its one reset", func(f *movedClose) {
			f.build("s", "attempts: 1")
			f.add(f.proj+"/.swarm/events.tsv", "2026-10-15T01:00:00Z\treset\ts\t-\tok (re-scoped)")
			f.close(0, "s", "impossible")
			f.blockHas("s", "- It was reset once already (DATET01:00:00Z)", "run `swarm.sh drop s <reason>`")
		}},
		{"an unknown cause", func(f *movedClose) {
			f.build("s", "attempts: 1")
			f.close(1, "s", "maybe")
			f.says(movedCloseCauses)
			f.silent("maybe")
			f.eq(ready+"|branch origin pane worktree", f.story("s")+"|"+f.left("s"))
			log := f.read(f.proj + "/.swarm/events.tsv")
			if got := f.events("close", "s"); !strings.HasPrefix(got, "close: the cause must be ") || strings.Contains(log, "maybe") {
				f.Errorf("events.tsv holds %q; want close's refusal and no maybe", log)
			}
		}},
		{"with goal on, a ready story needs a cause", func(f *movedClose) {
			f.write(f.proj+"/.claude/swarm/config", "goal = 5\n")
			f.build("s", "attempts: 1")
			f.close(1, "s")
			f.says(movedCloseCauses)
			f.eq(ready+"|branch origin pane worktree", f.story("s")+"|"+f.left("s"))
			f.item("gr", "status: review", "kind: code")
			for _, name := range []string{"gr", "gd", "conduct-g", "hld-g", "plan-g"} {
				f.record(name, "w:p5 "+name)
				f.agents = append(f.agents, name+" w:p5 idle")
				f.close(0, name)
				f.eq("gone", f.recorded(name))
			}
			f.write(f.proj+"/.claude/swarm/config", "")
			f.close(0, "s", "--drop")
			f.eq("2|", f.fm("s", "attempts")+"|"+f.left("s"))
		}},
		{"a hold is lifted without using the one reset", func(f *movedClose) {
			f.openPR()
			f.item("s", "status: ready", "kind: code", "attempts: 1")
			for range 2 {
				f.dead("s", "code", "paused", "--drop")
				f.eq(lead+" held_for=paused", f.story("s"))
				f.reset(0, "s", "lifted")
				f.eq(ready+"|", f.story("s")+"|"+f.block("s"))
			}
			f.dead("s", "code", "met", "--drop")
			f.eq("2", f.fm("s", "attempts"))
			f.reset(0, "s", "re-scoped")
			f.dead("s", "code", "met", "--drop")
			f.reset(1, "s", "again")
			f.says("reset: s was reset already")
		}},
	}
	for _, c := range []struct {
		name string
		fm   []string // nil for no story file
	}{
		{"a verify story", []string{"status: ready", "kind: verify"}}, {"a story in review", []string{"status: review", "kind: code"}},
		{"a lead story", []string{"status: ready", "kind: lead"}}, {"no story file", nil},
	} {
		cases = append(cases, movedCloseCase{"impossible is refused: " + c.name, func(f *movedClose) {
			f.build("s")
			f.item("s", c.fm...)
			before := f.story("s")
			if c.fm == nil {
				movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/s.md"))
				before = ""
			}
			f.close(1, "s", "impossible")
			f.says("close: s cannot be closed impossible, because")
			f.eq("branch origin pane worktree|", f.left("s")+"|"+f.block("s"))
			if c.fm != nil {
				f.eq(before, f.story("s"))
			}
		}})
	}
	for cause, want := range map[string]string{"met": "status=ready kind=code attempts=2", "stalled": "status=ready kind=code attempts=2",
		"bound": "status=ready kind=code attempts=2", "paused": lead + " held_for=paused", "cleared-on-error": lead + " held_for=cleared-on-error"} {
		cases = append(cases, movedCloseCase{cause + " --drop", func(f *movedClose) {
			f.openPR()
			f.build("s", "attempts: 1")
			f.close(0, "s", cause, "--drop")
			f.eq(want+"|", f.story("s")+"|"+f.left("s"))
			if !strings.Contains(want, "held_for") {
				f.eq("1 attempt 2 at s failed", f.closedPRs())
				return
			}
			f.eq("1 the build of s stopped ("+cause+")", f.closedPRs())
			f.blockHas("s", "- Lift the hold: run `swarm.sh reset s <reason>`", "- Or drop it: run `swarm.sh drop s <reason>`")
			if strings.Contains(f.block("s"), "**You:**") {
				f.Errorf("the block holds a **You:** step:\n%s", f.block("s"))
			}
		}})
		if !strings.Contains(want, "held_for") {
			continue
		}
		cases = append(cases, movedCloseCase{cause + " with no build it can end", func(f *movedClose) {
			f.build("s", "attempts: 1")
			f.fail("gh", true)
			f.close(0, "s", cause)
			f.says("not held: s ")
			f.eq(ready+"|"+movedCloseWhole, f.story("s")+"|"+f.left("s"))
			f.fail("gh", false)
			f.close(0, "s", cause) // its builder closed above
			f.says("not held: s ("+cause+") ", "list it for the lead and do not start it again\n")
			f.eq(ready+"|"+movedCloseWhole, f.story("s")+"|"+f.left("s"))
			f.record("conduct-h", "w:p79 conduct-h")
			f.agents = []string{"conduct-h w:p79 idle"}
			f.close(0, "conduct-h", cause)
			f.silent("No such file", "can't read", "held")
		}})
	}
	movedCloseRun(t, cases)
}

// merged puts story slug in review with PR n, which gh says merged, on the board, with its build.
func (f *movedClose) merged(slug string, n int, more ...string) {
	f.Helper()
	f.item(slug, append([]string{"status: review", "kind: code", fmt.Sprint("prs: ", movedCloseURL, n)}, more...)...)
	f.start(slug)
	f.write(fmt.Sprint(f.stub, "/pr-", n), `{"state":"MERGED"}`)
}

// from runs swarm.sh's args from pane, none for "", and wants its exit code.
func (f *movedClose) from(pane string, code int, args ...string) {
	f.Helper()
	if got := f.run([]string{"HERDR_PANE_ID=" + pane}, args...); got != code {
		f.Errorf("%q from pane %q exited %d; want %d:\n%s", args, pane, got, code, f.out)
	}
}

// If reconcile clears the build of a builder whose pane is still open, stops at one, or a close from an idle
// review agent's own pane takes that pane, a case goes red. So does a failed review start that leaves its
// pane open and says it closed, or a retired agent's pane-closed line that loses its slug.
func TestMovedCloseByReconcileAndOthers(t *testing.T) {
	long := "merged-story-of-a-slug-past-thirty-two-characters"
	kept := "kept review-s (the pane running this command) in tab "
	stepUp := func(pane, closed, record string) func(f *movedClose) {
		return func(f *movedClose) {
			f.item("s", "status: ready", "kind: code")
			f.start("s")
			f.built("s", "code")
			f.prs = `[{"number":12,"state":"OPEN","url":"` + movedCloseURL + `12","headRefName":"story/s"}]`
			f.write(f.proj+"/.claude/swarm/config", "escalate_ladder = sonnet,opus,fable\n")
			f.tabs += ",w:t20 s"
			f.record("s", "w:p101", "w:p102 review-s")
			f.pane("s", "w:p101", "w:t20", "idle")
			f.pane("review-s", "w:p102", "w:t20", "idle")
			f.run([]string{"HERDR_PANE_ID=" + pane}, "step-up", "s", "findings-3") // it cannot start the next builder, as herdr starts none
			f.eq(closed+"|"+record, f.closed()+"|"+f.recorded("s"))
			if pane != "" {
				f.says(kept + "s:")
			}
		}
	}
	// startFails is a review start of story s herdr fails once it has opened the agent's pane w:p131 and
	// recorded it. hook is what herdr does then.
	startFails := func(hook string, check func(f *movedClose)) func(f *movedClose) {
		return func(f *movedClose) {
			f.build("s")
			f.add(f.proj+"/docs/stories/s.md", "**Done when:**\n- it is.")
			movedCloseMust(f.T, os.Remove(f.worktree("s")+"/untracked"))
			movedCloseMust(f.T, os.Remove(f.proj+"/.swarm/state/s"))
			f.agents = nil
			f.git(f.proj, "fetch", "-q", "origin") // set-head reads the fetched branches
			f.write(f.stub+"/pr-41", f.git(f.worktree("s"), "rev-parse", "HEAD")+"\n")
			f.write(f.root+"/claude/.claude.json", fmt.Sprintf(`{"projects":{%q:{"hasTrustDialogAccepted":true},%q:{"hasTrustDialogAccepted":true}}}`, f.proj, f.worktree("s")))
			f.write(f.stub+"/hook", `R="`+f.proj+`/.swarm/state/s"
case "$1 $2" in "tab create")
  echo '{"result":{"agents":[{"name":"review-s","pane_id":"w:p131","agent_status":"idle"}]}}' > agent.json
  echo "w:p131 review-s" > "$R"; : > created; echo "herdr: no tab" >&2; exit 1 ;; esac
`+hook)
			f.from("w:me", 1, "review-agent", "s", movedCloseURL+"41")
			check(f)
		}
	}
	movedCloseRun(t, []movedCloseCase{
		{"reconcile finishes each merged story though no pane closes", func(f *movedClose) {
			f.merged("rm1", 21)
			f.merged("rm2", 22)
			f.record("rmt", "w:p51 rm1", "w:p52 rm2")
			f.agents = []string{"rm1 w:p51 idle", "rm2 w:p52 idle"}
			f.fail("pane-close", true)
			f.from("w:me", 0, "reconcile")
			for slug, pane := range map[string]string{"rm1": "w:p51", "rm2": "w:p52"} {
				f.says("deleted: ROOT/proj/docs/stories/"+slug+".md\n", "could not close pane "+slug+" ("+pane+")",
					"build kept: "+slug+"'s builder pane is still open")
				f.eq(movedCloseWhole, f.left(slug))
			}
		}},
		{"reconcile keeps the builds of a kept and of a refused close", func(f *movedClose) {
			f.merged("mk", 23)
			f.merged(long, 24)
			f.record("mk", "w:p53 mk")
			f.record("mkh", "w:p54 helper")
			f.agents = []string{"mk w:p53 idle", long[:32] + " w:p54 idle"}
			f.fail("tab-list", true)
			f.from("w:me", 0, "reconcile")
			f.eq("branch origin pane worktree|"+movedCloseWhole+"|", f.left("mk")+"|"+f.left(long)+"|"+f.closed())
			f.says("build kept: mk's builder pane is still open", "build kept: "+long+"'s builder pane is still open")
		}},
		{"a failed build whose pane will not close keeps its ZDOTDIR", func(f *movedClose) {
			f.build("pf")
			f.write(f.proj+"/.swarm/zdotdir/pf/.zshrc", "")
			f.fail("pane-close", true)
			f.close(0, "pf")
			f.eq("status=ready kind=code|branch origin pane worktree", f.story("pf")+"|"+f.left("pf"))
			f.says("not closed: pf's pane is still open, so nothing was counted or cleared")
			if _, err := os.Stat(f.proj + "/.swarm/zdotdir/pf"); err != nil {
				f.Error("the builder's ZDOTDIR went while its pane is open")
			}
		}},
		{"a step-up from the review agent's pane keeps that pane", stepUp("w:p102", "w:p101", "w:p102 review-s")},
		{"a step-up from no pane closes the whole tab", stepUp("", "w:t20", "gone")},
		{"reconcile from a backlog review agent's pane keeps that pane", func(f *movedClose) {
			f.merged("s", 31)
			f.tabs += ",w:t20 s"
			f.record("s", "w:p103", "w:p104 review-s")
			f.pane("s", "w:p103", "w:t20", "idle")
			f.pane("review-s", "w:p104", "w:t20", "idle")
			f.from("w:p104", 0, "reconcile")
			f.eq("w:p103|w:p104 review-s", f.closed()+"|"+f.recorded("s"))
			f.says(kept + "s:")
		}},
		{"reconcile from an epic review agent's pane keeps the tab it was moved to", func(f *movedClose) {
			f.merged("s", 32, "epic: ce")
			f.record("ce", "w:p90 conductor", "w:p106 review-s")
			f.record("ce-2", "w:p105 s")
			f.pane("conduct-ce", "w:p90", "w:t7", "idle")
			f.pane("s", "w:p105", "w:t8", "idle")
			f.pane("review-s", "w:p106", "w:t8", "idle")
			f.from("w:p106", 0, "reconcile")
			f.eq("w:p105|w:p106 review-s", f.closed()+"|"+f.recorded("ce-2"))
			f.says(kept + "ce-2:")
		}},
		{"a retired agent's pane logs its whole slug", func(f *movedClose) {
			slug := "pane-closed-retired-past-cut"
			name := "review-" + slug
			f.merged(slug, 34)
			f.built(name[:32], "review")
			f.record(slug, "w:p109 "+name)
			f.agents = []string{name[:32] + " w:p109 idle"}
			f.from("w:p109", 0, "reconcile")
			done := name[:27] + "-done"
			f.eq("w:p109 "+done+"\n|w:p109\t"+done+"\t"+name+"\n", f.read(f.stub+"/renamed")+"|"+f.read(f.proj+"/.swarm/retired.tsv"))
			f.agents = []string{done + " w:p109 idle"}
			f.from("w:me", 0, "tidy", "--yes")
			f.eq("w:p109|ok ~~ pane=w:p109 slug="+slug+" role=review", f.closed()+"|"+f.events("pane-closed", done))
		}},
		{"a failed review start closes a pane no record holds", startFails(`[ "$1 $2" != "agent list" ] || [ ! -e created ] || { [ ! -e listed ] || rm -f "$R"; : > listed; }
`, func(f *movedClose) {
			f.says("review-s did not start (its pane w:p131 is closed)")
			f.eq("w:p131|ok ~~ pane=w:p131 slug=s", f.closed()+"|"+f.events("pane-closed", "review-s"))
		})},
		{"a failed review start leaves a pane herdr could not close", startFails(`[ "$1 $2" != "pane close" ] || { echo "$3" >> asked; [ "$(wc -l < asked)" -ne 1 ] || exit 1; }
`, func(f *movedClose) {
			f.says("review-s did not start (its pane w:p131 could not be closed: close it by hand)")
			f.eq("w:p131\n||w:p131 review-s", f.read(f.stub+"/asked")+"|"+f.closed()+"|"+f.recorded("s"))
		})},
	})
}

// commit makes an empty commit in dir.
func (f *movedClose) commit(dir string) {
	f.git(dir, "commit", "-q", "--allow-empty", "-m", "work in "+filepath.Base(dir))
}

// clone clones branch of the repo from elsewhere, commits there and pushes it to origin's branch to.
func (f *movedClose) clone(from, branch, to string) {
	f.git(f.root, "clone", "-q", "-b", branch, from, "other")
	f.commit(f.root + "/other")
	f.git(f.root+"/other", "push", "-q", f.root+"/origin.git", "HEAD:refs/heads/"+to)
}

// A close that would clear a build with work origin does not have closes the pane alone, and says what is
// there; a pushed, clean build clears. If a count is wrong, or either does the other's work, a case goes red.
func TestMovedCloseUnpushed(t *testing.T) {
	var cases []movedCloseCase
	for _, c := range []struct {
		name  string
		work  func(f *movedClose, wt string)
		args  []string
		lost  string // what the kept line counts, "" for a build that clears
		left  string
		story string // "" for a build counted, or one kept as it was
	}{
		{"a commit not pushed", func(f *movedClose, wt string) { f.commit(wt) }, []string{"paused"}, "1 0 0", movedCloseWhole, ""},
		{"a staged file", func(f *movedClose, wt string) { f.write(wt+"/new", "x"); f.git(wt, "add", "new") }, nil, "0 1 0", movedCloseWhole, ""},
		{"two new files in a new folder", func(f *movedClose, wt string) { f.write(wt+"/src/a", ""); f.write(wt+"/src/b", "") }, nil,
			"0 0 2", movedCloseWhole, ""},
		{"clean, paused", func(*movedClose, string) {}, []string{"paused"}, "", "",
			"status=ready kind=lead attempts=1 escalated_from=code held_for=paused"},
		{"a child's branch that does not reach the commit", func(f *movedClose, wt string) {
			f.clone("origin.git", "story/s", "story/s-child")
			f.commit(wt)
		}, nil, "1 0 0", movedCloseWhole, ""},
	} {
		cases = append(cases, movedCloseCase{c.name, func(f *movedClose) {
			f.build("s", "attempts: 1")
			c.work(f, f.worktree("s"))
			f.close(0, append([]string{"s"}, c.args...)...)
			want := c.story
			if c.lost != "" {
				want = "status=ready kind=code attempts=1"
				n := strings.Fields(c.lost)
				f.says("swarm: s: kept its worktree ROOT/proj-wt/s and branch story/s in ROOT/proj: "+n[0]+" commit(s) origin does not have, "+n[1]+
					" tracked file(s) changed and not committed, "+n[2]+" new file(s) not added. So this close closed its pane only",
					"Push the work, and swarm.sh restart s starts its builder there again, or remove")
			} else {
				f.silent("kept its worktree")
			}
			if want == "" {
				want = "status=ready kind=code attempts=2"
			}
			f.eq(want+"|"+c.left+"|w:b", f.story("s")+"|"+f.left("s")+"|"+f.closed())
		}})
	}
	cases = append(cases, movedCloseCase{"a story in review is offered no restart", func(f *movedClose) {
		f.openPR()
		f.build("s")
		f.item("s", "status: review", "kind: code")
		f.commit(f.worktree("s"))
		f.close(0, "s", "--drop")
		f.eq("status=review kind=code|"+movedCloseWhole, f.story("s")+"|"+f.left("s"))
		f.says("kept its worktree", "1 commit(s) origin does not have")
		f.silent("swarm.sh restart")
	}})
	movedCloseRun(t, cases)
}

// movedFinishGh is gh for a merge of PR 7 of o/r: its head's and the merge commit's one check run is green,
// main has no rule and no protection, the workflow ci runs on push to main, and the merge takes only a
// --match-head-commit of the head.
const movedFinishGh = `
H=1111111111111111111111111111111111111111 M=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa B=7777777777777777777777777777777777777777
RUN='{"name":"ci","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/1","path":".github/workflows/ci.yml","head_sha":"'$M'"}'
case "$*" in
  "pr merge "*"--match-head-commit $H"*) cp pr-7-merged pr-7 ;;
  "pr merge "*) echo "GraphQL: Head branch was modified." >&2; exit 1 ;;
  "repo view "*nameWithOwner*) echo '{"nameWithOwner":"o/r"}' ;;
  "repo view "*) echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' ;;
  "api rate_limit"*) ;;
  *reviewThreads*) echo '{"data":{"repository":{"pullRequest":{"headRefOid":"'$H'","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}' ;;
  *"mergeQueue(branch"*) echo '{"data":{"repository":{"mergeQueue":null}}}' ;;
  *"/pulls/7/commits"*) echo "$H 1" ;;
  *"/pulls/7/files"*) echo '[{"filename":"docs/stories/s.md","status":"modified"}]' ;;
  *"/commits/main") echo "$B" ;;
  *"$B/check-runs"*) echo '{"total_count":0,"check_runs":[]}' ;;
  *"/check-runs"*) echo '{"total_count":1,"check_runs":['"$RUN"']}' ;;
  *"/status?"*) echo '{"total_count":0,"statuses":[]}' ;;
  *"/actions/runs"*) echo '{"total_count":1,"workflow_runs":['"$RUN"']}' ;;
  *"/rules/branches/"*|*"/workflows?ref=$H") echo '[]' ;;
  *"/workflows?ref="*) echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]' ;;
  *"/workflows/ci.yml?"*) printf 'name: ci\non:\n  push:\n    branches: [main]\n' ;;
  *"/compare/main..."*) echo '{"files":[{"filename":"docs/stories/s.md","status":"modified"}]}' ;;
  *"/compare/"*) echo '{"ahead_by":0,"files":[]}' ;;
  *"/issues/"*) echo '{"closed_by":null}' ;;
  api*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
esac
case "$1 $2" in "pr view"|"pr list") ;; *) exit 0 ;; esac
`

const movedFinishLine = "finish: epic e has no agent work left"

// movedFinishURL is the PRs' repo in these cases.
const movedFinishURL = "https://github.com/o/r/pull/"

// put puts a story on the board, "<slug>|<front matter line>|...", a prs: line's PRs by number.
func (f *movedClose) put(story string) {
	f.Helper()
	w := strings.Split(story, "|")
	for i, line := range w {
		if n, ok := strings.CutPrefix(line, "prs: "); ok {
			w[i] = "prs: " + movedFinishURL + strings.ReplaceAll(n, " ", " "+movedFinishURL)
		}
	}
	f.item(w[0], w[1:]...)
}

// event adds an events.tsv line, "<command>|<target>|<pane>|<outcome>".
func (f *movedClose) event(line string) {
	f.add(f.proj+"/.swarm/events.tsv", "2026-10-28T00:00:00Z\t"+strings.ReplaceAll(line, "|", "\t"))
}

// epic lays out epic e: the lead in w:lead, and in tab e its conductor w:c, story s's builder w:b and its
// review agent w:r, all idle. s is in review with PR 7, which gh merges.
func (f *movedClose) epic(merge string) {
	f.write(f.proj+"/.claude/swarm/config", "merge = "+merge+"\n")
	f.write(f.proj+"/docs/epics/e.md", "---\nstatus: active\n---\n")
	f.put("s|status: review|prs: 7|epic: e")
	f.tabs = "w:t0 lead,w:t1 e"
	f.pane("lead", "w:lead", "w:t0", "idle")
	f.pane("conduct-e", "w:c", "w:t1", "idle")
	f.pane("s", "w:b", "w:t1", "idle")
	f.pane("review-s", "w:r", "w:t1", "idle")
	f.record("e", "w:c conduct-e", "w:b s", "w:r review-s")
	f.built("review-s", "review")
	f.write(f.stub+"/gh-hook", movedFinishGh)
	pr := `{"state":%q,"headRefOid":"1111111111111111111111111111111111111111","baseRefName":"main","mergeCommit":%s,"changedFiles":1,"headRefName":"story/s","isDraft":false,"mergeable":"MERGEABLE"}`
	for n := 7; n <= 11; n++ {
		f.write(fmt.Sprint(f.stub, "/pr-", n), fmt.Sprintf(pr, "OPEN", "null"))
	}
	f.write(f.stub+"/pr-7-merged", fmt.Sprintf(pr, "MERGED", `{"oid":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`))
}

// inbox is conductor name's inbox, less its blank lines.
func (f *movedClose) inbox(name string) []string {
	return strings.FieldsFunc(f.read(f.proj+"/.swarm/inbox/"+name+".md"), func(r rune) bool { return r == '\n' })
}

// mergeOrReview merges PR 7 from the lead's pane, or hands slug over with PR n, and wants exit 0 and a note to
// conduct-e that holds note, its last line the finish: line or, with finish false, no such line in it.
func (f *movedClose) mergeOrReview(note string, finish bool, args ...string) {
	f.Helper()
	movedCloseMust(f.T, os.RemoveAll(f.proj+"/.swarm/inbox"))
	env := []string{"SWARM_MERGE_POLL=0", "SWARM_MERGE_READ_WAIT=0", "SWARM_MERGE_CI_GRACE=0", "SWARM_MERGE_CI_SECONDS=5", "SWARM_RELEASE_WAIT=0"}
	if !f.herdr {
		env = append(env, "HERDR_ENV=", "HERDR_PANE_ID=")
	}
	if code := f.run(env, args...); code != 0 {
		f.Errorf("%q exited %d:\n%s", args, code, f.out)
	}
	got := f.inbox("conduct-e")
	if !strings.Contains(strings.Join(got, "\n"), note) {
		f.Errorf("conduct-e's inbox holds %q; want a note with %q\n%s", got, note, f.out)
	}
	if at := slices.Index(got, movedFinishLine); finish && at != len(got)-1 || !finish && at >= 0 {
		f.Errorf("conduct-e's inbox is %q; want the finish: line last: %v", got, finish)
	}
}

// If a note after a merge or a handover tells the conductor to finish while an agent still has work of its
// epic, or never tells it once none has, a case goes red.
func TestMovedEpicFinish(t *testing.T) {
	merge := []string{"merge", movedFinishURL + "7"}
	cases := []movedCloseCase{
		{"the last merge closes the story's agents, and next collects the report", func(f *movedClose) {
			f.epic("agent")
			f.herdr = true
			f.put("l|status: ready|kind: lead|epic: e")
			f.put("b|status: blocked|depends_on: [l]|epic: e")
			f.mergeOrReview("The PR "+movedFinishURL+"7 of story s just merged", true, merge...)
			f.eq("w:b w:r", f.closed())
			f.agents, f.panes = f.agents[:2], f.panes[:2]
			f.write(f.proj+"/.swarm/conduct-e.report.md", "report\n")
			f.from("w:lead", 0, "next")
			report := strings.Index(f.out, "idle: conductor conduct-e has reported (DATE")
			collect := strings.Index(f.out, "\ncollect conduct-e\n")
			if report < 0 || collect < report || !strings.Contains(f.out, "Z), exit: read ROOT/proj/.swarm/conduct-e.report.md and relay it, then swarm.sh close conduct-e\n") {
				f.Errorf("next names no report and then its collect:\n%s", f.out)
			}
		}},
		{"a fix-main story's handover goes to the conductor that started it", func(f *movedClose) {
			f.epic("human")
			f.event("story|fix-main-abc1234|w:c|ok")
			f.put("fix-main-abc1234|status: ready|kind: code|prs: 11")
			f.mergeOrReview("Story fix-main-abc1234 is in review", true, "review", "fix-main-abc1234", movedFinishURL+"11")
		}},
		{"a fix-main story's merge goes to the conductor that started it", func(f *movedClose) {
			f.epic("agent")
			f.event("story|fix-main-abc1234|w:c|ok")
			movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/s.md"))
			f.put("fix-main-abc1234|status: review|kind: code|prs: 7")
			f.mergeOrReview("The PR "+movedFinishURL+"7 of story fix-main-abc1234, the fix-main story you started, just merged.", true, merge...)
			if note := strings.Join(f.inbox("conduct-e"), "\n"); strings.Contains(note, "ready now") {
				f.Errorf("the note lists the backlog's ready stories: %q", note)
			}
		}},
		{"the backlog's last story", func(f *movedClose) {
			f.epic("human")
			f.run(nil, "_conductor", "backlog")
			name := strings.TrimSpace(f.out)
			f.pane(name, "w:k", "w:t1", "idle")
			f.record("e", "w:c conduct-e", "w:k "+name)
			f.put("s2|status: ready|prs: 8")
			f.run([]string{"HERDR_ENV=", "HERDR_PANE_ID="}, "review", "s2", movedFinishURL+"8")
			if got := f.inbox(name); !slices.Contains(got, "finish: the backlog has no agent work left") {
				f.Errorf("the backlog conductor's inbox is %q; want its finish: line\n%s", got, f.out)
			}
		}},
	}
	const s2, s2Money = "s2|status: ready|prs: 8|epic: e", "s2|status: ready|prs: 8|epic: e|costs: money"
	const s3Review = "s3|status: review|prs: 9|epic: e"
	started := func(pane string) func(f *movedClose) {
		return func(f *movedClose) {
			movedCloseMust(f.T, os.MkdirAll(f.worktree("fix-main-abc1234"), 0o755))
			f.record("e", "w:c conduct-e", "w:b s", "w:r review-s", "w:f conduct-f")
			f.event("story|fix-main-abc1234|" + pane + "|ok")
		}
	}
	events := func(lines ...string) func(f *movedClose) {
		return func(f *movedClose) {
			for _, l := range lines {
				f.event(l)
			}
		}
	}
	grant := func(lines ...string) func(f *movedClose) {
		return func(f *movedClose) {
			f.write(f.proj+"/docs/hld/h.md", "---\nstatus: agreed\ngrants: [merge]\n---\n")
			f.write(f.proj+"/docs/epics/e.md", "---\nstatus: active\nhld: h\n---\n")
			events(lines...)(f)
		}
	}
	reviewed := "review|s3|w:r|ok (" + movedFinishURL + "9)"
	for _, c := range []struct {
		name    string
		merge   string // the merge setting
		stories []string
		set     func(f *movedClose)
		finish  bool
	}{
		{"s merges, s2's PR open and not in review", "agent", []string{s2}, nil, false},
		{"s merges, s3 in review with one PR", "agent", []string{s3Review}, nil, false},
		{"s merges, s3 in review with two PRs", "agent", []string{"s3|status: review|prs: 9 10|epic: e"}, nil, true},
		{"s3 still ready", "human", []string{s2, "s3|status: ready|prs: 9|epic: e"}, nil, false},
		{"every story in review", "human", []string{s2, s3Review}, nil, true},
		{"its fix-main story in review", "human", []string{s2, "fix-main-abc1234|status: review|kind: code|prs: 11"}, started("w:c"), false},
		{"another conductor's fix-main story", "human", []string{s2, "fix-main-abc1234|status: ready|kind: code|prs: 11"}, started("w:f"), true},
		{"a merge grant, s3 its review agent's to merge", "human", []string{s2Money, s3Review}, grant(reviewed), false},
		{"a merge grant, s3 held for the user", "human", []string{s2Money, s3Review},
			grant(reviewed, "merge|s3|w:r|held: s3 changes hooks/x, which only the user merges"), true},
		{"s3 its review agent's to merge", "agent", []string{s2Money, s3Review}, nil, false},
		{"s3 costs money", "agent", []string{s2Money, s3Review + "|costs: money"}, nil, true},
	} {
		cases = append(cases, movedCloseCase{"merge = " + c.merge + ": " + c.name, func(f *movedClose) {
			f.epic(c.merge)
			for _, s := range c.stories {
				f.put(s)
			}
			if c.set != nil {
				c.set(f)
			}
			if strings.HasPrefix(c.name, "s merges") {
				f.mergeOrReview("The PR "+movedFinishURL+"7 of story s just merged", c.finish, merge...)
				return
			}
			if slices.Contains(c.stories, s2Money) {
				movedCloseMust(f.T, os.Remove(f.proj+"/docs/stories/s.md")) // in review at no cost, it is its review agent's to merge
			}
			f.mergeOrReview("Story s2 is in review: its PR "+movedFinishURL+"8 now waits to be merged.", c.finish, "review", "s2", movedFinishURL+"8")
		}})
	}
	movedCloseRun(t, cases)
}
