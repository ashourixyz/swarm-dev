package merge

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// originTestURL is the origin every test repo with one names.
const originTestURL = "https://github.com/Acme/Widgets.git"

// originTestBound bounds the tests' own git setup.
const originTestBound = 30 * time.Second

// originTestHost answers gh repo view as run, and logs each call. With block set it waits for ctx's
// end and gives the cut, as the gh adapter does when the wait passes.
type originTestHost struct {
	run   iface.GhResult
	block bool
	calls [][]string
}

func (h *originTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, args)
	if h.block {
		<-ctx.Done()
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	return h.run
}

// originTestGit runs git with args in dir through the real adapter, failing the test when it fails.
func originTestGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: originTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
}

// originTestRepo is a local git repo whose origin is url, or with no origin when url is "".
func originTestRepo(t *testing.T, url string) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	originTestGit(t, dir, "init", "-q")
	if url != "" {
		originTestGit(t, dir, "remote", "add", "origin", url)
	}
	return dir
}

// originTestRun runs OriginRepo over a local repo with origin url, the memory holding kept for
// originTestURL, and gh answering as host does. It gives the name, the cause and each name kept.
func originTestRun(t *testing.T, url, kept string, host *originTestHost, wait time.Duration) (string, *OriginCause, [][2]string) {
	t.Helper()
	var keeps [][2]string
	r := OriginReads{
		Repo: git.Repo{Group: true},
		Host: host,
		Kept: func(o string) string {
			if o == originTestURL {
				return kept
			}
			return ""
		},
		Keep: func(o, own string) { keeps = append(keeps, [2]string{o, own}) },
	}
	name, cause := OriginRepo(r, originTestRepo(t, url), wait)
	return name, cause, keeps
}

// TestOriginRepoAsBashGaveIt pins OriginRepo to what bash's origin_repo printed, recorded from it over
// the same answers: the name lowered as tr lowers it and kept as gh gave it, or origin_repo's line.
func TestOriginRepoAsBashGaveIt(t *testing.T) {
	cases := []struct {
		name, url, kept string
		host            originTestHost
		want            string // the name, or origin_repo's line for the cause
		wantCause       OriginKind
		wantKeep        [][2]string
		wantCalls       int
	}{
		{name: "a name in mixed case, a hint on stderr", url: originTestURL,
			host: originTestHost{run: iface.GhResult{Stdout: []byte(`{"nameWithOwner":"Acme/Widgets"}` + "\n"), Stderr: []byte("hint: a newer gh\n")}},
			want: "acme/widgets", wantKeep: [][2]string{{originTestURL, "Acme/Widgets"}}, wantCalls: 1},
		{name: "a name the memory keeps, in mixed case", url: originTestURL, kept: "Acme/Kept", want: "acme/kept"},
		{name: "no origin", wantCause: OriginNone},
		{name: "gh failing", url: originTestURL,
			host: originTestHost{run: iface.GhResult{Exit: 1, Stdout: []byte("partial\n"), Stderr: []byte("line one\ngh: HTTP 502\n\n")}},
			want: "gh repo view failed (gh: HTTP 502)", wantCause: OriginFailed, wantCalls: 1},
		{name: "gh failing with nothing said", url: originTestURL, host: originTestHost{run: iface.GhResult{Exit: 1}},
			want: "gh repo view failed ()", wantCause: OriginFailed, wantCalls: 1},
		{name: "gh failing with stdout alone", url: originTestURL, host: originTestHost{run: iface.GhResult{Exit: 4, Stdout: []byte("one\ntwo\n")}},
			want: "gh repo view failed (two)", wantCause: OriginFailed, wantCalls: 1},
		{name: "gh killed by a signal", url: originTestURL, host: originTestHost{run: iface.GhResult{Exit: -1, Signal: 9, Stderr: []byte("bye\n")}},
			want: "gh repo view failed (bye)", wantCause: OriginFailed, wantCalls: 1},
		{name: "an answer with no nameWithOwner", url: originTestURL, host: originTestHost{run: iface.GhResult{Stdout: []byte(`{"name":"Widgets"}`)}},
			want: "gh repo view named no GitHub repo for " + originTestURL, wantCause: OriginNoName, wantCalls: 1},
		{name: "an answer that is no object", url: originTestURL, host: originTestHost{run: iface.GhResult{Stdout: []byte("[1]\n")}},
			want: "gh repo view named no GitHub repo for " + originTestURL, wantCause: OriginNoName, wantCalls: 1},
		{name: "an answer that is no JSON", url: originTestURL, host: originTestHost{run: iface.GhResult{Stdout: []byte("nope\n")}},
			want: "gh repo view named no GitHub repo for " + originTestURL, wantCause: OriginNoName, wantCalls: 1},
		// Python's print of "" and of None, which bash printed with exit 0; repo_name put kept neither.
		{name: "an empty nameWithOwner", url: originTestURL, host: originTestHost{run: iface.GhResult{Stdout: []byte(`{"nameWithOwner":""}`)}},
			want: "", wantKeep: [][2]string{{originTestURL, ""}}, wantCalls: 1},
		{name: "a null nameWithOwner", url: originTestURL, host: originTestHost{run: iface.GhResult{Stdout: []byte(`{"nameWithOwner":null}`)}},
			want: "none", wantKeep: [][2]string{{originTestURL, "None"}}, wantCalls: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, cause, keeps := originTestRun(t, tc.url, tc.kept, &tc.host, time.Second)
			switch {
			case tc.wantCause == 0 && cause != nil:
				t.Fatalf("cause %+v, want the name %q", *cause, tc.want)
			case tc.wantCause == 0 && name != tc.want:
				t.Errorf("name %q, want %q", name, tc.want)
			case tc.wantCause != 0 && cause == nil:
				t.Fatalf("name %q, want cause %d", name, tc.wantCause)
			case tc.wantCause != 0 && (cause.Kind != tc.wantCause || cause.Words("1") != tc.want || name != ""):
				t.Errorf("name %q, cause %d %q, want cause %d %q", name, cause.Kind, cause.Words("1"), tc.wantCause, tc.want)
			}
			if !reflect.DeepEqual(keeps, tc.wantKeep) {
				t.Errorf("kept %q, want %q", keeps, tc.wantKeep)
			}
			if len(tc.host.calls) != tc.wantCalls {
				t.Errorf("gh called %d times (%q), want %d", len(tc.host.calls), tc.host.calls, tc.wantCalls)
			}
		})
	}
}

// TestOriginRepoAsksGhForTheOrigin pins gh's call: repo view of the origin's URL, its nameWithOwner.
func TestOriginRepoAsksGhForTheOrigin(t *testing.T) {
	host := &originTestHost{run: iface.GhResult{Stdout: []byte(`{"nameWithOwner":"a/b"}`)}}
	_, _, _ = originTestRun(t, originTestURL, "", host, time.Second)
	want := [][]string{{"repo", "view", originTestURL, "--json", "nameWithOwner"}}
	if !reflect.DeepEqual(host.calls, want) {
		t.Errorf("gh calls %q, want %q", host.calls, want)
	}
}

// TestOriginRepoNoAnswerWithinTheWait pins gh past its wait: the no-answer cause and line, never gh's
// failure, and nothing kept. A wait of 0, within's deadline already passed, gives it too.
func TestOriginRepoNoAnswerWithinTheWait(t *testing.T) {
	for _, wait := range []time.Duration{50 * time.Millisecond, 0} {
		host := &originTestHost{block: true}
		name, cause, keeps := originTestRun(t, originTestURL, "", host, wait)
		if cause == nil || cause.Kind != OriginNoAnswer || name != "" || len(keeps) != 0 {
			t.Fatalf("wait %v: name %q, cause %+v, kept %q; want no answer, nothing kept", wait, name, cause, keeps)
		}
		if got, want := cause.Words("1"), "gh did not say within 1s which GitHub repo "+originTestURL+" is"; got != want {
			t.Errorf("wait %v: line %q, want %q", wait, got, want)
		}
	}
}
