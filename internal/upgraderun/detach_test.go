package upgraderun

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pidlock"
)

const (
	// detachTestPid is the worker's pid, and detachTestOther the pid of another run that holds the lock.
	detachTestPid   = 4242
	detachTestOther = 1
	detachTestEpic  = "e1"
	detachTestCases = 14
)

// detachTestCase is one case of testdata/detach.json, recorded from bash's upgrade_detach.
type detachTestCase struct {
	Case      string            `json:"case"`
	Pre       *string           `json:"pre"`
	NewDir    bool              `json:"new_dir"`
	UnderFile bool              `json:"under_file"`
	HoldAt    int               `json:"hold_at"`
	HoldOther bool              `json:"hold_other"`
	EndAt     int               `json:"end_at"`
	Appends   map[string]string `json:"appends"`
	Out       string            `json:"out"`
	Rc        int               `json:"rc"`
	Want      struct {
		Exit   int    `json:"exit"`
		Stdout string `json:"stdout"`
		Sleeps int    `json:"sleeps"`
		Die    string `json:"die"`
	} `json:"want"`
}

// detachFake is a case's worker, log and clock: each sleep is a tick, which appends the case's lines
// for it to the log.
type detachFake struct {
	t     *testing.T
	c     detachTestCase
	log   string
	tick  int
	epic  string
	start string
}

func (f *detachFake) at(from int) bool { return from >= 0 && f.tick >= from }

func (f *detachFake) appendLog(s string) {
	file, err := os.OpenFile(f.log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	detachTestMust(f.t, err)
	_, err = file.WriteString(s)
	detachTestMust(f.t, err)
	detachTestMust(f.t, file.Close())
}

func (f *detachFake) deps(pidFile string, out *bytes.Buffer) DetachDeps {
	return DetachDeps{
		Lock: pidlock.Deps{
			Store: store.Files{},
			Command: func(int) (string, error) {
				if !f.at(f.c.HoldAt) {
					return "", errors.New("no such process")
				}
				return "bash /x/bin/swarm.sh upgrade", nil
			},
		},
		PidFile: pidFile,
		Root:    "/x",
		Out:     out,
		Start: func(epic, log, _ string) (int, error) {
			f.epic, f.start = epic, log
			if f.c.Out != "" {
				f.appendLog(f.c.Out)
			}
			return detachTestPid, nil
		},
		Size: func(log string) int64 {
			info, err := os.Stat(log)
			if err != nil || !info.Mode().IsRegular() {
				return 0
			}
			return info.Size()
		},
		Tail: func(log string, from int64) []byte {
			b, err := os.ReadFile(log)
			if err != nil || int64(len(b)) < from {
				return nil
			}
			return b[from:]
		},
		Exited: func(pid int) (int, bool) {
			if pid != detachTestPid {
				f.t.Errorf("liveness read of pid %d, want the worker's %d", pid, detachTestPid)
			}
			return f.c.Rc, f.at(f.c.EndAt)
		},
		Sleep: func(d time.Duration) {
			if d != DetachTick {
				f.t.Errorf("slept %v, want %v", d, DetachTick)
			}
			f.tick++
			if s, ok := f.c.Appends[strconv.Itoa(f.tick)]; ok {
				f.appendLog(s)
			}
		},
	}
}

// TestDetachIsTheBash: each case of testdata/detach.json, recorded from bash's upgrade_detach, gives
// the same lines, exit, die and number of sleeps.
func TestDetachIsTheBash(t *testing.T) {
	raw, err := os.ReadFile("testdata/detach.json")
	detachTestMust(t, err)
	var rec struct {
		Cases []detachTestCase `json:"cases"`
	}
	detachTestMust(t, json.Unmarshal(raw, &rec))
	if len(rec.Cases) != detachTestCases {
		t.Fatalf("testdata/detach.json holds %d cases, want %d", len(rec.Cases), detachTestCases)
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) { detachTestRun(t, c) })
	}
}

func detachTestRun(t *testing.T, c detachTestCase) {
	dir := filepath.Join(t.TempDir(), "p")
	detachTestMust(t, os.MkdirAll(dir, 0o755))
	log := dir + "/upgrade-0.49.0.log"
	switch {
	case c.UnderFile:
		detachTestMust(t, os.WriteFile(dir+"/f", nil, 0o644))
		log = dir + "/f/sub/upgrade-0.49.0.log"
	case c.NewDir:
		log = dir + "/new/.swarm/upgrade-0.49.0.log"
	case c.Pre != nil:
		detachTestMust(t, os.WriteFile(log, []byte(*c.Pre), 0o644))
	}
	holder := detachTestPid
	if c.HoldOther {
		holder = detachTestOther
	}
	pidFile := dir + "/upgrade.pid"
	detachTestMust(t, os.WriteFile(pidFile, []byte(strconv.Itoa(holder)+" - "+log+"\n"), 0o644))
	f := &detachFake{t: t, c: c, log: log}
	var out bytes.Buffer
	code, err := Detach(f.deps(pidFile, &out), log, detachTestEpic)
	fill := strings.NewReplacer("{pid}", strconv.Itoa(detachTestPid), "{dir}", dir)
	if got, want := out.String(), fill.Replace(c.Want.Stdout); got != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, want)
	}
	if code != c.Want.Exit {
		t.Errorf("exit %d, want %d", code, c.Want.Exit)
	}
	if got := detachTestErr(err); got != fill.Replace(c.Want.Die) {
		t.Errorf("die %q, want %q", got, fill.Replace(c.Want.Die))
	}
	if f.tick != c.Want.Sleeps {
		t.Errorf("%d sleeps, want %d", f.tick, c.Want.Sleeps)
	}
	if !c.UnderFile && (f.epic != detachTestEpic || f.start != log) {
		t.Errorf("the worker started for %q with log %q, want %q and %q", f.epic, f.start, detachTestEpic, log)
	}
}

// TestDetachStartFails: a worker that cannot start is the start's die, and nothing is read or printed.
func TestDetachStartFails(t *testing.T) {
	f := &detachFake{t: t, c: detachTestCase{HoldAt: 0, EndAt: -1}}
	var out bytes.Buffer
	d := f.deps(t.TempDir()+"/upgrade.pid", &out)
	d.Start = func(string, string, string) (int, error) {
		return 0, errors.New("upgrade: bash /x/bin/swarm.sh: no bash")
	}
	code, err := Detach(d, t.TempDir()+"/upgrade.log", "")
	if code != 1 || detachTestErr(err) != "upgrade: bash /x/bin/swarm.sh: no bash" || out.Len() != 0 || f.tick != 0 {
		t.Errorf("exit %d, die %v, stdout %q, %d sleeps; want 1, the start's error, nothing and 0", code, err, out.String(), f.tick)
	}
}

// detachTestRounds is the worker TestDetachRunsInRoot starts: it waits for the file $1, which the test
// makes once it has removed the caller's folder, then runs two rounds, each writing the folder it runs
// in and its read of the state file under the project's root, by the relative path a conductor's state
// read takes.
const detachTestRounds = `until [ -e "$1" ]; do sleep 0.05; done
for n in 1 2; do printf 'round %s cwd [%s] state [%s]\n' "$n" "$(pwd -P)" "$(cat .swarm/state)"; done
`

// TestDetachRunsInRoot: a worker started from a folder that is removed before its first round runs its
// rounds in the project's root (Root), and its state reads answer. With the caller's folder kept, the
// rounds run in a removed folder and this goes red.
func TestDetachRunsInRoot(t *testing.T) {
	tmp := t.TempDir()
	root, caller, goFile := filepath.Join(tmp, "root"), filepath.Join(tmp, "caller"), filepath.Join(tmp, "go")
	detachTestMust(t, os.MkdirAll(filepath.Join(root, ".swarm"), 0o755))
	detachTestMust(t, os.MkdirAll(caller, 0o755))
	detachTestMust(t, os.WriteFile(filepath.Join(root, ".swarm", "state"), []byte("idle\n"), 0o644))
	t.Chdir(caller)
	log := filepath.Join(root, ".swarm", "upgrade-0.49.0.log")
	f := &detachFake{t: t, c: detachTestCase{HoldAt: -1, EndAt: -1}, log: log}
	var out bytes.Buffer
	d := f.deps(filepath.Join(root, ".swarm", "upgrade.pid"), &out)
	d.Root = root
	ended, rc := make(chan struct{}), 0
	d.Start = func(_, log, dir string) (int, error) {
		file, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return 0, err
		}
		defer func() { _ = file.Close() }()
		cmd := exec.Command("sh", "-c", detachTestRounds, "sh", goFile)
		cmd.Dir, cmd.Stdout, cmd.Stderr = dir, file, file
		if err := cmd.Start(); err != nil {
			return 0, err
		}
		go func() { _ = cmd.Wait(); rc = cmd.ProcessState.ExitCode(); close(ended) }()
		detachTestMust(t, os.RemoveAll(caller))
		detachTestMust(t, os.WriteFile(goFile, nil, 0o644))
		return cmd.Process.Pid, nil
	}
	d.Exited = func(int) (int, bool) {
		select {
		case <-ended:
			return rc, true
		default:
			return 0, false
		}
	}
	d.Sleep = time.Sleep
	code, err := Detach(d, log, "")
	rootReal, rerr := filepath.EvalSymlinks(root)
	detachTestMust(t, rerr)
	want := "round 1 cwd [" + rootReal + "] state [idle]\nround 2 cwd [" + rootReal + "] state [idle]\n"
	if code != 0 || err != nil || out.String() != want {
		t.Errorf("exit %d, die %v, stdout %q; want 0, none and %q", code, err, out.String(), want)
	}
}

// TestDetachNeedsRoot: a Detach given no Root dies and starts nothing, so a wiring that leaves Root
// unset never runs the worker in the caller's folder.
func TestDetachNeedsRoot(t *testing.T) {
	f := &detachFake{t: t, c: detachTestCase{HoldAt: 0, EndAt: -1}}
	var out bytes.Buffer
	d := f.deps(t.TempDir()+"/upgrade.pid", &out)
	d.Root = ""
	started := false
	d.Start = func(string, string, string) (int, error) { started = true; return detachTestPid, nil }
	code, err := Detach(d, t.TempDir()+"/upgrade.log", "")
	if code != 1 || detachTestErr(err) != detachDieRoot || started || out.Len() != 0 {
		t.Errorf("exit %d, die %v, started %t, stdout %q; want 1, %q, false and nothing", code, err, started, out.String(), detachDieRoot)
	}
}

func detachTestErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func detachTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
