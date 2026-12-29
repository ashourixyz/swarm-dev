package reviewagent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// atheadSlowFetch is how long a case's `fetch slow` takes: past FetchBound, so only a fetch bounded by
// it is cut, as within cuts bash's.
const atheadSlowFetch = FetchBound + time.Second

// atheadSHAs spells out a case's @a to @f.
var atheadSHAs = strings.NewReplacer(
	"@a", strings.Repeat("a", 40), "@b", strings.Repeat("b", 40), "@c", strings.Repeat("c", 40),
	"@d", strings.Repeat("d", 40), "@e", strings.Repeat("e", 40), "@f", strings.Repeat("f", 40))

// atheadCase is one case of testdata/cases.txt: each key's first value, and the round file's lines.
type atheadCase struct {
	name  string
	kv    map[string]string
	round []string
}

// atheadCases is testdata/cases.txt's cases, in order.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/reviewagent/testdata/record.sh
func atheadCases(t *testing.T) []atheadCase {
	t.Helper()
	data, err := os.ReadFile("testdata/cases.txt")
	atheadNoError(t, err)
	var out []atheadCase
	for _, l := range strings.Split(string(data), "\n") {
		if name, ok := strings.CutPrefix(l, "=== "); ok {
			out = append(out, atheadCase{name: name, kv: map[string]string{}})
			continue
		}
		if len(out) == 0 || l == "" {
			continue
		}
		c := &out[len(out)-1]
		k, v, _ := strings.Cut(l, " ")
		if k == "round" {
			c.round = append(c.round, atheadSHAs.Replace(v))
			continue
		}
		if _, held := c.kv[k]; !held {
			c.kv[k] = atheadSHAs.Replace(v)
		}
	}
	return out
}

// atheadRecorded is testdata/bash.txt's record of each case, by name.
func atheadRecorded(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/bash.txt")
	atheadNoError(t, err)
	out := map[string]string{}
	for _, block := range strings.Split(string(data), "=== ")[1:] {
		name, _, _ := strings.Cut(block, "\n")
		out[name] = "=== " + block
	}
	return out
}

// atheadRun is one case's run: its root, the stand-ins' calls, the worktree's HEAD and the bounds
// the reads ran under.
type atheadRun struct {
	t     *testing.T
	c     atheadCase
	root  string
	calls []string
	at    string
	ghN   int
	// ciLeft and infoLeft are the time CI's and the base read's contexts had left when they ran.
	ciLeft, infoLeft time.Duration
}

// Run is gh: the PR's head, in turn, with a changed file count when the case gives files, in turn too, and
// its base and changed file count.
func (r *atheadRun) Run(ctx context.Context, args ...string) iface.GhResult {
	r.calls = append(r.calls, "gh "+strings.Join(args, " "))
	dl, ok := ctx.Deadline()
	if !ok {
		r.t.Errorf("gh %v ran with no deadline", args)
	}
	joined := strings.Join(args, " ")
	var v string
	switch {
	case strings.Contains(joined, "headRefOid"):
		r.ghN++
		heads := strings.Fields(r.c.kv["gh-head"])
		if len(heads) > 0 {
			v = heads[min(r.ghN, len(heads))-1]
		}
		if files := strings.Fields(r.c.kv["files"]); len(files) > 0 {
			v += " " + files[min(r.ghN, len(files))-1]
		}
	case strings.Contains(joined, "baseRefName"):
		r.infoLeft = time.Until(dl)
		v = r.c.kv["prinfo"]
		if v == "" {
			v = "main 3"
		}
	}
	if v == "fail" {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(v + "\n")}
}

// Repo is git in the worktree, as record.sh's git stand-in answers.
type atheadRepo struct{ r *atheadRun }

func (g atheadRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r := g.r
	r.calls = append(r.calls, "git "+strings.Join(call.Args, " "))
	if call.Dir != r.root+"/proj-wt/s" {
		r.t.Errorf("git ran in %s", call.Dir)
	}
	ok := iface.GitResult{}
	fail := iface.GitResult{Code: 1}
	pick := func(b bool) iface.GitResult {
		if b {
			return ok
		}
		return fail
	}
	switch call.Args[0] {
	case "remote":
		o := r.c.kv["origin"]
		if o == "" {
			o = "https://github.com/o/r.git"
		}
		return iface.GitResult{Stdout: o + "\n"}, nil
	case "rev-parse":
		return iface.GitResult{Stdout: r.at + "\n"}, nil
	case "status":
		if r.c.kv["dirty"] != "" {
			return iface.GitResult{Stdout: " M f.txt\n"}, nil
		}
		return ok, nil
	case "cat-file":
		return pick(r.c.kv["have"] != "0"), nil
	case "fetch":
		switch r.c.kv["fetch"] {
		case "slow":
			if call.Bound < atheadSlowFetch {
				return iface.GitResult{Code: -9, TimedOut: true}, nil
			}
		case "fail":
			return fail, nil
		}
		return ok, nil
	case "merge-base":
		if r.c.kv["ahead"] != "" {
			// The worktree's HEAD descends from gh's head: only an ancestry check of its HEAD passes.
			return pick(call.Args[len(call.Args)-1] == r.at), nil
		}
		return pick(r.c.kv["ancestor"] != "0"), nil
	case "ls-remote":
		if t := r.c.kv["origin-tip"]; t != "" {
			return iface.GitResult{Stdout: t + "\trefs/heads/story/s\n"}, nil
		}
		return ok, nil
	case "rev-list":
		if m := r.c.kv["nonmerge"]; m != "" {
			return iface.GitResult{Stdout: m + "\n"}, nil
		}
		return ok, nil
	case "merge":
		if r.c.kv["ff"] == "fail" {
			return fail, nil
		}
		r.at = call.Args[len(call.Args)-1]
		return ok, nil
	}
	r.t.Errorf("unexpected git %v", call.Args)
	return fail, nil
}

func (atheadRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	return iface.SignerResult{}, errors.New("no signer")
}
func (atheadRepo) LookPath(string) (string, error) { return "", errors.New("no path") }
func (atheadRepo) Probe(iface.Probe, time.Duration) (bool, error) {
	return false, errors.New("no probe")
}
func (r *atheadRun) log(parts ...string) { r.calls = append(r.calls, strings.Join(parts, " ")) }
func (r *atheadRun) reviews() string     { return r.root + "/proj/.swarm/reviews" }
func (r *atheadRun) write(t *testing.T, name, text string) {
	atheadWrite(t, filepath.Join(r.reviews(), name), text)
}
func atheadWrite(t *testing.T, path, text string) {
	atheadNoError(t, os.WriteFile(path, []byte(text), 0o644))
}
func atheadMkdir(t *testing.T, path string) { atheadNoError(t, os.MkdirAll(path, 0o755)) }
func atheadUnescape(s string) string        { return strings.ReplaceAll(s, `\n`, "\n") }
func atheadHas(c atheadCase, k string) bool { return c.kv[k] != "" }

// atheadOr is the case's value for k, or def.
func atheadOr(c atheadCase, k, def string) string {
	if v := c.kv[k]; v != "" {
		return v
	}
	return def
}

// atheadSetup makes the case's root, as record.sh's setup does, and its Deps.
func atheadSetup(t *testing.T, c atheadCase) (*atheadRun, Deps, *bytes.Buffer) {
	r := &atheadRun{t: t, c: c, root: filepath.Join(t.TempDir(), "r"), at: c.kv["at"]}
	proj := r.root + "/proj"
	for _, d := range []string{proj + "/.git", proj + "/board/stories", r.reviews()} {
		atheadMkdir(t, d)
	}
	if !atheadHas(c, "no-story") {
		atheadWrite(t, proj+"/board/stories/s.md", "kind: code\n")
	}
	if atheadHas(c, "review-story") {
		atheadWrite(t, proj+"/board/stories/review-s.md", "kind: code\n")
	}
	if !atheadHas(c, "no-worktree") {
		atheadMkdir(t, r.root+"/proj-wt/s")
	}
	if atheadHas(c, "head-file") {
		r.write(t, "s.head", c.kv["head-file"]+"\n")
	}
	if atheadHas(c, "head-file-raw") {
		r.write(t, "s.head", c.kv["head-file-raw"])
	}
	if atheadHas(c, "findings") {
		r.write(t, "s.md", "old findings\n")
	}
	if c.round != nil {
		r.write(t, "s.round.md", strings.TrimRight(strings.Join(c.round, "\n"), "\n")+"\n")
	}
	stderr := &bytes.Buffer{}
	return r, atheadDeps(r, proj, stderr), stderr
}

// atheadDeps is the case's Deps: record.sh's stand-ins.
func atheadDeps(r *atheadRun, proj string, stderr *bytes.Buffer) Deps {
	c := r.c
	return Deps{
		Store: store.Files{}, Host: r, Repo: atheadRepo{r}, Project: proj, Board: proj + "/board",
		PaneID: c.kv["herdr-pane"], RecheckSeconds: c.kv["secs"], Stderr: stderr,
		RepoDir: func(string) (string, bool) {
			r.log("repo_dir")
			if f := c.kv["repo-fail"]; f != "" {
				return f, false
			}
			return proj, true
		},
		BaseMerged: func(slug, sha string) bool { r.log("base_merged", slug, sha); return sha == c.kv["base-merged"] },
		Record: func(slug, origin, pr, undone string) (string, int) {
			r.log("record", slug, origin, pr, undone)
			rc, line, _ := strings.Cut(atheadOr(c, "record", "0"), " ")
			n, _ := strconv.Atoi(rc)
			return line, n
		},
		ReviewPane: func(slug string) string { r.log("agent_field", "review-"+slug, "pane_id"); return c.kv["pane"] },
		HerdrLists: func() bool { r.log("herdr agent list"); return !atheadHas(c, "list-fail") },
		Rounds: func(slug string) (int, int) {
			r.log("rounds", slug)
			f := strings.Fields(atheadOr(c, "rounds", "1 0"))
			a, _ := strconv.Atoi(f[0])
			b, _ := strconv.Atoi(f[1])
			return a, b
		},
		Base: func(src string) (string, bool) {
			r.log("base_for", src)
			b := atheadOr(c, "base", "main")
			return b, b != "fail"
		},
		RoundLine: func(n int) string { return "This is review round " + strconv.Itoa(n) + " of the story." },
		DroppedCmd: func(pr, head, base string) string {
			return "swarm.sh dropped-lines " + pr + " " + head + " " + base + "\n"
		},
		Pass: func(slug, head, file string) bool { r.log("pass", slug, head, file); return atheadHas(c, "pass") },
		Named: func(file, wt string, points []string) (string, bool) {
			r.log("named", file, wt, strings.Join(points, " "))
			return c.kv["named"] + "\n", !atheadHas(c, "named")
		},
		Hunks: func(wt, old, head string, points []string) (string, bool) {
			r.log("hunks", wt, old, head, strings.Join(points, " "))
			return c.kv["hunks"] + "\n", !atheadHas(c, "hunks")
		},
		Handled: atheadHandled,
		CI: func(ctx context.Context, repo, head, base, number, changed string) (string, int) {
			r.log("ci_gate head", repo, head, base, number, changed)
			if dl, ok := ctx.Deadline(); ok {
				r.ciLeft = time.Until(dl)
			}
			n, _ := strconv.Atoi(atheadOr(c, "ci", "0"))
			return atheadUnescape(c.kv["ci-out"]), n
		},
	}
}

// atheadHandled is the bash --recheck's awk over the round file: each line of its ## Handled by the
// review agent that is not blank and not a none.
func atheadHandled(file string) string {
	data, _ := os.ReadFile(file)
	var out []string
	in := false
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if strings.HasPrefix(l, "## ") {
			in = strings.HasPrefix(l, "## Handled by the review agent")
			continue
		}
		none := strings.TrimLeft(strings.ToLower(l), "-* ")
		if in && strings.TrimSpace(l) != "" && none != "none" && none != "none." {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// atheadNoError stops the test on err.
func atheadNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// atheadReplay runs the case through the Go form its run line names and gives its record in
// bash.txt's form.
func atheadReplay(t *testing.T, c atheadCase) (string, *atheadRun) {
	r, d, stderr := atheadSetup(t, c)
	a := strings.Fields(c.kv["run"])
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	var stdout string
	var err error
	switch a[0] {
	case "at":
		var h Head
		if h, err = AtHead(d, arg(1), arg(2), Mode(arg(3))); err == nil {
			stdout = "src=" + h.Src + " wt=" + h.Worktree + " head=" + h.Head + "\n"
		}
	case "next":
		stdout, err = Next(d, arg(1), arg(2))
	case "recheck":
		var points []string
		if len(a) > 4 {
			points = a[4:]
		}
		stdout, err = Recheck(d, arg(1), arg(2), arg(3), points)
	}
	rc := 0
	if err != nil {
		var ref Refusal
		if !errors.As(err, &ref) {
			t.Fatalf("a step failed: %v", err)
		}
		stderr.WriteString("swarm: " + ref.Msg + "\n")
		rc = 1
	}
	return atheadRecord(t, r, c.name, rc, stdout, stderr.String()), r
}

// atheadRecord is a run's record in bash.txt's form, <root> for the case's root.
func atheadRecord(t *testing.T, r *atheadRun, name string, rc int, stdout, stderr string) string {
	show := func(s string) string {
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		return strings.ReplaceAll(s, r.root, "<root>")
	}
	var b strings.Builder
	b.WriteString("=== " + name + "\nrc=" + strconv.Itoa(rc) + "\n")
	b.WriteString("--- stdout\n" + show(stdout) + "--- stderr\n" + show(stderr))
	b.WriteString("--- calls\n" + show(strings.Join(r.calls, "\n")) + "--- files\n")
	entries, err := os.ReadDir(r.reviews())
	atheadNoError(t, err)
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.reviews(), e.Name()))
		atheadNoError(t, err)
		b.WriteString(e.Name() + "\n")
		if len(data) > 0 {
			for _, l := range strings.Split(strings.TrimSuffix(show(string(data)), "\n"), "\n") {
				b.WriteString("  " + l + "\n")
			}
		}
	}
	return b.String()
}

// atheadReplayAll replays every case whose run line starts with form against bash.txt.
func atheadReplayAll(t *testing.T, form string) {
	recorded := atheadRecorded(t)
	n := 0
	for _, c := range atheadCases(t) {
		if strings.Fields(c.kv["run"])[0] != form {
			continue
		}
		n++
		t.Run(c.name, func(t *testing.T) {
			want, ok := recorded[c.name]
			if !ok {
				t.Fatalf("testdata/bash.txt has no %s", c.name)
			}
			if got, _ := atheadReplay(t, c); atheadPastBash(got, c) != want {
				t.Errorf("the Go's record differs from bash's\n got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
	if n == 0 {
		t.Fatalf("cases.txt has no %s case", form)
	}
}

// atheadPastBash is got with each head read as bash made it, before the read gave the changed file count
// too (TestAtHeadFileLimit holds the count), and without the calls the plain start's catch-up (atheadCaughtUp) adds past bash,
// which had none: its ancestry check of gh's head against the worktree's and its ls-remote.
// TestAtHeadStartAhead holds them.
func atheadPastBash(got string, c atheadCase) string {
	drop := map[string]bool{
		"git merge-base --is-ancestor " + c.kv["gh-head"] + " " + c.kv["at"]: true,
		"git ls-remote origin refs/heads/story/s":                            true,
	}
	got = strings.ReplaceAll(got, `headRefOid,changedFiles --jq .headRefOid + " " + (.changedFiles | tostring)`, "headRefOid --jq .headRefOid")
	var out []string
	for _, l := range strings.Split(got, "\n") {
		if !drop[l] {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// Each AtHead case's output, calls and files are bash's, as bash.txt records them: at the head, behind it, on a
// base-merged head, dirty, fast-forwarded, a fetch past FetchBound, another repo and a record that
// fails, in each mode's words.
func TestAtHeadMatchesBash(t *testing.T) { atheadReplayAll(t, "at") }

// Every case cases.txt holds is in bash.txt, and every case bash.txt holds is in cases.txt.
func TestAtHeadEveryCaseRecorded(t *testing.T) {
	recorded := atheadRecorded(t)
	cases := atheadCases(t)
	if len(recorded) != len(cases) {
		t.Errorf("bash.txt records %d cases, cases.txt holds %d", len(recorded), len(cases))
	}
	for _, c := range cases {
		if _, ok := recorded[c.name]; !ok {
			t.Errorf("bash.txt has no %s", c.name)
		}
	}
}

// The fast-forward's fetch runs under FetchBound, 60 seconds as bash's bound was: a fetch that
// takes longer is cut and the worktree is refused, not fast-forwarded.
func TestAtHeadFetchBound(t *testing.T) {
	if FetchBound != 60*time.Second {
		t.Errorf("FetchBound is %v, not REVIEW_FETCH_SECONDS' 60s", FetchBound)
	}
	c := atheadCase{name: "slow", kv: map[string]string{"at": strings.Repeat("a", 40), "gh-head": strings.Repeat("b", 40),
		"have": "0", "fetch": "slow"}}
	_, d, _ := atheadSetup(t, c)
	_, err := AtHead(d, "s", "https://github.com/o/r/pull/7", ModeStart)
	var ref Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("AtHead gave %v, not a refusal", err)
	}
	if want := "not the PR's head " + strings.Repeat("b", 40) + "; nothing was started: wait for its builder"; !strings.Contains(ref.Msg, want) {
		t.Errorf("the refusal %q does not say %q", ref.Msg, want)
	}
}

// atheadReads is how many times a run read the PR's head.
func atheadReads(r *atheadRun) int {
	n := 0
	for _, l := range r.calls {
		if strings.Contains(l, "headRefOid") {
			n++
		}
	}
	return n
}

// The plain start reads the PR's head again, up to AheadReads more times, only for a clean worktree
// past gh's head on the commit origin's story branch is at, and goes on once gh reports it. Every other
// worktree not at the head, and --next and --recheck, are refused after one read as before.
func TestAtHeadStartAhead(t *testing.T) {
	t.Setenv("SWARM_SLEEP_SCALE", "0.001")
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	refused := "s's worktree is at " + b + ", not the PR's head " + a + ";"
	for _, tc := range []struct {
		name, mode, want string
		kv               map[string]string
		reads            int
	}{
		{"caught up on the second read", "", "head=" + b, map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": b}, 2},
		{"never caught up", "", refused, map[string]string{"ahead": "1", "gh-head": a, "origin-tip": b}, 1 + AheadReads},
		{"origin lacks the head", "", refused, map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": a}, 1},
		{"no origin branch", "", refused, map[string]string{"ahead": "1", "gh-head": a + " " + b}, 1},
		{"not past gh's head", "", refused, map[string]string{"gh-head": a + " " + b, "origin-tip": b, "ancestor": "0"}, 1},
		{"dirty", "", "uncommitted changes", map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": b, "dirty": "1"}, 1},
		{"base-merged", "", "GitHub's merge of the base", map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": b, "base-merged": a}, 1},
		{"--next", "next", "review-agent --next: " + refused, map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": b}, 1},
		{"--recheck", "recheck", "review-agent --recheck: " + refused, map[string]string{"ahead": "1", "gh-head": a + " " + b, "origin-tip": b}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.kv["at"] = b
			r, d, _ := atheadSetup(t, atheadCase{name: tc.name, kv: tc.kv})
			h, err := AtHead(d, "s", "https://github.com/o/r/pull/7", Mode(tc.mode))
			got := "head=" + h.Head
			if err != nil {
				got = err.Error()
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("AtHead gave %q, not %q", got, tc.want)
			}
			if n := atheadReads(r); n != tc.reads {
				t.Errorf("AtHead read the PR's head %d times, not %d:\n%s", n, tc.reads, strings.Join(r.calls, "\n"))
			}
		})
	}
}

// A PR of more files than swarm.sh merge can read is refused in every mode, naming its count and the
// split, and one at the limit passes. The count is the settled head's: the plain start's re-read of a head
// gh had not caught up with replaces the count the first read gave.
func TestAtHeadFileLimit(t *testing.T) {
	t.Setenv("SWARM_SLEEP_SCALE", "0.001")
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	refused := func(cmd, undone string) string {
		return cmd + ": https://github.com/o/r/pull/7 changes 301 files, and swarm.sh merge can read at most 300, so it would hold the PR after its review; " +
			undone + ": split it into PRs of 300 files or fewer"
	}
	for _, tc := range []struct {
		name string
		mode Mode
		want string
		kv   map[string]string
	}{
		{"300 files", ModeStart, "head=" + b, map[string]string{"gh-head": b, "files": "300"}},
		{"301 files", ModeStart, refused("review-agent", "nothing was started"), map[string]string{"gh-head": b, "files": "301"}},
		{"301 files, --next", ModeNext, refused("review-agent --next", "no round was started"), map[string]string{"gh-head": b, "files": "301"}},
		{"301 files, --recheck", ModeRecheck, refused("review-agent --recheck", "nothing was written"), map[string]string{"gh-head": b, "files": "301"}},
		{"301 files after a fast-forward", ModeStart, refused("review-agent", "nothing was started"), map[string]string{"at": a, "gh-head": b, "files": "301"}},
		{"grew to 301 in the push gh catches up with", ModeStart, refused("review-agent", "nothing was started"),
			map[string]string{"ahead": "1", "origin-tip": b, "gh-head": a + " " + b, "files": "300 301"}},
		{"cut to 300 in the push gh catches up with", ModeStart, "head=" + b,
			map[string]string{"ahead": "1", "origin-tip": b, "gh-head": a + " " + b, "files": "301 300"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.kv["at"] == "" {
				tc.kv["at"] = b
			}
			_, d, _ := atheadSetup(t, atheadCase{name: tc.name, kv: tc.kv})
			h, err := AtHead(d, "s", "https://github.com/o/r/pull/7", tc.mode)
			got := "head=" + h.Head
			if err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("AtHead gave %q, want %q", got, tc.want)
			}
		})
	}
}
