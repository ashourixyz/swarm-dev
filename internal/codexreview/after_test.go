package codexreview

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The recordings: afterTableDir holds one file per row of codex_review's table, afterTailDir the logs
// codex_keep_tail read and the files it wrote. Each was recorded from bin/swarm.sh's own code: the
// table's lines cut from codex_review into a function whose calls (codex_keep_tail, record_event,
// codex_end, die, codex_retry_wait, codex_fallback) are stubs that print a line, and codex_keep_tail
// itself under a date stub that prints afterTestNow. Each table file is its inputs (in:, asked:), then
// what bash printed, then exit and the function's status.
const (
	afterTableDir = "testdata/after/table"
	afterTailDir  = "testdata/after/tail"
)

// The recordings' settings and names: CODEX_RETRY_SECONDS, FALLBACK_MIN_SECONDS, the base the table
// ran for (so its target is codex-main), the pid in the temp file's name, and the date stub's time.
const (
	afterTestRetry   = 60
	afterTestMin     = 120
	afterTestBase    = "main"
	afterTestPid     = 4242
	afterTestProject = "<project>"
)

var afterTestNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// TestAfterTable runs After on each recorded row's inputs and prints its step as bash's stubs printed
// it. A reviewed row carries findings=, a count or - for none; failed and prompted carry none. The
// rate-limit retry runs once with left at RetrySeconds+FallbackMinSeconds, never with less and never on
// the retry, which logs no second incident.
func TestAfterTable(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(afterTableDir, "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no recorded rows in %s: %v", afterTableDir, err)
	}
	for _, f := range files {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".txt"), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			r := afterParseRun(t, lines[0], lines[1])
			got := afterRender(r, After(r))
			if want := lines[2:]; !slices.Equal(got, want) {
				t.Errorf("After(%+v) printed\n%s\nbash printed\n%s", r, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// afterParseRun reads a row's in: and asked: lines into After's inputs.
func afterParseRun(t *testing.T, in, asked string) AfterRun {
	t.Helper()
	r := AfterRun{Asked: strings.TrimPrefix(asked, "asked: "), RetrySeconds: afterTestRetry, FallbackMinSeconds: afterTestMin}
	for _, kv := range strings.Fields(strings.TrimPrefix(in, "in: ")) {
		k, v, _ := strings.Cut(kv, "=")
		n, err := strconv.Atoi(v)
		switch k {
		case "rc":
			r.Exit = n
		case "kind":
			r.Limit = strings.TrimPrefix(v, "-")
		case "findings":
			r.Findings, r.FindingsOK = n, err == nil
		case "left":
			r.Left = n
		case "try":
			r.Retried = n == 2
		case "fallback":
			r.Fallback = v != "-"
		default:
			t.Fatalf("unknown input %q", kv)
		}
	}
	return r
}

// afterRender prints a step as the recording's stubs did, in codex_review's order.
func afterRender(r AfterRun, st AfterStep) []string {
	var out []string
	target := "codex-" + afterTestBase
	if st.KeepTail {
		out = append(out, "keep-tail "+afterTestBase+" rc="+strconv.Itoa(r.Exit))
	}
	if st.Incident != "" {
		out = append(out, "event incident | "+target+" | "+st.Incident)
	}
	switch {
	case st.Retry:
		return append(out, "retry-wait "+target, "continue try=2", "exit 0")
	case st.Fallback:
		return append(out, "fallback left="+strconv.Itoa(r.Left)+" rc="+strconv.Itoa(r.Exit), "exit 0")
	}
	end := "end"
	for _, p := range st.End {
		k, v, _ := strings.Cut(p, "=")
		if v == "" {
			v = "-"
		}
		end += " " + k + "=" + v
	}
	out = append(out, end)
	if st.Die {
		out = append(out, "die swarm: "+st.Message)
	} else if st.Message != "" {
		out = append(out, st.Message)
	}
	return append(out, "exit "+strconv.Itoa(st.Exit))
}

// afterStore is the real store with each rename logged, so a test sees the file put in place by one.
type afterStore struct {
	iface.Store
	renames [][2]string
}

func (s *afterStore) Rename(oldpath, newpath string) error {
	s.renames = append(s.renames, [2]string{oldpath, newpath})
	return s.Store.Rename(oldpath, newpath)
}

// TestKeepTail writes the tail for a story, for a base with a slash and an underscore (named with
// dashes), and for a short log with no last newline, and holds each byte for byte to bash's file. The
// file is 0600 in a 0700 folder and lands by a rename of <file>.<pid>.tmp, which is gone after.
func TestKeepTail(t *testing.T) {
	rows := []struct {
		name, story, base, log string
		exit                   int
		want, file             string
	}{
		{"story", "codex-after-go", afterTestBase, "codex.log", 1, "story.tail", "codex-after-go.tail"},
		{"base with a slash", "", "feature/x.y_z", "codex.log", 2, "base-slash.tail", "feature-x.y-z.tail"},
		{"short log", "", afterTestBase, "short.log", 1, "short.tail", "main.tail"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			project := t.TempDir()
			s := &afterStore{Store: store.Files{}}
			log, _ := filepath.Abs(filepath.Join(afterTailDir, row.log))
			warn := KeepTail(s, AfterTail{Project: project, Story: row.story, Base: row.base, Log: log, Exit: row.exit, Pid: afterTestPid, Now: afterTestNow})
			if warn != "" {
				t.Fatalf("KeepTail warned: %s", warn)
			}
			dir := filepath.Join(project, ".swarm", "codex")
			file := filepath.Join(dir, row.file)
			afterSame(t, file, filepath.Join(afterTailDir, row.want))
			afterMode(t, file, 0o600)
			afterMode(t, dir, 0o700)
			if want := [][2]string{{file + "." + strconv.Itoa(afterTestPid) + ".tmp", file}}; !slices.Equal(s.renames, want) {
				t.Errorf("renames %q, want %q", s.renames, want)
			}
			if names, _ := os.ReadDir(dir); len(names) != 1 {
				t.Errorf("%s holds %d files, want the tail alone", dir, len(names))
			}
		})
	}
}

// TestKeepTailUnwritable gives bash's warning, and leaves nothing behind, when the folder cannot be
// written.
func TestKeepTailUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a 0500 folder")
	}
	project := t.TempDir()
	dir := filepath.Join(project, ".swarm", "codex")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	log, _ := filepath.Abs(filepath.Join(afterTailDir, "codex.log"))
	got := KeepTail(store.Files{}, AfterTail{Project: project, Base: afterTestBase, Log: log, Exit: 1, Pid: afterTestPid, Now: afterTestNow})
	want, err := os.ReadFile(filepath.Join(afterTailDir, "unwritable.err"))
	if err != nil {
		t.Fatal(err)
	}
	if got = strings.ReplaceAll(got, project, afterTestProject); got != strings.TrimSuffix(string(want), "\n") {
		t.Errorf("KeepTail warned %q, bash warned %q", got, want)
	}
	if names, _ := os.ReadDir(dir); len(names) != 0 {
		t.Errorf("%s holds %d files, want none", dir, len(names))
	}
}

// afterSame fails unless got's bytes are want's.
func afterSame(t *testing.T, got, want string) {
	t.Helper()
	g, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	w, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(g) != string(w) {
		t.Errorf("%s holds\n%s\nbash wrote\n%s", got, g, w)
	}
}

// afterMode fails unless path's permission bits are mode.
func afterMode(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != mode {
		t.Errorf("%s is %o, want %o", path, fi.Mode().Perm(), mode)
	}
}
