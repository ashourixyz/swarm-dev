package retro

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fixtures: testdata/reads.json holds each case, written by hand, and its want, which the
// -reads-record run writes from what readsBashTag's retro_report gave on it.
const (
	readsJSON        = "testdata/reads.json"
	readsTestBound   = time.Minute
	readsRepoDir     = "repo"
	readsRootMark    = "{root}"
	readsRootDashed  = "{root-}"
	readsProjectsDir = "claude projects"
	readsCommitter   = "t <t@example.com>"
	// readsLocale is the locale the recorder runs the bash in: UTF-8, with ASCII ranges. Under macOS's
	// en_GB.UTF-8, bash 3.2's [A-Za-z] takes in é, which keeps it in the folder's name, where Claude
	// Code turns it into a dash.
	readsLocale = "C.UTF-8"
)

// readsRecord makes TestReads run the bash on each case first and write the wants into reads.json.
// Run it only to add a case, and read the diff:
// go test ./internal/retro/ -run 'TestReads$|TestReadsClaudeDirName' -reads-record
var readsRecord = flag.Bool("reads-record", false, "record reads.json's wants from bin/lib/reports.sh's retro_report")

// readsBashTag is a release whose bin/ holds retro_report and the bash it calls (main_checkout,
// plugin_version, newest_tag and version_gt) as the Go copies them. A recording reads that release's
// bin/ (readsBashRoot), never the checkout's, so it still runs once retro's port deletes the bash.
const readsBashTag = "v0.44.0"

// readsFile is reads.json: the cases for the reads, and the names for ClaudeDirName alone.
type readsFile struct {
	Cases []readsCase `json:"cases"`
	Names []readsName `json:"names"`
}

// readsCase is one run of retro_report's reads. The project's repo (RepoDir under the root) has one
// commit on main, committed at Time, with Tags on it, Annotated tags on it too (tagged a day later),
// and SideTags on a child commit main does not contain. origin/HEAD names origin/main unless
// NoOriginHead. Project is "repo", "worktree" (a detached worktree of it), "sub" (a folder in it) or
// "outside" (a folder in no repo). Home is the SWARM_HOME kind: "checkout" (a git checkout's top),
// "link" (a symlink to one), "sub" (a folder in one), "copy" (a folder with Plugin as its
// plugin.json) or "bare" (a folder with no plugin.json). Since is retro's --since, "" for none.
// Zone is the local zone the Go reads in, an offset such as +0000. With none it is readsDefaultZone,
// the committer's, where the local day is the day the bash read, so the recorded want holds. The bash
// read the committer's zone, whatever the local one, so a recording leaves a case with a Zone as it
// is: its want is written by hand.
type readsCase struct {
	Name         string      `json:"name"`
	Why          string      `json:"why"`
	RepoDir      string      `json:"repo_dir,omitempty"`
	Time         string      `json:"time,omitempty"`
	Tags         []string    `json:"tags,omitempty"`
	Annotated    []string    `json:"annotated,omitempty"`
	SideTags     []string    `json:"side_tags,omitempty"`
	NoOriginHead bool        `json:"no_origin_head,omitempty"`
	Project      string      `json:"project"`
	Home         string      `json:"home"`
	Plugin       string      `json:"plugin,omitempty"`
	Since        string      `json:"since,omitempty"`
	Zone         string      `json:"zone,omitempty"`
	Want         *readsWants `json:"want,omitempty"`
}

// readsWants is what the reads gave: the exit status and the lines printed, with the root's path as
// {root}, and ClaudeDirName of it as {root-}.
type readsWants struct {
	Exit  int      `json:"exit"`
	Lines []string `json:"lines"`
}

// readsName is one path's bytes, in hex since a JSON string cannot hold bytes that are not UTF-8,
// and the name bash gave it.
type readsName struct {
	Hex  string `json:"hex"`
	Why  string `json:"why"`
	Want string `json:"want"`
}

const (
	readsDefaultTime = "1704063600 +0200" // 2023-12-31 23:00 UTC, which is 2024-01-01 in +0200
	// readsDefaultZone is the local zone a case with no Zone reads in: readsDefaultTime's own.
	readsDefaultZone = "+0200"
	// readsZoneLayout is how a Zone is written.
	readsZoneLayout = "-0700"
)

// readsLocal sets time.Local, the zone WindowDay's day is read in, to zone (readsDefaultZone when
// it is ""), and puts the machine's zone back when the test ends. So a case's day is the same under
// any TZ the test runs in.
func readsLocal(t *testing.T, zone string) {
	t.Helper()
	if zone == "" {
		zone = readsDefaultZone
	}
	at, err := time.Parse(readsZoneLayout, zone)
	if err != nil {
		t.Fatalf("zone %q: %v", zone, err)
	}
	_, offset := at.Zone()
	was := time.Local
	t.Cleanup(func() { time.Local = was })
	time.Local = time.FixedZone(zone, offset)
}

func readsRead(t *testing.T) readsFile {
	t.Helper()
	b, err := os.ReadFile(readsJSON)
	if err != nil {
		t.Fatal(err)
	}
	var f readsFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", readsJSON, err)
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		if c.Name == "" || seen[c.Name] {
			t.Fatalf("%s: case name %q is empty or used twice", readsJSON, c.Name)
		}
		seen[c.Name] = true
	}
	if len(f.Cases) == 0 || len(f.Names) == 0 {
		t.Fatalf("%s has no cases or no names", readsJSON)
	}
	return f
}

func readsWrite(t *testing.T, f readsFile) {
	t.Helper()
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readsJSON, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readsGitEnv makes every git the test starts, the Go's and the bash's too, read no user or system
// config, so a signing rule, an abbrev length or a quotePath setting cannot change a case.
func readsGitEnv(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

// readsRun runs git in dir with stdin on its stdin, failing the test when git fails.
func readsRun(t *testing.T, dir, stdin string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), readsTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func readsMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// readsRoot is a new folder as its real path, which the project's path always is (pwd -P), and
// which must be ASCII so readsDashASCII can name it without the rule under test.
func readsRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(root); i++ {
		if root[i] >= 0x80 {
			t.Fatalf("the temp folder %q is not ASCII", root)
		}
	}
	return root
}

// readsDashASCII is ClaudeDirName for an ASCII path, written apart from it.
func readsDashASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			b[i] = '-'
		}
	}
	return string(b)
}

// readsRepo makes the case's repo with an init and a fast-import, and gives its folder.
func readsRepo(t *testing.T, root string, c readsCase) string {
	t.Helper()
	rel := c.RepoDir
	if rel == "" {
		rel = readsRepoDir
	}
	dir := filepath.Join(root, rel)
	readsMkdir(t, dir)
	readsRun(t, dir, "", "init", "-q", "--template=", "-b", "main")
	when := c.Time
	if when == "" {
		when = readsDefaultTime
	}
	var fi strings.Builder
	fmt.Fprintf(&fi, "commit refs/heads/main\nmark :1\ncommitter %s %s\ndata 0\n", readsCommitter, when)
	fi.WriteString("M 100644 inline sub/README.md\ndata 2\nx\n\n")
	if len(c.SideTags) > 0 {
		fmt.Fprintf(&fi, "commit refs/heads/side\nmark :2\ncommitter %s 1706742000 +0000\ndata 0\nfrom :1\n", readsCommitter)
	}
	for _, tag := range c.Tags {
		fmt.Fprintf(&fi, "reset refs/tags/%s\nfrom :1\n", tag)
	}
	for _, tag := range c.Annotated {
		fmt.Fprintf(&fi, "tag %s\nfrom :1\ntagger %s 1704236400 +0000\ndata 0\n", tag, readsCommitter)
	}
	for _, tag := range c.SideTags {
		fmt.Fprintf(&fi, "reset refs/tags/%s\nfrom :2\n", tag)
	}
	fi.WriteString("reset refs/remotes/origin/main\nfrom :1\n")
	readsRun(t, dir, fi.String(), "fast-import", "--quiet")
	readsRun(t, dir, "", "checkout", "-q", "-f", "main")
	if !c.NoOriginHead {
		readsRun(t, dir, "", "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	}
	return dir
}

// readsProject lays the case's project out under root and gives its path.
func readsProject(t *testing.T, root string, c readsCase) string {
	t.Helper()
	repo := readsRepo(t, root, c)
	switch c.Project {
	case "repo":
		return repo
	case "sub":
		return filepath.Join(repo, "sub")
	case "worktree":
		wt := filepath.Join(root, "wt")
		readsRun(t, repo, "", "worktree", "add", "-q", "--detach", wt, "main")
		return wt
	case "outside":
		dir := filepath.Join(root, "plain")
		readsMkdir(t, dir)
		return dir
	}
	t.Fatalf("%s: project %q is none of repo, sub, worktree and outside", c.Name, c.Project)
	return ""
}

// readsHome lays the case's SWARM_HOME out under root and gives its path.
func readsHome(t *testing.T, root string, c readsCase) string {
	t.Helper()
	dir := filepath.Join(root, "home")
	readsMkdir(t, dir)
	writeJSON := func(in string) {
		readsMkdir(t, filepath.Join(in, ".claude-plugin"))
		if err := os.WriteFile(filepath.Join(in, readsPluginJSON), []byte(c.Plugin), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	switch c.Home {
	case "copy":
		writeJSON(dir)
		return dir
	case "bare":
		return dir
	case "checkout", "link", "sub":
		readsRun(t, dir, "", "init", "-q", "--template=", "-b", "main")
		fi := fmt.Sprintf("commit refs/heads/main\ncommitter %s 1704063600 +0000\ndata 0\nM 100644 inline plugin/x\ndata 2\nx\n\n", readsCommitter)
		readsRun(t, dir, fi, "fast-import", "--quiet")
		readsRun(t, dir, "", "checkout", "-q", "-f", "main")
		switch c.Home {
		case "link":
			link := filepath.Join(root, "home-link")
			if err := os.Symlink(dir, link); err != nil {
				t.Fatal(err)
			}
			return link
		case "sub":
			sub := filepath.Join(dir, "plugin")
			writeJSON(sub)
			return sub
		}
		return dir
	}
	t.Fatalf("%s: home %q is none of checkout, link, sub, copy and bare", c.Name, c.Home)
	return ""
}

// readsMark puts the marks in place of the root's path in each line.
func readsMark(root string, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		l = strings.ReplaceAll(l, readsDashASCII(root), readsRootDashed)
		out[i] = strings.ReplaceAll(l, root, readsRootMark)
	}
	return out
}

// readsGo runs the Go reads in retro_report's order and prints what it prints, a die as "die <text>"
// with exit 1, and the memory folder after either, as readsRecorder's stubs print it.
func readsGo(t *testing.T, project, home, projects, since string) readsWants {
	t.Helper()
	repo := git.Repo{}
	memory, err := MemoryDir(repo, project, projects)
	if err != nil {
		t.Fatalf("MemoryDir: %v", err)
	}
	die := func(err error) readsWants {
		return readsWants{Exit: 1, Lines: []string{"die " + err.Error(), "memory " + memory}}
	}
	tag := since
	if tag == "" {
		if tag, err = DefaultTag(repo, project); err != nil {
			return die(err)
		}
	}
	if err := CheckTag(repo, project, tag); err != nil {
		return die(err)
	}
	day, err := WindowDay(repo, project, tag)
	if err != nil {
		t.Fatalf("WindowDay: %v", err)
	}
	writer, err := Writer(store.Files{}, repo, home)
	if err != nil {
		t.Fatalf("Writer: %v", err)
	}
	// A writer can hold a newline (an escaped LF inside the version), so the text is split as the bash's output is.
	text := strings.Join([]string{
		"retro since " + tag + ": from " + day + ", the day of its commit",
		"written by swarm.sh at " + writer,
		"",
		"memory " + memory,
	}, "\n")
	return readsWants{Lines: strings.Split(text, "\n")}
}

// TestReads goes red when a Go read answers a case otherwise than retro_report did: the tags
// compared as text (v0.9.0 above v0.10.0), a pre-release or a tag on another branch taken, a stop's
// text changed, the window's day read from the tag's date or in the committer's zone in place of the
// local one, the writer read from a home that is not its checkout's top (a folder in one, a symlink
// not followed), a version that keeps the newlines at its end, or the memory folder named from a
// worktree or a folder in the repo where the bash names the main checkout. Each case's git is real, made from reads.json.
func TestReads(t *testing.T) {
	readsGitEnv(t)
	f := readsRead(t)
	var bashRoot string
	if *readsRecord {
		bashRoot = readsBashRoot(t)
	}
	for i, c := range f.Cases {
		root := readsRoot(t)
		project, home := readsProject(t, root, c), readsHome(t, root, c)
		projects := filepath.Join(root, readsProjectsDir)
		if *readsRecord {
			if c.Zone == "" {
				w := readsBash(t, bashRoot, root, project, home, projects, c.Since)
				f.Cases[i].Want = &readsWants{Exit: w.Exit, Lines: readsMark(root, w.Lines)}
			}
			continue
		}
		if c.Want == nil {
			t.Errorf("%s: no recorded want in %s; run with -reads-record", c.Name, readsJSON)
			continue
		}
		readsLocal(t, c.Zone)
		got := readsGo(t, project, home, projects, c.Since)
		got.Lines = readsMark(root, got.Lines)
		if got.Exit != c.Want.Exit || !slices.Equal(got.Lines, c.Want.Lines) {
			t.Errorf("%s (%s):\n got exit %d, %q\nwant exit %d, %q", c.Name, c.Why, got.Exit, got.Lines, c.Want.Exit, c.Want.Lines)
		}
	}
	if *readsRecord {
		readsWrite(t, f)
		t.Logf("recorded %d cases into %s", len(f.Cases), readsJSON)
	}
}

// TestReadsClaudeDirName goes red when ClaudeDirName names a path otherwise than bash's
// ${p//[^A-Za-z0-9]/-} did: a multibyte character given a dash for each of its bytes, a byte that is
// not UTF-8 dropped or merged with the next, or a letter outside ASCII kept.
func TestReadsClaudeDirName(t *testing.T) {
	f := readsRead(t)
	for i, n := range f.Names {
		b, err := hex.DecodeString(n.Hex)
		if err != nil {
			t.Fatalf("%s: %v", n.Hex, err)
		}
		if *readsRecord {
			f.Names[i].Want = readsBashName(t, b)
			continue
		}
		if got := ClaudeDirName(string(b)); got != n.Want {
			t.Errorf("ClaudeDirName(%q) (%s) = %q, want %q", b, n.Why, got, n.Want)
		}
	}
	if *readsRecord {
		readsWrite(t, f)
	}
}

// readsFakeRepo answers its first good git calls with exit 0 and out, and every later one with res
// and err.
type readsFakeRepo struct {
	good, calls int
	out         string
	res         iface.GitResult
	err         error
}

func (r *readsFakeRepo) Run(iface.GitCall) (iface.GitResult, error) {
	r.calls++
	if r.calls <= r.good {
		return iface.GitResult{Stdout: r.out + "\n"}, nil
	}
	return r.res, r.err
}
func (r *readsFakeRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	return iface.SignerResult{}, nil
}
func (r *readsFakeRepo) LookPath(string) (string, error)                { return "", os.ErrNotExist }
func (r *readsFakeRepo) Probe(iface.Probe, time.Duration) (bool, error) { return false, nil }

// TestReadsGitBound goes red when a git that ran past its bound, or could not start, reads as a
// git that answered, at any of a read's git calls: origin/HEAD unset, a tag list cut short that names
// an older tag or none, a missing tag, a home that is no checkout, or a project in no repo, whose
// memory folder would be named from the project's own path. The bash has no bound, so there is no
// recorded want; each must be an error that says why. Each earlier call answers with home's real
// path, which Writer takes as its checkout's top.
func TestReadsGitBound(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reads := []struct {
		name  string
		calls int // the git calls the read makes when each answers
		run   func(iface.Repo) error
	}{
		{"DefaultTag", 2, func(r iface.Repo) error { _, err := DefaultTag(r, "/p"); return err }},
		{"CheckTag", 1, func(r iface.Repo) error { return CheckTag(r, "/p", "v1.0.0") }},
		{"WindowDay", 1, func(r iface.Repo) error { _, err := WindowDay(r, "/p", "v1.0.0"); return err }},
		{"Writer", 2, func(r iface.Repo) error { _, err := Writer(store.Files{}, r, home); return err }},
		{"MemoryDir", 2, func(r iface.Repo) error { _, err := MemoryDir(r, "/p", "/c"); return err }},
		{"MainCheckout", 2, func(r iface.Repo) error { _, err := MainCheckout(r, "/p"); return err }},
	}
	for _, fail := range []readsFakeRepo{
		{res: iface.GitResult{Code: -9, TimedOut: true}},
		{err: os.ErrNotExist},
	} {
		why := "ran past 30 s"
		if fail.err != nil {
			why = "could not start"
		}
		for _, rd := range reads {
			for good := 0; good < rd.calls; good++ {
				r := fail
				r.good, r.out = good, home
				if err := rd.run(&r); err == nil || !strings.Contains(err.Error(), why) {
					t.Errorf("%s with git call %d of %d that %s: error %v, want one that says %q", rd.name, good+1, rd.calls, why, err, why)
				}
			}
		}
	}
}

// TestReadsWindowDayNoTime goes red when WindowDay takes a git that printed no time in seconds for
// a day, such as 1970-01-01 from a time read as 0, in place of an error that names what git printed.
func TestReadsWindowDayNoTime(t *testing.T) {
	for _, out := range []string{"", "2024-01-01"} {
		day, err := WindowDay(&readsFakeRepo{good: 1, out: out}, "/p", "v1.0.0")
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("printed %q, not a time in seconds", out)) {
			t.Errorf("WindowDay with git printing %q = %q, %v; want an error naming it", out, day, err)
		}
	}
}

// readsBashRoot is a new folder holding readsBashTag's bin/ from the checkout's git.
func readsBashRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), readsTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", `set -o pipefail; git -C "$1" archive "$2" bin | tar -x -C "$3"`,
		"readsBashRoot", "../..", readsBashTag, dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("cannot read %s's bin/: %v\n%s", readsBashTag, err, out)
	}
	return dir
}

// readsRecorder takes retro_report and the bash it calls out of the release's bin/ ($1) and runs it
// as swarm.sh does, under set -euo pipefail, on one project ($2), SWARM_HOME ($3) and
// CLAUDE_PROJECTS ($4), with --since $5 when it is not empty. die prints "die <text>" and the memory
// folder, then exits 1; binary_run, which runs the sections, prints only the memory folder. Each
// reads retro_report's own local, which bash's dynamic scope shows it.
const readsRecorder = `set -euo pipefail
root="$1"; PROJECT_DIR="$2"; SWARM_HOME="$3"; CLAUDE_PROJECTS="$4"
for f in "retro_report:lib/reports.sh" "newest_tag:lib/board.sh" "version_gt:lib/board.sh" \
  "main_checkout:swarm.sh" "plugin_version:swarm.sh"; do
  def="$(sed -n "/^${f%%:*}() {/,/^}/p" "${root}/bin/${f#*:}")"
  [[ -n "${def}" ]] || { echo "no ${f%%:*} in ${f#*:}" >&2; exit 3; }
  eval "${def}"
done
die() { echo "die $*"; echo "memory ${memory}"; exit 1; }
binary_run() { echo "memory ${memory}"; }
out_of_scope_findings() { :; }
FINDING_REVIEWERS=""; BOARD="${PROJECT_DIR}/board"; EVENTS_LOG=/dev/null; FINDINGS_LOG_NAME=findings.tsv
if [[ -n "$5" ]]; then retro_report --since "$5"; else retro_report; fi`

// readsBash runs readsRecorder on one case in readsLocale and gives what it printed.
func readsBash(t *testing.T, bashRoot, root, project, home, projects, since string) readsWants {
	t.Helper()
	tmp := filepath.Join(root, "tmp")
	readsMkdir(t, tmp)
	ctx, cancel := context.WithTimeout(context.Background(), readsTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", readsRecorder, "readsRecorder", bashRoot, project, home, projects, since)
	cmd.Env = append(os.Environ(), "LC_ALL="+readsLocale, "TMPDIR="+tmp)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	w := readsWants{Lines: strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		w.Exit = 1
	} else if err != nil {
		t.Fatalf("bash: %v\n%s%s", err, out, stderr.String())
	}
	return w
}

// readsBashName gives bash's ${p//[^A-Za-z0-9]/-} of b in readsLocale.
func readsBashName(t *testing.T, b []byte) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), readsTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", `p="$1"; printf '%s' "${p//[^A-Za-z0-9]/-}"`, "readsBashName", string(b))
	cmd.Env = append(os.Environ(), "LC_ALL="+readsLocale)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v", err)
	}
	return string(out)
}
