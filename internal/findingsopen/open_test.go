package findingsopen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// openRecordFile holds what bash's out_of_scope_findings printed for each case of openCases,
// recorded once with -findingsopen-record.
const openRecordFile = "testdata/open.json"

// openRecordFrom, when set, names a bin/lib/reports.sh: TestOpenRecord then runs its
// out_of_scope_findings over each case's fixture and writes testdata/open.json. It is how that file
// was recorded; the bash goes once the retro port moves its callers to the binary, and the file stays.
var openRecordFrom = flag.String("findingsopen-record", "", "record testdata/open.json from this bin/lib/reports.sh")

// openSetupBound bounds one git or bash run that builds or records a fixture.
const openSetupBound = 30 * time.Second

// The days the fixtures' commits are made on, at noon UTC, and the day every case but two counts from.
const (
	openSince     = "2026-11-10"
	openDayBefore = "2026-11-02"
	openDayAfter  = "2026-11-20"
)

// openGit is how a case's board stands with git.
type openGit int

const (
	openNoGit    openGit = iota // the board is in no git repo
	openBranches                // the board is in a repo whose branches added stories after and before openSince
	openGitFails                // as openBranches, with every git log failing
)

// openCase is one case: findings.tsv's text, the story files on the board, how the board stands with
// git and the day Open is given.
type openCase struct {
	name     string
	findings string
	stories  map[string]string
	git      openGit
	since    string
}

// row is one findings.tsv row of its fields.
func row(fields ...string) string { return strings.Join(fields, "\t") + "\n" }

var openCases = []openCase{
	{name: "a later fixed row", since: openSince, findings: row("2026-11-11", "k", "o/r#1", "fixed later", "declined", "codex", "deferred") +
		row("2026-11-12", "k", "o/r#2", "fixed later", "fixed", "codex") +
		row("2026-11-11", "k", "o/r#1", "fixed then declined", "fixed", "codex") +
		row("2026-11-12", "k", "o/r#2", "fixed then declined", "declined", "codex", "out-of-scope") +
		row("2026-11-13", "k", "o/r#3", "wrong reason", "declined", "codex", "wrong") +
		row("2026-11-09", "k", "o/r#4", "before the day", "declined", "codex", "deferred") +
		row("2026-11-10", "k", "o/r#5", "on the day", "declined", "codex", "out-of-scope")},
	{name: "an 8- and a 9-field row", since: openSince, findings: row("2026-11-11", "k", "o/r#1", "with a round", "declined", "codex", "deferred", "2") +
		row("2026-11-12", "k2", "https://github.com/o/r/pull/2", "with a because", "declined", "fallback", "out-of-scope", "", "it is not mine")},
	{name: "a short row", since: openSince, findings: row("2026-11-11", "k", "o/r#1", "cut short", "declined", "codex", "deferred") +
		row("2026-11-12", "k", "o/r#1", "cut short", "declined") +
		row("2026-11-12", "k", "o/r#2", "five fields", "declined", "deferred") +
		row("2026-11-13", "k", "o/r#3", "kept", "declined", "codex", "deferred") +
		"\n" + row("2026-11-14") + "2026-11-15\tk\to/r#4\tno newline\tdeclined\tcodex\tdeferred"},
	{name: "an empty text", since: openSince, findings: row("2026-11-11", "k", "o/r#1", "", "declined", "codex", "deferred") +
		row("2026-11-12", "k", "o/r#2", "", "declined", "codex", "out-of-scope") +
		row("2026-11-13", "k", "o/r#3", "named", "declined", "codex", "deferred")},
	{name: "a text a story carries", since: openSince,
		findings: row("2026-11-11", "k", "o/r#1", "carried text", "declined", "codex", "deferred") +
			row("2026-11-12", "k", "o/r#2", "not carried", "declined", "codex", "deferred") +
			row("2026-11-13", "k", "o/r#3", "in a dot file", "declined", "codex", "deferred") +
			row("2026-11-14", "k", "o/r#4", "in a txt file", "declined", "codex", "deferred"),
		stories: map[string]string{"s.md": "---\nstatus: later\n---\n\n# Follow up: the carried text, filed\n",
			".hidden.md": "in a dot file\n", "notes.txt": "in a txt file\n", "empty.md": ""}},
	{name: "a story added on another branch since the day, one added before it", git: openBranches, since: openSince,
		findings: row("2026-11-12", "k", "o/r#1", "late text", "declined", "codex", "deferred") +
			row("2026-11-12", "k", "o/r#2", "early text", "declined", "codex", "deferred") +
			row("2026-11-21", "k", "o/r#3", "The late", "declined", "codex", "out-of-scope")},
	{name: "a board not in git", since: openSince,
		findings: row("2026-11-12", "k", "o/r#1", "late text", "declined", "codex", "deferred")},
	{name: "a git that fails", git: openGitFails, since: openSince,
		findings: row("2026-11-12", "k", "o/r#1", "late text", "declined", "codex", "deferred")},
	{name: "no findings file", since: openSince},
	{name: "a day that is not YYYY-MM-DD", since: "2026-11-1", findings: row("2026-11-12", "k", "o/r#1", "t", "declined", "codex", "deferred")},
}

// openRecord is what bash gave for one case.
type openRecord struct {
	Name   string `json:"name"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Code   int    `json:"code"`
}

// openPinEnv keeps the fixture's git from any config of the machine's, pins its names, and reads
// every day in UTC, the recording's and the test's git alike.
func openPinEnv(t *testing.T) {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "A", "GIT_AUTHOR_EMAIL": "a@example.com",
		"GIT_COMMITTER_NAME": "C", "GIT_COMMITTER_EMAIL": "c@example.com", "TZ": "UTC",
	} {
		t.Setenv(k, v)
	}
}

// openBuilt is one case's fixture: findings.tsv's path, the board and the project.
type openBuilt struct{ findings, board, project string }

// build makes c's fixture under root: the project's .swarm/findings.tsv and its board. git stops
// looking for a repo at root, so a root inside a checkout keeps a board that is in no repo out of it.
func (c openCase) build(t *testing.T, root string) openBuilt {
	t.Helper()
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", real)
	b := openBuilt{project: filepath.Join(real, "proj")}
	b.findings = filepath.Join(b.project, ".swarm", "findings.tsv")
	b.board = filepath.Join(b.project, "board")
	openWrite(t, filepath.Join(b.board, "stories", "README.md"), "# Stories\n")
	if c.findings != "" {
		openWrite(t, b.findings, c.findings)
	}
	if c.git != openNoGit {
		openGitRun(t, b.project, "", "init", "-q", "-b", "main")
		openCommit(t, b.project, "2026-11-01", "Start")
		openGitRun(t, b.project, "", "checkout", "-q", "-b", "early")
		openWrite(t, filepath.Join(b.board, "stories", "early.md"), "# The early text\n")
		openCommit(t, b.project, openDayBefore, "Plan early")
		openGitRun(t, b.project, "", "checkout", "-q", "-b", "late", "main")
		openWrite(t, filepath.Join(b.board, "stories", "late.md"), "# The late text\n")
		openCommit(t, b.project, openDayAfter, "Plan late")
		openGitRun(t, b.project, "", "checkout", "-q", "main")
	}
	for name, text := range c.stories {
		openWrite(t, filepath.Join(b.board, "stories", name), text)
	}
	return b
}

func openWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// openCommit commits everything in dir at noon UTC on day.
func openCommit(t *testing.T, dir, day, msg string) {
	t.Helper()
	openGitRun(t, dir, "", "add", "-A")
	openGitRun(t, dir, day+"T12:00:00+0000", "commit", "-q", "-m", msg)
}

// openGitRun runs git -C dir <args>, with its dates pinned to date when it is set.
func openGitRun(t *testing.T, dir, date string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), openSetupBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = os.Environ()
	if date != "" {
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// openRepo is git as Open runs it, counting each run by its first argument, with every git log
// failing when failLog is set, and every run cut when cut names its first argument.
type openRepo struct {
	iface.Repo
	failLog bool
	cut     string
	runs    map[string]int
}

func (r *openRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if r.runs == nil {
		r.runs = map[string]int{}
	}
	r.runs[call.Args[0]]++
	if call.Bound != GitSeconds*time.Second {
		return iface.GitResult{}, fmt.Errorf("git %v bound %v, want %ds", call.Args, call.Bound, GitSeconds)
	}
	switch {
	case r.cut == call.Args[0]:
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	case r.failLog && call.Args[0] == "log":
		return iface.GitResult{Code: 1}, nil
	}
	return r.Repo.Run(call)
}

// openText is Open's lines as bash prints them.
func openText(lines []string) string {
	var s strings.Builder
	for _, l := range lines {
		s.WriteString(l + "\n")
	}
	return s.String()
}

// If Open's rows stop matching what bash's out_of_scope_findings printed over the same files (the
// newest row per text, the awk split of a short row, bash read's shift of an empty text, a story that
// carries the text, a story another branch added since the day, a git that fails, and bash's die
// line), this goes red.
func TestOpenAsBashRecorded(t *testing.T) {
	openPinEnv(t)
	raw, err := os.ReadFile(openRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Cases []openRecord `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) != len(openCases) {
		t.Fatalf("%s holds %d cases, want %d", openRecordFile, len(data.Cases), len(openCases))
	}
	for i, c := range openCases {
		want := data.Cases[i]
		t.Run(c.name, func(t *testing.T) {
			if want.Name != c.name {
				t.Fatalf("recorded case %d is %q, want %q", i, want.Name, c.name)
			}
			b := c.build(t, t.TempDir())
			repo := &openRepo{Repo: git.Repo{}, failLog: c.git == openGitFails}
			lines, err := Open(store.Files{}, repo, b.findings, b.board, c.since)
			got := openRecord{Name: c.name, Stdout: openText(lines)}
			if err != nil {
				got.Stderr, got.Code = "swarm: "+err.Error()+"\n", 1
			}
			if got != want {
				t.Errorf("Open gave %+v, bash gave %+v", got, want)
			}
			if c.git == openNoGit && repo.runs["log"] != 0 {
				t.Errorf("%d git log runs for a board in no repo, want none", repo.runs["log"])
			}
		})
	}
}

// If a git that is cut (past GitSeconds) drops a row, or a cut rev-parse reads the board as in a
// repo, this goes red: bash's git had no bound, and Open keeps the row whenever git gave no answer.
func TestOpenKeepsARowGitCuts(t *testing.T) {
	openPinEnv(t)
	var c openCase // the story added on another branch since the day, which a git that answers drops
	for _, k := range openCases {
		if k.git == openBranches {
			c = k
		}
	}
	for _, cut := range []string{"log", "rev-parse"} {
		b := c.build(t, t.TempDir())
		repo := &openRepo{Repo: git.Repo{}, cut: cut}
		lines, err := Open(store.Files{}, repo, b.findings, b.board, c.since)
		if err != nil || len(lines) != 3 {
			t.Errorf("with git %s cut: %q, %v; want all 3 rows kept", cut, lines, err)
		}
	}
	b := c.build(t, t.TempDir())
	repo := &openRepo{Repo: git.Repo{}}
	if lines, err := Open(store.Files{}, repo, b.findings, b.board, c.since); err != nil || len(lines) != 2 {
		t.Errorf("with git answering: %q, %v; want the late text dropped", lines, err)
	}
	if repo.runs["rev-parse"] != 1 {
		t.Errorf("%d rev-parse runs over 3 rows, want 1", repo.runs["rev-parse"])
	}
}

// If Open's default day counts from SWARM_DASH_NOW's pinned clock, or from any day but
// IdleFindingDays before today on the real clock, this goes red: bash's date -v-30d reads no pin.
func TestOpenDefaultDayIsTheRealClocks(t *testing.T) {
	t.Setenv("SWARM_DASH_NOW", "1700000000") // 2023-11-14, years before any row here
	now := time.Now()
	in := now.AddDate(0, 0, 2-IdleFindingDays).Format(dayLayout)
	out := now.AddDate(0, 0, -2-IdleFindingDays).Format(dayLayout)
	dir := t.TempDir()
	findings := filepath.Join(dir, "findings.tsv")
	openWrite(t, findings, row(out, "k", "o/r#1", "too old", "declined", "codex", "deferred")+
		row(in, "k", "o/r#2", "recent", "declined", "codex", "deferred"))
	lines, err := Open(store.Files{}, &openRepo{Repo: git.Repo{}}, findings, filepath.Join(dir, "board"), "")
	if want := []string{"deferred\t" + in + " k o/r#2: recent"}; err != nil || strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("Open with no day: %q, %v; want %q", lines, err, want)
	}
}

// TestOpenRecord runs bash's out_of_scope_findings from -findingsopen-record's reports.sh over each
// case's fixture and writes testdata/open.json. It is skipped without the flag.
func TestOpenRecord(t *testing.T) {
	if *openRecordFrom == "" {
		t.Skip("set -findingsopen-record <bin/lib/reports.sh> to record " + openRecordFile)
	}
	openPinEnv(t)
	fn := openBashFunction(t, *openRecordFrom)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shim := t.TempDir()
	// The failing git: every git log exits 1 with no output, and every other run is the real git.
	openWrite(t, filepath.Join(shim, "git"), "#!/bin/sh\n[ \"$3\" = log ] && exit 1\nexec '"+realGit+"' \"$@\"\n")
	if err := os.Chmod(filepath.Join(shim, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "die() { echo \"swarm: $*\" >&2; exit 1; }\nBOARD=\"$1\" PROJECT_DIR=\"$2\" FINDINGS_LOG_NAME=findings.tsv\n" +
		fn + "\nout_of_scope_findings \"$3\"\n"
	var recs []openRecord
	for _, c := range openCases {
		b := c.build(t, t.TempDir())
		ctx, cancel := context.WithTimeout(context.Background(), openSetupBound)
		cmd := exec.CommandContext(ctx, "bash", "-c", script, "bash", b.board, b.project, c.since)
		cmd.Env = os.Environ()
		if c.git == openGitFails {
			cmd.Env = append(cmd.Env, "PATH="+shim+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		cancel()
		rec := openRecord{Name: c.name, Stdout: stdout.String(), Stderr: stderr.String()}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			rec.Code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, rec)
	}
	version, err := exec.CommandContext(context.Background(), "bash", "-c", "echo \"$BASH_VERSION\"").Output()
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.MarshalIndent(map[string]any{
		"recorded": "bash " + strings.TrimSpace(string(version)) + "'s out_of_scope_findings from bin/lib/reports.sh, over the fixtures TestOpenRecord builds",
		"cases":    recs,
	}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(openRecordFile, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// openBashFunction is reports.sh's IDLE_FINDING_DAYS line through the end of out_of_scope_findings.
func openBashFunction(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\nIDLE_FINDING_DAYS=")
	if start < 0 {
		t.Fatalf("%s has no IDLE_FINDING_DAYS line", path)
	}
	end := strings.Index(text[start:], "\n}\n")
	if end < 0 {
		t.Fatalf("%s's out_of_scope_findings has no end", path)
	}
	return text[start+1 : start+end+2]
}
