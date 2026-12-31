package main

// The cases only the bash tests of the gh cache, the conditional reads, the kept repo names and the spent
// hourly limit checked: what wait-pr, watch, next and flow ask gh again, and what they serve from the
// answers they kept.

import (
	"errors"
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

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// movedGhReadsGh is a gh that answers as the real one does (gh 2.101.0 against api.github.com, checked
// 2026-12-05): with -i, a status line, header lines ending in CR, a CR line, then what a plain call prints.
// A request whose If-None-Match holds the answer's ETag gets 304 Not Modified with no body, a line on
// stderr and exit 1. With STUB_PLAIN set it ignores -i and If-None-Match, as a gh with no ETags would. It
// answers no GraphQL, so wait-pr and watch read by REST.
const movedGhReadsGh = `
inc="" inm="" q="" path="" prev=""
for a in "$@"; do
  case "${prev}" in -q|--jq) q="${a}" ;; -H|--header) [[ "${a}" != If-None-Match:* ]] || inm="${a#If-None-Match: }" ;; esac
  case "${a}" in -i|--include) inc=1 ;; repos/*) path="${a}" ;; esac
  prev="${a}"
done
[[ -z "${STUB_PLAIN:-}" ]] || inc=""
case "$1 $2" in
  "pr view") echo "` + movedWaitHead + ` MERGEABLE main OPEN - story/s1"; exit 0 ;;
  "repo view") echo o/svc; exit 0 ;;
esac
case "${path}" in
  */check-runs\?*) b='{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2026-12-05T00:00:00Z"}]}' ;;
  */status\?*) b='{"total_count":0,"statuses":[]}' ;;
  */pulls\?state=open*) b='[{"number":3,"head":{"ref":"story/s1","sha":"` + movedWaitHead + `"},"created_at":"2026-12-05T00:00:00Z","updated_at":"2026-12-05T00:00:00Z"}]' ;;
  */pulls/[0-9]*) b='{"number":3,"mergeable":true}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
etag="W/\"$(cksum <<< "${b}" | cut -d' ' -f1)\""
if [[ -n "${inc}" && -n "${inm}" && "W/${inm#W/}" == "${etag}" ]]; then
  printf 'HTTP/2.0 304 Not Modified\nEtag: %s\r\n\r\n' "${etag#W/}"
  if [[ -n "${q}" ]]; then echo "unexpected end of JSON input" >&2; else echo "gh: HTTP 304" >&2; fi
  exit 1
fi
[[ -z "${inc}" ]] || printf 'HTTP/2.0 200 OK\nContent-Type: application/json; charset=utf-8\r\nEtag: %s\r\n\r\n' "${etag}"
if [[ -n "${q}" ]]; then jq -r "${q}" <<< "${b}"; else printf '%s' "${b}"; fi
`

// If wait-pr's check reads, or watch's list and mergeable reads, stopped being conditional, the second run
// would send no If-None-Match and log no 304: this goes red. If a 304 were not served from the kept
// answer, or an answer were kept with its headers, a run would not print what a plain gh gives it.
func TestMovedGhReadsConditional(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name, want string
		args       []string
		reads      []string // a part of each read's arguments
	}{
		{"wait-pr", "head " + movedWaitHead + "\ngreen:\n  test (success)\n", []string{"wait-pr", "https://github.com/o/svc/pull/3"}, []string{"/check-runs?", "/status?"}},
		{"watch", "o/svc #3 story/s1 checks finished on " + movedWaitHead[:7] + "\n", []string{"watch"}, []string{"/pulls?state=open", "/pulls/3 "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, map[string]string{"on/gh": `exec bash "$R/gh.bash" "$@"`, "gh.bash": movedGhReadsGh,
				"proj/docs/stories/s1.md": "---\nstatus: ready\nkind: code\n---\n"})
			movedReportsGit(t, f.proj, "init", "-q")
			movedReportsGit(t, f.proj, "remote", "add", "origin", "https://github.com/o/svc")
			// run is one run's output, how it sent each read, and how many of its reads were logged as 304s.
			run := func(env ...string) (said string, reads []string, free int) {
				t.Helper()
				f.write(t, map[string]string{"calls": "-", "proj/.swarm/gh-calls.tsv": "-", "proj/.swarm/state/watch-seen": "-"})
				code, out, errs := f.run(t, append(env, "SWARM_MERGE_POLL=1", "HERDR_ENV="), tc.args...)
				if code != 0 || out != tc.want {
					t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errs, tc.want)
				}
				for _, part := range tc.reads {
					for l := range strings.SplitSeq(f.read("calls"), "\n") {
						switch {
						case !strings.Contains(l+" ", part):
						case strings.Contains(l, `-i -H If-None-Match: W/"`):
							reads = append(reads, "etag")
						case strings.HasSuffix(l, " -i"):
							reads = append(reads, "-i")
						default:
							reads = append(reads, "plain")
						}
					}
				}
				return out + errs, reads, strings.Count(f.read("proj/.swarm/gh-calls.tsv"), "\t304\t-\t0\n")
			}
			plain, _, _ := run("STUB_PLAIN=1")
			for i, want := range []string{"-i", "etag"} {
				said, reads, free := run()
				if said != plain {
					t.Errorf("run %d said %q; a plain gh gives %q", i+1, said, plain)
				}
				if !slices.Equal(reads, []string{want, want}) {
					t.Errorf("run %d sent its reads %q as %q; want each as %s", i+1, tc.reads, reads, want)
				}
				if (free >= len(reads)) != (want == "etag") {
					t.Errorf("run %d logged %d 304s of %d reads", i+1, free, len(reads))
				}
			}
		})
	}
}

// movedGhReadsShimGh answers repos/o/svc/sig: with -i a 200 with an ETag and the REST budget (with --paginate
// a Link to a next page too), or a 304 to an If-None-Match; without -i its whole answer. With SIG_WAIT and -i
// it then says it is ready and waits: on a TERM it exits 0, or with SIG_WAIT=die it dies of it.
const movedGhReadsShimGh = `#!/usr/bin/env bash
R="${0%/bin/*}"
echo "$*" >> "$R/calls"
inc="" inm="" paged=""
for a in "$@"; do case "${a}" in -i) inc=1 ;; If-None-Match:*) inm=1 ;; --paginate) paged=1 ;; esac; done
if [[ -z "${inc}" ]]; then printf '[1,2]'; exit 0; fi
rate='X-Ratelimit-Remaining: 4999\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Reset: 1790000000\r\n'
if [[ -n "${inm}" ]]; then
  printf 'HTTP/2.0 304 Not Modified\nEtag: "s1"\r\n'"${rate}"'\r\n'
  echo "gh: HTTP 304" >&2
else
  printf 'HTTP/2.0 200 OK\nEtag: W/"s1"\r\n'"${rate}"
  [[ -z "${paged}" ]] || printf 'Link: <https://api.github.com/repos/o/svc/sig?page=2>; rel="next"\r\n'
  printf '\r\n[1]'
  echo "stub: a warning" >&2
fi
case "${SIG_WAIT:-}" in
  "") [[ -z "${inm}" ]]; exit ;;
  die) touch "$R/ready"; exec sleep 30 ;;
esac
sleep 30 & s=$!
trap 'kill "${s}"; exit 0' TERM
touch "$R/ready"   # only once the trap is set, so a TERM never finds the default action
wait "${s}"
`

// The shim as the binary runs it, over a gh that prints a warning. If a write stopped pruning the kept
// files, a kept answer whose digits changed were trusted, or the shim dropped what gh said on stderr or
// the signal that ended a read, a row goes red: a signalled read keeps and serves nothing, writes no rate
// line, and runs gh once.
func TestMovedGhReadsShim(t *testing.T) {
	t.Parallel()
	const answer, warned, rate = "[1]", "stub: a warning\n", "4999 5000 1790000000\n"
	plain := []string{"api repos/o/svc/sig -i"}
	for _, tc := range []struct {
		name, seed string // seed is what a first read's kept file has changed: "" for no first read, else old=new
		wait       string // SIG_WAIT, and a TERM to the shim once gh waits
		paged      bool
		code       int
		out, errs  string
		rate       string
		calls      []string
		kept       int
	}{
		{name: "a 200", out: answer, errs: warned, rate: rate, calls: plain, kept: 1},
		{name: "a kept answer with a digit changed", seed: "[1]=[2]", out: answer, errs: warned, rate: rate, calls: plain, kept: 1},
		{name: "a TERM during a 200", wait: "exit", out: answer, errs: warned, calls: plain},
		{name: "a TERM during a 304 to a kept answer", seed: "[1]=[1]", wait: "die", code: 143, errs: "gh: HTTP 304\n",
			calls: []string{`api repos/o/svc/sig -i -H If-None-Match: W/"s1"`}, kept: 1},
		{name: "a TERM during a many-page answer", wait: "exit", paged: true, out: answer, errs: warned, calls: []string{"api --paginate repos/o/svc/sig -i"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := movedReportsRoot(t)
			tellMust(t, os.Mkdir(root+"/bin", 0o755))
			writeExecutable(t, root+"/bin/gh", movedGhReadsShimGh)
			kept := func(name string) []string {
				files, err := filepath.Glob(root + "/etag/" + name)
				tellMust(t, err)
				return files
			}
			run := func(wait string) (int, string, string) {
				t.Helper()
				args := []string{"_gh-shim", "/no/such/shim", "api", "repos/o/svc/sig"}
				if tc.paged {
					args = slices.Insert(args, 3, "--paginate")
				}
				var out, errs strings.Builder
				cmd := exec.Command(os.Args[0], args...)
				cmd.Env = mainEnv(root, "PATH="+root+"/bin:"+os.Getenv("PATH"), "SWARM_GH_ETAG="+root+"/etag", "SWARM_GH_RATE="+root+"/rate",
					"SWARM_GH_TRIM_EVERY=1", "SIG_WAIT="+wait)
				cmd.Stdout, cmd.Stderr = &out, &errs
				tellMust(t, cmd.Start())
				if wait != "" {
					if !movedWatchNextAwait(func() bool { _, err := os.Stat(root + "/ready"); return err == nil }) {
						t.Error("gh never waited")
					}
					tellMust(t, cmd.Process.Signal(syscall.SIGTERM))
				}
				if err := cmd.Wait(); err != nil && cmd.ProcessState == nil {
					t.Fatal(err)
				}
				return cmd.ProcessState.ExitCode(), out.String(), errs.String()
			}
			if from, to, ok := strings.Cut(tc.seed, "="); ok {
				run("")
				files := kept("*.etag")
				if len(files) != 1 {
					t.Fatalf("the first read kept %q; want one file", files)
				}
				b, err := os.ReadFile(files[0])
				tellMust(t, err)
				if !strings.Contains(string(b), from) {
					t.Fatalf("the kept file %q does not hold %q", b, from)
				}
				tellMust(t, os.WriteFile(files[0], []byte(strings.Replace(string(b), from, to, 1)), 0o600))
				tellMust(t, errors.Join(os.Remove(root+"/calls"), os.Remove(root+"/rate")))
			}
			old := root + "/etag/1-1.etag"
			tellWrite(t, old, "")
			tellMust(t, os.Chtimes(old, time.Time{}, time.Now().AddDate(0, 0, -2)))
			code, out, errs := run(tc.wait)
			if code != tc.code || out != tc.out || errs != tc.errs {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, %q, %q", code, out, errs, tc.code, tc.out, tc.errs)
			}
			got, _ := os.ReadFile(root + "/rate")
			if string(got) != tc.rate {
				t.Errorf("the rate file holds %q; want %q", got, tc.rate)
			}
			calls, _ := os.ReadFile(root + "/calls")
			if got := strings.Split(strings.TrimSuffix(string(calls), "\n"), "\n"); !slices.Equal(got, tc.calls) {
				t.Errorf("gh ran %q; want %q", got, tc.calls)
			}
			pruned := len(kept("1-1.etag")) == 0
			if pruned != (tc.wait == "") { // only a read that keeps its answer prunes
				t.Errorf("a kept file two days old is gone: %v", pruned)
			}
			if n := len(kept("*.etag")) - len(kept("1-1.etag")); n != tc.kept {
				t.Errorf("%d answers kept; want %d", n, tc.kept)
			}
		})
	}
}

// movedGhReadsNow is flow's clock over the cache fixture, whose stories a to e were built on 12-04.
var movedGhReadsNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// movedGhReadsFlowGh answers from the files under G and logs each call to G/gh.log. It lists the repo's runs
// by their created day, as GitHub does.
const movedGhReadsFlowGh = `#!/bin/sh
echo "$*" >> "$G/gh.log"
case "$*" in
"pr list --head story/"*) cat "$G/head-${4##*/}" ;;
"pr list -R o/r --state merged "*) cat "$G/merged" ;;
"pr view https://github.com/o/r/pull/"*" --json createdAt"*) cut -f4 "$G/head-a" ;;
"api repos/o/r/pulls/"*) cat "$G/pull-${2##*/}" ;;
"api --paginate --slurp repos/o/r/pulls/"*"/commits?per_page=100") cat "$G/commits-$(echo "$4" | cut -d/ -f5)" ;;
"run list -R o/r --branch story/"*) cat "$G/runs-${6##*/}" ;;
"api --paginate --slurp repos/o/r/actions/runs?created="*)
  c="${4#*created=}"; c="${c%%&*}"; hi=9999-12-31
  case "$c" in %3E%3D*) lo="${c#%3E%3D}" ;; *) lo="${c%%..*}"; hi="${c##*..}" ;; esac
  jq -c --arg lo "$lo" --arg hi "$hi" 'map(select(.created_at[0:10] >= $lo and .created_at[0:10] <= $hi)) | [{total_count: length, workflow_runs: .}]' "$G/runs.json" ;;
"api --paginate --slurp repos/o/r/actions/runs/"*"/jobs?per_page=100") cat "$G/jobs" ;;
"api repos/o/r/actions/runs/11/attempts/1") echo '{"conclusion":"failure","status":"completed"}' ;;
"run view 11 -R o/r --attempt 1 --log-failed") cat "$G/log-11" ;;
esac
`

// movedGhReadsFlowSetup makes root's gh stub and the project root/repo, and gives its path. a's PR 1 merged
// 5 days ago; its run 11 went green on a rerun of a red attempt, whose log names a FAIL line. b's PR 2 is
// open. c's PR 3 merged, but its run 31, created 2 days ago, still runs. d's PR 4 was closed without a
// merge. e's PR 5 merged, and gh lists no runs for it. PR 9, no story's, merged 3 days ago.
func movedGhReadsFlowSetup(t *testing.T, root string) string {
	t.Helper()
	p, g := root+"/repo", root+"/gh/"
	day := func(ago int) string { return movedGhReadsNow.AddDate(0, 0, -ago).Format(time.RFC3339) }
	m1, m3, m9 := day(5), day(4), day(3)
	var agents string
	var listed []string
	for i, s := range []struct{ slug, state, merged, updated, run string }{
		{"a", "closed", m1, m1, "11 completed success 2 " + m1}, {"b", "open", "", m1, "21 completed success 1 " + day(1)},
		{"c", "closed", m3, m3, "31 in_progress - 1 " + day(2)}, {"d", "closed", "", m3, "41 completed success 1 " + m1}, {"e", "closed", m3, m3, ""},
	} {
		n := strconv.Itoa(i + 1)
		tellWrite(t, p+"/docs/stories/"+s.slug+".md", "---\nkind: code\nstatus: ready\n---\n")
		agents += movedReportsFlowBuild("2026-12-04", s.slug, "-")
		state, at, closed := strings.ToUpper(s.state), "null", ""
		if s.merged != "" {
			state, at = "MERGED", `"`+s.merged+`"`
		}
		if s.state == "closed" {
			closed = s.updated
		}
		tellWrite(t, g+"head-"+s.slug, movedReportsFlowURL+"/"+n+"\t"+state+"\t"+s.merged+"\t"+m1+"\t0\t\t\t"+closed+"\t0\n")
		tellWrite(t, g+"pull-"+n, `{"state":"`+s.state+`","merged_at":`+at+`,"updated_at":"`+s.updated+`","head":{"ref":"story/`+s.slug+`"},"base":{"ref":"main"}}`)
		tellWrite(t, g+"commits-"+n, `[[{"sha":"`+s.slug+`1","commit":{"message":"`+s.slug+`"}}]]`)
		runs := ""
		if r := strings.Fields(s.run); len(r) == 5 {
			conclusion := strings.Trim(r[2], "-")
			runs = `{"databaseId":` + r[0] + `,"headSha":"` + s.slug + `1","workflowName":"CI","event":"pull_request","status":"` + r[1] + `","conclusion":"` + conclusion +
				`","attempt":` + r[3] + `,"createdAt":"` + r[4] + `","startedAt":"` + r[4] + `","updatedAt":"` + r[4] + `"}`
			listed = append(listed, `{"id":`+r[0]+`,"head_sha":"`+s.slug+`1","name":"CI","event":"pull_request","status":"`+r[1]+`","conclusion":"`+conclusion+
				`","run_attempt":`+r[3]+`,"created_at":"`+r[4]+`"}`)
		}
		tellWrite(t, g+"runs-"+s.slug, "["+runs+"]")
	}
	tellWrite(t, p+"/.swarm/agents.tsv", agents)
	merged := func(n, at string) string {
		return `{"url":"` + movedReportsFlowURL + "/" + n + `","mergedAt":"` + at + `","title":"t","body":"","files":[]}`
	}
	tellWrite(t, g+"merged", "["+merged("1", m1)+","+merged("9", m9)+"]")
	tellWrite(t, g+"runs.json", "["+strings.Join(listed, ",")+"]")
	tellWrite(t, g+"jobs", `[{"jobs":[{"name":"test","run_attempt":1,"started_at":"2026-10-01T10:00:00Z","completed_at":"2026-10-01T10:05:00Z"}]}]`)
	tellWrite(t, g+"log-11", "test\trun\t2026-10-01T10:04:00.000Z --- FAIL: TestX (0.01s)\n"+
		"test\trun\t2026-10-01T10:04:00.000Z FAIL\texample.com/m\t3.012s\ntest\trun\t2026-10-01T10:04:01.000Z noise\n")
	movedReportsGit(t, p, "init", "-q")
	movedReportsGit(t, p, "remote", "add", "origin", "https://github.com/o/r.git") // a window with no PR still lists the origin's runs
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", movedGhReadsFlowGh)
	return p
}

// movedGhReadsPR1 is each call that reads PR 1 or its runs, movedGhReadsAsk the days runs are listed from
// and to, movedGhReadsSearch the day merged PRs are searched from, and movedGhReadsCall the start of any call.
var (
	movedGhReadsPR1    = regexp.MustCompile(`(?m)^.*(pulls/1$|pulls/1/|branch story/a |runs/11/|run view 11 |pull/1 ).*$`)
	movedGhReadsAsk    = regexp.MustCompile(`runs\?created=([^&]*)`)
	movedGhReadsSearch = regexp.MustCompile(`--search merged:([0-9-]*)\.\.`)
	movedGhReadsCall   = regexp.MustCompile(`(?m)^(api( --paginate --slurp)?|run list -R o/r --branch|run view|pr (list|view)( --head| -R)?) \S+`)
)

// flow over the gh cache. If a finished PR were read again, or an open one, a closed one that may reopen, a
// run still going or a PR gh lists no runs for were not, the second run's calls change. If --no-cache read
// the cache, a damaged file stood for one that holds nothing new or were left damaged, or a window were
// listed from a day outside it, that case goes red. So does the last read of the merged PRs if the cache kept
// one merged over 120 days ago.
func TestMovedGhReadsFlowCache(t *testing.T) {
	t.Parallel()
	root := movedReportsRoot(t)
	p := movedGhReadsFlowSetup(t, root)
	cache := p + "/.swarm/gh-cache/o--r/"
	const since = "2026-12-03"
	flow := func(args ...string) (out, calls string) {
		t.Helper()
		if err := os.Remove(root + "/gh/gh.log"); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		env := movedReportsEnv(t, root, "G="+root+"/gh", "SWARM_GH_CACHE="+p+"/.swarm/gh-cache", "SWARM_DASH_NOW="+strconv.FormatInt(movedGhReadsNow.Unix(), 10))
		code, out := movedReportsRun(t, p, env, append([]string{"flow"}, args...)...)
		if code != 0 {
			t.Fatalf("flow %q: exit %d:\n%s", args, code, out)
		}
		log, err := os.ReadFile(root + "/gh/gh.log")
		tellMust(t, err)
		head, rest, _ := strings.Cut(out, "## gh_calls\n") // it counts each run's own calls
		_, rest, _ = strings.Cut(rest, "\n## ")
		return head + rest, string(log)
	}
	// reads is how many of calls read PR 1, the day merged PRs are searched from and the days runs are listed.
	reads := func(calls string) string {
		got := strconv.Itoa(len(movedGhReadsPR1.FindAllString(calls, -1)))
		for _, re := range []*regexp.Regexp{movedGhReadsSearch, movedGhReadsAsk} {
			for _, m := range re.FindAllStringSubmatch(calls, -1) {
				got += " " + m[1]
			}
		}
		return got
	}

	first, calls := flow("--since", since)
	movedReportsIs(t, "the first run reads PR 1 whole, and lists from the window's start", reads(calls), "7 2026-12-05 %3E%3D"+since)
	if !strings.Contains(first, "\nexample.com/m TestX\t1\t") {
		t.Errorf("no flaky TestX from run 11's log in:\n%s", first)
	}
	second, calls := flow("--since", since)
	movedReportsIs(t, "a second run prints the first's output", second, first)
	// It searches from a day before PR 9's, and lists from 3 days before run 31's, which still runs.
	movedReportsIs(t, "it reads nothing of PR 1, and lists what is new", reads(calls), "0 2026-12-06 %3E%3D2026-12-05")
	got := movedGhReadsCall.FindAllString(calls, -1)
	slices.Sort(got)
	movedReportsIs(t, "it reads only what may have changed", strings.Join(got, "\n"), strings.Join([]string{
		"api --paginate --slurp repos/o/r/actions/runs?created=%3E%3D2026-12-05&per_page=100",
		"api --paginate --slurp repos/o/r/pulls/2/commits?per_page=100", "api repos/o/r/pulls/2", "api repos/o/r/pulls/4",
		"pr list --head story/a", "pr list --head story/b", "pr list --head story/c", "pr list --head story/d", "pr list --head story/e", "pr list -R o/r",
		"run list -R o/r --branch story/b", "run list -R o/r --branch story/c", "run list -R o/r --branch story/e"}, "\n"))

	fresh, calls := flow("--since", since, "--no-cache")
	movedReportsIs(t, "--no-cache prints the same", fresh, first)
	movedReportsIs(t, "--no-cache reads all of it again", reads(calls), "7 2026-12-05 %3E%3D"+since)

	damaged := []string{"pulls/1.json", "runs.json", "merged.json"}
	for _, f := range damaged {
		tellMust(t, os.WriteFile(cache+f, []byte(`{"half`), 0o600))
	}
	again, calls := flow("--since", since)
	movedReportsIs(t, "a damaged cache prints the same", again, first)
	movedReportsIs(t, "it reads the damaged PR again, and lists from the window's start", reads(calls), "1 2026-12-05 %3E%3D"+since)
	for _, f := range damaged {
		b, err := os.ReadFile(cache + f)
		tellMust(t, err)
		if _, err := pyjson.Decode(b); err != nil {
			t.Errorf("%s is still damaged: %q", f, b)
		}
	}

	b, err := os.ReadFile(cache + "merged.json")
	tellMust(t, err)
	for _, ago := range []int{121, 119} { // the cache keeps the PRs merged in the last 120 days
		item := `"items": {"o/r#` + strconv.Itoa(ago) + `": ["` + movedGhReadsNow.AddDate(0, 0, -ago).Format(time.RFC3339) + `", "old\n", []], `
		b = []byte(strings.Replace(string(b), `"items": {`, item, 1))
	}
	tellMust(t, os.WriteFile(cache+"merged.json", b, 0o600))
	flow("--since", since)
	b, err = os.ReadFile(cache + "merged.json")
	tellMust(t, err)
	if strings.Contains(string(b), `"o/r#121"`) || !strings.Contains(string(b), `"o/r#119"`) {
		t.Errorf("want the PR merged 121 days ago dropped and the one of 119 days ago kept, in:\n%s", b)
	}

	_, calls = flow("--since", since, "--until", "2026-12-04")
	movedReportsIs(t, "a window that ends before the days to list again lists no runs", strings.Join(movedGhReadsAsk.FindAllString(calls, -1), " "), "")
	_, calls = flow("--since", "2026-12-10", "--until", "2026-12-10")
	movedReportsIs(t, "a window that starts after them lists its own days", strings.Join(movedGhReadsAsk.FindAllString(calls, -1), " "), "runs?created=2026-12-10..2026-12-10")
}

// If watch or next asked gh for the name of a repo whose origin's name is kept, or kept the name a gh printed
// before it was cut, a count here changes. That gh prints the name, then hangs past next's deadline.
func TestMovedGhReadsRepoName(t *testing.T) {
	t.Parallel()
	fx := movedWatchNextQueuedFx(t, 31)
	tellMust(t, os.Mkdir(fx.root+"/namebin", 0o755))
	writeExecutable(t, fx.root+"/namebin/gh", `#!/bin/sh
F="$`+movedWatchNextRoot+`"
[ "$1 $2" = "repo view" ] || exec "`+fx.bin+`/gh" "$@"
echo "$`+movedWatchNextWho+` $*" >> "$F/gh.log"; echo o/svc
[ ! -e "$F/slow" ] || exec /bin/sleep 300
`)
	path := "PATH=" + fx.root + "/namebin:" + fx.bin + ":" + os.Getenv("PATH")
	seen := fx.read("proj/.swarm/state/watch-seen")
	watch := func(who string) {
		t.Helper()
		fx.write("proj/.swarm/state/watch-seen", seen) // so the poll queues #3 again and returns
		w := fx.watch(who, "proj", movedWatchNextOff, path)
		if w.napping(1) {
			t.Fatalf("watch %s naps; it said %q", who, w.said())
		}
		fx.is("watch "+who+" said", w.said(), movedWatchNextQ3+"\n")
	}
	const names, view = "proj/.swarm/repo-names", "repo view "
	watch("w1")
	watch("w2")
	fx.is("two watches' gh repo views", fx.calls("", view), 1)
	fx.is("the names kept", fx.read(names), "https://github.com/o/svc o/svc\n")

	fx.write("proj/.swarm/state/watch-seen", seen)
	limit := fx.limit(path, movedWatchNextWho+"=n", movedWatchNextCache) // it runs next to its end
	fx.is("gh repo views of a next with the name kept", fx.calls("n", view), 0)
	fx.is("its lists of o/svc's open PRs", fx.calls("n", "pr list -R o/svc "), 1)

	fx.git("proj", "remote", "set-url", "origin", "https://github.com/o/svc.git")
	fx.write("slow", "")
	_, out, errs := fx.next(path, movedWatchNextWho+"=cut", nextEnvSeconds+"="+limit)
	fx.remove("slow")
	if !strings.Contains(out, "(gh repo view cut at "+limit+" s)") {
		t.Errorf("next's stdout %q, stderr %q; want its gh repo view cut", out, errs)
	}
	fx.is("gh repo views of the next that was cut", fx.calls("cut", view), 1)
	fx.is("the names kept after it", fx.read(names), "https://github.com/o/svc o/svc\n")
	watch("w3")
	fx.is("gh repo views of the watch after it", fx.calls("w3", view), 1)
}

// flow runs ci_health, then merge_ins, over two merged PRs: #1 with no merge-in and #2 with one. If
// ci_health did not hand gh's spent hourly limit on, merge_ins would read #2 and name that call's own error.
func TestMovedGhReadsSpentLimit(t *testing.T) {
	t.Parallel()
	const limit = "gh: API rate limit exceeded for user ID 1. (HTTP 403)"
	root := movedReportsRoot(t)
	p := root + "/repo"
	for _, s := range []string{"a", "b"} {
		tellWrite(t, p+"/docs/stories/"+s+".md", "---\nkind: code\nstatus: ready\n---\n")
	}
	tellWrite(t, p+"/.swarm/agents.tsv", movedReportsFlowBuild("2020-01-01", "a", "-")+movedReportsFlowBuild("2020-01-01", "b", "-"))
	movedReportsGit(t, p, "init", "-q")
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	writeExecutable(t, root+"/bin/gh", `#!/bin/sh
row() { printf '`+movedReportsFlowURL+`/%s\tMERGED\t2020-01-01T11:00:00Z\t2020-01-01T10:00:00Z\t%s\n' "$1" "$2"; }
case "$*" in
"pr list --head story/a "*) row 1 0 ;;
"pr list --head story/b "*) row 2 1 ;;
"api "*|"run "*) echo "$*" >> "$LOG"; echo '`+limit+`' >&2; exit 1 ;;
*) exit 1 ;;
esac
`)
	_, out := movedReportsRun(t, p, movedReportsEnv(t, root, "LOG="+root+"/rest.log", "SWARM_FLOW_SECTIONS=ci_health merge_ins"),
		"flow", "--since", "2020-01-01", "--until", "2020-01-01")
	calls, err := os.ReadFile(root + "/rest.log")
	tellMust(t, err)
	movedReportsIs(t, "ci_health's first REST call is the only one", string(calls), "api repos/o/r/pulls/1")
	if want := "merge ins: left out " + movedReportsFlowURL + "/2: gh api repos/o/r/pulls/2: not tried: " + limit; !slices.Contains(strings.Split(out, "\n"), want) {
		t.Errorf("want the line %q in:\n%s", want, out)
	}
}
