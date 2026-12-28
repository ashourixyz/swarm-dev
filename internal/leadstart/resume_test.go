package leadstart

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/leadprompt"
)

// resumeStopText is a pane whose last turn, under a prompt on line 2, ended on the sleep stop. Its sum in
// pane w:p1 is resumeTestSum, whose two checksums cksum(1) gave for the turn's two lines and for the stop's
// text.
const resumeStopText = "⏺ Earlier output.\n❯ Read the brief.\n⏺ API Error: Your computer went to sleep mid-response.\n\n────\n❯ \n────\n"

// resumeFixture is one project in a temp dir with agent a's pane read, the pids that run, and a start that
// records each tell and gives pid.
type resumeFixture struct {
	deps   ResumeDeps
	base   string // .swarm/lead/resume/a
	stop   leadprompt.SleepStop
	pid    int
	starts [][3]string
}

func newResumeFixture(t *testing.T, alive map[int]bool) *resumeFixture {
	t.Helper()
	project := t.TempDir()
	f := &resumeFixture{base: project + "/.swarm/lead/resume/a", pid: 777}
	read := filepath.Join(project, "read")
	restartMust(t, os.WriteFile(read, []byte(resumeStopText), 0o644))
	f.stop = leadprompt.SleepStop{Name: "a", Stop: "1700", ReadFile: read, Pane: "w:p1", LastKind: "sleep", Kind: "sleep"}
	f.deps = ResumeDeps{
		Store: restartStore{alive: alive}, Project: project,
		Now: func() time.Time { return time.Date(2026, 12, 27, 12, 0, 0, 0, time.FixedZone("", 3600)) },
		Start: func(agent, file, out string) int {
			f.starts = append(f.starts, [3]string{agent, file, out})
			return f.pid
		},
	}
	restartMust(t, os.MkdirAll(filepath.Dir(f.base), 0o755))
	return f
}

// record writes the pid file and the tell's output.
func (f *resumeFixture) record(t *testing.T, pid, out string) {
	t.Helper()
	restartMust(t, os.WriteFile(f.base+".pid", []byte(pid), 0o644))
	restartMust(t, os.WriteFile(f.base+".out", []byte(out), 0o644))
}

const (
	resumeWent     = "none, wait --lead resumed it (swarm.sh tell a resume <file>)"
	resumeNoStart  = "swarm.sh tell a resume <file>, which wait --lead could not start"
	resumeTestTurn = "4031243275-77"
	resumeTestLine = "2777538059-52"
	resumeTestSum  = "w:p1/" + resumeTestTurn + "/" + resumeTestLine
)

// check runs SleepExit and wants its two answers and how many tells it started.
func (f *resumeFixture) check(t *testing.T, isNew bool, exit string, starts int) {
	t.Helper()
	gotNew, got := SleepExit(f.deps, f.stop)
	if gotNew != isNew || got != exit {
		t.Errorf("SleepExit = %v, %q; want %v, %q", gotNew, got, isNew, exit)
	}
	if len(f.starts) != starts {
		t.Errorf("%d tells started, want %d", len(f.starts), starts)
	}
	restartCheck(t, !restartThere(f.base+".lock"), "the lock is left")
}

// A new stop: the text (by kind, with the time in UTC), then the tell, then its pid, stop and sum.
func TestResumeStarts(t *testing.T) {
	for kind, msg := range map[string]string{"sleep": resumeSleepMsg, "outage": resumeOutageMsg} {
		t.Run(kind, func(t *testing.T) {
			f := newResumeFixture(t, nil)
			f.stop.New, f.stop.LastKind, f.stop.Kind = true, "-", kind
			f.check(t, true, resumeWent, 1)
			if want := [3]string{"a", f.base + ".md", f.base + ".out"}; f.starts[0] != want {
				t.Errorf("start %q, want %q", f.starts[0], want)
			}
			if b, _ := os.ReadFile(f.base + ".md"); string(b) != msg+" (2026-12-27T11:00:00Z)\n" {
				t.Errorf("the text is %q", b)
			}
			if b, _ := os.ReadFile(f.base + ".pid"); string(b) != "777 1700 "+resumeTestSum+"\n" {
				t.Errorf("the record is %q, want sum %s", b, resumeTestSum)
			}
		})
	}
}

// A stop whose resume is on record gets no second tell: its line says what that tell's output says.
func TestResumeOnRecord(t *testing.T) {
	f := newResumeFixture(t, map[int]bool{42: true})
	failed := "swarm.sh tell a resume <file>, since wait --lead's resume did not go (" + f.base + ".out)"
	unsure := "herdr agent read a, then swarm.sh tell a resume <file> only if it is still on the sleep stop, since wait --lead's resume may have reached it (" + f.base + ".out)"
	for _, c := range []struct{ name, pid, out, exit string }{
		{"told", "9 1700 " + resumeTestSum + "\n", "x\ntold a\n", resumeWent},
		{"told another", "9 1700 " + resumeTestSum + "\n", "told ab\nnot told a\n", failed},
		{"queued", "9 1700 " + resumeTestSum + "\n", "queued: a (busy)\n", resumeWent},
		{"replaced", "9 1700 " + resumeTestSum + "\n", "replaced: a\n", resumeWent},
		{"warned", "9 1700 " + resumeTestSum + "\n", "warning: herdr sent it\n", resumeWent},
		{"queued, not at a line's start", "9 1700 " + resumeTestSum + "\n", "a queued: b\n", failed},
		{"nothing said", "9 1700 " + resumeTestSum + "\n", "", failed},
		{"sent, then failed", "9 1700 " + resumeTestSum + "\n", "swarm: herdr sent it the brief once\n", unsure},
		{"reply unread", "9 1700 " + resumeTestSum + "\n", "swarm: herdr's reply to the brief could not be read\n", unsure},
		{"may have it", "9 1700 " + resumeTestSum + "\n", "a: it may or may not have the brief\n", unsure},
		{"still running", "42 1700 " + resumeTestSum + "\n", "", resumeWent},
		{"no sum on record", "9 1700\n", "told a\n", resumeWent},
		{"no prompt in the recorded read", "9 1700 w:p1/-/" + resumeTestLine + "\n", "told a\n", resumeWent},
		{"started nothing", "0 1700 " + resumeTestSum + "\n", "", failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			f.record(t, c.pid, c.out)
			f.check(t, false, c.exit, 0)
		})
	}
	f.stop.Kind, f.stop.LastKind = "outage", "outage"
	f.record(t, "9 1700 "+resumeTestSum+"\n", "herdr sent it the brief\n")
	if _, exit := SleepExit(f.deps, f.stop); exit != "herdr agent read a, then swarm.sh tell a resume <file> only if it is still on the outage stop, since wait --lead's resume may have reached it ("+f.base+".out)" {
		t.Errorf("an outage's unsure exit is %q", exit)
	}
}

// The same own-work time but another stop (a new turn, another pane, another line with no prompt to go by)
// is a new stop, resumed again.
func TestResumeAnotherStop(t *testing.T) {
	for name, sum := range map[string]string{
		"turn": "w:p1/1-1/" + resumeTestLine, "pane": "w:p2/" + resumeTestTurn + "/" + resumeTestLine, "line": "w:p1/-/1-1",
	} {
		t.Run(name, func(t *testing.T) {
			f := newResumeFixture(t, nil)
			f.record(t, "9 1700 "+sum+"\n", "told a\n")
			f.check(t, true, resumeWent, 1)
		})
	}
}

// A stop not judged against the record (new, its kind changed, another own-work time, a record bash's read
// or its pid check fails on) starts a tell, and only a changed sum on the same time makes an old stop new.
func TestResumeNotOnRecord(t *testing.T) {
	for _, c := range []struct {
		name, pid, lastKind string
		isNew               bool
	}{
		{"new", "9 1699 " + resumeTestSum + "\n", "sleep", true},
		{"other kind", "9 1699 " + resumeTestSum + "\n", "api-error", false},
		{"other time", "9 1699 " + resumeTestSum + "\n", "sleep", false},
		{"no newline", "9 1700 " + resumeTestSum, "sleep", false},
		{"no pid", "x 1700 " + resumeTestSum + "\n", "sleep", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newResumeFixture(t, nil)
			f.stop.New, f.stop.LastKind = c.isNew, c.lastKind
			f.record(t, c.pid, "")
			f.check(t, c.isNew, resumeWent, 1)
		})
	}
}

// Under the lock a poll that overlapped another's resume starts none: it says the resume went when the
// record is this stop's, ended or running, and names the tell while one for an earlier stop runs.
func TestResumeOverlap(t *testing.T) {
	for _, c := range []struct{ name, pid, exit string }{
		{"ended, same stop", "9 1700 " + resumeTestSum + "\n", resumeWent},
		{"running, same stop", "42 1700 w:p1/1-1/1-1\n", resumeWent},
		{"running, earlier stop", "42 1699 " + resumeTestSum + "\n", resumeNoStart},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newResumeFixture(t, map[int]bool{42: true})
			f.stop.New = true
			f.record(t, c.pid, "")
			f.check(t, true, c.exit, 0)
		})
	}
}

// Nothing starts while another poll holds the lock, which is left to it, or when the resume folder or the
// text cannot be written.
func TestResumeCannotStart(t *testing.T) {
	f := newResumeFixture(t, nil)
	restartMust(t, os.Mkdir(f.base+".lock", 0o755))
	if _, exit := SleepExit(f.deps, f.stop); exit != resumeNoStart || !restartThere(f.base+".lock") {
		t.Errorf("a held lock gives %q, and is there: %v", exit, restartThere(f.base+".lock"))
	}
	restartMust(t, os.Remove(f.base+".lock"))
	restartMust(t, os.Mkdir(f.base+".md", 0o755))
	f.check(t, false, resumeNoStart, 0)
	restartMust(t, os.RemoveAll(filepath.Dir(f.base)))
	restartMust(t, os.WriteFile(filepath.Dir(f.base), nil, 0o644))
	f.check(t, false, resumeNoStart, 0)
}

// A tell that did not start is on record as pid 0, which runs as nothing: this poll's line reads as bash's
// did, and the next gives the lead the tell.
func TestResumeStartFails(t *testing.T) {
	f := newResumeFixture(t, nil)
	f.pid, f.stop.New = 0, true
	f.check(t, true, resumeWent, 1)
	f.stop.New = false
	f.check(t, false, "swarm.sh tell a resume <file>, since wait --lead's resume did not go ("+f.base+".out)", 1)
}

// A read that shows no stop has no sum, which counts for the stop on record.
func TestResumeNoSum(t *testing.T) {
	f := newResumeFixture(t, nil)
	f.record(t, "9 1700 w:p2/1-1/1-1\n", "told a\n")
	restartMust(t, os.WriteFile(f.stop.ReadFile, []byte("⏺ Running.\n"), 0o644))
	f.check(t, false, resumeWent, 0)
	f.stop.ReadFile += ".gone"
	f.check(t, false, resumeWent, 0)
}
