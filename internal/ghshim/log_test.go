package ghshim

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// logStamp is the time every recorded line carries: the recorder's date stub prints it.
const logStamp = "2026-12-25T10:00:00Z"

// logCase is one call whose line bin/gh-shim/gh wrote into testdata/log/expected.tsv.
type logCase struct {
	name               string
	args               []string
	caller, agent, via string
	code               int
}

var logCases = []logCase{
	{name: "pr-view", args: []string{"pr", "view", "12", "--json", "state"}, agent: "story-a"},
	{name: "pr-view-failed", args: []string{"pr", "view", "12"}, code: 1},
	{name: "pr-diff", args: []string{"pr", "diff", "12"}},
	{name: "pr-checks-watch", args: []string{"pr", "checks", "5", "--watch"}},
	{name: "api-graphql", args: []string{"api", "graphql", "-f", "query=x"}},
	{name: "api-graphql-url", args: []string{"api", "https://api.github.com/graphql", "-f", "query=x"}},
	{name: "api-url", args: []string{"api", "https://api.github.com/repos/o/r/pulls/7/files"}},
	{name: "ghes-v3", args: []string{"api", "https://ghe.example.com/api/v3/repos/o/r/pulls/12?per_page=1"}},
	{name: "ghes-graphql", args: []string{"api", "https://ghe.example.com/api/graphql", "-f", "query=x"}},
	{name: "api-owner", args: []string{"api", "repos/{owner}/{repo}/pulls/12/comments"}},
	{name: "api-flags-first", args: []string{"api", "-H", "Accept: x", "--method", "GET", "/repos/o/r/commits/abc123/check-runs"}},
	{name: "api-trailing-slash", args: []string{"api", "repos/o/r/"}},
	{name: "api-odd-path", args: []string{"api", "repos/o/r/pulls?q=a b"}},
	{name: "api-space-path", args: []string{"api", "repos/o r/pulls"}},
	{name: "api-no-path", args: []string{"api", "-X"}},
	{name: "api-rate-limit", args: []string{"api", "rate_limit"}},
	{name: "paginate", args: []string{"api", "--paginate", "repos/o/r/pulls"}},
	{name: "repo-pr-list", args: []string{"-R", "o/r", "pr", "list", "--state", "open"}},
	{name: "repo-long-pr-view", args: []string{"--repo", "o/r", "pr", "view", "-R", "o/r", "3"}},
	{name: "run-watch", args: []string{"run", "watch", "123"}},
	{name: "run-list", args: []string{"run", "list"}},
	{name: "help", args: []string{"pr", "view", "--help"}},
	{name: "version", args: []string{"--version"}},
	{name: "bare", args: nil},
	{name: "auth-token", args: []string{"auth", "token"}},
	{name: "search-issues", args: []string{"search", "issues", "foo"}},
	{name: "status", args: []string{"status"}},
	{name: "label-list", args: []string{"label", "list"}},
	{name: "config-get", args: []string{"config", "get", "git_protocol"}},
	{name: "not-a-word", args: []string{"PR", "view"}},
	{name: "caller-first", args: []string{"pr", "view"}, caller: "conduct-e", agent: "story-a"},
	{name: "caller-dash", args: []string{"pr", "view"}, caller: "-", agent: "story-a"},
	{name: "via-tab", args: []string{"pr", "view"}, agent: "a\rb", via: "swarm.sh\twatch\nx"},
}

// TestLogLine holds LogLine to the line bin/gh-shim/gh wrote for each case. If word did not skip
// -R's value, repo-pr-list would log ?; if apiPath kept a segment holding a digit, pr numbers would show.
func TestLogLine(t *testing.T) {
	want := logReadRecorded(t, "expected.tsv")
	at, err := time.Parse(time.RFC3339, logStamp)
	logMust(t, err)
	for _, c := range logCases {
		t.Run(c.name, func(t *testing.T) {
			line, ok := want[c.name]
			if !ok {
				t.Fatalf("no recorded line for %s: run TestRecordLog", c.name)
			}
			got := logLineAt(at, Call{Args: c.args, Caller: c.caller, Agent: c.agent, Via: c.via, Code: c.code})
			if got != line {
				t.Errorf("LogLine(%q)\n got %q\nwant %q", c.args, got, line)
			}
		})
	}
}

// A 304 served from a kept answer spends no budget and one request, whatever the call.
func TestLogLineFree(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	got := logLineAt(at, Call{Args: []string{"api", "--paginate", "repos/o/r/pulls/3"}, Free: true})
	if want := logStamp + "\t-\t-\tapi repos/o/r/pulls/:id\t304\t-\t0"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLogLineTimesInUTC(t *testing.T) {
	got, err := LogLine(Call{Args: []string{"pr", "view"}})
	logMust(t, err)
	stamp, _, _ := strings.Cut(got, "\t")
	if _, err := time.Parse("2006-01-02T15:04:05Z", stamp); err != nil {
		t.Errorf("stamp %q: %v", stamp, err)
	}
}

// If Trim kept the oldest lines, or trimmed at keep lines or fewer, these would fail.
func TestTrim(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "gh-calls.tsv")
	for _, c := range []struct {
		name, log, want string
		keep            int
	}{
		{"past keep keeps the newest", "1\n2\n3\n4\n5\n", "3\n4\n5\n", 3},
		{"at keep is left", "1\n2\n3\n", "1\n2\n3\n", 3},
		{"a last line with no newline counts", "1\n2\n3\n4", "3\n4", 2},
		{"keep one", "1\n2\n", "2\n", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			logMust(t, os.WriteFile(log, []byte(c.log), 0o644))
			logMust(t, Trim(store.Files{}, log, c.keep))
			got, err := os.ReadFile(log)
			logMust(t, err)
			if string(got) != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
	if err := Trim(store.Files{}, filepath.Join(dir, "missing"), 1); err == nil {
		t.Error("a missing log trimmed with no error")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); !slices.Equal(left, []string{log}) {
		t.Errorf("left %q, want only the log: a temp file left behind", left)
	}
}

func logMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// logReadRecorded reads a testdata/log file of <case> TAB <line> rows.
func logReadRecorded(t *testing.T, name string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "log", name))
	logMust(t, err)
	rows := map[string]string{}
	for _, row := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		k, v, ok := strings.Cut(row, "\t")
		if !ok {
			t.Fatalf("row %q has no tab", row)
		}
		rows[k] = v
	}
	return rows
}

// logRecordEnv is the recorder's environment for the shim: nothing of the session's, the stubs
// first on PATH, and the given variables.
func logRecordEnv(stubs string, vars ...string) []string {
	return append([]string{"PATH=" + stubs + ":/usr/bin:/bin", "LC_ALL=C"}, vars...)
}

// TestRecordLog rewrites testdata/log from bin/gh-shim/gh itself, under /bin/bash, with a gh stub
// that exits with the case's code and a date stub that prints logStamp. It runs only with
// GHSHIM_RECORD=1: `GHSHIM_RECORD=1 go test ./internal/ghshim/ -run TestRecordLog`, then read the diff.
func TestRecordLog(t *testing.T) {
	if os.Getenv("GHSHIM_RECORD") != "1" {
		t.Skip("records testdata/log only with GHSHIM_RECORD=1")
	}
	shim, err := filepath.Abs("../../bin/gh-shim/gh")
	logMust(t, err)
	stubs := t.TempDir()
	logWriteStub(t, stubs, "gh", "#!/bin/sh\nexit \"${STUB_RC:-0}\"\n")
	logWriteStub(t, stubs, "date", "#!/bin/sh\necho "+logStamp+"\n")
	var rows []string
	for _, c := range logCases {
		log := filepath.Join(t.TempDir(), "log")
		env := logRecordEnv(stubs, "SWARM_GH_LOG="+log, "STUB_RC="+strconv.Itoa(c.code))
		for k, v := range map[string]string{"SWARM_GH_CALLER": c.caller, "SWARM_AGENT": c.agent, "SWARM_GH_VIA": c.via} {
			if v != "" {
				env = append(env, k+"="+v)
			}
		}
		cmd := exec.Command("/bin/bash", append([]string{shim}, c.args...)...)
		cmd.Env = env
		if err := cmd.Run(); c.code == 0 && err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		line, err := os.ReadFile(log)
		logMust(t, err)
		rows = append(rows, c.name+"\t"+strings.TrimSuffix(string(line), "\n"))
	}
	logWriteRecorded(t, "expected.tsv", rows)
	logRecordRefusals(t, shim, stubs)
}

// logRecordRefusals records the shim's exit-1 and exit-127 lines, its temp folders written as <dir>.
func logRecordRefusals(t *testing.T, shim, stubs string) {
	copyDir := t.TempDir()
	body, err := os.ReadFile(shim)
	logMust(t, err)
	logWriteStub(t, copyDir, "gh", string(body))
	empty := t.TempDir()
	runs := []struct {
		name string
		args []string
		env  []string
		code int
	}{
		{"self", []string{copyDir + "/gh"}, []string{"PATH=" + copyDir + ":/usr/bin:/bin"}, 1},
		{"deep", []string{shim}, logRecordEnv(stubs, "SWARM_GH_SHIM_DEPTH=4"), 1},
		{"none", []string{shim}, []string{"PATH=" + empty + ":/x/gh-shim"}, 127},
	}
	var rows []string
	for _, r := range runs {
		cmd := exec.Command("/bin/bash", r.args...)
		cmd.Env = r.env
		var stderr strings.Builder
		cmd.Stderr = &stderr
		var exit *exec.ExitError
		if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != r.code {
			t.Fatalf("%s: %v, want exit %d", r.name, err, r.code)
		}
		line := strings.TrimSuffix(stderr.String(), "\n")
		for _, d := range []string{copyDir, stubs} {
			line = strings.ReplaceAll(line, d, "<dir>")
		}
		rows = append(rows, r.name+"\t"+line)
	}
	logWriteRecorded(t, "refuse.tsv", rows)
}

func logWriteStub(t *testing.T, dir, name, body string) {
	t.Helper()
	logMust(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755))
}

func logWriteRecorded(t *testing.T, name string, rows []string) {
	t.Helper()
	logMust(t, os.WriteFile(filepath.Join("testdata", "log", name), []byte(strings.Join(rows, "\n")+"\n"), 0o644))
}
