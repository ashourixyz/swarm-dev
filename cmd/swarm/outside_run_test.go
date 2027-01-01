package main

// _outside-run (outside_run.go), over installed versions whose swarm.sh is a stub that each project's name
// steers, and for the handover a second name of this test binary in the job's place.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
)

const outsideRunTestID = "swarm-dev@swarm-dev"

// outsideRunTestStub is an installed version's swarm.sh: it adds its own path and its project to $HOME/ran and
// its environment to $HOME/env, and hangs for slow, its pid in $HOME/pid.
const outsideRunTestStub = `#!/bin/bash
[ "$*" = _outside-check ] || exit 9
echo "$0 ${SWARM_PROJECT##*/}" >> "${HOME}/ran"
/usr/bin/env > "${HOME}/env"
case "${SWARM_PROJECT##*/}" in
  slow) echo $$ > "${HOME}/pid"; exec sleep 120 ;;
esac
`

// outsideRunTestHome makes HOME, with a gh and a curl on PATH that note their start in $HOME/started, and the
// job's folder. It gives HOME, its links resolved.
func outsideRunTestHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	tellMust(t, os.MkdirAll(outsidejob.Folder(home), 0o700))
	tellMust(t, os.Mkdir(filepath.Join(home, "bin"), 0o755))
	for _, name := range []string{"gh", "curl"} {
		writeExecutable(t, filepath.Join(home, "bin", name), "#!/bin/sh\necho "+name+" >> \"${HOME}/started\"\n")
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", home+"/bin:/usr/bin:/bin")
	t.Setenv(waitsProjectsEnv, filepath.Join(home, "projects"))
	return home
}

// outsideRunTestInstall makes the installed version's folder name under home, its binary this test binary run as
// the command, and has the record name it.
func outsideRunTestInstall(t *testing.T, home, name string) string {
	t.Helper()
	folder := filepath.Join(home, name)
	tellMust(t, os.MkdirAll(filepath.Join(folder, "bin"), 0o755))
	writeExecutable(t, filepath.Join(folder, "bin", "swarm.sh"), outsideRunTestStub)
	writeExecutable(t, filepath.Join(folder, "swarm"), "#!/bin/sh\n"+runMainEnv+"=1 exec '"+os.Args[0]+"' \"$@\"\n")
	outsideRunTestRecord(t, home, outsideRunTestID, folder)
	return folder
}

func outsideRunTestRecord(t *testing.T, home, id, folder string) {
	t.Helper()
	tellWrite(t, filepath.Join(home, "record"), `{"plugins": {"`+id+`": [{"scope": "user", "installPath": "`+folder+`"}]}}`)
}

// outsideRunTestList makes each project under home, and lists them in that order after the lines of extra.
func outsideRunTestList(t *testing.T, home string, extra []string, names ...string) {
	t.Helper()
	list := slices.Clone(extra)
	for _, n := range names {
		tellWrite(t, filepath.Join(home, n, ".claude", "swarm", "config"), "")
		list = append(list, filepath.Join(home, n))
	}
	tellWrite(t, filepath.Join(home, "projects"), strings.Join(list, "\n")+"\n")
}

// outsideRunTestTimes are bounds no run here reaches but on purpose.
func outsideRunTestTimes() outsideRunTimes {
	return outsideRunTimes{each: 60 * time.Second, work: 60 * time.Second, hand: 60 * time.Second, file: 30 * time.Second}
}

// outsideRunTestRun runs the entry in this process, which stands for the installed version's binary, and gives its
// exit code and the last-run file. It fails the test when the run takes over a minute.
func outsideRunTestRun(t *testing.T, home string, st iface.Store, times outsideRunTimes) (int, outsidejob.Run) {
	t.Helper()
	c := &call{args: []string{outsideRunTestID, filepath.Join(home, "record")}, stdin: strings.NewReader(""), stdout: &bytes.Buffer{},
		stderr: &bridgeTail{}, store: st}
	code := make(chan int, 1)
	go func() { code <- outsideRun(c, times) }()
	select {
	case got := <-code:
		return got, outsideRunTestFile(t, home)
	case <-time.After(time.Minute):
		t.Fatal("the run did not end within a minute")
		return 0, outsidejob.Run{}
	}
}

func outsideRunTestFile(t *testing.T, home string) outsidejob.Run {
	t.Helper()
	run, err := outsidejob.ReadRun(store.Files{}, home)
	tellMust(t, err)
	return run
}

// outsideRunTestLines gives file's lines sorted, as the projects run all at once; none for no file.
func outsideRunTestLines(t *testing.T, file string) []string {
	t.Helper()
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	tellMust(t, err)
	return slices.Sorted(strings.Lines(string(data)))
}

// outsideRunTestCopy is a run of the job's own program, which is this test binary under a second name.
func outsideRunTestCopy(t *testing.T, home string, env ...string) *exec.Cmd {
	t.Helper()
	program := outsidejob.Program(home)
	if _, err := os.Lstat(program); err != nil {
		if err := os.Link(os.Args[0], program); err != nil { // another disk
			data, err := os.ReadFile(os.Args[0])
			tellMust(t, err)
			writeExecutable(t, program, string(data))
		}
	}
	cmd := exec.Command(program, outsidejob.RunCommand, outsideRunTestID, filepath.Join(home, "record"))
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), env...)
	return cmd
}

// Of three projects one has no folder, one hangs and one is checked: the run ends at the hung one's bound, leaves
// no process, and names the two with why. Drop the bound of each and it goes red.
func TestOutsideRunProjects(t *testing.T) {
	home := outsideRunTestHome(t)
	folder := outsideRunTestInstall(t, home, "v1")
	gone := filepath.Join(home, "gone")
	outsideRunTestList(t, home, []string{gone}, "slow", "well")
	times := outsideRunTestTimes()
	times.each = 5 * time.Second // ample for the stub to start
	before := time.Now().Truncate(time.Second)
	code, run := outsideRunTestRun(t, home, store.Files{}, times)
	want := []string{gone + ": gone: no such folder", home + "/slow: could not be read: it ran past 5s"}
	if code != 0 || !slices.Equal(run.Missed, want) || run.Began.Before(before) || run.Whole.Before(run.Began) {
		t.Errorf("the run exited %d and recorded %+v; want 0, a whole run and %q", code, run, want)
	}
	script := folder + "/bin/swarm.sh "
	if got := outsideRunTestLines(t, home+"/ran"); !slices.Equal(got, []string{script + "slow\n", script + "well\n"}) {
		t.Errorf("the checks that ran are %q; want slow's and well's", got)
	}
	if waitsProjectsTestAlive(t, home+"/pid") {
		t.Error("the check that was cut still runs")
	}
}

// outsideRunTestHung is a store whose read of the list hangs until free is closed.
type outsideRunTestHung struct {
	store.Files
	free chan struct{}
}

func (s outsideRunTestHung) ReadRegular(string) ([]byte, error) {
	<-s.free
	return nil, os.ErrClosed
}

// Whatever holds the run is cut: a hung read of Claude Code's record or of the list, before any child starts, or
// a check. The run exits 1, leaves no process, says it was cut and keeps the time of the last whole one. Start
// the timer after the reads, or record a cut run as whole, and it goes red.
func TestOutsideRunCut(t *testing.T) {
	for name, tc := range map[string]struct {
		hang   func(t *testing.T, home string) iface.Store
		missed []string
	}{
		"the record": {hang: func(t *testing.T, home string) iface.Store {
			fifo := filepath.Join(home, "record")
			tellMust(t, os.Remove(fifo))
			tellMust(t, syscall.Mkfifo(fifo, 0o600))
			t.Cleanup(func() { // ends the read left behind
				if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
					_ = f.Close()
				}
			})
			return store.Files{}
		}},
		"the list": {hang: func(t *testing.T, _ string) iface.Store {
			st := outsideRunTestHung{free: make(chan struct{})}
			t.Cleanup(func() { close(st.free) })
			return st
		}},
		"a check": {hang: func(*testing.T, string) iface.Store { return store.Files{} },
			missed: []string{"/slow: not done when the run was cut"}},
	} {
		t.Run(name, func(t *testing.T) {
			home := outsideRunTestHome(t)
			outsideRunTestInstall(t, home, "v1")
			outsideRunTestList(t, home, nil, "slow", "well")
			whole := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
			tellMust(t, outsidejob.WriteRun(store.Files{}, home, outsidejob.Run{Began: whole, Whole: whole}))
			times := outsideRunTestTimes()
			times.work = time.Second
			if tc.missed != nil {
				times.work = 5 * time.Second // ample for the stub to start
			}
			code, run := outsideRunTestRun(t, home, tc.hang(t, home), times)
			want := []string{"the run was cut after " + times.work.String()}
			for _, m := range tc.missed {
				want = append(want, home+m)
			}
			if code != 1 || !slices.Equal(run.Missed, want) || !run.Whole.Equal(whole) || !run.Began.After(whole) {
				t.Errorf("the run exited %d and recorded %+v; want 1, %q and the last whole run at %v", code, run, want, whole)
			}
			if tc.missed == nil {
				if got := outsideRunTestLines(t, home+"/ran"); got != nil {
					t.Errorf("the checks that ran are %q; want none", got)
				}
			} else if waitsProjectsTestAlive(t, home+"/pid") {
				t.Error("the check that was cut still runs")
			}
		})
	}
}

// A run that could check no project says why in the last-run file. A list that is a FIFO nobody writes to is
// refused, and is no whole run; an empty list or none is one. Leave a line out, or record the FIFO's as whole, and
// it goes red.
func TestOutsideRunNoProjects(t *testing.T) {
	for name, tc := range map[string]struct {
		set    func(t *testing.T, list string)
		code   int
		missed string
	}{
		"a FIFO": {set: func(t *testing.T, list string) { tellMust(t, syscall.Mkfifo(list, 0o600)) }, code: 1,
			missed: "the list of projects could not be read: "},
		"no list": {set: func(*testing.T, string) {}, missed: waitsProjectsNone},
		"off":     {set: func(t *testing.T, _ string) { t.Setenv(waitsProjectsEnv, "") }, missed: waitsProjectsOff},
	} {
		t.Run(name, func(t *testing.T) {
			home := outsideRunTestHome(t)
			outsideRunTestInstall(t, home, "v1")
			tc.set(t, filepath.Join(home, "projects"))
			code, run := outsideRunTestRun(t, home, store.Files{}, outsideRunTestTimes())
			if code != tc.code || len(run.Missed) != 1 || !strings.HasPrefix(run.Missed[0], tc.missed) || run.Whole.IsZero() != (tc.code == 1) {
				t.Errorf("the run exited %d and recorded %+v; want %d and %q", code, run, tc.code, tc.missed)
			}
		})
	}
}

// The job's copy runs the version the record names at each run, its binary and its swarm.sh both. Keep the first
// folder and it goes red. With no such version nothing starts, and the last-run file says why.
func TestOutsideRunHandsOver(t *testing.T) {
	home := outsideRunTestHome(t)
	outsideRunTestInstall(t, home, "v1")
	outsideRunTestList(t, home, nil, "well")
	for _, version := range []string{"v1", "v2"} {
		folder := outsideRunTestInstall(t, home, version)
		said, err := outsideRunTestCopy(t, home).CombinedOutput()
		got := outsideRunTestLines(t, home+"/ran")
		if run := outsideRunTestFile(t, home); err != nil || len(run.Missed) > 0 || run.Whole.IsZero() ||
			!slices.Equal(got, []string{folder + "/bin/swarm.sh well\n"}) {
			t.Errorf("with %s installed the copy ended %v, said %q, ran %q and recorded %+v; want %s's check alone, in a whole run",
				version, err, said, got, run, version)
		}
		if env := outsideRunTestLines(t, home+"/env"); !slices.Contains(env, "SWARMDEV_BIN="+folder+"/swarm\n") {
			t.Errorf("with %s installed the check got %q; want %s's binary in SWARMDEV_BIN", version, env, version)
		}
		tellMust(t, os.Remove(home+"/ran"))
	}
	for name, tc := range map[string]struct {
		set func(t *testing.T)
		why string
	}{
		"no such id": {func(t *testing.T) { outsideRunTestRecord(t, home, outsideRunTestID+"-pre", home+"/v2") }, "has no user entries for " + outsideRunTestID},
		"no folder":  {func(t *testing.T) { outsideRunTestRecord(t, home, outsideRunTestID, home+"/v3") }, "there is no " + home + "/v3/swarm"},
		"a relative": {func(t *testing.T) { outsideRunTestRecord(t, home, outsideRunTestID, "v2") }, "v2 is not an absolute path"},
		"not runnable": {func(t *testing.T) {
			tellWrite(t, home+"/v4/swarm", "")
			outsideRunTestRecord(t, home, outsideRunTestID, home+"/v4")
		}, home + "/v4/swarm is not a program"},
		"an old binary": {func(t *testing.T) {
			tellMust(t, os.MkdirAll(home+"/v5", 0o755))
			writeExecutable(t, home+"/v5/swarm", "#!/bin/sh\nexit 2\n")
			outsideRunTestRecord(t, home, outsideRunTestID, home+"/v5")
		}, home + "/v5/swarm recorded no run"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.set(t)
			whole := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
			tellMust(t, outsidejob.WriteRun(store.Files{}, home, outsidejob.Run{Began: whole, Whole: whole}))
			cmd := outsideRunTestCopy(t, home)
			said, _ := cmd.CombinedOutput()
			run := outsideRunTestFile(t, home)
			if code := cmd.ProcessState.ExitCode(); code != 1 || len(run.Missed) != 1 || !strings.Contains(run.Missed[0], tc.why) ||
				!run.Whole.Equal(whole) || !run.Began.After(whole) {
				t.Errorf("the copy exited %d, said %q and recorded %+v; want 1 and %q", code, said, run, tc.why)
			}
			for _, file := range []string{"/ran", "/started"} {
				if got := outsideRunTestLines(t, home+file); got != nil {
					t.Errorf("%s holds %q; want nothing started", file, got)
				}
			}
		})
	}
}

// The bounds the job runs with leave room for each cut and each use of the file at its longest: a check's within the
// work, the installed version's whole run within its handover, and all after the handover within a minute. Raise one
// and it goes red.
func TestOutsideRunBounds(t *testing.T) {
	b := outsideRunBounds
	for name, sum := range map[string][2]time.Duration{
		"a check within the work":      {b.each + outsideRunGrace, b.work},
		"a run within its handover":    {b.work + outsideRunGrace + b.file, b.hand},
		"the handover within a minute": {b.hand + 2*bridgeProgramGrace + 2*b.file, time.Minute},
	} {
		if sum[0] > sum[1] {
			t.Errorf("%s: it can take %v; want at most %v", name, sum[0], sum[1])
		}
	}
}

// An installed binary that runs past the handover's bound and ignores TERM is killed, and the job's copy records that.
// Drop the bound and it goes red.
func TestOutsideRunHandoverCut(t *testing.T) {
	home := outsideRunTestHome(t)
	binary := filepath.Join(home, "deaf")
	writeExecutable(t, binary, "#!/bin/sh\ntrap '' TERM\necho $$ > \"${HOME}/pid\"\nexec sleep 30\n")
	times := outsideRunTestTimes()
	times.hand = 2 * time.Second
	r := &outsideRunner{c: &call{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &bridgeTail{}}, st: store.Files{},
		times: times, home: home, began: time.Now(), installedBinary: binary}
	code := r.handOver(t.Context())
	want := []string{binary + " recorded no run: it was cut at its deadline"}
	if run := outsideRunTestFile(t, home); code != 1 || !slices.Equal(run.Missed, want) || !run.Whole.IsZero() {
		t.Errorf("the copy gave %d and recorded %+v; want 1 and %q", code, run, want)
	}
	if waitsProjectsTestAlive(t, home+"/pid") {
		t.Error("the binary that was cut still runs")
	}
}

// A check gets the job's names, PATH cleaned, and nothing else of the environment. Pass the environment on and it
// goes red.
func TestOutsideRunEnv(t *testing.T) {
	home := outsideRunTestHome(t)
	folder := outsideRunTestInstall(t, home, "v1")
	outsideRunTestList(t, home, nil, "well")
	passed := []string{"HERDR_SOCKET_PATH=/herdr", "GH_CONFIG_DIR=/gh", "XDG_CONFIG_HOME=/config", "DISPLAY=:1", "WAYLAND_DISPLAY=w1",
		"XDG_RUNTIME_DIR=/run/me", "DBUS_SESSION_BUS_ADDRESS=unix:path=/bus", "SWARM_NOTIFY=off", "SWARM_FORBID_PROJECT=/none"}
	env := append([]string{"GH_TOKEN=secret", "MADE_UP=1", "PATH=" + home + "/bin/gh-shim:rel:" + os.Getenv("PATH")}, passed...)
	if said, err := outsideRunTestCopy(t, home, env...).CombinedOutput(); err != nil {
		t.Fatalf("the copy ended %v and said %q", err, said)
	}
	want := append(passed, "HOME="+home, "PATH="+os.Getenv("PATH"), waitsProjectsEnv+"="+home+"/projects", "SWARM_PROJECT="+home+"/well",
		"SWARMDEV_BIN="+folder+"/swarm", "SWARM_GH_VIA=swarm.sh outside-run")
	got := slices.DeleteFunc(outsideRunTestLines(t, home+"/env"), func(kv string) bool { // bash's own
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{"PWD", "OLDPWD", "SHLVL", "_", "__CF_USER_TEXT_ENCODING"}, name)
	})
	for i := range got {
		got[i] = strings.TrimSuffix(got[i], "\n")
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the check got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A TERM to the job ends the installed version's run and its check, or an installed binary that ignores it, before
// the job exits, and writes no last-run file, as a remove of the job deletes it. Hand over outside the catch, or
// exit before the KILL, and it goes red.
func TestOutsideRunSignal(t *testing.T) {
	for name, deaf := range map[string]bool{"a check": false, "a deaf binary": true} {
		t.Run(name, func(t *testing.T) {
			home := outsideRunTestHome(t)
			folder := outsideRunTestInstall(t, home, "v1")
			outsideRunTestList(t, home, nil, "slow")
			if deaf {
				writeExecutable(t, folder+"/swarm", "#!/bin/sh\ntrap '' TERM\necho $$ > \"${HOME}/pid\"\nexec sleep 120\n")
			}
			cmd := outsideRunTestCopy(t, home)
			tellMust(t, cmd.Start())
			for range 1200 {
				if data, _ := os.ReadFile(home + "/pid"); len(data) > 0 {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			tellMust(t, cmd.Process.Signal(syscall.SIGTERM))
			_ = cmd.Wait()
			if code := cmd.ProcessState.ExitCode(); code != 143 {
				t.Errorf("on a TERM the copy exited %d; want 143", code)
			}
			if waitsProjectsTestAlive(t, home+"/pid") {
				t.Error("what the job started still runs")
			}
			if _, err := os.Lstat(outsidejob.RunFile(home)); !os.IsNotExist(err) {
				t.Errorf("the last-run file is there (%v); want none", err)
			}
		})
	}
}
