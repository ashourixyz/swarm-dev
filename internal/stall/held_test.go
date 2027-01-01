package stall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The values these tests expect are what bin/lib/agents.sh's story_work_time and sign_held gave over
// the same worktrees and events.tsv rows, with repo_dir, worktree_for and sign_blocked stubbed; the
// sign_held polls are the SIGNS_SH cases a bash test held before they moved here.

const (
	heldTestCommit   = 1700000000               // the epoch every fixture commit is made at
	heldTestCommitAt = "2023-11-14T22:13:20Z"   // that commit's time as sign_held words it, in UTC
	heldTestDate     = "@1700000000 +0200"      // that commit's GIT_*_DATE, in a zone not UTC
	heldTestLater    = "@1700000600 +0000"      // a second commit, ten minutes on
	heldTestLaterAt  = "2023-11-14T22:23:20Z"   // its time as sign_held words it
	heldTestBound    = 30 * time.Second         // each git run's bound, in the tests and setup
	heldTestTail     = eventsoutcomeSep + "k=v" // the tail every row has in the tailed runs
	heldTestStall    = 30                       // stall_minutes
	heldTestCapAge   = "90"                     // TestRunStalls (3) times heldTestStall: refused
	heldTestUnderCap = "89"                     // one minute under it
)

// eventsoutcomeSep is the outcome column's tail separator (eventsoutcome.Sep), named here so a
// constant expression can use it.
const eventsoutcomeSep = " ~~ "

// heldTestGit runs git -C dir <args> with every date pinned to date and no user config.
func heldTestGit(t *testing.T, dir, date string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), heldTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// heldTestFile writes name under dir with its mtime at epoch at, its text naming at so a rewrite is a change.
func heldTestFile(t *testing.T, dir, name string, at int64) {
	t.Helper()
	p := filepath.Join(dir, name)
	heldTestOK(t, os.MkdirAll(filepath.Dir(p), 0o755))
	heldTestOK(t, os.WriteFile(p, []byte(fmt.Sprintf("%s %d\n", name, at)), 0o644))
	heldTestOK(t, os.Chtimes(p, time.Unix(at, 0), time.Unix(at, 0)))
}

// heldTestRepo is a new repo, with files (name: mtime) committed at heldTestDate when commit is set.
func heldTestRepo(t *testing.T, commit bool, files map[string]int64) string {
	t.Helper()
	dir := t.TempDir()
	heldTestGit(t, dir, heldTestDate, "init", "-q")
	for name, at := range files {
		heldTestFile(t, dir, name, at)
	}
	if commit {
		heldTestGit(t, dir, heldTestDate, "add", "-A")
		heldTestGit(t, dir, heldTestDate, "commit", "-q", "--allow-empty", "-m", "c")
	}
	return dir
}

// heldTestHeld is Held over worktree wt and the events file under dir, the verdict verdict, each
// incident appended as record_event writes it (with the tail when tailed), and each verdict asked logged.
func heldTestHeld(dir, wt string, verdict *string, tailed bool, asked *int) Held {
	events := filepath.Join(dir, "events.tsv")
	return Held{
		Repo:         git.Repo{},
		Store:        store.Files{},
		Now:          time.Now,
		GitBound:     heldTestBound,
		StallMinutes: heldTestStall,
		PaneDir:      filepath.Join(dir, "panes"),
		Events:       events,
		RepoDir: func(slug string) (string, error) {
			if slug == "gone" {
				return "", errors.New("no repo")
			}
			return wt, nil
		},
		WorktreeFor: func(repoDir, _ string) string { return repoDir },
		Verdict: func(string) string {
			*asked++
			return *verdict
		},
		Incident: func(name, line, _ string) {
			if tailed {
				line += heldTestTail
			}
			f, err := os.OpenFile(events, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				panic(err)
			}
			defer func() { _ = f.Close() }()
			_, _ = fmt.Fprintf(f, "2026-10-29T03:00:00Z\tincident\t%s\t-\t%s\n", name, line)
		},
	}
}

// heldTestIncidents is name's incident outcomes in events.tsv under dir, tails cut.
func heldTestIncidents(t *testing.T, dir, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "events.tsv"))
	heldTestOK(t, err)
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		row := strings.Split(l, "\t")
		if row[1] == "incident" && row[2] == name {
			o, _, _ := strings.Cut(row[4], eventsoutcomeSep)
			out = append(out, o)
		}
	}
	return out
}

// heldTestEvents writes the polls' sign rows to events.tsv under dir, among others
// of other kinds and targets, each with the tail when tailed.
func heldTestEvents(t *testing.T, dir string, tailed bool) {
	t.Helper()
	rows := [][2]string{
		{"incident\tzzsb", "login: Login expired"},
		{"incident\tzzsb", "sign-blocked: zzsb (unsigned work since no commit)"},
		{"tell:findings\tzzsb", "sign-clear: zzsb"},
		{"incident\tzzsc", "sign-blocked: zzsc (unsigned work since no commit)"},
		{"incident\tzzsc", "sign-clear: zzsc"},
		{"incident\tzzsc", "api-error: API Error: 500"},
		{"incident\tzzsb-other", "sign-clear: zzsb"},
	}
	var b strings.Builder
	for i, r := range rows {
		o := r[1]
		if tailed {
			o += heldTestTail
		}
		fmt.Fprintf(&b, "2026-10-29T02:00:%02dZ\t%s\t-\t%s\n", i+1, r[0], o)
	}
	heldTestOK(t, os.WriteFile(filepath.Join(dir, "events.tsv"), []byte(b.String()), 0o644))
}

// heldTestForms runs f once over plain events.tsv rows and once with a tail on every row.
func heldTestForms(t *testing.T, f func(t *testing.T, tailed bool)) {
	for _, tailed := range []bool{false, true} {
		t.Run(fmt.Sprintf("tailed=%v", tailed), func(t *testing.T) { f(t, tailed) })
	}
}

// If WorkTime stops giving what story_work_time gave (the commit alone, an uncommitted edit newer than
// it, a rename whose source is not an entry, a deleted file passed over, the 301st changed file never
// read, and nothing with neither or with no repo), this goes red.
func TestHeldWorkTime(t *testing.T) {
	newer := int64(heldTestCommit + 500)
	cases := []struct {
		name  string
		setup func(t *testing.T) string
		slug  string
		want  string
	}{
		{"a commit only", func(t *testing.T) string {
			return heldTestRepo(t, true, map[string]int64{"kept.txt": heldTestCommit + 900})
		}, "s", "1700000000"},
		{"an uncommitted edit newer than it", func(t *testing.T) string {
			wt := heldTestRepo(t, true, map[string]int64{"edit.txt": 1})
			heldTestFile(t, wt, "edit.txt", newer)
			return wt
		}, "s", "1700000500"},
		{"a rename: its source is no entry", func(t *testing.T) string {
			// The source xx/f, read as an entry, would be the path f: clean and newest of all.
			wt := heldTestRepo(t, true, map[string]int64{"xx/f": 1, "f": heldTestCommit + 900})
			heldTestGit(t, wt, heldTestDate, "mv", "xx/f", "new.txt")
			heldTestOK(t, os.Chtimes(filepath.Join(wt, "new.txt"), time.Unix(newer, 0), time.Unix(newer, 0)))
			return wt
		}, "s", "1700000500"},
		{"a deleted file passed over", func(t *testing.T) string {
			wt := heldTestRepo(t, true, map[string]int64{"a-gone.txt": 1, "b-edit.txt": 1})
			heldTestOK(t, os.Remove(filepath.Join(wt, "a-gone.txt")))
			heldTestFile(t, wt, "b-edit.txt", newer)
			return wt
		}, "s", "1700000500"},
		{"301 changed files: the 301st not read", func(t *testing.T) string {
			wt := heldTestRepo(t, false, nil)
			for i := range StallPaths + 1 {
				at := int64(heldTestCommit + i)
				if i == StallPaths {
					at = heldTestCommit + 9999
				}
				heldTestFile(t, wt, fmt.Sprintf("f%03d", i), at)
			}
			return wt
		}, "s", "1700000299"},
		{"none of either", func(t *testing.T) string { return heldTestRepo(t, false, nil) }, "s", ""},
		{"no repo", func(t *testing.T) string { return t.TempDir() }, "gone", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wt := c.setup(t)
			var verdict string
			var asked int
			h := heldTestHeld(t.TempDir(), wt, &verdict, false, &asked)
			heldTestEqual(t, c.want, h.WorkTime(c.slug))
		})
	}
}

// heldTestPoll is one sign_held call: the verdict, what it returns and the incidents it adds.
type heldTestPoll struct {
	verdict string
	held    bool
	logged  []string
}

// If SignHeld's polls stop giving what sign_held gave over the SIGNS_SH sequence (blocked, blocked
// again with no second line, clear with one sign-clear, clear again with none, blocked again), from a
// newest sign-blocked:, from a newest sign-clear: and from none (a clear logs nothing), plain and tailed, this goes red.
func TestHeldSignHeldPolls(t *testing.T) {
	blocked := func(n string) string { return "sign-blocked: " + n + " (unsigned work since no commit)" }
	clear := func(n string) string { return "sign-clear: " + n }
	cases := map[string][]heldTestPoll{
		"zzsb": {{"blocked", true, nil}, {"blocked", true, nil}, {"clear", false, []string{clear("zzsb")}},
			{"clear", false, nil}, {"blocked", true, []string{blocked("zzsb")}}},
		"zzsc": {{"blocked", true, []string{blocked("zzsc")}}, {"blocked", true, nil},
			{"clear", false, []string{clear("zzsc")}}, {"clear", false, nil}, {"blocked", true, []string{blocked("zzsc")}}},
		// zzsn has no sign incident yet: a clear logs nothing until a blocked one is logged.
		"zzsn": {{"clear", false, nil}, {"blocked", true, []string{blocked("zzsn")}}, {"clear", false, []string{clear("zzsn")}}},
	}
	heldTestForms(t, func(t *testing.T, tailed bool) {
		for name, polls := range cases {
			dir := t.TempDir()
			heldTestEvents(t, dir, tailed)
			var verdict string
			var asked int
			h := heldTestHeld(dir, heldTestRepo(t, false, nil), &verdict, tailed, &asked)
			before := len(heldTestIncidents(t, dir, name))
			for i, p := range polls {
				verdict = p.verdict
				heldTestEqual(t, p.held, h.SignHeld(name, name, "1"), "%s poll %d", name, i)
				got := heldTestIncidents(t, dir, name)[before:]
				heldTestEqual(t, p.logged, append([]string(nil), got...), "%s poll %d", name, i)
				before += len(got)
			}
			heldTestDir(t, false, filepath.Join(dir, "panes", name+heldLockSuffix), "%s: the lock is let go of", name)
		}
	})
}

// If a blocked poll after a new commit stops logging a new line naming that commit's UTC time, or
// unknown starts logging or holding, this goes red.
func TestHeldSignHeldCommitAndUnknown(t *testing.T) {
	heldTestForms(t, func(t *testing.T, tailed bool) {
		dir := t.TempDir()
		heldTestEvents(t, dir, tailed)
		wt := heldTestRepo(t, true, nil)
		verdict := "blocked"
		var asked int
		h := heldTestHeld(dir, wt, &verdict, tailed, &asked)
		heldTestEqual(t, true, h.SignHeld("zzsb", "zzsb", "1"))
		heldTestEqual(t, true, h.SignHeld("zzsb", "zzsb", "1"))
		heldTestGit(t, wt, heldTestLater, "commit", "-q", "--allow-empty", "-m", "later")
		heldTestEqual(t, true, h.SignHeld("zzsb", "zzsb", "1"))
		verdict = "unknown"
		heldTestEqual(t, false, h.SignHeld("zzsb", "zzsb", "1"))
		want := []string{
			"login: Login expired", "sign-blocked: zzsb (unsigned work since no commit)",
			"sign-blocked: zzsb (unsigned work since " + heldTestCommitAt + ")",
			"sign-blocked: zzsb (unsigned work since " + heldTestLaterAt + ")",
		}
		heldTestEqual(t, want, heldTestIncidents(t, dir, "zzsb"))
	})
}

// If SignHeld stops refusing, before it asks the verdict, an age at TestRunStalls times stall_minutes,
// an empty age, a story with no repo or no worktree folder, or stops asking it one minute under the
// cap, this goes red.
func TestHeldSignHeldRefusals(t *testing.T) {
	heldTestForms(t, func(t *testing.T, tailed bool) {
		cases := []struct {
			name, slug, age string
			gone, held      bool
		}{
			{"age at the cap", "zzsb", heldTestCapAge, false, false},
			{"no age", "zzsb", "", false, false},
			{"no repo", "gone", "1", false, false},
			{"no worktree", "zzsb", "1", true, false},
			{"one minute under the cap", "zzsb", heldTestUnderCap, false, true},
		}
		for _, c := range cases {
			dir := t.TempDir()
			heldTestEvents(t, dir, tailed)
			wt := heldTestRepo(t, false, nil)
			if c.gone {
				wt = filepath.Join(dir, "no-such-worktree")
			}
			verdict := "blocked"
			var asked int
			h := heldTestHeld(dir, wt, &verdict, tailed, &asked)
			before := heldTestIncidents(t, dir, "zzsb")
			heldTestEqual(t, c.held, h.SignHeld("zzsb", c.slug, c.age), c.name)
			heldTestEqual(t, before, heldTestIncidents(t, dir, "zzsb"), "%s: no line", c.name)
			want := 0
			if c.held {
				want = 1
			}
			heldTestEqual(t, want, asked, "%s: verdicts asked", c.name)
		}
	})
}

// If SignHeld stops taking its lock at PaneDir/<name>.sign.lock exactly (a fresh lock held there logs
// nothing, and the verdict still holds), stops clearing one over a minute old, or removes a fresh one
// it did not take, this goes red.
func TestHeldSignHeldLock(t *testing.T) {
	heldTestForms(t, func(t *testing.T, tailed bool) {
		for _, stale := range []bool{false, true} {
			dir := t.TempDir()
			heldTestEvents(t, dir, tailed)
			verdict := "blocked"
			var asked int
			h := heldTestHeld(dir, heldTestRepo(t, false, nil), &verdict, tailed, &asked)
			lock := filepath.Join(dir, "panes", "zzsc.sign.lock")
			heldTestOK(t, os.MkdirAll(lock, 0o755))
			if stale {
				old := time.Now().Add(-2 * time.Minute)
				heldTestOK(t, os.Chtimes(lock, old, old))
			}
			before := heldTestIncidents(t, dir, "zzsc")
			heldTestEqual(t, true, h.SignHeld("zzsc", "zzsc", "1"), "stale=%v", stale)
			var want []string
			if stale {
				want = []string{"sign-blocked: zzsc (unsigned work since no commit)"}
				heldTestDir(t, false, lock, "a stale lock is cleared, then taken and let go of")
			} else {
				heldTestDir(t, true, lock, "a fresh lock is left to its holder")
			}
			heldTestEqual(t, want, append([]string(nil), heldTestIncidents(t, dir, "zzsc")[len(before):]...), "stale=%v", stale)
		}
	})
}

// heldTestLocked is a store that fails the test on a read of events while lock is no folder.
type heldTestLocked struct {
	store.Files
	t            *testing.T
	events, lock string
	reads        int
}

func (s *heldTestLocked) ReadFile(path string) ([]byte, error) {
	if path == s.events {
		s.reads++
		heldTestDir(s.t, true, s.lock, "the sign lock while the newest incident is read")
	}
	return s.Files.ReadFile(path)
}

// If SignHeld read the newest incident before it took the lock, two waits that overlap would both read none
// and log one stop twice: this goes red.
func TestHeldSignHeldReadsUnderTheLock(t *testing.T) {
	dir := t.TempDir()
	verdict := "blocked"
	var asked int
	h := heldTestHeld(dir, heldTestRepo(t, false, nil), &verdict, false, &asked)
	s := &heldTestLocked{t: t, events: h.Events, lock: filepath.Join(h.PaneDir, "zzsc"+heldLockSuffix)}
	h.Store = s
	heldTestEqual(t, true, h.SignHeld("zzsc", "zzsc", "1"))
	heldTestEqual(t, 1, s.reads, "reads of events.tsv")
}

// heldTestOK stops the test on a setup step's error.
func heldTestOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// heldTestEqual fails the test, naming what, when got is not want.
func heldTestEqual(t *testing.T, want, got any, what ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: got %#v, want %#v", heldTestMsg(what), got, want)
	}
}

// heldTestDir fails the test, naming what, unless path is a folder exactly when there is set.
func heldTestDir(t *testing.T, there bool, path string, what ...any) {
	t.Helper()
	info, err := os.Stat(path)
	if (err == nil && info.IsDir()) != there {
		t.Errorf("%s: %s a folder: %v, want %v", heldTestMsg(what), path, !there, there)
	}
}

// heldTestMsg is a check's description: a format and its arguments, or "" with none.
func heldTestMsg(what []any) string {
	if len(what) == 0 {
		return ""
	}
	return fmt.Sprintf(what[0].(string), what[1:]...)
}

// If Edits counted the worktree's commit, lost the newest edit, or kept quiet about a read that failed or
// was cut short, swarm.sh work would show a builder as older than it is with nothing said: it goes red.
func TestHeldEdits(t *testing.T) {
	var verdict string
	var asked int
	edits := func(wt, slug string) (string, string) {
		at, err := heldTestHeld(t.TempDir(), wt, &verdict, false, &asked).Edits(slug)
		why := ""
		if err != nil {
			why = err.Error()
		}
		if at.IsZero() {
			return "", why
		}
		return fmt.Sprint(at.Unix()), why
	}
	wt := heldTestRepo(t, true, map[string]int64{"edit.txt": 1})
	at, why := edits(wt, "s")
	heldTestEqual(t, []string{"", ""}, []string{at, why}, "a commit and no edit")
	heldTestFile(t, wt, "edit.txt", heldTestCommit-500)
	at, why = edits(wt, "s")
	heldTestEqual(t, []string{"1699999500", ""}, []string{at, why}, "an edit older than the commit")
	heldTestOK(t, os.Remove(filepath.Join(wt, "edit.txt")))
	at, why = edits(wt, "s")
	heldTestEqual(t, []string{"", ""}, []string{at, why}, "a deleted file")

	many := heldTestRepo(t, false, nil)
	for i := range StallPaths {
		heldTestFile(t, many, fmt.Sprintf("f%03d", i), int64(heldTestCommit+i))
	}
	at, why = edits(many, "s")
	heldTestEqual(t, []string{"1700000299", ""}, []string{at, why}, "300 changed files")
	heldTestFile(t, many, "f300", heldTestCommit+9999)
	at, why = edits(many, "s")
	heldTestEqual(t, []string{"1700000299", "only its first 300 changed files were read"}, []string{at, why}, "301 changed files")

	_, why = edits(t.TempDir(), "gone")
	heldTestEqual(t, "no repo", why, "no repo")
	at, why = edits(filepath.Join(t.TempDir(), "no-worktree"), "s")
	heldTestEqual(t, true, at == "" && strings.HasPrefix(why, "git status exited 128: "), "no worktree gives %q, %q", at, why)
}
