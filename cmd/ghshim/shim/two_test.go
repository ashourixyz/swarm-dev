package shim

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/ghenv"
)

// These tests run the shim over a stub gh that answers a read by each of its forms.

// twoGh logs its arguments to $STUB/calls, then runs $STUB/rest for a REST call of a repo and $STUB/own for
// any other. With -i, twoAnswer prints the reply's headers before REST's PR 7 through the call's --jq.
const twoGh = `#!/bin/sh
echo "$*" >> "$STUB/calls"
q=. prev=
for a in "$@"; do [ "$prev" != --jq ] || q="$a"; prev="$a"; done
case "$1 $2" in "api repos/"*) . "$STUB/rest" ;; *) . "$STUB/own" ;; esac
`

// What each form does in a case: gh's answers, its failures, and the ways a TERM ends it.
const (
	twoOwn    = `echo '{"state":"OPEN"}'`
	twoAnswer = `printf 'HTTP/2.0 200 OK\r\nEtag: "e1"\r\nX-Ratelimit-Remaining: %s\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Reset: 4102444800\r\nX-Ratelimit-Resource: core\r\n\r\n' "${LEFT:-4000}"
echo '{"number":7,"state":"open","merged_at":null,"full_name":"o/r"}' | jq -r "$q"`
	twoNotFound  = `echo "gh: Not Found (HTTP 404)" >&2; exit 1`
	twoSpent     = `echo "GraphQL: API rate limit already exceeded for user ID 1." >&2; exit 4`
	twoSpentSaid = "GraphQL: API rate limit already exceeded for user ID 1.\n"
	twoSecondary = `echo "GraphQL: You have exceeded a secondary rate limit. Please wait a few minutes." >&2; exit 1`
	twoTerm      = `kill -TERM "$PPID"; exec sleep 20` // TERM to the shim, which hands it to gh
	twoTermGh    = `kill -TERM $$; exec sleep 20`      // TERM to gh alone
)

// twoView is the read most cases make, and twoREST its REST call as the stub logs it.
var twoView = []string{"pr", "view", "7", "-R", "o/r", "--json", "state"}

const (
	twoViewCall = "pr view 7 -R o/r --json state"
	twoREST     = `api repos/o/r/pulls/7 --jq {state: (if .merged_at then "MERGED" else (.state | ascii_upcase) end)} | tojson -i`
)

// twoFx is a shim over twoGh, its log in the folder swarm, run in an empty folder.
type twoFx struct {
	t                *testing.T
	d                ghShimDeps
	root, swarm, cwd string
}

// twoNew makes a fixture under mode, its gh's GraphQL calls doing own and its REST calls rest.
func twoNew(t *testing.T, mode, own, rest string) twoFx {
	t.Helper()
	path := os.Getenv("PATH")
	d, _, root := ghShimTestSetup(t)
	f := twoFx{t: t, d: d, root: root, swarm: filepath.Join(root, ".swarm"), cwd: filepath.Join(root, "cwd")}
	f.d.through = gh.Shim{}
	wrapperProgram(t, filepath.Join(root, "bin", "gh"), twoGh)
	f.does(own, rest)
	ghShimTestMust(t, os.MkdirAll(f.swarm, 0o755))
	ghShimTestMust(t, os.MkdirAll(f.cwd, 0o755))
	t.Chdir(f.cwd)
	for name, value := range map[string]string{"PATH": filepath.Join(root, "bin") + ":" + path, "STUB": root, ghenv.API: mode,
		agentenv.SwarmGhLog: filepath.Join(f.swarm, "gh-calls.tsv"), "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CEILING_DIRECTORIES": root} {
		t.Setenv(name, value)
	}
	return f
}

// does sets what each form does from now on.
func (f twoFx) does(own, rest string) {
	f.t.Helper()
	ghShimTestMust(f.t, os.WriteFile(filepath.Join(f.root, "own"), []byte(own+"\n"), 0o600))
	ghShimTestMust(f.t, os.WriteFile(filepath.Join(f.root, "rest"), []byte(rest+"\n"), 0o600))
}

// twoRan is one run of the shim: what it printed, its exit, and the gh calls it made.
type twoRan struct {
	code     int
	out, err string
	calls    []string
}

// run is one run of the shim with args.
func (f twoFx) run(args ...string) twoRan {
	f.t.Helper()
	f.t.Setenv(ghShimDepth, "0")
	code := ghShim(f.d, "/no/such/shim", args)
	out, _ := ghShimTestRead(f.t, f.d.files.Stdout, f.root)
	stderr, _ := ghShimTestRead(f.t, f.d.files.Stderr, f.root)
	calls := f.read(filepath.Join(f.root, "calls"))
	_ = os.Remove(filepath.Join(f.root, "calls"))
	return twoRan{code, out, stderr, strings.Split(strings.TrimSuffix(calls, "\n"), "\n")}
}

// want fails unless got is want.
func (f twoFx) want(name string, got, want twoRan) {
	f.t.Helper()
	if got.code != want.code || got.out != want.out || got.err != want.err || !slices.Equal(got.calls, want.calls) {
		f.t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q;\nwant %d, %q, %q, %q",
			name, got.code, got.out, got.err, got.calls, want.code, want.out, want.err, want.calls)
	}
}

// read is the file at path, "" for none.
func (f twoFx) read(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

// marked is how many seconds ahead the mark of a spent GraphQL budget is, 0 for none.
func (f twoFx) marked() int64 {
	until, _ := strconv.ParseInt(strings.TrimSpace(f.read(filepath.Join(f.swarm, "gh-graphql-spent"))), 10, 64)
	return max(0, until-time.Now().Unix())
}

// With gh_api = rest a read is one REST call, prints GraphQL's bytes, and is logged as that call. If the
// shim ignored the mode, or logged the caller's arguments, this goes red.
func TestGhShimRESTForm(t *testing.T) {
	f := twoNew(t, "graphql", twoOwn, twoAnswer)
	own := f.run(twoView...)
	f.want("graphql", own, twoRan{out: "{\"state\":\"OPEN\"}\n", calls: []string{twoViewCall}})
	t.Setenv(ghenv.API, "rest")
	f.want("rest", f.run(twoView...), twoRan{out: own.out, calls: []string{twoREST}})
	_, lines, _ := strings.Cut(f.read(filepath.Join(f.swarm, "gh-calls.tsv")), "\n")
	if _, line, _ := strings.Cut(lines, "\t"); line != "-\t-\tapi repos/o/r/pulls/:id\trest\t-\t0\n" {
		t.Errorf("the REST read's log line is %q", line)
	}
}

// With both forms failing, whichever is first: two gh calls, and the call's own stderr and exit code. If
// the fallbacks called each other, or REST's error were printed, this goes red. A refusal of GraphQL leaves
// the mark in either order.
func TestGhShimBothFormsFail(t *testing.T) {
	for mode, calls := range map[string][]string{"rest": {twoREST, twoViewCall}, "graphql": {twoViewCall, twoREST}} {
		t.Run(mode, func(t *testing.T) {
			f := twoNew(t, mode, twoSpent, twoNotFound)
			f.want("both fail", f.run(twoView...), twoRan{code: 4, err: twoSpentSaid, calls: calls})
			if s := f.marked(); s < 240 || s > 300 {
				t.Errorf("the mark is %d seconds ahead; want about 300", s)
			}
		})
	}
	f := twoNew(t, "rest", twoOwn, twoNotFound)
	f.want("REST alone fails", f.run(twoView...), twoRan{out: "{\"state\":\"OPEN\"}\n", calls: []string{twoREST, twoViewCall}})
	f = twoNew(t, "graphql", twoNotFound, twoAnswer)
	f.want("GraphQL fails with budget left", f.run(twoView...), twoRan{code: 1, err: "gh: Not Found (HTTP 404)\n", calls: []string{twoViewCall}})
}

// GraphQL refused for a spent budget: REST's answer, nothing on stderr, two calls and a mark 5 minutes
// ahead, so the next read is one call, by REST, though gh-rate shows GraphQL with room. If the retry went,
// the refusal were printed, or the rule did not read the mark, this goes red.
func TestGhShimGraphQLSpent(t *testing.T) {
	for _, mode := range []string{"", "graphql", "auto"} {
		t.Run("mode "+mode, func(t *testing.T) {
			f := twoNew(t, mode, twoSpent, twoAnswer)
			const room = "graphql 5000 5000 4102444800\n"
			ghShimTestMust(t, os.WriteFile(filepath.Join(f.swarm, ghShimRateName), []byte(room), 0o600))
			answer := twoRan{out: "{\"state\":\"OPEN\"}\n", calls: []string{twoViewCall, twoREST}}
			f.want("the refused read", f.run(twoView...), answer)
			if s := f.marked(); s < 240 || s > 300 {
				t.Errorf("the mark is %d seconds ahead; want about 300", s)
			}
			answer.calls = []string{twoREST}
			f.want("the next read", f.run(twoView...), answer)
		})
	}
}

// A secondary limit spends no budget: its error is the caller's, with one call and no mark. If it counted
// as a spent budget, this goes red.
func TestGhShimSecondaryLimit(t *testing.T) {
	f := twoNew(t, "graphql", twoSecondary, twoAnswer)
	f.want("a secondary limit", f.run(twoView...), twoRan{code: 1, err: "GraphQL: You have exceeded a secondary rate limit. Please wait a few minutes.\n", calls: []string{twoViewCall}})
	if s := f.marked(); s != 0 {
		t.Errorf("the mark is %d seconds ahead; want none", s)
	}
}

// A call with no REST form reaches gh as it is in every mode, a refused one with no second call and no
// mark. If the shim rewrote one, or retried it, this goes red.
func TestGhShimOtherCallsUnchanged(t *testing.T) {
	for _, mode := range []string{"auto", "graphql", "rest"} {
		f := twoNew(t, mode, twoSpent, twoAnswer)
		for _, call := range []string{"pr merge 7 -R o/r --squash", "pr ready 7 -R o/r", "api graphql -f query=q",
			"pr view 7 -R o/r --json state,reviewDecision", "pr view 7 -R o/r --web"} {
			f.want(mode, f.run(strings.Fields(call)...), twoRan{code: 4, err: twoSpentSaid, calls: []string{call}})
		}
		if s := f.marked(); s != 0 {
			t.Errorf("%s: the mark is %d seconds ahead; want none", mode, s)
		}
	}
}

// A TERM ends the read at the run it lands in, whether the shim got it or gh alone: the shim exits 143 and
// starts no other gh. If a signal counted as a failed try, a row goes red.
func TestGhShimSignalIsFinal(t *testing.T) {
	for _, c := range []struct {
		name, mode, own, rest string
		calls                 []string
	}{
		{"the REST try", "rest", twoOwn, twoTerm, []string{twoREST}},
		{"the GraphQL try", "graphql", twoTerm, twoAnswer, []string{twoViewCall}},
		{"the REST fallback", "graphql", twoSpent, twoTerm, []string{twoViewCall, twoREST}},
		{"the GraphQL fallback", "rest", twoTerm, twoNotFound, []string{twoREST, twoViewCall}},
		{"gh alone, by REST", "rest", twoOwn, twoTermGh, []string{twoREST}},
		{"gh alone, by GraphQL", "graphql", "echo 'API rate limit' >&2; " + twoTermGh, twoAnswer, []string{twoViewCall}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := twoNew(t, c.mode, c.own, c.rest)
			if got := f.run(twoView...); got.code != 143 || !slices.Equal(got.calls, c.calls) {
				t.Errorf("exit %d after the calls %q; want 143 after %q", got.code, got.calls, c.calls)
			}
		})
	}
}

// A read that names no repo takes the folder's only when every remote names one repo on github.com and gh's
// own default is no other. If the shim used gh's {owner} placeholder, or took a remote alone, a row goes red.
func TestGhShimFolderRepo(t *testing.T) {
	const origin = "remote add origin https://github.com/o/r.git"
	for _, c := range []struct {
		name string
		git  []string
		rest bool
	}{
		{"one repo, by both URL forms", []string{origin, "remote add up git@github.com:o/r.git"}, true},
		{"gh's default is a remote", []string{origin, "config remote.origin.gh-resolved base"}, true},
		{"gh's default is another repo", []string{origin, "config remote.origin.gh-resolved up/r"}, false},
		{"another host", []string{"remote add origin https://git.example.com/o/r"}, false},
		{"an ssh alias", []string{"remote add origin work:o/r.git"}, false},
		{"a folder", []string{"remote add origin o/r"}, false},
		{"two repos", []string{origin, "remote add up https://github.com/up/r"}, false},
		{"a push URL of another repo", []string{origin, "remote set-url --push origin https://github.com/me/r"}, false},
		{"no remote", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := twoNew(t, "rest", twoOwn, twoAnswer)
			for _, args := range append([]string{"init -q"}, c.git...) {
				if out, err := exec.Command("git", append([]string{"-C", f.cwd}, strings.Fields(args)...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %s: %v: %s", args, err, out)
				}
			}
			for call, rest := range map[string]string{"pr view 7 --json state": "api repos/o/r/pulls/7 ",
				"repo view --json nameWithOwner": "api repos/o/r "} {
				got := f.run(strings.Fields(call)...)
				if got.code != 0 || len(got.calls) != 1 || c.rest != strings.HasPrefix(got.calls[0], rest) || !c.rest && got.calls[0] != call {
					t.Errorf("%s: exit %d, calls %q; want one call, by REST %v", call, got.code, got.calls, c.rest)
				}
			}
		})
	}
	f := twoNew(t, "rest", twoOwn, twoAnswer)
	if got := f.run("pr", "view", "7", "--json", "state"); !slices.Equal(got.calls, []string{"pr view 7 --json state"}) {
		t.Errorf("outside a git checkout gh ran %q; want the call as it is", got.calls)
	}
}

// A REST read leaves its reply's budget in gh-rate, so auto moves the next read to GraphQL once REST is
// under 2%. If the shim dropped the reply's headers, the second read goes by REST and this goes red.
func TestGhShimRESTKeepsTheBudget(t *testing.T) {
	f := twoNew(t, "auto", twoOwn, twoAnswer)
	t.Setenv("LEFT", "50")
	rate := filepath.Join(f.swarm, ghShimRateName)
	const graphql = "graphql 1000 5000 4102444800\n"
	ghShimTestMust(t, os.WriteFile(rate, []byte(graphql), 0o600))
	for i, call := range []string{twoREST, twoViewCall} {
		if got := f.run(twoView...); !slices.Equal(got.calls, []string{call}) {
			t.Errorf("read %d ran %q; want %q", i+1, got.calls, call)
		}
		if got := f.read(rate); got != "50 5000 4102444800\n"+graphql {
			t.Errorf("after read %d gh-rate holds %q", i+1, got)
		}
	}
}

// With the kept answers' folder set, the REST form is a conditional read: the second sends the first's ETag
// and prints the kept answer. The folder holds that one file, and no answer is left anywhere else. If the
// form went past the conditional path, this goes red.
func TestGhShimRESTFormConditional(t *testing.T) {
	f := twoNew(t, "rest", twoOwn, `case "$*" in *If-None-Match*) printf 'HTTP/2.0 304 Not Modified\r\n\r\n'; exit 1 ;; esac
`+twoAnswer)
	etag := filepath.Join(f.root, "gh-etag")
	t.Setenv(EnvEtag, etag)
	for _, tail := range []string{"", ` -H If-None-Match: "e1"`} {
		f.want("conditional"+tail, f.run(twoView...), twoRan{out: "{\"state\":\"OPEN\"}\n", calls: []string{twoREST + tail}})
	}
	if log := f.read(filepath.Join(f.swarm, "gh-calls.tsv")); !strings.HasSuffix(log, "\tapi repos/o/r/pulls/:id\t304\t-\t0\n") {
		t.Errorf("the 304 is logged as %q", log)
	}
	if kept, _ := filepath.Glob(filepath.Join(etag, "*")); len(kept) != 1 {
		t.Errorf("the folder holds %q; want one kept answer", kept)
	}
}

// With no log named there is no project: the read is one call, as it is, and nothing is written in the
// working folder, where a budget file named from an empty path would land. If the shim took the folder of an
// unset log, this goes red.
func TestGhShimNoLog(t *testing.T) {
	f := twoNew(t, "rest", twoSpent, twoAnswer)
	t.Setenv(agentenv.SwarmGhLog, "")
	f.want("no log", f.run(twoView...), twoRan{code: 4, err: twoSpentSaid, calls: []string{twoViewCall}})
	left, err := os.ReadDir(f.cwd)
	if err != nil || len(left) != 0 {
		t.Errorf("the working folder holds %v (%v); want nothing", left, err)
	}
}

// A process gh leaves behind, still holding its output, does not keep the shim waiting, and the answer is
// whole. If the shim read gh's output to its end, it would wait out the sleep and this goes red.
func TestGhShimProcessLeftBehind(t *testing.T) {
	const left = 30 * time.Second
	long := strings.Repeat("x", 1<<20)
	f := twoNew(t, "graphql", fmt.Sprintf(`sleep %d & echo $! > "$STUB/pid"; cat "$STUB/long"`, int(left.Seconds())), twoAnswer)
	ghShimTestMust(t, os.WriteFile(filepath.Join(f.root, "long"), []byte(long), 0o600))
	start := time.Now()
	got := f.run(twoView...)
	took := time.Since(start)
	if pid, err := strconv.Atoi(strings.TrimSpace(f.read(filepath.Join(f.root, "pid")))); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL) // the stub's own sleep; gone already is fine
	}
	if got.code != 0 || got.out != long || took >= left {
		t.Errorf("exit %d, %d bytes after %v; want 0 and %d bytes in under %v", got.code, len(got.out), took, len(long), left)
	}
}
