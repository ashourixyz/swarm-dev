package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	sqlitedriver "modernc.org/sqlite"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const (
	requestTestKept  = ". The file still holds the text."
	requestTestOther = "swarm: request: another session leads this project, and only that one records and changes a request\n"
	requestTestAgent = "swarm: request: an agent's session records and changes no request (SWARM_AGENT or SWARM_GH_CALLER is set)\n"
	requestTestUsage = "swarm: usage: swarm.sh request add [--standing] <file> | swarm.sh request drop <id> | swarm.sh request forget <id> | " +
		"swarm.sh request point <id> story|epic|pr <slug or PR URL>"

	// requestTestBound is how long a run that must not wait may take.
	requestTestBound = 30 * time.Second
	// requestTestWait is how long a write waits for the lock in these tests.
	requestTestWait = 50 * time.Millisecond
)

// requestTestFull is the folder whose stores have no page to add, nil for none. TestRequestFullDisk sets it.
var requestTestFull atomic.Pointer[string]

// The hook makes SQLite itself find the disk full: it raises the limit to the pages the store has, and keeps
// it for the one connection.
func init() {
	sqlitedriver.RegisterConnectionHook(func(conn sqlitedriver.ExecQuerierContext, dsn string) error {
		if dir := requestTestFull.Load(); dir == nil || !strings.Contains(dsn, *dir+"/") {
			return nil
		}
		_, err := conn.ExecContext(context.Background(), "PRAGMA max_page_count = 1", []driver.NamedValue{})
		return err
	})
}

// requestTestProject is a project that the session s1 leads from this process, and the environment of a
// command that s1 runs in it.
func requestTestProject(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	proj := root + "/proj"
	leadStopWrite(t, proj+"/.claude/swarm/config", "")
	requestTestLead(t, proj)
	return proj
}

// requestTestLead makes s1, in this process, the lead of proj and this test's session.
func requestTestLead(t *testing.T, proj string) {
	t.Helper()
	ps, err := herdr.Runner{}.Processes(leadfile.PsColumns, baseTestBound)
	tellMust(t, err)
	start, ok := leadfile.StartOf(ps, os.Getpid())
	if !ok {
		t.Fatal("ps gives this process no start")
	}
	leadStopWrite(t, leadfile.Path(proj), hookLeadClaim("s1", os.Getpid(), start))
	for name, value := range map[string]string{
		leadfile.EnvSession: "s1", leadfile.EnvPid: strconv.Itoa(os.Getpid()), leadCmdEnvAgent: "", leadCmdEnvGhCaller: "",
	} {
		t.Setenv(name, value)
	}
}

// requestTestFile is a file in proj's .swarm/ that holds text, where the docs tell the lead to write it.
func requestTestFile(t *testing.T, proj, text string) string {
	t.Helper()
	path := proj + "/.swarm/request.txt"
	leadStopWrite(t, path, text)
	return path
}

// requestTestRun runs the command in this process with args, over proj's store, whose lock it waits
// requestTestWait for.
func requestTestRun(t *testing.T, proj string, args ...string) result {
	t.Helper()
	return runFunc(t, []string{envProject + "=" + proj, envHome + "=" + tellRepo(t)}, "", func(c *call) int {
		record := recordStore(c)
		record.Wait = requestTestWait
		return requestCmd(c, record)
	}, args...)
}

// requestTestWant fails unless got is code, stdout and stderr.
func requestTestWant(t *testing.T, got result, code int, stdout, stderr string) {
	t.Helper()
	if got.code != code || got.stdout != stdout || got.stderr != stderr {
		t.Errorf("code %d, stdout %q, stderr %q\nwant %d, %q, %q", got.code, got.stdout, got.stderr, code, stdout, stderr)
	}
}

// requestTestAll is every request in proj's store.
func requestTestAll(t *testing.T, proj string) []requests.Request {
	t.Helper()
	all, err := sqlite.Record{Project: proj, Files: store.Files{}}.Requests()
	tellMust(t, err)
	return all
}

// requestTestLines is the line of each request in proj's store.
func requestTestLines(t *testing.T, proj string) (lines []string) {
	t.Helper()
	for _, q := range requestTestAll(t, proj) {
		lines = append(lines, q.Line)
	}
	return lines
}

// requestTestNoStore fails when proj has a store, its lock or a store that was moved aside.
func requestTestNoStore(t *testing.T, proj string) {
	t.Helper()
	if made, err := filepath.Glob(proj + "/.swarm/store*"); err != nil || len(made) != 0 {
		t.Errorf("the run made %q (%v), want no store", made, err)
	}
}

// requestTestProcess is the command in a process of its own, run through bin/swarm.sh with env and no other
// name, and stdin as its input. It gives the exit code and all it printed.
func requestTestProcess(t *testing.T, env []string, stdin string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{watchTestSwarm(t), requestCommand}, args...)...)
	cmd.Env, cmd.Stdin = append(env, runMainEnv+"=1", "SWARMDEV_BIN="+os.Args[0]), strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if exit := (*exec.ExitError)(nil); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("the command did not end by itself: %v, %v: %s", err, ctx.Err(), out)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// requestTestHolds is the files under dir that hold marker. It fails when there is no file to look in.
func requestTestHolds(t *testing.T, dir, marker string) (holds []string) {
	t.Helper()
	files := 0
	tellMust(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files++
		data, err := os.ReadFile(path)
		if bytes.Contains(data, []byte(marker)) {
			holds = append(holds, path)
		}
		return err
	}))
	if files == 0 {
		t.Fatalf("%s has no file", dir)
	}
	return holds
}

// If a request lost its line, its owner, its time or its standing mark, if its id was not printed, or if the
// lead's own process was refused after a /clear, this goes red.
func TestRequestAdd(t *testing.T) {
	proj := requestTestProject(t)
	before := clock.Real().Truncate(time.Millisecond)
	line := "keep the docs' \"short\" form; tell me $HOW — when done "
	requestTestWant(t, requestTestRun(t, proj, "add", requestTestFile(t, proj, line)), 0, "request 1: recorded\n", "")
	t.Setenv(leadfile.EnvSession, "s1-after-clear")
	requestTestWant(t, requestTestRun(t, proj, "add", "--standing", requestTestFile(t, proj, "watch the nightly run\n")), 0, "request 2: recorded\n", "")
	after := clock.Real()

	all := requestTestAll(t, proj)
	for i := range all {
		if at := all[i].Opened; at.Before(before) || at.After(after) {
			t.Errorf("request %d was recorded at %s, want between %s and %s", all[i].ID, at, before, after)
		}
		all[i].Opened = time.Time{}
	}
	want := []requests.Request{
		{ID: 1, Line: line, Owner: requests.OwnerLead},
		{ID: 2, Line: "watch the nightly run", Owner: requests.OwnerLead, Standing: true},
	}
	if !slices.Equal(all, want) {
		t.Errorf("the store holds\n     %+v\nwant %+v", all, want)
	}
	if text := handoverRead(t, proj+"/.swarm/request.txt"); text != "watch the nightly run\n" {
		t.Errorf("the lead's file holds %q, want it as it was", text)
	}
}

// If an agent's session or one that does not lead records a request, if a verb is looked up before the
// session is, or if a session is told to run swarm.sh lead while another leads, this goes red.
func TestRequestRefusesOtherSessions(t *testing.T) {
	const unread = "swarm: request: only the lead records and changes a request, and "
	for _, tc := range []struct {
		name string
		env  map[string]string
		lead string // replaces the lead file's text when add is not set, and goes after it when it is
		add  bool
		want string
	}{
		{name: "an agent's session", env: map[string]string{leadCmdEnvAgent: "builder-a"}, add: true, want: requestTestAgent},
		{name: "an agent's gh caller", env: map[string]string{leadCmdEnvGhCaller: "builder-a"}, add: true, want: requestTestAgent},
		{name: "a second session", env: map[string]string{leadfile.EnvSession: "s2", leadfile.EnvPid: "1"}, add: true, want: requestTestOther},
		{name: "a second session with no pid", env: map[string]string{leadfile.EnvSession: "s2", leadfile.EnvPid: ""}, add: true, want: requestTestOther},
		{name: "no session id", env: map[string]string{leadfile.EnvSession: ""}, add: true,
			want: unread + "CLAUDE_CODE_SESSION_ID holds no session id to tell it by\n"},
		{name: "a superseded session", lead: hookLeadClaim("s2", 1, "-"), add: true,
			want: "swarm: request: superseded: another lead took over at 2027-01-01T09:00:00Z, exit: end this session\n"},
		{name: "no lead recorded", want: unread + "no lead is recorded: run swarm.sh lead in the session that leads, then try again\n"},
		{name: "a lead file that cannot be read", lead: "claim\ts1\n", want: unread + "the lead file cannot be read: {lead}: line 1: 2 fields, not 5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := requestTestProject(t)
			path := leadfile.Path(proj)
			if tc.add {
				tc.lead = handoverRead(t, path) + tc.lead
			}
			leadStopWrite(t, path, tc.lead)
			for name, value := range tc.env {
				t.Setenv(name, value)
			}
			file, want := requestTestFile(t, proj, "a line\n"), strings.Replace(tc.want, "{lead}", path, 1)
			for _, args := range [][]string{{"add", file}, {"no-such-verb"}, nil} {
				requestTestWant(t, requestTestRun(t, proj, args...), 1, "", want)
			}
			if names := strings.Contains(want, "swarm.sh lead"); names != (tc.name == "no lead recorded") {
				t.Errorf("the refusal names swarm.sh lead: %v", names)
			}
			requestTestNoStore(t, proj)
			if got := handoverRead(t, path); got != tc.lead {
				t.Errorf("leads.tsv is now %q, want it as it was, %q", got, tc.lead)
			}
		})
	}
}

// If arguments that fit no verb recorded something, or the usage quoted them, this goes red.
func TestRequestUsage(t *testing.T) {
	proj := requestTestProject(t)
	file := requestTestFile(t, proj, "a line\n")
	for _, args := range [][]string{nil, {"no-such-verb", file}, {"add"}, {"add", "--standing"}, {"add", file, "--standing"}, {"add", "fix", "the", "docs"}} {
		requestTestWant(t, requestTestRun(t, proj, args...), exitUsage, "", requestTestUsage+"\n")
	}
	requestTestNoStore(t, proj)
}

// If a full disk passed for a request that was stored, was told in other words, cost the lead its text or
// lost a request stored before it, this goes red.
func TestRequestFullDisk(t *testing.T) {
	proj := requestTestProject(t)
	want := []string{"the first", "the second"}
	for _, line := range want {
		if got := requestTestRun(t, proj, "add", requestTestFile(t, proj, line)); got.code != 0 {
			t.Fatalf("code %d, stderr %q", got.code, got.stderr)
		}
	}
	requestTestFull.Store(&proj)
	t.Cleanup(func() { requestTestFull.Store(nil) })
	// The limit stops only a write that needs a new page, so lines near the cap fill the last one first.
	var got result
	var file, line string
	for i := range 10 {
		line = fmt.Sprintf("%d %s", i, strings.Repeat("x", requests.LineMax-2))
		file = requestTestFile(t, proj, line)
		if got = requestTestRun(t, proj, "add", file); got.code != 0 {
			break
		}
		want = append(want, line)
	}
	requestTestWant(t, got, 1, "", "swarm: request: the disk is full, and nothing was stored: database or disk is full (13)"+requestTestKept+"\n")
	if text := handoverRead(t, file); text != line {
		t.Errorf("the lead's file holds %q, want the line it had", text)
	}
	requestTestFull.Store(nil)
	if lines := requestTestLines(t, proj); !slices.Equal(lines, want) {
		t.Errorf("the store holds %.40q, want the %d requests stored before, %.40q", lines, len(want), want)
	}
	requestTestWant(t, requestTestRun(t, proj, "add", file), 0, fmt.Sprintf("request %d: recorded\n", len(want)+1), "")
}

// requestTestHeldVar names, for TestRequestLockedStore's second process, the lock it holds.
const requestTestHeldVar = "REQUEST_TEST_HELD"

// If a store that another process has locked passed for one that took the request, or the run did not say
// that it is locked, this goes red. The second process holds the lock until its stdin closes.
func TestRequestLockedStore(t *testing.T) {
	if path := os.Getenv(requestTestHeldVar); path != "" {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		tellMust(t, err)
		tellMust(t, syscall.Flock(int(f.Fd()), syscall.LOCK_EX))
		fmt.Println("held")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		return
	}
	proj := requestTestProject(t)
	file := requestTestFile(t, proj, "a line\n")
	requestTestWant(t, requestTestRun(t, proj, "add", file), 0, "request 1: recorded\n", "")

	ctx, cancel := context.WithTimeout(context.Background(), requestTestBound)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$")
	child.Env = append(os.Environ(), requestTestHeldVar+"="+proj+"/.swarm/store.lock")
	stdin, err := child.StdinPipe()
	tellMust(t, err)
	stdout, err := child.StdoutPipe()
	tellMust(t, err)
	tellMust(t, child.Start())
	if said, err := bufio.NewReader(stdout).ReadString('\n'); said != "held\n" {
		t.Fatalf("the second process says %q (%v), want held", said, err)
	}
	requestTestWant(t, requestTestRun(t, proj, "add", file), 1, "",
		"swarm: request: the store is locked, and nothing was stored: waited 50ms for the lock"+requestTestKept+"\n")
	tellMust(t, stdin.Close())
	_ = child.Wait() // its own result says nothing of this test
	if lines := requestTestLines(t, proj); !slices.Equal(lines, []string{"a line"}) {
		t.Errorf("the store holds %q, want the one request stored before", lines)
	}
}

// If the command wrote to a store that a newer release made, or did not say which release to install, this
// goes red.
func TestRequestNewerStore(t *testing.T) {
	proj := requestTestProject(t)
	file := requestTestFile(t, proj, "a line\n")
	requestTestWant(t, requestTestRun(t, proj, "add", file), 0, "request 1: recorded\n", "")
	path := filepath.Join(proj, sqlite.File)
	handoverStoreSQL(t, path, "PRAGMA user_version = 99")
	handoverStoreSQL(t, path, "PRAGMA application_id = 99001002")
	before := handoverRead(t, path)
	got := requestTestRun(t, proj, "add", file)
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: request: .swarm/store.db was written by swarm-dev 99.1.2, ") ||
		!strings.HasSuffix(got.stderr, "Nothing was stored. Install 99.1.2 or later: swarm.sh update"+requestTestKept+"\n") {
		t.Errorf("code %d, stdout %q, stderr %q; want 1, nothing, and the release to install", got.code, got.stdout, got.stderr)
	}
	if handoverRead(t, path) != before {
		t.Error("the run changed the store's bytes")
	}
}

// If a damaged store kept a request from being recorded, or was moved aside without a word to the user and a
// note to the lead, this goes red.
func TestRequestDamagedStore(t *testing.T) {
	proj := requestTestProject(t)
	damaged := strings.Repeat("no SQLite file ", 1000)
	leadStopWrite(t, filepath.Join(proj, sqlite.File), damaged)
	got := requestTestRun(t, proj, "add", requestTestFile(t, proj, "a line\n"))
	moved, err := filepath.Glob(filepath.Join(proj, sqlite.File) + ".damaged-*")
	tellMust(t, err)
	if len(moved) != 1 || handoverRead(t, moved[0]) != damaged {
		t.Fatalf("the files moved aside are %q, want one with the damaged store's bytes", moved)
	}
	name := ".swarm/" + filepath.Base(moved[0])
	if got.code != 0 || got.stdout != "request 1: recorded\n" || !strings.Contains(got.stderr, "It is now "+name+",") {
		t.Errorf("code %d, stdout %q, stderr %q; want 0, request 1 and the name %s", got.code, got.stdout, got.stderr, name)
	}
	if lines := requestTestLines(t, proj); !slices.Equal(lines, []string{"a line"}) {
		t.Errorf("the fresh store holds %q, want the request", lines)
	}
	notes, err := filepath.Glob(proj + "/.swarm/inbox/to-lead-store-*.md")
	tellMust(t, err)
	if len(notes) != 1 || !strings.Contains(handoverRead(t, notes[0]), name) {
		t.Errorf("the notes to the lead are %q, want one that names %s", notes, name)
	}
}

// If the command stored or printed its environment, this goes red: every name an agent may get holds a
// marker. Those the run needs hold it beside what they need.
func TestRequestKeepsNoEnvironment(t *testing.T) {
	const marker = "marker-4711"
	proj := requestTestProject(t)
	root := filepath.Dir(proj)
	lists, err := agentenv.Load()
	tellMust(t, err)
	names := slices.Concat(lists.AgentEnv, lists.AgentSet, []string{agentenv.BedrockToken, "ANTHROPIC_FOUNDRY_API_KEY", "ANTHROPIC_FOUNDRY_RESOURCE",
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN"})
	for _, prefix := range lists.AgentPrefixes {
		names = append(names, prefix+"MARKED")
	}
	home, tmp := root+"/home-"+marker, root+"/tmp-"+marker
	needed := map[string]string{"PATH": root + "/" + marker + ":" + os.Getenv("PATH"), "HOME": home, "TMPDIR": tmp}
	env := []string{"SWARM_PROJECT=" + proj, leadfile.EnvSession + "=s1", leadfile.EnvPid + "=" + strconv.Itoa(os.Getpid())}
	for _, name := range names {
		value, ok := needed[name]
		if !ok {
			value = marker
		}
		env = append(env, name+"="+value)
	}
	tellMust(t, errors.Join(os.Mkdir(home, 0o700), os.Mkdir(tmp, 0o700)))

	for _, tc := range []struct {
		text string
		code int
		want string
	}{{"a line\n", 0, "request 1: recorded\n"}, {"two\nlines\n", 1, "swarm: request: "}} {
		code, out := requestTestProcess(t, env, "", "add", requestTestFile(t, proj, tc.text))
		if code != tc.code || !strings.Contains(out, tc.want) || strings.Contains(out, marker) {
			t.Errorf("with %q: code %d and %q; want %d, %q and no marker", tc.text, code, out, tc.code, tc.want)
		}
	}
	if lines := requestTestLines(t, proj); !slices.Equal(lines, []string{"a line"}) {
		t.Errorf("the store holds %q, want the one request", lines)
	}
	if holds := requestTestHolds(t, proj+"/.swarm", marker); len(holds) != 0 {
		t.Errorf("the marker is in %q", holds)
	}
}

// If the user's words reached events.tsv, from the file or from where the file or the verb goes, this goes
// red.
func TestRequestWordsStayOutOfTheLog(t *testing.T) {
	const marker = "zebra-4711"
	proj := requestTestProject(t)
	env := append(os.Environ(), "SWARM_PROJECT="+proj)
	words := "please fix " + marker
	var want []string
	for _, tc := range []struct {
		text    string
		args    []string
		code    int
		outcome string
	}{
		{words, []string{"add", proj + "/.swarm/request.txt"}, 0, "ok"},
		{words + "\nand more", []string{"add", proj + "/.swarm/request.txt"}, 1,
			"request: the request's line has a line break, a tab or another character that does not print" + requestTestKept},
		{words, []string{"add", words}, 1, "request: the file to read the line from cannot be read, and nothing was stored: no such file or directory"},
		{words, []string{words}, exitUsage, strings.TrimPrefix(requestTestUsage, "swarm: ")},
	} {
		requestTestFile(t, proj, tc.text)
		code, out := requestTestProcess(t, env, "", tc.args...)
		if code != tc.code || strings.Contains(out, marker) {
			t.Errorf("with %q: code %d and %q; want %d and no marker", tc.args, code, out, tc.code)
		}
		want = append(want, "request - "+tc.outcome)
	}
	var got []string
	for line := range strings.Lines(eventsCommandLog(t, proj)) {
		if strings.Contains(line, marker) {
			t.Errorf("events.tsv has the marker: %q", line)
		}
		if f := strings.Split(strings.TrimSuffix(line, "\n"), "\t"); len(f) >= 5 {
			outcome, _, _ := strings.Cut(f[4], " ~~ ")
			got = append(got, f[1]+" "+f[2]+" "+outcome)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("events.tsv has\n     %q\nwant %q", got, want)
	}
}

// If a file that is no one line was recorded, if anything but a regular file was read or waited for, or if
// such a one was said to hold the text still, this goes red.
func TestRequestFileRefused(t *testing.T) {
	proj := requestTestProject(t)
	pipe := proj + "/pipe"
	tellMust(t, syscall.Mkfifo(pipe, 0o600))
	link := proj + "/link"
	tellMust(t, os.Symlink(requestTestFile(t, proj, "a line\n"), link))
	const unread, printed = "the file to read the line from cannot be read, and nothing was stored: ", "the request's line has a line break, a tab or another character that does not print"
	for _, tc := range []struct{ name, path, text, want string }{
		{name: "two lines", text: "one\ntwo\n", want: printed + requestTestKept},
		{name: "a blank line", text: " \n", want: "the request's line is blank" + requestTestKept},
		{name: "an empty file", want: "the request's line is blank" + requestTestKept},
		{name: "a pipe with no writer", path: pipe, want: unread + "not a regular file"},
		{name: "a symlink", path: link, want: unread + "not a regular file"},
		{name: "a folder", path: proj, want: unread + "not a regular file"},
		{name: "a missing file", path: proj + "/none", want: unread + "no such file or directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.path == "" {
				tc.path = requestTestFile(t, proj, tc.text)
			}
			done := make(chan result, 1)
			go func() { done <- requestTestRun(t, proj, "add", tc.path) }()
			select {
			case got := <-done:
				requestTestWant(t, got, 1, "", "swarm: request: "+tc.want+"\n")
			case <-time.After(requestTestBound):
				t.Fatal("the run still waits")
			}
		})
	}
	code, out := requestTestProcess(t, append(os.Environ(), "SWARM_PROJECT="+proj), "a line\n", "add", "/dev/stdin")
	if want := "swarm: request: " + unread + "not a regular file\n"; code != 1 || out != want {
		t.Errorf("/dev/stdin: code %d and %q, want 1 and %q", code, out, want)
	}
	requestTestNoStore(t, proj)
}

// If a handover took the text that a failed add left in the lead's file, this goes red.
func TestRequestTextInNoHandover(t *testing.T) {
	const marker = "zebra-4711"
	root, proj, environ := handoverProject(t)
	requestTestLead(t, proj)
	file := requestTestFile(t, proj, "one "+marker+"\ntwo\n")
	if got := requestTestRun(t, proj, "add", file); got.code != 1 || !strings.Contains(handoverRead(t, file), marker) {
		t.Fatalf("code %d, stderr %q; want 1 and the text still in the file", got.code, got.stderr)
	}
	out := filepath.Join(root, "h")
	if got := runFixture(t, environ, "", "handover", out); got.code != 0 {
		t.Fatalf("handover: code %d, stderr %q", got.code, got.stderr)
	}
	if holds := requestTestHolds(t, out, marker); len(holds) != 0 {
		t.Errorf("the handover has the text in %q", holds)
	}
}
