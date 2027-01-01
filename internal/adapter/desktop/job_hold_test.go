package desktop

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// If jobTestHold let a test start a program outside the temp folder, a case goes red. The program is a stub,
// and TMPDIR names another folder, so a broken hold starts no real scheduler. SWARM_NOTIFY is not set.
func TestJobHoldKeepsTestsOffTheRealScheduler(t *testing.T) {
	for name, call := range map[string]func(Desktop) error{
		"load":   func(d Desktop) error { return d.LoadJob("/x/a.job.timer") },
		"unload": func(d Desktop) error { _, err := d.UnloadJob(jobTestLabel); return err },
		"loaded": func(d Desktop) error { _, err := d.JobLoaded(jobTestLabel); return err },
		"reload": Desktop.ReloadJobs,
	} {
		for _, system := range bothSystems {
			if name == "reload" && system == macOS {
				continue // it starts nothing there
			}
			t.Run(name+" on "+system, func(t *testing.T) {
				dir := jobStubs(t, "exit 113")
				t.Setenv("TMPDIR", t.TempDir())
				if err := call(shown(system, nil)); err == nil || !strings.Contains(err.Error(), "a test may start only a stub in ") {
					t.Errorf("error %v, want the hold's", err)
				}
				if calls := jobCalls(t, dir); calls != nil {
					t.Errorf("it started %q, want nothing", calls)
				}
			})
		}
	}
}

// If the hold took a link in the temp folder for a stub, a test could reach what it points at: this goes red.
func TestJobHoldFollowsALink(t *testing.T) {
	dir := jobStubs(t, "exit 113")
	temp, err := filepath.EvalSymlinks(t.TempDir()) // macOS's own temp folder is behind a link
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{jobMacProgram, jobLinuxProgram} {
		if err := os.Symlink(filepath.Join(dir, name), filepath.Join(temp, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", temp)
	t.Setenv("PATH", temp)
	for _, system := range bothSystems {
		// A stub started through its link notes the call beside the link.
		if _, err := shown(system, nil).JobLoaded(jobTestLabel); err == nil || jobCalls(t, temp) != nil {
			t.Errorf("on %s: error %v after the calls %q, want an error and none", system, err, jobCalls(t, temp))
		}
	}
}

// jobHoldWords are the ways to the scheduler that a file can name: its programs, and the command that runs
// them. A job's file or folder, as in swarm-dev.outside-check.timer, is none, nor is _outside-check.
var jobHoldWords = regexp.MustCompile(`\b(launchctl|systemctl)\b|(^|[^\w/.-])outside-check\b`)

// jobHoldDirs are the folders whose tests may name them: in the first two jobTestHold holds each start, and
// internal/layers only reads code.
var jobHoldDirs = []string{"internal/adapter/desktop", "cmd/swarm", "internal/layers"}

// jobHoldNamed gives each test file under root, and each file of a testdata or tests folder, that is not in
// jobHoldDirs and names a way to the scheduler.
func jobHoldNamed(root string) ([]string, error) {
	var named []string
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if e.IsDir() && (slices.Contains(jobHoldDirs, rel) || e.Name() == ".git" || e.Name() == ".swarm") {
			return fs.SkipDir
		}
		fixture := strings.HasPrefix(rel, "tests/") || strings.Contains(rel, "/testdata/")
		if !e.Type().IsRegular() || !fixture && !strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		text, err := os.ReadFile(path)
		if err == nil && jobHoldWords.Match(text) {
			named = append(named, rel)
		}
		return err
	})
	return named, err
}

// jobTestHold holds a test binary alone. If a test of another package named a way to the scheduler, for a
// binary it builds or a shell it runs, or the scan missed one, this goes red.
func TestJobHoldNoOtherTestNamesTheScheduler(t *testing.T) {
	root := t.TempDir()
	var want []string
	for _, c := range []struct {
		path, text string
		named      bool
	}{
		{"cmd/other/a_test.go", `exec.Command(bin, "outside-check", "--remove")`, true},
		{"cmd/swarm/a_test.go", `"outside-check"`, false},
		{"internal/a/a.go", `"launchctl"`, false},
		{"internal/a/b_test.go", "`swarm.sh outside-check --remove`", true},
		{"internal/a/c_test.go", `"/bin/launchctl"`, true},
		{"internal/a/d_test.go", `"/h/.swarm/outside-check/swarm", "swarm-dev.outside-check.timer", "_outside-check"`, false},
		{"internal/a/testdata/run.sh", "systemctl --user stop x", true},
		{"tests/run.sh", "launchctl print x", true},
	} {
		file := filepath.Join(root, c.path)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		if c.named {
			want = append(want, c.path)
		}
	}
	if got, err := jobHoldNamed(root); err != nil || !slices.Equal(got, want) {
		t.Errorf("the scan names %q (%v), want %q", got, err, want)
	}
	if got, err := jobHoldNamed("../../.."); err != nil || got != nil {
		t.Errorf("%q name the scheduler (%v): test that in cmd/swarm, whose binary jobTestHold holds", got, err)
	}
}
