package main

// moved_merge_after_test.go is what merge does once a PR has merged, run as the real merge command: the wait
// for CI on main, the merge queue, reconcile, and what each hands the next.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The commits of a movedMergeAfterWorld's PR 7: its head, its merge commit, the merge group the queue tests, and
// main's head before the merge.
const (
	movedMergeAfterURL   = "https://github.com/o/r/pull/7"
	movedMergeAfterHead  = "1111111111111111111111111111111111111111"
	movedMergeAfterOther = "2222222222222222222222222222222222222222"
	movedMergeAfterOid   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	movedMergeAfterGroup = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	movedMergeAfterTip   = "7777777777777777777777777777777777777777"
)

// movedMergeAfterGh is gh over the files in $FX, each call logged to gh.log. serve <key> prints <key>.<n> on the
// nth read of <key> when that is there, else <key>; it fails with the line of <key>.<n>.fail or
// <key>.fail when one is there, a 502 when that is empty, and with a 404 when there is neither. PR 7 is the file pr, or merged once `pr merge`
// or a read of the queue that says MERGED has made it so; pr merge runs on-merge first, and each read of check
// runs on-checks. While slow is there, naming a repo takes 2 s. main's head is $STUB_HEAD,
// else the file head. The stub forks
// nothing, as a merge makes some 30 calls.
const movedMergeAfterGh = `echo "$*" >> "$FX/gh.log"
put() { while IFS= read -r l || [ -n "$l" ]; do said="$l"; printf '%s\n' "$l"; done < "$1"; }
serve() {
  n=0; [ ! -e "$FX/$1.n" ] || read -r n < "$FX/$1.n"; n=$((n + 1)); echo $n > "$FX/$1.n"
  for f in "$FX/$1.$n.fail" "$FX/$1.fail"; do
    [ ! -e "$f" ] || { read -r why < "$f"; echo "${why:-gh: HTTP 502}" >&2; exit 1; }
  done
  for f in "$FX/$1.$n" "$FX/$1"; do [ ! -e "$f" ] || { put "$f"; return; }; done
  echo "gh: Not Found (HTTP 404)" >&2; exit 1
}
for path; do [ "$path" = -i ] || last="$path"; done
case "$*" in
  "pr view 7 "*|"pr view "*/7" "*) [ -e "$FX/merged" ] && put "$FX/pr.merged" || put "$FX/pr" ;;
  "pr view "*) serve "pr.${3##*/}" ;;
  "pr merge "*--auto*) ;;
  "pr merge "*) [ ! -e "$FX/on-merge" ] || . "$FX/on-merge"; : > "$FX/merged" ;;
  "pr diff "*) ;;
  "pr list "*) echo '[]' ;;
  "repo view "*nameWithOwner*) [ ! -e "$FX/slow" ] || sleep 2
    repo=o/r; case "$3" in *other/repo*) repo=other/repo ;; esac
    case "$*" in *" -q "*) echo $repo ;; *) echo '{"nameWithOwner":"'$repo'"}' ;; esac ;;
  "repo view "*) serve repo ;;
  "run rerun "*) . "$FX/rerun.$3" ;;
  "run view "*--json*) echo completed ;;
  "run view "*) serve "run.$3" ;;
  "api rate_limit"*) serve rate_limit ;;
  *reviewThreads*) echo '{"data":{"repository":{"pullRequest":{"headRefOid":"` + movedMergeAfterHead + `","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}' ;;
  *"mergeQueue(branch"*) serve mq ;;
  *"/issues/"*) echo '{"closed_by":null}' ;;
  *"mutation("*) echo '{"data":{}}' ;;
  *statusCheckRollup*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
  *isInMergeQueue*) serve queue; case "$said" in *'"state":"MERGED"'*) : > "$FX/merged" ;; esac ;;
  *) sha="${last#*/commits/}"; sha="${sha%%/*}"
    case "$last" in
      */pulls/*/commits*) echo '` + movedMergeAfterHead + ` 0000000000000000000000000000000000000000' ;;
      */pulls/*/files*) serve files ;;
      */check-runs*) [ ! -e "$FX/on-checks" ] || . "$FX/on-checks"; serve "$sha.checks" ;;
      */commits/*/status*) echo '{"total_count":0,"statuses":[]}' ;;
      *event=merge_group*) serve mgruns ;;
      */actions/workflows/*/runs*) serve wfruns ;;
      */actions/runs*) sha="${last#*head_sha=}"; serve "${sha%%&*}.runs" ;;
      */actions/workflows*) echo '{"total_count":0,"workflows":[]}' ;;
      */activity*) serve activity ;;
      */rules/branches/*) serve rules ;;
      */git/ref/heads/*|*/git/ref/tags/*) echo '{"object":{"sha":"` + movedMergeAfterOid + `"}}' ;;
      */releases/tags/*) serve release ;;
      */branches/*/protection*) echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
      */branches/main) serve basehead ;;
      */compare/*...main*) echo '{"ahead_by":0,"files":[]}' ;;
      */compare/*) printf '{"status":"ahead","behind_by":0,"files":'; serve files; echo '}' ;;
      */contents/.github/workflows\?*ref=` + movedMergeAfterHead + `) echo '[]' ;;
      */contents/.github/workflows\?*) serve workflows ;;
      */contents/*) f="${last%%\?*}"; f="${f##*/}"; if [ -e "$FX/$f.${last##*ref=}" ]; then serve "$f.${last##*ref=}"; else serve "$f"; fi ;;
      */commits/refs/pull/*) echo "gh: No commit found for SHA (HTTP 422)" >&2; exit 1 ;;
      */commits/main) if [ -n "$STUB_HEAD" ]; then echo "$STUB_HEAD"; else serve head; fi ;;
      */commits/*) serve "commit.$sha" ;;
      *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
    esac ;;
esac
`

// movedMergeAfterHerdr is herdr over $FX/agents, the running agents as "<name> <pane>" lines, each call logged to
// herdr.log. An agent start adds its agent. While agents.fail is there each call fails, while agents.garbage
// is there the list is no JSON, and while agents.hang is there it answers after 20 s, once agents.pass has let one by.
const movedMergeAfterHerdr = `A="$FX/agents"
[ ! -e "$A.fail" ] || exit 1
echo "$*" >> "$FX/herdr.log"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:new"}}}' ;;
  "agent start") echo "$3 w:new" >> "$A" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent read") [ ! -e "$A.screen" ] || while IFS= read -r l; do echo "$l"; done < "$A.screen" ;;
  "agent list")
    if [ -e "$A.pass" ]; then rm "$A.pass"; elif [ -e "$A.hang" ]; then sleep 20; fi
    [ ! -e "$A.garbage" ] || { echo "not json"; exit; }
    all=; while read -r n p; do all="$all${all:+,}{\"name\":\"$n\",\"agent_status\":\"idle\",\"pane_id\":\"$p\"}"; done < "$A"
    echo '{"result":{"agents":['"$all"']}}' ;;
esac
`

// movedMergeAfterWorld is a project at <root>/proj, its board at docs/, whose origin is <root>/up, a
// repo with a checkout that a test lands commits in. $FX holds gh's answers for a green PR 7 of o/r, which story
// s lists.
type movedMergeAfterWorld struct {
	*testing.T
	root, proj, fx string
	env            []string
	out            string // what the last run printed
}

func movedMergeAfterNew(t *testing.T) *movedMergeAfterWorld {
	t.Helper()
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &movedMergeAfterWorld{T: t, root: root, proj: root + "/proj", fx: root + "/fx"}
	plugin, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// Under -race each process a merge starts sleeps 1 s as it exits unless GORACE says not to.
	w.env = mainEnv(root, "GORACE=atexit_sleep_ms=0", "PATH="+root+"/bin:"+os.Getenv("PATH"), envHome+"="+plugin, envDispatched+"=1", "SWARMDEV_BIN="+os.Args[0],
		envClaudeConfig+"="+root+"/claude", mainWorkflowCacheVar+"=", ghEnvSharedCache+"=", "SWARM_MERGE_POLL=0", "SWARM_MERGE_READ_WAIT=0",
		"SWARM_MERGE_CI_GRACE=0", "SWARM_MERGE_CI_SECONDS=300", "SWARM_RELEASE_WAIT=0", noteWakeSecsEnv+"=0")
	for _, d := range []string{"bin", "fx", "claude", "up/docs/stories", "up/docs/epics", "up/.claude/swarm"} {
		if err := os.MkdirAll(root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"gh": movedMergeAfterGh, "herdr": movedMergeAfterHerdr,
		"claude": "echo \"$*\" >> \"$FX/claude.log\"\ncase \"$*\" in --version) echo '2.1.296 (Claude Code)' ;; agents*) echo '[]' ;; esac\n"} {
		writeExecutable(t, root+"/bin/"+name, "#!/bin/sh\nFX='"+w.fx+"'\n"+body)
	}
	w.write("up/.claude/swarm/config", "merge = agent\nlead_epics = on\n")
	w.write("up/.gitignore", ".swarm/\n")
	w.git("up", "init", "-q", "-b", "main")
	w.land("init")
	w.git(".", "clone", "-q", "up", "proj")
	if err := os.MkdirAll(w.proj+"/docs/stories", 0o755); err != nil {
		t.Fatal(err)
	}
	w.write("claude/settings.json", `{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}`)
	w.pr("pr", "OPEN", "null", 1, "{}")
	w.pr("pr.merged", "MERGED", movedMergeAfterOid, 1, "{}")
	t.Cleanup(w.settle)
	w.put("files", `[{"filename":"docs/stories/s.md","status":"modified"}]`)
	w.put("repo", `{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`)
	w.put("mq", `{"data":{"repository":{"mergeQueue":null}}}`)
	w.put("rules", "[]")
	w.put("rate_limit", "{}")
	w.put("head", movedMergeAfterTip)
	w.put("commit."+movedMergeAfterOid, `{"files":[{"filename":"bin/x"}],"parents":[]}`)
	w.checks(movedMergeAfterHead, movedMergeAfterRun("test", "success", 1))
	w.checks(movedMergeAfterTip)
	w.checks(movedMergeAfterOid, movedMergeAfterRun("test", "success", 2))
	w.workflows("ci")
	w.runs(movedMergeAfterOid, "", movedMergeAfterWorkflowRun("ci", movedMergeAfterOid, "success", 2))
	w.write("fx/agents", "conduct-e w:c\nt w:b\n")
	w.write("proj/.swarm/state/e", "w:c conduct-e\nw:b t\n")
	w.story("proj", "s", "status: review", "prs: "+movedMergeAfterURL)
	return w
}

// settle waits for the checks a note leaves running, which write in the project.
func (w *movedMergeAfterWorld) settle() {
	for end := time.Now().Add(childWait); time.Now().Before(end); time.Sleep(readPoll) {
		if left, _ := filepath.Glob(w.proj + "/.swarm/inbox/*.later"); len(left) == 0 {
			return
		}
	}
	w.Error("a note's check still runs")
}

func (w *movedMergeAfterWorld) write(rel, text string) {
	w.Helper()
	path := filepath.Join(w.root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.Fatal(err)
	}
}

// put is one of gh's answers.
func (w *movedMergeAfterWorld) put(key, text string) { w.Helper(); w.write("fx/"+key, text+"\n") }

// pr is PR 7 as pr view reads it, oid its merge commit or null, changing files files in those commits.
func (w *movedMergeAfterWorld) pr(key, state, oid string, files int, commits string) {
	w.Helper()
	if oid != "null" {
		oid = `{"oid":"` + oid + `"}`
	}
	w.put(key, `{"state":"`+state+`","headRefOid":"`+movedMergeAfterHead+`","baseRefName":"main","mergeCommit":`+oid+
		`,"changedFiles":`+strconv.Itoa(files)+`,"body":"","commits":[`+commits+`],"mergeable":"MERGEABLE","headRefName":"story/s","isCrossRepository":false,"isDraft":false,"reviewDecision":""}`)
}

// movedMergeAfterRun is a check run of Actions run id, conclusion "" one still going.
func movedMergeAfterRun(name, conclusion string, id int) string {
	return movedMergeAfterEnded(`{"name":"`+name+`","html_url":"https://github.com/o/r/actions/runs/`+strconv.Itoa(id)+`/job/5",`, conclusion)
}

// movedMergeAfterWorkflowRun is run id of <name>.yml on sha, conclusion "" one still going.
func movedMergeAfterWorkflowRun(name, sha, conclusion string, id int) string {
	return movedMergeAfterEnded(fmt.Sprintf(`{"id":%d,"run_attempt":1,"name":"%s","path":".github/workflows/%[2]s.yml","head_sha":"%s","html_url":"https://github.com/o/r/actions/runs/%[1]d",`, id, name, sha), conclusion)
}

func movedMergeAfterEnded(head, conclusion string) string {
	if conclusion == "" {
		return head + `"status":"in_progress","conclusion":null}`
	}
	return head + `"status":"completed","conclusion":"` + conclusion + `"}`
}

// movedMergeAfterPage is a page of a list, as gh's REST gives it.
func movedMergeAfterPage(key string, items ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"%s":[%s]}`, len(items), key, strings.Join(items, ","))
}

func (w *movedMergeAfterWorld) checks(sha string, items ...string) {
	w.Helper()
	w.put(sha+".checks", movedMergeAfterPage("check_runs", items...))
}

// runs is the workflow runs on sha, nth ".<n>" for the nth read's alone.
func (w *movedMergeAfterWorld) runs(sha, nth string, items ...string) {
	w.Helper()
	w.put(sha+".runs"+nth, movedMergeAfterPage("workflow_runs", items...))
}

// workflows is .github/workflows on the merge commit: each <name>.yml runs on a push to main.
func (w *movedMergeAfterWorld) workflows(names ...string) {
	w.Helper()
	var list []string
	for _, n := range names {
		list = append(list, `{"name":"`+n+`.yml","path":".github/workflows/`+n+`.yml","type":"file"}`)
		w.put(n+".yml", "name: "+n+"\non:\n  push:\n    branches: [main]")
	}
	w.put("workflows", "["+strings.Join(list, ",")+"]")
}

// story is docs/stories/<slug>.md in the checkout dir, with those front-matter lines.
func (w *movedMergeAfterWorld) story(dir, slug string, lines ...string) {
	w.Helper()
	w.write(dir+"/docs/stories/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
}

func (w *movedMergeAfterWorld) epic(dir, slug string, lines ...string) {
	w.Helper()
	w.write(dir+"/docs/epics/"+slug+".md", "---\n"+strings.Join(lines, "\n")+"\n---\n\n# "+slug+"\n")
}

func (w *movedMergeAfterWorld) git(dir string, args ...string) string {
	w.Helper()
	cmd := exec.Command("git", append([]string{"-C", filepath.Join(w.root, dir), "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	cmd.Env = mainEnv(w.root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.Fatalf("git %q: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// land commits all of origin's checkout on its main, and gives the commit.
func (w *movedMergeAfterWorld) land(msg string) string {
	w.Helper()
	w.git("up", "add", "-A")
	w.git("up", "commit", "-q", "-m", msg)
	return w.git("up", "rev-parse", "HEAD")
}

// run runs swarm.sh args in the project with env added, and gives its exit code and all it printed.
func (w *movedMergeAfterWorld) run(env []string, args ...string) (int, string) {
	w.Helper()
	out := mainRunIn(w.T, w.proj, append(slices.Clone(w.env), env...), append([]string{os.Args[0]}, args...)...)
	i := strings.LastIndex(out, "exit ")
	code, err := strconv.Atoi(strings.TrimSpace(out[i+len("exit "):]))
	if err != nil {
		w.Fatal(err)
	}
	w.out = out[:i]
	return code, w.out
}

func (w *movedMergeAfterWorld) read(rel string) string {
	w.Helper()
	return readyTellTestRead(filepath.Join(w.root, rel))
}

// events is events.tsv's lines as `<command> <target> <outcome>`, joined by |.
func (w *movedMergeAfterWorld) events() string {
	w.Helper()
	var got []string
	for l := range strings.Lines(w.read("proj/.swarm/events.tsv")) {
		f := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		outcome, _, _ := strings.Cut(f[4], " ~~ ")
		got = append(got, f[1]+" "+f[2]+" "+outcome)
	}
	return strings.Join(got, "|")
}

// has fails the test when text, named what, lacks any of wants, and hasNo when it holds any of bad.
func (w *movedMergeAfterWorld) has(what, text string, wants ...string) {
	w.Helper()
	if missing := slices.DeleteFunc(slices.Clone(wants), func(s string) bool { return strings.Contains(text, s) }); len(missing) > 0 {
		w.Errorf("%s lacks %q:\n%s", what, missing, text)
	}
}

func (w *movedMergeAfterWorld) hasNo(what, text string, bad ...string) {
	w.Helper()
	if held := slices.DeleteFunc(slices.Clone(bad), func(s string) bool { return !strings.Contains(text, s) }); len(held) > 0 {
		w.Errorf("%s holds %q:\n%s", what, held, text)
	}
}

// merge runs swarm.sh merge args, and fails the test when it does not exit code. It gives what merge printed.
func (w *movedMergeAfterWorld) merge(code int, env []string, args ...string) string {
	w.Helper()
	got, out := w.run(env, append(append([]string{"merge"}, args...), movedMergeAfterURL)...)
	if got != code {
		w.Errorf("merge %q: exit %d, want %d:\n%s", args, got, code, out)
	}
	return out
}

// red has main require test alone, and makes it red in run on the merge commit sha, its log one FAIL line. Its
// one rerun ends rerun.
func (w *movedMergeAfterWorld) red(sha string, run int, rerun string) {
	w.Helper()
	id := strconv.Itoa(run)
	w.put("rules", movedMergeAfterRequireTest)
	w.checks(sha, movedMergeAfterRun("test", "failure", run))
	w.runs(sha, "", movedMergeAfterWorkflowRun("ci", sha, "failure", run))
	w.put("run."+id, "test\tRun tests\t2026-10-18T10:00:01.1Z FAIL tests/run"+id+"_test.sh")
	again := strings.Replace(movedMergeAfterWorkflowRun("ci", sha, rerun, run), `"run_attempt":1`, `"run_attempt":2`, 1)
	job := strings.Replace(movedMergeAfterRun("test", rerun, run), "/job/5", "/job/6", 1)
	w.put("rerun."+id, "echo '"+movedMergeAfterPage("check_runs", job)+"' > \"$FX/"+sha+".checks\"\n"+
		"echo '"+movedMergeAfterPage("workflow_runs", again)+"' > \"$FX/"+sha+".runs\"")
}

const movedMergeAfterRequireTest = `[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]`

// movedMergeAfterFix is the fix-main story of a red at sha.
func movedMergeAfterFix(sha string) string { return "fix-main-" + sha[:7] }

// A red main after a merge has its failed jobs rerun once. Green then is a flake: logged with the first
// attempt's FAIL line, and no fix. Red again is the merge's failure, with a fix-main story that says so. If
// merge took the first red, reran for ever, lost the rerun's note or wrote a fix for a flake, a row goes red.
func TestMovedMergeAfterRerunsARedMain(t *testing.T) {
	for _, tc := range []struct {
		name, rules, rerun string
		code               int
		out, events        string
	}{
		{"green on its rerun", movedMergeAfterRequireTest, "success", 0, "flaky: test (FAIL tests/run99_test.sh), green on rerun\n",
			"flake s test https://github.com/o/r/actions/runs/99: FAIL tests/run99_test.sh"},
		{"green on its rerun, no check required", "[]", "success", 0, "flaky: test; ci (", "flake s test; ci "},
		{"red again", movedMergeAfterRequireTest, "failure", 1, "\n  note: Run 99's failed jobs were rerun once, and the rerun failed too", "main-ci s red test (failure)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			w.red(movedMergeAfterOid, 99, tc.rerun)
			w.put("rules", tc.rules)
			w.has("merge's output", w.merge(tc.code, nil), tc.out)
			w.has("events.tsv", w.events(), tc.events)
			calls := w.read("fx/gh.log")
			if n := strings.Count(calls, "\nrun rerun 99 --failed --repo o/r\n"); n != 1 {
				w.Errorf("reran run 99 %d times, want once", n)
			}
			fix := w.read("proj/docs/stories/" + movedMergeAfterFix(movedMergeAfterOid) + ".md")
			if tc.code == 0 {
				w.has("gh.log", calls, "\nrun view 99 --repo o/r --attempt 1 --log-failed\n")
				w.hasNo("gh.log", calls, "run view 99 --repo o/r --json status")
				w.hasNo("events.tsv", w.events(), "fix-main")
				if fix != "" {
					w.Errorf("a flake has the fix-main story %q", fix)
				}
				return
			}
			w.has("the fix-main story", fix, "note: Run 99's failed jobs were rerun once, and the rerun failed too")
			w.hasNo("events.tsv", w.events(), "flake ")
		})
	}
}

// On a board outside any git repo, a red's story names the red repo's folder in repo:, and a second red takes
// the first's story into its own, as no ancestry can be read there; next then names that one. If merge did not
// say the project is no clone, swarm.sh story would find no repo for the fix, or two fixes would stand.
func TestMovedMergeAfterRedOnABoardOutsideARepo(t *testing.T) {
	w := movedMergeAfterNew(t)
	if err := os.Rename(w.proj+"/.git", w.root+"/aside.git"); err != nil {
		t.Fatal(err)
	}
	first, second := movedMergeAfterFix(movedMergeAfterOid), movedMergeAfterFix(movedMergeAfterGroup)
	w.red(movedMergeAfterOid, 99, "failure")
	w.merge(1, nil)
	w.has("the first red's story", w.read("proj/docs/stories/"+first+".md"), "\nrepo: r\n")
	// The two merges raced: the first's story lands once the second has read the base and merged.
	if err := os.Rename(w.proj+"/docs/stories/"+first+".md", w.root+"/first.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(w.fx + "/merged"); err != nil {
		t.Fatal(err)
	}
	w.put("on-merge", "mv '"+w.root+"/first.md' '"+w.proj+"/docs/stories/"+first+".md'")
	w.story("proj", "s", "status: review", "prs: "+movedMergeAfterURL)
	w.pr("pr.merged", "MERGED", movedMergeAfterGroup, 1, "{}")
	w.put("commit."+movedMergeAfterGroup, `{"files":[{"filename":"bin/x"}],"parents":[]}`)
	w.red(movedMergeAfterGroup, 98, "failure")
	w.has("the second merge's output", w.merge(1, nil), "retired: "+first+" (moved into "+second)
	w.has("events.tsv", w.events(), "fix-main "+first+" retired: moved into "+second)
	story := w.read("proj/docs/stories/" + second + ".md")
	w.has("the second red's story", story, "CI on main at "+movedMergeAfterGroup+" is red", "\n## Also red at "+movedMergeAfterOid[:7]+"\n",
		"CI on main at "+movedMergeAfterOid+" is red")
	newer, older := strings.Index(story, "\nFAIL tests/run98_test.sh\n"), strings.Index(story, "\nFAIL tests/run99_test.sh\n")
	if newer < 0 || older < newer || w.read("proj/docs/stories/"+first+".md") != "" {
		w.Errorf("the second red's FAIL line at %d, the first's at %d, the first's story %q; want one story, the newer first:\n%s",
			newer, older, w.read("proj/docs/stories/"+first+".md"), story)
	}
	if _, out := w.run(nil, "next"); !strings.Contains("\n"+out, "\nfix-main "+second+"\n") {
		w.Errorf("next says %q; want fix-main %s", out, second)
	}
}

// A board outside the repo of a project that is the red repo's own clone names that clone's folder. If merge
// took the project for the board's repo, the fix-main story would have no repo: line.
func TestMovedMergeAfterRedOnABoardBesideTheProject(t *testing.T) {
	w := movedMergeAfterNew(t)
	w.write("proj/.claude/swarm/config", "merge = agent\nboard_dir = "+w.root+"/board\n")
	w.story(".", "x")
	if err := os.Rename(w.root+"/docs", w.root+"/board"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(w.proj+"/docs/stories/s.md", w.root+"/board/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	w.red(movedMergeAfterOid, 99, "failure")
	w.merge(1, nil)
	w.has("the fix-main story", w.read("board/stories/"+movedMergeAfterFix(movedMergeAfterOid)+".md"), "\nrepo: proj\n")
}

// merge waits for each workflow a push to main runs, a quoted '*' branch among them, and says which had no run
// when its time is up; a read of CI that fails is a missed poll, and the third in a row ends the wait. If
// merge handed the wait another time, a workflow with no run read as green, '*' read as an alias, or the count
// of missed reads went on over a read that worked, a row goes red.
func TestMovedMergeAfterWaitsForMain(t *testing.T) {
	const ok = "merge s ok|main-ci s ok|reconcile s ok (finished)"
	checks := movedMergeAfterOid + ".checks"
	for _, tc := range []struct {
		name string
		set  func(*movedMergeAfterWorld)
		code int
		want string
	}{
		{"a workflow with no run", func(w *movedMergeAfterWorld) { w.runs(movedMergeAfterOid, "") }, 1,
			"main-ci s timeout (.github/workflows/ci.yml (no run"},
		{"a workflow on a quoted '*'", func(w *movedMergeAfterWorld) {
			w.workflows("ci", "star")
			w.put("star.yml", "on:\n  push:\n    branches: ['*']")
		}, 1, "main-ci s timeout (.github/workflows/star.yml (no run"},
		{"one failed read", func(w *movedMergeAfterWorld) {
			w.put(checks+".1", movedMergeAfterPage("check_runs", movedMergeAfterRun("test", "", 2)))
			w.put(checks+".2.fail", "")
		}, 0, ok},
		{"two failed reads, twice", func(w *movedMergeAfterWorld) {
			w.put(checks+".3", movedMergeAfterPage("check_runs", movedMergeAfterRun("test", "", 2)))
			for _, n := range []string{"1", "2", "4", "5"} {
				w.put(checks+"."+n+".fail", "")
			}
		}, 0, ok},
		{"a listing cut short", func(w *movedMergeAfterWorld) { w.put("workflows.1", `[{"name":`) }, 0, ok},
		{"a listing with no path", func(w *movedMergeAfterWorld) { w.put("workflows.1", `[{"name":"ci.yml"}]`) }, 0, ok},
		{"three failed reads in a row", func(w *movedMergeAfterWorld) { w.put(checks+".fail", "") }, 1, "3 reads in a row failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			tc.set(w)
			var env []string
			if strings.Contains(tc.want, "timeout") {
				env = []string{"SWARM_MERGE_CI_SECONDS=0.5"}
			}
			w.merge(tc.code, env)
			if got := w.events(); !strings.Contains(got, tc.want) || tc.want == ok && got != ok {
				w.Errorf("events.tsv holds %q; want %q", got, tc.want)
			}
		})
	}
}

// queue puts a merge queue on main, whose reads of PR 7 are reads, the last of them again after that.
func (w *movedMergeAfterWorld) queue(reads ...string) {
	w.Helper()
	w.put("mq", `{"data":{"repository":{"mergeQueue":{"id":"MQ_1","entries":{"totalCount":0,"nodes":[]}}}}}`)
	for i, r := range reads {
		key := "queue." + strconv.Itoa(i+1)
		if i == len(reads)-1 {
			key = "queue"
		}
		w.put(key, `{"data":{"repository":{"pullRequest":{"id":"PR_7","headRefOid":"`+movedMergeAfterHead+`",`+r+`}}}}`)
	}
}

// The queue's reads of PR 7: not there yet, in it with a merge group, out of it with no reason given, merged with no
// merge commit yet, and merged.
const (
	movedMergeAfterAbsent  = `"state":"OPEN","isInMergeQueue":false,"autoMergeRequest":null,"mergeCommit":null,"mergeQueueEntry":null,"timelineItems":{"nodes":[]}`
	movedMergeAfterQueued  = `"state":"OPEN","isInMergeQueue":true,"autoMergeRequest":null,"mergeCommit":null,"mergeQueueEntry":{"state":"AWAITING_CHECKS","headCommit":{"oid":"` + movedMergeAfterGroup + `"}},"timelineItems":{"nodes":[]}`
	movedMergeAfterLanding = `"state":"MERGED","isInMergeQueue":false,"autoMergeRequest":null,"mergeCommit":null,"mergeQueueEntry":null,"timelineItems":{"nodes":[]}`
	movedMergeAfterLanded  = `"state":"MERGED","isInMergeQueue":false,"autoMergeRequest":null,"mergeCommit":{"oid":"` + movedMergeAfterOid + `"},"mergeQueueEntry":null,"timelineItems":{"nodes":[]}`
)

// Through a merge queue merge enqueues the head it checked and waits: one read before the queue shows the PR,
// one out of it and one merged with no commit yet end nothing. Then it waits for CI on main and reconciles. If
// it merged directly, took any of those reads for the end, or skipped a step after the queue, this goes red.
func TestMovedMergeAfterTheQueueMerges(t *testing.T) {
	w := movedMergeAfterNew(t)
	w.queue(movedMergeAfterAbsent, movedMergeAfterQueued, movedMergeAfterAbsent, movedMergeAfterLanding, movedMergeAfterLanded)
	w.has("merge's output", w.merge(0, nil), "queued: s #7 (head 1111111)", "merged: #7 through the merge queue (head 1111111, merge commit aaaaaaa)")
	if got, want := w.events(), "merge s ok|main-ci s ok|reconcile s ok (finished)"; got != want {
		w.Errorf("events.tsv holds %q; want %q; merge said:\n%s", got, want, w.out)
	}
	calls := w.read("fx/gh.log")
	if want := "\npr merge 7 --repo o/r --auto --match-head-commit " + movedMergeAfterHead + "\n"; strings.Count(calls, "\npr merge ") != 1 || !strings.Contains(calls, want) {
		w.Errorf("gh.log holds other merges than %q:\n%s", want, calls)
	}
	w.hasNo("gh.log", calls, "mutation(")
}

// A PR the queue drops is refused with GitHub's reason and the red check on its merge group, and stays on the
// board. If merge lost the group or the reason, or reconciled a PR that did not merge, this goes red.
func TestMovedMergeAfterTheQueueDropsIt(t *testing.T) {
	w := movedMergeAfterNew(t)
	after := time.Now().Add(time.Minute).UTC().Format(time.RFC3339)
	w.queue(movedMergeAfterQueued, strings.Replace(movedMergeAfterAbsent, `"nodes":[]`, `"nodes":[{"reason":"MERGE_QUEUE_STATUS_CHECK_FAILED","createdAt":"`+after+`"}]`, 1))
	w.checks(movedMergeAfterGroup, movedMergeAfterRun("test", "success", 3), movedMergeAfterRun("lint", "failure", 4))
	want := "dequeued (MERGE_QUEUE_STATUS_CHECK_FAILED): lint (failure) https://github.com/o/r/actions/runs/4/job/5"
	w.has("merge's output", w.merge(1, nil), want)
	if got := w.events(); got != "merge s "+want || w.read("proj/docs/stories/s.md") == "" {
		w.Errorf("events.tsv holds %q, the story %q; want the one merge line and the story kept", got, w.read("proj/docs/stories/s.md"))
	}
}

// A queue read GitHub refused for a spent budget is waited out until the reset, but no longer than the whole wait's
// limit, which takes the PR out of the queue and names itself. If the wait took no limit, or the limit left the PR to
// merge unwatched, this goes red.
func TestMovedMergeAfterTheWholeWaitEndsAResetWait(t *testing.T) {
	w := movedMergeAfterNew(t)
	// The stop's own read finds it queued. With no limit the wait would end at the reset, and find it merged.
	w.queue("", movedMergeAfterQueued, movedMergeAfterLanded)
	w.put("queue.1.fail", "GraphQL: API rate limit already exceeded for user ID 1.")
	reset := time.Now().Add(time.Minute)
	w.put("rate_limit", fmt.Sprintf(`{"resources":{"core":{"remaining":4000,"limit":5000,"reset":%d},"graphql":{"remaining":0,"limit":5000,"reset":%[1]d}}}`, reset.Unix()))
	out := w.merge(1, []string{mergeWaiterLimitVar + "=10"})
	w.has("merge's output", out, "rate limited: GitHub's GraphQL budget resets at "+reset.UTC().Format(time.RFC3339)+"; #7 stays queued with auto-merge on")
	w.has("events.tsv", w.events(), "merge s timed out: this run has waited on "+movedMergeAfterURL+" for ", ", past merge's limit of 10s on the whole wait",
		"; auto-merge is off and it is out of the merge queue")
	w.has("gh.log", w.read("fx/gh.log"), "disablePullRequestAutoMerge", "dequeuePullRequest")
	if now := time.Now(); !now.Before(reset) {
		t.Errorf("merge ended at %v, after the reset at %v; want it to end at its limit", now, reset)
	}
}

// covered puts a merge queue on main whose run of ci on the merge commit, with test in it, was green, and whose
// push put that commit on main.
func (w *movedMergeAfterWorld) covered() {
	w.Helper()
	before := strings.Repeat("d", 40)
	w.queue(movedMergeAfterQueued, movedMergeAfterLanded)
	w.put("rules", movedMergeAfterRequireTest)
	suite := func(item, key string) string { return strings.TrimSuffix(item, "}") + "," + key + "}" }
	w.checks(movedMergeAfterOid, suite(movedMergeAfterRun("test", "success", 601), `"check_suite":{"id":501},"app":{"id":15368}`))
	w.put("mgruns", movedMergeAfterPage("workflow_runs",
		suite(movedMergeAfterWorkflowRun("ci", movedMergeAfterOid, "success", 601), `"event":"merge_group","check_suite_id":501`)))
	w.put("activity", `[{"before":"`+before+`","after":"`+movedMergeAfterOid+`","activity_type":"merge_queue_merge"}]`)
}

const movedMergeAfterCovered = "main-ci: ok (queue run on aaaaaaa)\n"

// The queue's own green run on the commit it pushed stands for CI on main, so merge waits only for the
// workflow the queue never ran, and goes on as from any green main: here it clears an earlier red and retires
// its unstarted fix. If merge did not ask, or left that green out of what follows, this goes red.
func TestMovedMergeAfterTheQueuesRunCoversMain(t *testing.T) {
	w := movedMergeAfterNew(t)
	w.covered()
	w.workflows("ci", "release")
	release := func(conclusion string) string {
		return movedMergeAfterPage("workflow_runs", strings.TrimSuffix(movedMergeAfterWorkflowRun("release", movedMergeAfterOid, conclusion, 700), "}")+
			`,"event":"push","head_branch":"main"}`)
	}
	w.put("ci.yml", "on:\n  pull_request:\n  merge_group:\n  push:\n    branches: [main]")
	w.put("wfruns.1", release(""))
	w.put("wfruns", release("success"))
	// The PR is an older red's fix, as no other story merges while a red is open.
	fix, open := movedMergeAfterFix(strings.Repeat("4", 40)), movedMergeAfterFix(movedMergeAfterOther)
	w.write("proj/.swarm/events.tsv", "2026-10-18T09:00:00Z\tmain-red\t"+strings.Repeat("4", 40)+"\t-\to/r main test (failure)\n"+
		"2026-10-18T10:00:00Z\tmain-red\t"+movedMergeAfterOther+"\t-\to/r main test (failure)\n")
	if err := os.Remove(w.proj + "/docs/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	w.story("proj", fix, "status: review", "kind: code", "prs: "+movedMergeAfterURL)
	w.story("proj", open, "status: ready", "kind: code")
	w.has("merge's output", w.merge(0, nil), movedMergeAfterCovered)
	w.has("events.tsv", w.events(), "|main-ci "+fix+" ok (queue run on aaaaaaa)|", "|reconcile "+fix+" ok (finished)", "main-green "+movedMergeAfterOid+" o/r main "+movedMergeAfterOther)
	if left := w.read("proj/docs/stories/" + open + ".md"); left != "" {
		w.Errorf("the red's unstarted fix is still there: %q", left)
	}
	calls := w.read("fx/gh.log")
	if n := strings.Count(calls, "/actions/workflows/release.yml/runs?"); n != 2 {
		w.Errorf("read release.yml's runs %d times, want until green, 2:\n%s", n, calls)
	}
	w.hasNo("gh.log", calls, "/actions/workflows/ci.yml/runs")
}

// With merge_admin = on merge reads main's rules before it passes --admin, and refuses one --admin would skip.
// If merge did not ask, it would bypass a rule nobody agreed to: this goes red.
func TestMovedMergeAfterAdminReadsTheRules(t *testing.T) {
	for _, tc := range []struct {
		name, params string
		code, merges int
	}{
		{"a rule --admin skips", `"required_review_thread_resolution":true`, 1, 0},
		{"none it skips", `"allowed_merge_methods":["squash"]`, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			w.write("proj/.claude/swarm/config", "merge = agent\nmerge_admin = on\n")
			w.put("rules", `[{"type":"pull_request","parameters":{`+tc.params+`}}]`)
			out := w.merge(tc.code, nil)
			if tc.code != 0 {
				w.has("merge's output", out, "pull_request's required_review_thread_resolution")
			}
			if n := strings.Count(w.read("fx/gh.log"), "\npr merge 7 --repo o/r --squash --match-head-commit "+movedMergeAfterHead+" --admin\n"); n != tc.merges {
				w.Errorf("merged with --admin %d times, want %d:\n%s", n, tc.merges, w.read("fx/gh.log"))
			}
		})
	}
}

const movedMergeAfterInbox = "proj/.swarm/inbox/conduct-e.md"

// movedMergeAfterNote is what a merge under one setting says and what conduct-e's inbox holds after it. No inbox
// is there with no note, and at most one note is.
type movedMergeAfterNote struct {
	name string
	set  func(*movedMergeAfterWorld)
	env  []string
	code int
	out  []string
	note []string
	bad  []string // in neither the output nor the inbox
}

func (n movedMergeAfterNote) check(w *movedMergeAfterWorld, args ...string) {
	w.Helper()
	if n.set != nil {
		n.set(w)
	}
	out := w.merge(n.code, n.env, args...)
	inbox := w.read(movedMergeAfterInbox)
	w.has("merge's output", out, n.out...)
	w.has("conduct-e's inbox", inbox, n.note...)
	w.hasNo("merge's output and the inbox", out+inbox, n.bad...)
	if got, want := strings.Count("\n"+inbox, "\nFrom the lead"), min(len(n.note), 1); got != want {
		w.Errorf("conduct-e got %d notes, want %d:\n%s", got, want, inbox)
	}
}

// lock holds reconcile's lock as a reconcile that still runs, this test, does.
func (w *movedMergeAfterWorld) lock() {
	w.write("proj/.swarm/reconcile.lock/holder", fmt.Sprintf("%d 2026-12-08T09:08:00Z reconcile\n", os.Getpid()))
}

// Once story s has merged, its epic's conductor hears it in one note: the stories it freed, or why to start none.
// A herdr that hangs, or lists nothing it can read, costs a warning and never the merge. If merge told no
// conductor, called a story ready on a red main or after a failed reconcile, waited on herdr past its bound or
// failed for a note, a row goes red.
func TestMovedMergeAfterStoryNote(t *testing.T) {
	const merged = "The PR " + movedMergeAfterURL + " of story s just merged"
	const override = "This overrides the startable pass after this note: do not start any story whose depends_on names s."
	const alone = "ready now: s2 (of epic e); no conductor runs for it yet"
	onMerge := func(files ...string) func(*movedMergeAfterWorld) {
		return func(w *movedMergeAfterWorld) {
			w.put("on-merge", `for f in `+strings.Join(files, " ")+`; do : > "$FX/agents.$f"; done`)
		}
	}
	for _, tc := range []movedMergeAfterNote{
		{name: "it frees s2", out: []string{"noted conduct-e"},
			note: []string{merged + ", and these stories of epic e are ready now: s2. Start them now"}, bad: []string{"s3"}},
		{name: "the queue merged another head", code: 1, bad: []string{"ready now"},
			set: func(w *movedMergeAfterWorld) {
				w.queue(movedMergeAfterLanded)
				w.put("queue", strings.Replace(w.read("fx/queue"), movedMergeAfterHead, movedMergeAfterOther, 1))
			},
			note: []string{merged + ", but the merge queue merged a head nobody checked (#7 merged at head 2222222", override}},
		{name: "main is red", code: 1, bad: []string{"Start them now"},
			set:  func(w *movedMergeAfterWorld) { w.checks(movedMergeAfterOid, movedMergeAfterRun("test", "failure", 2)) },
			note: []string{merged + ", but CI on main at aaaaaaa is not green (red), so start none", override}},
		{name: "herdr hangs", env: []string{conductorNoteWaitEnv + "=1"}, set: onMerge("hang"),
			out: []string{"warning: herdr cannot list its agents, so conduct-e was not told that s2 are ready"}},
		// The answer has 4 s, as a new process can take one of them on a loaded machine.
		{name: "herdr hangs after one answer", env: []string{conductorNoteWaitEnv + "=4"}, set: onMerge("pass", "hang"),
			out: []string{"warning: could not note conduct-e that s2 are ready"}},
		{name: "herdr's list is no JSON", set: onMerge("garbage"),
			out: []string{"warning: herdr cannot list its agents, so conduct-e was not told that s2 are ready"}},
		{name: "reconcile fails", code: 1, env: []string{reconcileWaitVar + "=0"}, set: (*movedMergeAfterWorld).lock, bad: []string{"ready now"},
			out:  []string{"merge: reconcile failed after the merge; run swarm.sh reconcile"},
			note: []string{merged + ", but reconcile failed after it (board state: ", "/.swarm/reconcile is locked"}},
		{name: "reconcile holds the pull", note: []string{merged + ", but reconcile has not finished s yet (it is still in review)"},
			set: func(w *movedMergeAfterWorld) {
				w.story("proj", "q", "status: review", "prs: https://github.com/o/r/pull/9")
				w.put("pr.9", `{"state":"x`)
				w.git("proj", "add", "docs/stories/s.md")
				w.git("proj", "commit", "-q", "-m", "s")
			}},
		{name: "no conductor runs", out: []string{alone},
			set: func(w *movedMergeAfterWorld) { w.write("fx/agents", "t w:b\n") }},
		{name: "its conductor has reported", out: []string{alone},
			set: func(w *movedMergeAfterWorld) { w.write("proj/.swarm/conduct-e.report.md", "done\n") }},
		{name: "the inbox cannot be made", out: []string{"warning: could not note conduct-e that s2 are ready"},
			set: func(w *movedMergeAfterWorld) { w.write("proj/.swarm/inbox", "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			w.epic("proj", "e", "status: active")
			w.story("proj", "s", "status: review", "prs: "+movedMergeAfterURL, "epic: e")
			w.story("proj", "s2", "status: blocked", "depends_on: [s]", "epic: e")
			w.story("proj", "s3", "status: blocked", "depends_on: [s, x]", "epic: e")
			w.story("proj", "x", "status: ready", "kind: code", "epic: e")
			tc.check(w)
			if tc.name == "reconcile fails" {
				w.has("events.tsv", w.events(), "|reconcile - board state: ")
			}
		})
	}
}

// board has origin and the project hold base, then lands each of prs on origin alone, and makes PR 7 the pr-th of
// them, counted from 0, merged onto main green. Each is a set of board files by path under docs/, front
// matter lines joined by |, or "" for a file deleted.
func (w *movedMergeAfterWorld) board(base map[string]string, pr int, prs ...map[string]string) {
	w.Helper()
	if err := os.Remove(w.proj + "/docs/stories/s.md"); err != nil {
		w.Fatal(err)
	}
	put := func(files map[string]string) string {
		for path, lines := range files {
			if lines == "" {
				w.git("up", "rm", "-q", "docs/"+path+".md")
				continue
			}
			w.write("up/docs/"+path+".md", "---\n"+strings.ReplaceAll(lines, "|", "\n")+"\n---\n")
		}
		return w.land("land")
	}
	put(base)
	w.git("proj", "pull", "-q", "--ff-only")
	for i, files := range prs {
		oid := put(files)
		if i != pr {
			continue
		}
		var list []string
		for path := range files {
			list = append(list, `{"filename":"docs/`+path+`.md","status":"modified"}`)
			if strings.HasPrefix(path, "epics/") {
				w.put(filepath.Base(path)+".md", w.read("up/docs/"+path+".md"))
			}
		}
		w.put("files", "["+strings.Join(list, ",")+"]")
		w.landed(oid, len(files), "{}")
	}
}

// landed makes oid PR 7's merge commit, with CI green there.
func (w *movedMergeAfterWorld) landed(oid string, files int, commits string) {
	w.Helper()
	w.pr("pr", "OPEN", "null", files, commits)
	w.pr("pr.merged", "MERGED", oid, files, commits)
	w.put("commit."+oid, `{"files":[{"filename":"docs/x"}],"parents":[]}`)
	w.checks(oid, movedMergeAfterRun("test", "success", 2))
	w.runs(oid, "", movedMergeAfterWorkflowRun("ci", oid, "success", 2))
}

// movedMergeAfterInHerdr is the lead's own pane.
var movedMergeAfterInHerdr = []string{"HERDR_ENV=1", "HERDR_PANE_ID=w:lead"}

const (
	movedMergeAfterReady = "status: ready|kind: code|epic: "
	movedMergeAfterNow   = "The board PR " + movedMergeAfterURL + " just merged, and these stories of epic e are ready now: "
)

// A board merge notes conduct-e the stories it made ready and starts a conductor for each group that has none:
// not for one ready before (r0), one of a draft epic (w1), or one whose build has begun (o1). If merge lost
// what the board was before, or a start, this goes red.
func TestMovedMergeAfterBoardMergeStartsWork(t *testing.T) {
	w := movedMergeAfterNew(t)
	w.board(map[string]string{
		"epics/e": "status: active", "epics/f": "status: draft", "epics/h": "status: draft", "epics/d": "status: draft",
		"stories/r0": movedMergeAfterReady + "e", "stories/r2": "status: blocked|kind: code|epic: e",
		"stories/r3": movedMergeAfterReady + "h", "stories/f1": movedMergeAfterReady + "f", "stories/o1": "status: blocked|kind: code",
	}, 0, map[string]string{
		"epics/f": "status: active", "stories/r0": movedMergeAfterReady + "e|estimate_lines: 2", "stories/r1": movedMergeAfterReady + "e",
		"stories/r2": movedMergeAfterReady + "e", "stories/r3": movedMergeAfterReady + "e", "stories/b1": "status: ready|kind: code",
		"stories/w1": movedMergeAfterReady + "d", "stories/o1": "status: ready|kind: code",
	})
	w.write("proj-wt/o1/x", "")
	movedMergeAfterNote{env: movedMergeAfterInHerdr, note: []string{movedMergeAfterNow + "r1 r2 r3. Start them now"}, out: []string{"noted conduct-e",
		"ready now: b1 (with no epic); no conductor runs for it yet", "ready now: f1 (of epic f); no conductor runs for it yet",
		"(swarm.sh conduct --backlog)", "started: conduct-f (swarm.sh conduct f)"}, bad: []string{"r0", "w1", "o1", "swarm.sh conduct e"}}.check(w, "--board")
	starts := w.read("fx/herdr.log")
	w.has("herdr.log", starts, "\nagent start conduct-backlog-proj-", "\nagent start conduct-f ")
	if n := strings.Count(starts, "\nagent start "); n != 2 {
		w.Errorf("started %d agents, want 2:\n%s", n, starts)
	}
}

// A board PR that readies r1 of epic e, which conduct-e runs, and k1 of epic k, which none does, under one trouble
// each: merge names what it did not do and why, and starts nothing from a board it did not pull or beside a
// conductor that has stopped. If merge took any of them for a quiet board, a row goes red.
func TestMovedMergeAfterBoardNote(t *testing.T) {
	const note = movedMergeAfterNow + "r1. Start them now"
	const nothing = "\nstarted: "
	red := func(w *movedMergeAfterWorld) {
		oid := w.git("up", "rev-parse", "HEAD")
		w.checks(oid, movedMergeAfterRun("test", "failure", 2))
	}
	screen := func(text string) func(*movedMergeAfterWorld) {
		return func(w *movedMergeAfterWorld) { w.write("fx/agents.screen", text+"\n") }
	}
	for _, tc := range []movedMergeAfterNote{
		{name: "a conductor's own merge", env: []string{"SWARM_AGENT=conduct-e", "HERDR_ENV=1", "HERDR_PANE_ID=w:c"},
			note: []string{note}, out: []string{"started: conduct-k (swarm.sh conduct k)"}},
		{name: "outside herdr", note: []string{note}, out: []string{"ready now: k1 (of epic k); no conductor runs for it yet",
			"no conductor: run swarm.sh conduct k for its ready stories"}, bad: []string{nothing}},
		{name: "another reconcile pulled the board first", note: []string{note}, bad: []string{nothing},
			set: func(w *movedMergeAfterWorld) { w.put("on-merge", "git -C '"+w.proj+"' pull -q --ff-only") }},
		{name: "main is red", code: 1, env: movedMergeAfterInHerdr, set: red, bad: []string{nothing, "ready now", "conduct k"}},
		{name: "conduct-e stopped on an API error", env: movedMergeAfterInHerdr, set: screen("⏺ API Error: Connection dropped (ECONNRESET)"),
			note: []string{note}, out: []string{"no conductor started: conduct-e stopped on an API error"}, bad: []string{nothing}},
		{name: "conduct-e stopped on a model error", env: movedMergeAfterInHerdr,
			set:  screen("⏺ API Error (eu.anthropic.claude-x-9): 400 The provided model identifier is invalid."),
			note: []string{note}, out: []string{"no conductor started: conduct-e stopped on a model error"}, bad: []string{nothing}},
		{name: "conduct-e has reported", env: movedMergeAfterInHerdr, set: func(w *movedMergeAfterWorld) { w.write("proj/.swarm/conduct-e.report.md", "done\n") },
			out: []string{"ready now: r1 (of epic e); no conductor runs for it yet", "no conductor started: conduct-e has reported; read ",
				"/proj/.swarm/conduct-e.report.md and relay it, then swarm.sh close conduct-e"}},
		{name: "herdr cannot list its agents", set: func(w *movedMergeAfterWorld) { w.put("agents.fail", "") }, bad: []string{nothing, "ready now", "no conductor: run"},
			out: []string{"warning: herdr cannot list its agents, so conduct-e was not told that r1 are ready",
				"warning: herdr cannot list its agents, so which conductors run is not known; none was started for ready work"}},
		{name: "reconcile did not pull", env: movedMergeAfterInHerdr, bad: []string{nothing, "ready now", "conduct k"},
			set: func(w *movedMergeAfterWorld) {
				w.put("on-merge", "git -C '"+w.proj+"' remote set-url origin '"+w.root+"/gone'")
			},
			out: []string{"warning: reconcile did not pull ", ", so no conductor was told what " + movedMergeAfterURL + " made ready; run swarm.sh reconcile"}},
		{name: "reconcile's pull fails", env: movedMergeAfterInHerdr, bad: []string{nothing, "conduct k"},
			set: func(w *movedMergeAfterWorld) { w.story("proj", "r1", "status: draft") },
			out: []string{"warning: reconcile failed after the merge (reconcile: cannot pull", "run swarm.sh reconcile\n"}, note: []string{"but reconcile failed after it"}},
		{name: "reconcile is locked out", env: []string{reconcileWaitVar + "=0"}, set: (*movedMergeAfterWorld).lock,
			out:  []string{"warning: reconcile failed after the merge (board state:"},
			note: []string{"The board PR " + movedMergeAfterURL + " just merged, but reconcile failed after it (board state: ", "/.swarm/reconcile is locked"}},
		{name: "reconcile is locked out and herdr hangs", env: []string{reconcileWaitVar + "=0", conductorNoteWaitEnv + "=1"},
			set: func(w *movedMergeAfterWorld) { w.lock(); w.put("on-merge", `: > "$FX/agents.hang"`) },
			out: []string{"warning: herdr cannot list its agents, so no conductor was told that " + movedMergeAfterURL + " merged"}},
		{name: "reconcile is locked out and herdr's list is no JSON", env: []string{reconcileWaitVar + "=0"},
			set: func(w *movedMergeAfterWorld) { w.lock(); w.put("on-merge", `: > "$FX/agents.garbage"`) },
			out: []string{"warning: herdr cannot list its agents, so no conductor was told that " + movedMergeAfterURL + " merged"}},
		{name: "the inbox cannot be made", set: func(w *movedMergeAfterWorld) { w.write("proj/.swarm/inbox", "") },
			out: []string{"warning: could not note conduct-e that r1 are ready"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			w.board(map[string]string{"epics/e": "status: active", "epics/k": "status: active"}, 0,
				map[string]string{"stories/r1": movedMergeAfterReady + "e", "stories/k1": movedMergeAfterReady + "k"})
			tc.check(w, "--board")
			starts := strings.Count(w.read("fx/herdr.log"), "\nagent start ")
			if none := slices.Contains(tc.bad, nothing); none && starts != 0 {
				w.Errorf("started %d conductors, want none:\n%s", starts, w.read("fx/herdr.log"))
			}
		})
	}
}

// The note names what PR 7 itself made ready: read at its own merge commit's first parent, or for a rebased PR
// before its first commit, not off a board PR merged before it or in one push after it. If merge read the board
// at another commit, a row goes red.
func TestMovedMergeAfterBoardNoteNamesItsOwnStories(t *testing.T) {
	base := map[string]string{"epics/e": "status: active", "epics/g": "status: draft", "stories/g1": movedMergeAfterReady + "g",
		"stories/r2": "status: blocked|kind: code|epic: e", "stories/r7": "status: blocked|kind: code|epic: e"}
	before := map[string]string{"stories/r1": movedMergeAfterReady + "e", "stories/r2": movedMergeAfterReady + "e", "epics/g": "status: active"}
	own := map[string]string{"stories/r3": movedMergeAfterReady + "e", "stories/r2": movedMergeAfterReady + "e|estimate_lines: 1",
		"epics/g": "status: active|title: g2", "stories/r7": "status: blocked|kind: code|epic: e|estimate_lines: 1"}
	after := map[string]string{"stories/r7": movedMergeAfterReady + "e", "stories/r3": movedMergeAfterReady + "e|estimate_lines: 2"}
	for _, tc := range []struct {
		name string
		set  func(*movedMergeAfterWorld)
	}{
		{"merged directly", func(w *movedMergeAfterWorld) { w.board(base, 1, before, own, after) }},
		{"in one push of the merge queue", func(w *movedMergeAfterWorld) {
			w.board(base, 1, before, own, after)
			oid, tip := w.git("up", "rev-parse", "HEAD^"), w.git("up", "rev-parse", "HEAD")
			w.queue(movedMergeAfterQueued, strings.ReplaceAll(movedMergeAfterLanded, movedMergeAfterOid, oid))
			w.put("basehead", `{"commit":{"sha":"`+tip+`"}}`)
			w.checks(tip, movedMergeAfterRun("test", "success", 2))
			w.runs(tip, "", movedMergeAfterWorkflowRun("ci", tip, "success", 2))
			// CI runs on the commit pushed, never on PR 7's own.
			w.checks(oid)
			w.runs(oid, "")
		}},
		{"rebased, in two commits", func(w *movedMergeAfterWorld) {
			w.board(base, 2, before, map[string]string{"stories/r3": movedMergeAfterReady + "e"}, map[string]string{"stories/r3": movedMergeAfterReady + "e|estimate_lines: 1"})
			w.put("repo", `{"squashMergeAllowed":false,"mergeCommitAllowed":false,"rebaseMergeAllowed":true}`)
			w.landed(w.git("up", "rev-parse", "HEAD"), 1, "{},{}")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterNew(t)
			tc.set(w)
			movedMergeAfterNote{note: []string{movedMergeAfterNow + "r3. Start them now"}, bad: []string{"r1", "r2", "r7", "g1"}}.check(w, "--board")
		})
	}
}

// reconcile clears what waited before it pulls a board merge: q, whose PR merged, is finished though the pull
// deletes its file, and z, whose PR closed, goes back to ready, which PR 7 did not do. If the note went
// before reconcile, or took z for the PR's, this goes red.
func TestMovedMergeAfterBoardNoteAfterReconcile(t *testing.T) {
	w := movedMergeAfterNew(t)
	const q, z = "status: review|kind: code|epic: e|prs: https://github.com/o/r/pull/9", "status: review|kind: code|epic: e|prs: https://github.com/o/r/pull/11"
	w.board(map[string]string{"epics/e": "status: active", "stories/q": q, "stories/z": z}, 0,
		map[string]string{"stories/q": "", "stories/z": z + "|estimate_lines: 3", "stories/r1": movedMergeAfterReady + "e"})
	w.git("proj", "worktree", "add", "-q", "-b", "story/z", w.root+"/proj-wt/z")
	w.put("pr.9", `{"state":"MERGED"}`)
	w.put("pr.11", `{"state":"CLOSED"}`)
	movedMergeAfterNote{note: []string{movedMergeAfterNow + "r1. Start them now"}, out: []string{"back to ready: z"}}.check(w, "--board")
	w.has("events.tsv", w.events(), "|reconcile q ok")
	w.hasNo("merge's output", w.out, "ready now: ")
}

// A release the queue's run covers updates the plugin, as one on any green main does. If merge left the covered
// green out of the release's end, the plugin would stay on the old version: this goes red.
func TestMovedMergeAfterACoveredReleaseUpdatesThePlugin(t *testing.T) {
	w := movedMergeAfterNew(t)
	const plugin = ".claude-plugin/plugin.json"
	version := func(v string) string {
		return `{"name":"x","version":"` + v + `","hooks":{},"repository":"https://github.com/o/r"}`
	}
	home := mainPlugin(t)
	if err := os.Symlink(w.root+"/up/.claude-plugin", home+"/.claude-plugin"); err != nil {
		t.Fatal(err)
	}
	scripts, err := filepath.Abs("../../scripts")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(scripts, home+"/scripts"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(w.proj + "/docs/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	w.write("up/"+plugin, version("1.2.0"))
	w.write("claude/plugins/installed_plugins.json", `{"version":2,"plugins":{"swarm-dev@swarm-dev":[{"scope":"user","installPath":"x","version":"1.2.0"}]}}`)
	w.write("up/docs/retros/v1.3.0.md", "---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n\n# Retro: v1.3.0\n")
	base := w.land("retro")
	w.git("up", "update-ref", "refs/tags/v1.2.0", "HEAD")
	w.covered()
	w.put("files", `[{"filename":"`+plugin+`","status":"modified"}]`)
	w.put("commit."+movedMergeAfterOid, `{"files":[{"filename":"`+plugin+`"}],"parents":[{"sha":"`+base+`"}]}`)
	w.put("plugin.json", version("1.2.0"))
	w.put("plugin.json."+movedMergeAfterHead, version("1.3.0"))
	var assets []string
	for _, a := range []string{"swarm-darwin-arm64", "swarm-darwin-amd64", "swarm-linux-arm64", "swarm-linux-amd64",
		"ghshim-darwin-arm64", "ghshim-darwin-amd64", "ghshim-linux-arm64", "ghshim-linux-amd64", "SHA256SUMS", "THIRD-PARTY-LICENSES"} {
		assets = append(assets, `{"name":"`+a+`","state":"uploaded"}`)
	}
	w.put("release", `{"draft":false,"assets":[`+strings.Join(assets, ",")+`]}`)
	out := w.merge(0, []string{envHome + "=" + home, mergeEnvPlugin + "=swarm-dev@swarm-dev", mergeEnvMarket + "=swarm-dev"}, "--release")
	w.has("merge's output", out, movedMergeAfterCovered)
	if got, want := w.read("fx/claude.log"), "plugin marketplace update swarm-dev\nplugin update swarm-dev@swarm-dev\n"; got != want {
		w.Errorf("claude ran %q, want %q; merge said:\n%s", got, want, out)
	}
}

// movedMergeAfterReds is a world whose project clone holds main's commits a then b, and x, y and origin's c
// by name: x and y are two children of a's parent, c a child of b that only origin has, and f is in no clone.
type movedMergeAfterReds struct {
	*movedMergeAfterWorld
	sha map[string]string
}

func movedMergeAfterRedsNew(t *testing.T) movedMergeAfterReds {
	w := movedMergeAfterReds{movedMergeAfterNew(t), map[string]string{"f": strings.Repeat("f", 40)}}
	if err := os.Remove(w.proj + "/docs/stories/s.md"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b"} {
		w.sha[n] = w.land1(n)
	}
	w.git("proj", "pull", "-q", "--ff-only")
	for _, n := range []string{"x", "y"} {
		w.sha[n] = w.git("proj", "commit-tree", "-p", "HEAD~2", "-m", n, "HEAD^{tree}")
	}
	w.sha["c"] = w.land1("c")
	w.write("proj/.claude/swarm/config", "merge = agent\nrepos_dir = "+w.root+"/repos\n")
	for name, repo := range map[string]string{"rx": "other/repo", "px": "o/r"} {
		if err := os.MkdirAll(w.root+"/repos/"+name, 0o755); err != nil {
			t.Fatal(err)
		}
		w.git("repos/"+name, "init", "-q")
		w.git("repos/"+name, "remote", "add", "origin", "https://github.com/"+repo+".git")
	}
	return w
}

// land1 is an empty commit on origin's main.
func (w movedMergeAfterReds) land1(name string) string {
	w.git("up", "commit", "-q", "--allow-empty", "-m", name)
	return w.git("up", "rev-parse", "HEAD")
}

// red runs what wait --lead starts for a red main of repo at the commit name, and gives what it printed.
func (w movedMergeAfterReds) red(repo, name string, env ...string) string {
	w.Helper()
	w.head(name, "failure")
	code, out := w.run(env, fixMainRunName, repo, "main", w.sha[name])
	if code != 0 {
		w.Errorf("the red at %s of %s: exit %d:\n%s", name, repo, code, out)
	}
	return out
}

// green runs reconcile with CI on main green at its head, the commit name.
func (w movedMergeAfterReds) green(name string) {
	w.Helper()
	w.head(name, "success")
	if code, out := w.run(nil, "reconcile"); code != 0 {
		w.Errorf("reconcile, main green at %s: exit %d:\n%s", name, code, out)
	}
}

func (w movedMergeAfterReds) head(name, conclusion string) {
	w.Helper()
	w.put("head", w.sha[name])
	w.checks(w.sha[name], movedMergeAfterRun("test", conclusion, 2))
	w.runs(w.sha[name], "", movedMergeAfterWorkflowRun("ci", w.sha[name], conclusion, 2))
	w.put("run.2", "test\tRun tests\t2026-10-18T10:00:01.1Z FAIL tests/a_test.sh")
	w.put("commit."+w.sha[name], `{"files":[{"filename":"bin/x"}],"parents":[]}`)
}

// start makes the worktree a build of the red's fix would have.
func (w movedMergeAfterReds) start(name string) {
	w.Helper()
	w.write("proj-wt/"+movedMergeAfterFix(w.sha[name])+"/x", "")
}

// want fails the test unless the fixes on the board are left's and events.tsv retired those of retired, each
// "<name> <why>", a fix in it written as fix-<name>.
func (w movedMergeAfterReds) want(left string, retired ...string) {
	w.Helper()
	named := func(text string) string {
		for name, sha := range w.sha {
			text = strings.ReplaceAll(strings.ReplaceAll(text, movedMergeAfterFix(sha), "fix-"+name), sha[:7], name)
		}
		return text
	}
	files, _ := filepath.Glob(w.proj + "/docs/stories/fix-main-*.md")
	var got, gone []string
	for _, f := range files {
		got = append(got, strings.TrimPrefix(named(strings.TrimSuffix(filepath.Base(f), ".md")), "fix-"))
	}
	slices.Sort(got)
	for _, l := range strings.Split(w.events(), "|") {
		if why, ok := strings.CutPrefix(named(l), "fix-main fix-"); ok {
			gone = append(gone, why)
		}
	}
	if strings.Join(got, " ") != left || !slices.Equal(gone, retired) {
		w.Errorf("the fixes left are of %q, retired %q; want %q, %q; the last run said:\n%s", got, gone, left, retired, w.out)
	}
}

// next fails the test unless swarm.sh next names the fix of the red at name.
func (w movedMergeAfterReds) next(name string) {
	w.Helper()
	if _, out := w.run(nil, "next"); !strings.Contains("\n"+out, "\nfix-main "+movedMergeAfterFix(w.sha[name])+"\n") {
		w.Errorf("next said %q; want the fix of %s, %s", out, name, w.sha[name][:7])
	}
}

// Which open fix a red main keeps goes by commit ancestry in the project's clone, not by the order CI ended in; with
// no ancestry to read, the second red takes the first's fix into its own. Each case runs the real red,
// green and next. If the command read no ancestry, asked the wrong clone, never fetched, or lost a hold, a
// started build or a green, a case goes red.
func TestMovedMergeAfterRedsRetireByAncestry(t *testing.T) {
	for name, run := range map[string]func(movedMergeAfterReds){
		"the newer red first": func(w movedMergeAfterReds) {
			w.red(".", "b")
			w.has("the older red's run", w.red(".", "a"), "\nstory: "+w.proj+"/docs/stories/"+movedMergeAfterFix(w.sha["b"])+
				".md, whose red descends from "+w.sha["a"][:7]+", so it covers this red too\n")
			w.want("b", "a retired: superseded by fix-b")
			w.next("b")
		},
		"the older red first, the newer one only fetched": func(w movedMergeAfterReds) {
			w.red(".", "b")
			w.red(".", "c")
			w.want("c", "b retired: superseded by fix-c")
		},
		"neither descends from the other": func(w movedMergeAfterReds) {
			w.red(".", "x")
			w.red(".", "y")
			w.want("x y")
		},
		"a commit no clone has": func(w movedMergeAfterReds) {
			w.red(".", "f")
			w.red(".", "a")
			w.want("a f")
		},
		"a fix already building": func(w movedMergeAfterReds) {
			w.start("a")
			w.red(".", "a")
			w.red(".", "b")
			w.want("a b")
		},
		"a red a green cleared while its fix was building": func(w movedMergeAfterReds) {
			w.start("b")
			w.red(".", "b")
			w.green("b")
			w.red(".", "a")
			w.want("a b")
			w.next("a")
		},
		"another repo's reds, then its green": func(w movedMergeAfterReds) {
			w.red("rx", "b")
			w.red("rx", "a")
			w.want("a", "b retired: moved into fix-a")
			w.next("a")
			w.green("b")
			w.want("", "b retired: moved into fix-a", "a retired: CI on main is green at b")
		},
		"another repo's fix under the lead's hold": func(w movedMergeAfterReds) {
			w.red("rx", "b")
			if code, out := w.run(nil, "hold", "--lead", movedMergeAfterFix(w.sha["b"]), "reading its logs"); code != 0 {
				w.Fatalf("hold: exit %d: %s", code, out)
			}
			w.red("rx", "a")
			w.want("a b")
		},
		"a red events.tsv cannot take": func(w movedMergeAfterReds) {
			w.red("rx", "b")
			events := w.proj + "/.swarm/events.tsv"
			if err := os.Chmod(events, 0o444); err != nil {
				w.Fatal(err)
			}
			w.has("the red's run", w.red("rx", "a"), "warning: main-red "+w.sha["a"][:7]+" is not in")
			w.want("a b")
		},
		"a project clone with no origin": func(w movedMergeAfterReds) {
			w.git("proj", "remote", "remove", "origin")
			w.red("px", "b")
			w.red("px", "a")
			w.want("a", "b retired: moved into fix-a")
		},
		"a red logged while reconcile reads CI": func(w movedMergeAfterReds) {
			w.red(".", "a")
			line := "2026-10-18T10:00:01Z\tmain-red\t" + w.sha["b"] + "\t-\to/r main test (failure)"
			w.story("proj", movedMergeAfterFix(w.sha["b"]), "kind: code", "status: ready")
			w.put("on-checks", "echo '"+line+"' >> '"+w.proj+"/.swarm/events.tsv'; rm \"$FX/on-checks\"")
			w.green("c")
			w.hasNo("events.tsv", w.events(), "main-green")
			w.next("b")
		},
	} {
		t.Run(name, func(t *testing.T) { run(movedMergeAfterRedsNew(t)) })
	}
}

// Two reds at once each ask gh before they take the lock: with gh slower than the lock's wait, both still write
// their story, and the newer covers the older. If the reads went under the lock, one red would get no
// story: this goes red.
func TestMovedMergeAfterTwoRedsAtOnce(t *testing.T) {
	w := movedMergeAfterRedsNew(t)
	w.head("a", "failure")
	w.head("b", "failure")
	w.put("slow", "")
	var cmds [2]*exec.Cmd
	var outs [2]bytes.Buffer
	for i, name := range []string{"a", "b"} {
		cmds[i] = exec.Command(os.Args[0], fixMainRunName, ".", "main", w.sha[name])
		cmds[i].Dir, cmds[i].Env = w.proj, append(slices.Clone(w.env), stateLockWaitVar+"=1", "STUB_HEAD="+w.sha[name])
		cmds[i].Stdout, cmds[i].Stderr = &outs[i], &outs[i]
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Errorf("a red's run: %v", err)
		}
		w.has("a red's run", "\n"+outs[i].String(), "\nfix-main: test (failure) on ")
	}
	w.want("b", "a retired: superseded by fix-b")
}

// A git that hangs holds a red's run no longer than the bound on each read: a fetch and the ls-remote after it are
// both cut and the run judges by what the clone has; a merge-base cut says nothing, so both fixes stay. If a
// read lost its bound, the run would outlast the hang, or take its end for an answer: this goes red.
func TestMovedMergeAfterRedsBoundGit(t *testing.T) {
	const hang, limit = 37, 30 * time.Second // two 1 s bounds and slack for process starts, under the hang
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, first, second, want, cut string }{
		{"fetch and ls-remote", "a", "f", "a f", "fetch\nls-remote\n"},
		{"merge-base", "b", "a", "a b", "merge-base\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := movedMergeAfterRedsNew(t)
			stub := "#!/bin/sh\ncase \" $* \" in\n"
			for read, pattern := range map[string]string{"fetch": `*" fetch "*`, "ls-remote": `*" ls-remote "*`, "merge-base": `*" merge-base "*--is-ancestor*`} {
				stub += "  " + pattern + ") echo " + read + " >> '" + w.fx + "/hung'; exec sleep " + strconv.Itoa(hang) + " ;;\n"
			}
			if err := os.Mkdir(w.root+"/hang", 0o755); err != nil {
				t.Fatal(err)
			}
			writeExecutable(t, w.root+"/hang/git", stub+"esac\nexec '"+git+"' \"$@\"\n")
			// macOS checks a new script on its first run: here, so no read's bound is spent on it.
			if err := exec.Command(w.root+"/hang/git", "--version").Run(); err != nil {
				t.Fatal(err)
			}
			w.red(".", tc.first)
			start := time.Now()
			w.red(".", tc.second, refsWaitEnv+"=1", "PATH="+w.root+"/hang:"+w.root+"/bin:"+os.Getenv("PATH"))
			if took := time.Since(start); took > limit {
				w.Errorf("the run took %v, want under %v", took, limit)
			}
			w.want(tc.want)
			if got := w.read("fx/hung"); got != tc.cut {
				w.Errorf("the reads cut were %q, want %q", got, tc.cut)
			}
		})
	}
}
