package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const (
	requestEndsTestPR = "https://github.com/o/r/pull/"
	// requestEndsTestGh gives PR 1 as merged, 2 as closed and 9 as open, and can read no other. It logs each call.
	requestEndsTestGh = `echo "$*" >> "${0%/*}/gh-calls"
case "$1 $2 $3" in
  "pr view ` + requestEndsTestPR + `1") echo '{"state":"MERGED"}' ;;
  "pr view ` + requestEndsTestPR + `2") echo '{"state":"CLOSED"}' ;;
  "pr view ` + requestEndsTestPR + `9") echo '{"state":"OPEN"}' ;;
  "pr list "*) echo '[]' ;;
  "pr create "*) echo ` + boardPRTestURL + ` ;;
  *) exit 1 ;;
esac
`
)

// requestEndsTestPoint points request id at what, a kind and a name, at the time at.
func requestEndsTestPoint(t *testing.T, proj string, id int, kind requests.Kind, name string, at time.Time) {
	t.Helper()
	handoverStoreSQL(t, filepath.Join(proj, sqlite.File), fmt.Sprintf("UPDATE requests SET points = '%s', points_to = '%s', pointed = %d WHERE id = %d",
		kind, name, at.UnixMilli(), id))
}

// requestEndsTestAdd records a request for each of lines, one that starts "standing" as a standing one.
func requestEndsTestAdd(t *testing.T, proj string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		args := []string{"add", requestTestFile(t, proj, line)}
		if strings.HasPrefix(line, "standing") {
			args = slices.Insert(args, 1, requestStanding)
		}
		if got := requestTestRun(t, proj, args...); got.code != 0 {
			t.Fatalf("request add: code %d, stderr %q", got.code, got.stderr)
		}
	}
}

// requestEndsTestBoard is a project with a real origin and its board in it: story m in review, whose PR 1
// merged, epic last, whose last story m is, epic fin and the escalated story esc. This process leads it.
func requestEndsTestBoard(t *testing.T) boardPRFx {
	t.Helper()
	f := boardPRSetup(t)
	writeExecutable(t, filepath.Join(f.root, "bin", "gh"), "#!/bin/sh\n"+requestEndsTestGh)
	for path, text := range map[string]string{
		"stories/m.md":   "---\nstatus: review\nkind: code\nepic: last\nprs: " + requestEndsTestPR + "1\n---\n# m\n",
		"stories/esc.md": dropTestEscalated,
		"epics/last.md":  "---\nstatus: active\n---\n# last\n",
		"epics/fin.md":   "---\nstatus: active\n---\n# fin\n",
	} {
		pullBoardWrite(t, filepath.Join(f.proj, path), text)
	}
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "items")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	state := f.proj + "/.swarm/"
	f.env = append(f.env, envHome+"="+tellRepo(t), frameEnvAgentNameMax+"=32", frameEnvAgentKinds+"=code docs", frameEnvEventsLog+"="+state+"events.tsv",
		frameEnvStateDir+"="+state+"state", frameEnvPaneDir+"="+state+"panes", frameEnvRetiredLog+"="+state+"retired.tsv")
	requestTestLead(t, f.proj)
	return f
}

// requestEndsTestSwarm runs the command in a process of its own, as swarm.sh does, and gives its stdout.
func (f boardPRFx) requestEndsTestSwarm(t *testing.T, args ...string) string {
	t.Helper()
	code, out, errs := runMain(t, f.env, "", args...)
	if code != 0 {
		t.Fatalf("%q: exit %d, stdout %q, stderr %q", args, code, out, errs)
	}
	t.Logf("%q: stdout %q, stderr %q", args, out, errs)
	return out
}

// requestEndsTestLand puts on origin's main the board PR of each of branches, then a PR that deletes paths.
func (f boardPRFx) requestEndsTestLand(t *testing.T, branches []string, paths ...string) {
	t.Helper()
	other := filepath.Join(f.root, "other")
	if _, err := os.Stat(other); err != nil {
		refsGit(t, f.root, "clone", "-q", "origin.git", "other")
	}
	refsGit(t, other, "pull", "-q", "--ff-only")
	for _, b := range branches {
		refsGit(t, other, "merge", "-q", "--no-edit", "origin/"+b)
	}
	if len(paths) > 0 {
		refsGit(t, other, append([]string{"rm", "-q"}, paths...)...)
		refsGit(t, other, "commit", "-q", "-m", "a PR")
	}
	refsGit(t, other, "push", "-q", "origin", "main")
}

// requestEndsTestEvent is the time of the newest events.tsv line of the command with the target.
func requestEndsTestEvent(t *testing.T, proj, command, target string) (at time.Time) {
	t.Helper()
	for line := range strings.Lines(pullBoardRead(t, proj+"/.swarm/events.tsv")) {
		if f := strings.Split(line, "\t"); f[1] == command && f[2] == target {
			var err error
			at, err = time.Parse(time.RFC3339, f[0])
			tellMust(t, err)
		}
	}
	if at.IsZero() {
		t.Fatalf("events.tsv has no %s line for %s", command, target)
	}
	return at
}

// requestEndsTestOpen is the id of each open request in proj's store.
func requestEndsTestOpen(t *testing.T, proj string) (ids []int64) {
	t.Helper()
	for _, q := range requestTestAll(t, proj) {
		if q.End == "" {
			ids = append(ids, q.ID)
		}
	}
	return ids
}

// requestEndsTestSaid is the lines of out about a request.
func requestEndsTestSaid(out string) (lines []string) {
	for line := range strings.Lines(out) {
		if strings.Contains(line, "request") {
			lines = append(lines, strings.TrimSuffix(line, "\n"))
		}
	}
	return lines
}

// If a request whose story merged, whose epic left with its last story's PR or through swarm.sh finish, or
// whose PR merged stayed open, had no date or was not named, this goes red. So it does if a finish logged in
// the second of the pointing did not count, if merge's own reconcile touched the store, or if a second run did.
func TestRequestEndsDone(t *testing.T) {
	f := requestEndsTestBoard(t)
	requestEndsTestAdd(t, f.proj, "a story", "an epic with its last story", "a finished epic", "a PR")
	path := filepath.Join(f.proj, sqlite.File)
	recorded := handoverRead(t, path)
	f.requestEndsTestSwarm(t, "finish", "fin")
	f.requestEndsTestLand(t, []string{"board/finish-fin"}, "stories/m.md", "epics/last.md")
	f.requestEndsTestSwarm(t, "reconcile", "--pid", strconv.Itoa(os.Getpid())) // as merge runs it
	if handoverRead(t, path) != recorded {
		t.Error("merge's reconcile changed the store")
	}

	late := 999 * time.Millisecond // later in the second than the finish, which events.tsv does not show
	requestEndsTestPoint(t, f.proj, 1, requests.Story, "m", requestEndsTestEvent(t, f.proj, "reconcile", "m").Add(late))
	requestEndsTestPoint(t, f.proj, 2, requests.Epic, "last", requestEndsTestEvent(t, f.proj, "reconcile", "m").Add(late))
	requestEndsTestPoint(t, f.proj, 3, requests.Epic, "fin", requestEndsTestEvent(t, f.proj, "finish", "fin").Add(late))
	requestEndsTestPoint(t, f.proj, 4, requests.PR, requestEndsTestPR+"1", clock.Real())
	before := clock.Real().Truncate(time.Millisecond)
	said := requestEndsTestSaid(f.requestEndsTestSwarm(t, "reconcile"))
	after := clock.Real()
	want := []string{"request 1: done (story m)", "request 2: done (epic last)", "request 3: done (epic fin)", "request 4: done (pr " + requestEndsTestPR + "1)"}
	if !slices.Equal(said, want) {
		t.Errorf("reconcile said %q, want %q", said, want)
	}
	for _, q := range requestTestAll(t, f.proj) {
		if q.End != requests.Done || q.Ended.Before(before) || q.Ended.After(after) {
			t.Errorf("request %d ended as %q at %s, want done between %s and %s", q.ID, q.End, q.Ended, before, after)
		}
	}
	ended := handoverRead(t, path)
	if out := f.requestEndsTestSwarm(t, "reconcile"); len(requestEndsTestSaid(out)) != 0 || handoverRead(t, path) != ended {
		t.Errorf("a second run said %q, and the store is as it was: %v", out, handoverRead(t, path) == ended)
	}
}

// If a story that was dropped, a PR that closed or that gh cannot read, a story still on the board, a standing
// request or one that points to nothing passed for an end, this goes red. So it does if a dropped story did
// for an older story of its slug that had merged.
func TestRequestEndsStaysOpen(t *testing.T) {
	f := requestEndsTestBoard(t)
	requestEndsTestAdd(t, f.proj, "a dropped story", "a closed PR", "an unread PR", "an open story", "standing, on a merged PR", "nothing", "a slug used again")
	f.requestEndsTestLand(t, nil, "stories/m.md", "epics/last.md")
	f.requestEndsTestSwarm(t, "reconcile")
	old := requestEndsTestEvent(t, f.proj, "reconcile", "m")
	pullBoardWrite(t, filepath.Join(f.proj, "stories", "m.md"), dropTestEscalated)
	refsGit(t, f.proj, "add", "stories/m.md")
	refsGit(t, f.proj, "commit", "-q", "-m", "m again")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	for clock.Real().Before(old.Add(time.Second)) {
		clock.Sleep(50 * time.Millisecond)
	}
	for id, to := range map[int]struct {
		kind requests.Kind
		name string
	}{1: {requests.Story, "esc"}, 2: {requests.PR, requestEndsTestPR + "2"}, 3: {requests.PR, requestEndsTestPR + "3"}, 4: {requests.Story, "a"},
		5: {requests.PR, requestEndsTestPR + "1"}, 7: {requests.Story, "m"}} {
		requestEndsTestPoint(t, f.proj, id, to.kind, to.name, clock.Real())
	}
	f.requestEndsTestSwarm(t, "drop", "esc", "too big")
	f.requestEndsTestSwarm(t, "drop", "m", "too big")
	f.requestEndsTestLand(t, []string{"board/drop-esc", "board/drop-m"})
	path := filepath.Join(f.proj, sqlite.File)
	before := handoverRead(t, path)
	out := f.requestEndsTestSwarm(t, "reconcile")
	for _, slug := range []string{"esc", "m"} {
		if got := pullBoardRead(t, filepath.Join(f.proj, "stories", slug+".md")); got != "gone" {
			t.Fatalf("the dropped story %s is still on the board", slug)
		}
	}
	if open := requestEndsTestOpen(t, f.proj); !slices.Equal(open, []int64{1, 2, 3, 4, 5, 6, 7}) || handoverRead(t, path) != before {
		t.Errorf("the open requests are %d, want all seven, and no byte of the store changed", open)
	}
	if said := requestEndsTestSaid(out); len(said) != 0 {
		t.Errorf("reconcile said %q, want nothing of a request", said)
	}
}

// requestEndsTestSmall is reconcile's own fixture, outside git, with story s in review on PR 9, led by this
// process. Its request 1 points to the epic gone, which is off the board.
func requestEndsTestSmall(t *testing.T) *reconcileTestFx {
	t.Helper()
	f := requestEndsTestNone(t)
	requestEndsTestAdd(t, f.proj, "an epic that is off the board")
	requestEndsTestPoint(t, f.proj, 1, requests.Epic, "gone", clock.Real())
	return f
}

// requestEndsTestNone is requestEndsTestSmall with no store.
func requestEndsTestNone(t *testing.T) *reconcileTestFx {
	t.Helper()
	f := reconcileTestSetup(t, "")
	f.c.frame.env[frameEnvBoardPaths] = ""
	writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "gh"), "#!/bin/sh\n"+requestEndsTestGh)
	pullBoardWrite(t, f.proj+"/docs/stories/s.md", "---\nstatus: review\nkind: code\nprs: "+requestEndsTestPR+"9\n---\n# s\n")
	requestTestLead(t, f.proj)
	return f
}

// If reconcile wrote to the store inside another command, such as a merge, in an agent's session, in one that
// does not lead or after its own work failed, this goes red.
func TestRequestEndsOnlyForTheLead(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		code int
		done bool
	}{
		{name: "the lead's session", done: true},
		{name: "inside another command", args: []string{reconcilePidFlag, strconv.Itoa(os.Getpid())}},
		{name: "an agent's session", env: map[string]string{leadCmdEnvAgent: "builder-a"}},
		{name: "a second session", env: map[string]string{leadfile.EnvSession: "s2", leadfile.EnvPid: "1"}},
		{name: "a reconcile that failed", env: map[string]string{reconcileWaitVar: "0"}, code: reconcileDied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := requestEndsTestSmall(t)
			f.c.args = tc.args
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			if tc.code != 0 {
				stateHeldLock(t, f.proj+"/.swarm/reconcile.lock", os.Getppid(), reconcileName)
			}
			path := filepath.Join(f.proj, sqlite.File)
			before := handoverRead(t, path)
			if code := reconcileCmd(f.c); code != tc.code {
				t.Errorf("exit %d, stderr %q; want %d", code, f.err.String(), tc.code)
			}
			if changed := handoverRead(t, path) != before; changed != tc.done || (len(requestEndsTestOpen(t, f.proj)) == 0) != tc.done {
				t.Errorf("the store changed: %v, want %v", changed, tc.done)
			}
			if said := requestEndsTestSaid(f.out.String() + f.err.String()); (len(said) != 0) != tc.done {
				t.Errorf("reconcile said %q of a request", said)
			}
		})
	}
}

// If a store that is locked, full, damaged or newer failed reconcile, kept it from its own work, or got no
// warning or more than one, this goes red.
func TestRequestEndsWarnsOfTheStore(t *testing.T) {
	const ended = "warning: reconcile: the epic of request 1 has ended, and that is not recorded: "
	for _, tc := range []struct {
		name string
		to   func(t *testing.T, proj string) // what becomes of the store
		want string                          // how the warning starts
	}{
		{"locked", func(t *testing.T, proj string) {
			requestEndsTestAdd(t, proj, "a second")
			requestEndsTestPoint(t, proj, 2, requests.Epic, "gone", clock.Real()) // one warning for both
			lock, err := os.OpenFile(proj+"/.swarm/store.lock", os.O_RDWR, 0)
			tellMust(t, err)
			t.Cleanup(func() { _ = lock.Close() })
			tellMust(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
		}, ended + "the store is locked, and nothing was stored: waited 5s for the lock"},
		{"on a full disk", requestEndsTestFill, ended + "the disk is full, and nothing was stored: database or disk is full (13)"},
		{"damaged", func(t *testing.T, proj string) {
			leadStopWrite(t, filepath.Join(proj, sqlite.File), strings.Repeat("no SQLite file ", 1000))
		}, "warning: reconcile: the user's requests cannot be read: the store cannot be read: "},
		{"newer", func(t *testing.T, proj string) {
			handoverStoreSQL(t, filepath.Join(proj, sqlite.File), "PRAGMA user_version = 99")
		}, "warning: reconcile: the user's requests cannot be read: .swarm/store.db was written by swarm-dev "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			none := requestEndsTestNone(t)
			writeExecutable(t, filepath.Join(none.c.frame.home, "bin", "gh"), "#!/bin/sh\necho '{\"state\":\"MERGED\"}'\n")
			code := reconcileCmd(none.c)
			f := requestEndsTestSmall(t)
			writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "gh"), "#!/bin/sh\necho '{\"state\":\"MERGED\"}'\n")
			tc.to(t, f.proj)
			path := filepath.Join(f.proj, sqlite.File)
			before := handoverRead(t, path)
			got := reconcileCmd(f.c)
			if out, want := strings.ReplaceAll(f.out.String(), f.proj, ""), strings.ReplaceAll(none.out.String(), none.proj, ""); got != code || out != want || want == "" {
				t.Errorf("exit %d, stdout %q; want %d and %q, as with no store", got, out, code, want)
			}
			own := strings.ReplaceAll(none.err.String(), none.proj, f.proj)
			warning, ok := strings.CutPrefix(f.err.String(), own)
			if !ok || !strings.HasPrefix(warning, tc.want) || strings.Count(warning, "\n") != 1 {
				t.Errorf("stderr %q; want what it says with no store, %q, and one line that starts %q", f.err.String(), own, tc.want)
			}
			if handoverRead(t, path) != before {
				t.Error("the store's bytes changed")
			}
		})
	}
}

// requestEndsTestFill lets proj's store take no new page, and fills the one page that holds its request until
// not even a byte more fits, so the update that ends the request needs another.
func requestEndsTestFill(t *testing.T, proj string) {
	requestTestFull.Store(&proj)
	t.Cleanup(func() { requestTestFull.Store(nil) })
	record := sqlite.Record{Project: proj, Files: store.Files{}}
	added := 0
	for size := requests.LineMax; size > 0; {
		if _, err := record.RequestAdd(strings.Repeat("x", size), false, clock.Real()); err != nil {
			size-- // the longest line that fits leaves no byte free
			continue
		}
		added++
	}
	if added == 0 {
		t.Fatal("no line went in beside the request")
	}
}

// If reconcile made a store, changed one with no table of requests or said a word of requests in a project that
// never recorded one, this goes red.
func TestRequestEndsNeverRecorded(t *testing.T) {
	for _, tables := range []bool{false, true} {
		f := requestEndsTestNone(t)
		path, before := filepath.Join(f.proj, sqlite.File), "gone"
		if tables {
			handoverStoreSQL(t, path, "CREATE TABLE other (a)")
			before = handoverRead(t, path)
		}
		code := reconcileCmd(f.c)
		if code != 0 || f.out.String() != "" || f.err.String() != "" {
			t.Errorf("exit %d, stdout %q, stderr %q; want 0 and nothing", code, f.out.String(), f.err.String())
		}
		if got := pullBoardRead(t, path); got != before {
			t.Errorf("the store's bytes changed (a store before: %v)", tables)
		}
		made, err := os.ReadDir(f.proj + "/.swarm")
		tellMust(t, err)
		for _, e := range made {
			if name := e.Name(); name != "store.db" && name != "state" && name != "lead" {
				t.Errorf("reconcile made .swarm/%s", name)
			}
		}
	}
}

// If requests that point to no PR cost a gh read, if two on one PR cost two, or if a PR that reconcile's one
// read of the board's PRs gave was read again, this goes red.
func TestRequestEndsGhReads(t *testing.T) {
	calls := func(t *testing.T, f *reconcileTestFx) []string {
		t.Helper()
		log := filepath.Join(f.c.frame.home, "bin", "gh-calls")
		tellMust(t, os.RemoveAll(log))
		if code := reconcileCmd(f.c); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, f.err.String())
		}
		return strings.Split(strings.TrimSpace(pullBoardRead(t, log)), "\n")
	}
	none := calls(t, requestEndsTestNone(t))
	view := func(pr string) string { return "pr view " + requestEndsTestPR + pr + " --json state" }

	f := requestEndsTestSmall(t)
	requestEndsTestAdd(t, f.proj, "standing, on a PR", "nothing", "a story on the board")
	requestEndsTestPoint(t, f.proj, 2, requests.PR, requestEndsTestPR+"1", clock.Real())
	requestEndsTestPoint(t, f.proj, 4, requests.Story, "s", clock.Real())
	if got := calls(t, f); !slices.Equal(got, none) {
		t.Errorf("with no open request on a PR, gh ran %q; want %q, as with no store", got, none)
	}

	requestEndsTestAdd(t, f.proj, "a PR", "the same PR")
	requestEndsTestPoint(t, f.proj, 5, requests.PR, requestEndsTestPR+"2", clock.Real())
	requestEndsTestPoint(t, f.proj, 6, requests.PR, requestEndsTestPR+"2", clock.Real())
	if got, want := calls(t, f), append(slices.Clone(none), view("2")); !slices.Equal(got, want) {
		t.Errorf("with two open requests on one PR, gh ran %q; want %q", got, want)
	}

	// Two PRs of one repo go in one graphql read.
	pullBoardWrite(t, f.proj+"/docs/stories/s2.md", "---\nstatus: review\nkind: code\nprs: "+requestEndsTestPR+"2 "+requestEndsTestPR+"9\n---\n# s2\n")
	gh := strings.Replace(requestEndsTestGh, `  "pr list "*)`, `  "api graphql "*) echo '{"data":{"repository":{"p2":{"state":"MERGED"},"p9":{"state":"OPEN"}}}}' ;;`+"\n"+`  "pr list "*)`, 1)
	writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "gh"), "#!/bin/sh\n"+gh)
	got := calls(t, f)
	if open := requestEndsTestOpen(t, f.proj); slices.Contains(got, view("2")) || !slices.Equal(open, []int64{2, 3, 4}) {
		t.Errorf("gh ran %q, and the open requests are %d; want no read of PR 2 on its own, and 2, 3 and 4", got, open)
	}
}

// If reconcile went on to the next PR once GitHub's rate limit refused one, failed for it or did not say so,
// this goes red.
func TestRequestEndsRateLimited(t *testing.T) {
	f := requestEndsTestNone(t)
	tellMust(t, os.Remove(f.proj+"/docs/stories/s.md"))
	requestEndsTestAdd(t, f.proj, "a PR", "another PR")
	requestEndsTestPoint(t, f.proj, 1, requests.PR, requestEndsTestPR+"1", clock.Real())
	requestEndsTestPoint(t, f.proj, 2, requests.PR, requestEndsTestPR+"2", clock.Real())
	writeExecutable(t, filepath.Join(f.c.frame.home, "bin", "gh"), `#!/bin/sh
echo "$*" >> "${0%/*}/gh-calls"
case "$1 $2" in
  "api rate_limit") echo "1797170700 2026-12-13T14:05:00Z" ;;
  *) echo "gh: API rate limit exceeded for user ID 1. (HTTP 403)" >&2; exit 1 ;;
esac
`)
	code := reconcileCmd(f.c)
	want := "warning: reconcile: a request that points to " + requestEndsTestPR + "1 stays open: GitHub's rate limit refused a read of the PRs; the budget resets at 2026-12-13T14:05:00Z, so run it again after that\n"
	if code != 0 || f.out.String() != "" || f.err.String() != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, nothing and %q", code, f.out.String(), f.err.String(), want)
	}
	if calls := pullBoardRead(t, filepath.Join(f.c.frame.home, "bin", "gh-calls")); strings.Contains(calls, requestEndsTestPR+"2") {
		t.Errorf("gh ran %q; want no read after the refused one", calls)
	}
}
