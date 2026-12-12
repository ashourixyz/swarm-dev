package prqueue

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// basesTestDir holds a folder per case, with what the bash's lead_bases gave for it (record.sh).
const basesTestDir = "testdata/bases"

// basesTestNow is the epoch second a case runs at when its folder has no now file, as record.sh's.
const basesTestNow = "1765500000"

// basesTestSlack is the most of a read's bound that may be gone when the read starts, on a slow machine.
const basesTestSlack = 5 * time.Second

// basesTestRed is merge.sh's red_names_only, then ci_data, written out here: each check's URL
// dropped after its conclusion, trailing spaces cut, control characters but the newline dropped and
// the first 300 characters kept.
var (
	basesTestRedURL  = regexp.MustCompile(` \((failure|cancelled|timed_out|action_required|startup_failure|stale|error|skipped|neutral|success)\)[^;]*(;|$)`)
	basesTestTrail   = regexp.MustCompile(`[[:space:]]+$`)
	basesTestControl = regexp.MustCompile("[\x00-\x09\x0b-\x1f\x7f]")
)

func basesTestRed(first string) string {
	s := basesTestControl.ReplaceAllString(basesTestTrail.ReplaceAllString(basesTestRedURL.ReplaceAllString(first, " ($1)$2"), ""), "")
	return s[:min(len(s), 300)]
}

// basesTestHost is a CodeHost double that answers each gh call from a case's gh table, `<exit>
// <answer file, or -> <arguments>` a line (a call with no row exits 1), and logs each call with the
// time its context had left.
type basesTestHost struct {
	rows  map[string]iface.GhResult
	calls []string
	left  map[string]time.Duration
}

func (h *basesTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	if d, ok := ctx.Deadline(); ok {
		h.left[call] = time.Until(d)
	}
	if res, ok := h.rows[call]; ok {
		return res
	}
	return iface.GhResult{Exit: 1}
}

func basesTestHostFor(t *testing.T, table string) *basesTestHost {
	t.Helper()
	h := &basesTestHost{rows: map[string]iface.GhResult{}, left: map[string]time.Duration{}}
	for _, row := range reposRecords(table) {
		f := strings.SplitN(row, " ", 3)
		if len(f) != 3 {
			t.Fatalf("gh table row %q is not <exit> <file> <arguments>", row)
		}
		res := iface.GhResult{}
		if f[0] != "0" {
			res.Exit = 1
		}
		if f[1] != "-" {
			res.Stdout = basesTestRead(t, filepath.Join(basesTestDir, f[1]))
		}
		h.rows[f[2]] = res
	}
	return h
}

func basesTestRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// basesTestWorld is record.sh's world: a project whose clone has origin o/proj, and a repos folder
// with svc (o/svc), other (o/other) and noorigin (no origin), its bases file in a temp folder.
type basesTestWorld struct {
	reads  BaseReads
	host   *basesTestHost
	clears *strings.Builder
	stderr *strings.Builder
}

func basesTestNew(t *testing.T, table, now string) *basesTestWorld {
	t.Helper()
	// merge.CIGate reads the poll cache's settings from the process's own environment: a run with
	// them set would share answers between cases, and write outside the temp folder.
	t.Setenv("SWARM_POLL_CACHE", "")
	t.Setenv("SWARM_POLL_CACHE_SECONDS", "")
	root := t.TempDir()
	proj, repos := filepath.Join(root, "proj"), filepath.Join(root, "repos")
	for _, d := range []string{proj, repos + "/svc", repos + "/other", repos + "/noorigin"} {
		if err := os.MkdirAll(d+"/.git", 0o755); err != nil {
			t.Fatal(err)
		}
	}
	secs, err := strconv.ParseInt(strings.TrimSpace(now), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	host := basesTestHostFor(t, table)
	repo := &reposTestRepo{origins: map[string]string{
		proj: "git@github.com:o/proj.git", repos + "/svc": "git@github.com:o/svc.git", repos + "/other": "git@github.com:o/other.git",
	}}
	clears, errs := &strings.Builder{}, &strings.Builder{}
	clock := func() time.Time { return time.Unix(secs, 0) }
	return &basesTestWorld{
		reads: BaseReads{
			RepoReads: RepoReads{Host: host, Repo: repo, Store: store.Files{}, Project: proj, ReposDir: repos,
				Wait: 30 * time.Second, WarnAfter: 3, Stderr: errs},
			Gate:     merge.Deps{Store: store.Files{}, Getenv: func(string) string { return "" }, Now: clock, Sleep: func(time.Duration) {}, Pid: 1},
			HeadWait: 30 * time.Second, CIWait: 60 * time.Second, BasesFile: filepath.Join(root, "bases"), Now: clock,
			RedChecks: basesTestRed,
			ClearRed:  func(key, sha, why string) { clears.WriteString(key + "|" + sha + "|" + why + "\n") },
		},
		host: host, clears: clears, stderr: errs,
	}
}

// basesTestOptional is a case's file, or "" when it has none.
func basesTestOptional(t *testing.T, dir, name string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// If Bases stopped writing a line the bash writes, kept or dropped an old line otherwise than the bash
// (a head or CI it could not read, a head that is no sha, an old line whose sha or epoch is none, a
// red head read pending or red again, a green head under or past 7200 s, a base git refuses, a repo
// gh could not name, a repo with no origin), picked another base (not the first base_branches entry
// GitHub has, one after a read that failed, none for a list of spaces alone), named a red line's
// checks from more than ci_gate's first line, cleared a red main the bash does not or on another
// head, counted or warned otherwise, handed back other memory, or made another gh call or the same in
// another order, its case goes red.
func TestBasesAsBash(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(basesTestDir, "*", "gh"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases under %s: %v", basesTestDir, err)
	}
	for _, gh := range dirs {
		dir := filepath.Dir(gh)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			now, ok := basesTestOptional(t, dir, "now")
			if !ok {
				now = basesTestNow
			}
			w := basesTestNew(t, string(basesTestRead(t, gh)), now)
			if old, ok := basesTestOptional(t, dir, "bases"); ok {
				if err := os.WriteFile(w.reads.BasesFile, []byte(old), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			m, err := ReadMemory(bytes.NewReader(basesTestRead(t, filepath.Join(dir, "memory"))))
			if err != nil {
				t.Fatal(err)
			}
			reds, _ := basesTestOptional(t, dir, "reds")
			w.reads.Branches, _ = basesTestOptional(t, dir, "branches")
			if err := w.reads.Bases(&m, reds); err != nil {
				t.Fatalf("Bases: %v", err)
			}
			wantMem, err := ReadMemory(bytes.NewReader(basesTestRead(t, filepath.Join(dir, "want.memory"))))
			if err != nil {
				t.Fatal(err)
			}
			if m != wantMem {
				t.Errorf("memory:\n got %q\nwant %q", m, wantMem)
			}
			got, gotOK := basesTestOptional(t, filepath.Dir(w.reads.BasesFile), "bases")
			want, wantOK := basesTestOptional(t, dir, "want.bases")
			if got != want || gotOK != wantOK {
				t.Errorf("LEAD_BASES:\n got %q (there: %v)\nwant %q (there: %v)", got, gotOK, want, wantOK)
			}
			if _, there := basesTestOptional(t, filepath.Dir(w.reads.BasesFile), "bases.new"); there {
				t.Error("bases.new was left behind")
			}
			for _, c := range []struct{ name, got string }{
				{"want.calls", basesTestLines(w.host.calls)},
				{"want.clears", w.clears.String()},
				{"want.stderr", w.stderr.String()},
			} {
				if want := string(basesTestRead(t, filepath.Join(dir, c.name))); c.got != want {
					t.Errorf("%s:\n got %q\nwant %q", c.name, c.got, want)
				}
			}
		})
	}
}

func basesTestLines(calls []string) string {
	if len(calls) == 0 {
		return ""
	}
	return strings.Join(calls, "\n") + "\n"
}

// If a read of a base, its head or its CI lost its bound, or took another's (LEAD_PRS_WAIT for the
// repo's name, BASE_HEAD_WAIT for its base and head, BASE_CI_WAIT for every read ci_gate base
// makes, each floored at a second), a row goes red.
func TestBasesBounds(t *testing.T) {
	const a = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	table := "0 answers/proj.txt repo view git@github.com:o/proj.git --json nameWithOwner -q .nameWithOwner\n" +
		"0 answers/main.txt api --jq .default_branch repos/o/proj\n" +
		"0 answers/A.txt api --jq .sha repos/o/proj/commits/main\n" +
		"0 answers/green.json api --paginate repos/o/proj/commits/" + a + "/check-runs?per_page=100\n" +
		"0 answers/nostatus.json api --paginate repos/o/proj/commits/" + a + "/status?per_page=100\n"
	for _, tc := range []struct {
		name              string
		nwo, head, ci     time.Duration
		wantNwo, wantHead time.Duration
		wantCI            time.Duration
	}{
		{name: "each read has its own bound", nwo: 30 * time.Second, head: 20 * time.Second, ci: 50 * time.Second,
			wantNwo: 30 * time.Second, wantHead: 20 * time.Second, wantCI: 50 * time.Second},
		{name: "a bound under a second waits a second", nwo: 0, head: time.Millisecond, ci: 0,
			wantNwo: time.Second, wantHead: time.Second, wantCI: time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := basesTestNew(t, table, basesTestNow)
			w.reads.Wait, w.reads.HeadWait, w.reads.CIWait = tc.nwo, tc.head, tc.ci
			m := Memory{}
			if err := w.reads.Bases(&m, ""); err != nil {
				t.Fatal(err)
			}
			for call, want := range map[string]time.Duration{
				"repo view git@github.com:o/proj.git --json nameWithOwner -q .nameWithOwner": tc.wantNwo,
				"api --jq .default_branch repos/o/proj":                                      tc.wantHead,
				"api --jq .sha repos/o/proj/commits/main":                                    tc.wantHead,
				"api --paginate repos/o/proj/commits/" + a + "/check-runs?per_page=100":      tc.wantCI,
				"api --paginate repos/o/proj/commits/" + a + "/status?per_page=100":          tc.wantCI,
			} {
				left, ok := w.host.left[call]
				// At most half the bound may be gone when the read starts, so a floored second that
				// lost its floor, which has nothing left, goes red.
				if !ok || left > want || left < want-min(basesTestSlack, want/2) {
					t.Errorf("%s: %v left of its bound (there: %v), want about %v", call, left, ok, want)
				}
			}
		})
	}
}

// basesTestStuck is a CodeHost whose check-runs read ignores its context and waits until release
// closes, as a wait the context cannot reach (the poll cache's lock) does. Every other call is h's.
type basesTestStuck struct {
	*basesTestHost
	release chan struct{}
}

func (h basesTestStuck) Run(ctx context.Context, args ...string) iface.GhResult {
	res := h.basesTestHost.Run(ctx, args...)
	if strings.HasSuffix(args[len(args)-1], "/check-runs?per_page=100") {
		<-h.release
	}
	return res
}

// If ci_gate base's run stopped ending at BASE_CI_WAIT, as within ends it, when a wait inside it
// ignores the context, Bases would hang until the wait ended, or write the run's late verdict in
// place of unread, and this goes red.
func TestBasesGateBoundEndsTheRun(t *testing.T) {
	const a = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	table := "0 answers/A.txt api --jq .sha repos/o/proj/commits/main\n" +
		"0 answers/green.json api --paginate repos/o/proj/commits/" + a + "/check-runs?per_page=100\n" +
		"0 answers/nostatus.json api --paginate repos/o/proj/commits/" + a + "/status?per_page=100\n"
	w := basesTestNew(t, table, basesTestNow)
	stuck := basesTestStuck{basesTestHost: w.host, release: make(chan struct{})}
	defer close(stuck.release)
	w.reads.Host, w.reads.CIWait = stuck, time.Second
	m := Memory{Repos: ". o/proj\n", BaseOf: "o/proj main\n"}
	ended := make(chan error, 1)
	go func() { ended <- w.reads.Bases(&m, "") }()
	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Bases did not end at BASE_CI_WAIT while ci_gate base's read hung")
	}
	got, err := os.ReadFile(w.reads.BasesFile)
	if err != nil {
		t.Fatal(err)
	}
	if want := "o/proj main " + a + " unread " + basesTestNow + "\n"; string(got) != want {
		t.Errorf("LEAD_BASES: got %q, want %q", got, want)
	}
	if want := "\no/proj main\t1"; m.BaseFails != want {
		t.Errorf("LEAD_BASE_FAILS: got %q, want %q", m.BaseFails, want)
	}
}
