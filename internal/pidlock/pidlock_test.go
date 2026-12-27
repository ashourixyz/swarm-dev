package pidlock

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// pidlockTestPid is this run's pid in every test, and pidlockTestEarlier and pidlockTestNewer the
	// pids of two other wait --lead runs.
	pidlockTestPid     = 7777
	pidlockTestEarlier = 4242
	pidlockTestNewer   = 5151
	// pidlockTestFile is the lock's pid file, under a folder the take makes.
	pidlockTestFile = "/p/.swarm/lead/pid"
	// pidlockTestTmp is the temp file a take by pidlockTestPid writes beside it.
	pidlockTestTmp = pidlockTestFile + ".7777"
	// pidlockTestLeadCmd and pidlockTestUpgradeCmd are command lines each holder names.
	pidlockTestLeadCmd    = "bash /x/bin/swarm.sh wait --lead"
	pidlockTestUpgradeCmd = "bash /x/bin/swarm.sh upgrade --foreground"
)

// pidlockFakeFile is one file of the fake store: a hard link is a second name for the same value.
type pidlockFakeFile struct {
	data []byte
	ino  uint64
}

// pidlockFake is the fake store, process table, signals and clock. Each method the lock does not
// call is iface.Store's nil one, so a call of it panics.
type pidlockFake struct {
	iface.Store
	files      map[string]*pidlockFakeFile
	dirs       map[string]bool
	inos       uint64
	unwritable map[string]bool // folders a file cannot be written in
	failRemove map[string]int  // how many more removals of a path fail
	makeDirs   []string        // each MakeDir's path, in order
	onMakeDir  func(path string)
	moves      []string // each MoveNew that linked, as "old -> new"
	writes     []string // each WriteFile's path
	procs      map[int]string
	cutReads   map[int]bool // pids whose command read fails, as a ps cut at its bound
	usr1, kill []int
	killAt     []time.Duration // the fake time at each KILL
	onSleep    func(n int)
	sleeps     int
	now        time.Duration
	stderr     bytes.Buffer
}

func pidlockTestFake() *pidlockFake {
	return &pidlockFake{
		files: map[string]*pidlockFakeFile{}, dirs: map[string]bool{"/": true}, unwritable: map[string]bool{},
		failRemove: map[string]int{}, procs: map[int]string{}, cutReads: map[int]bool{},
	}
}

func (f *pidlockFake) deps() Deps {
	return Deps{
		Store: f, MoveNew: f.moveNew, Command: f.command, Sleep: f.sleep, Stderr: &f.stderr, Pid: pidlockTestPid,
		Usr1: func(pid int) error { f.usr1 = append(f.usr1, pid); return nil },
		Kill: func(pid int) error { f.kill = append(f.kill, pid); f.killAt = append(f.killAt, f.now); return nil },
	}
}

// plant makes path hold text, as another run left it.
func (f *pidlockFake) plant(path, text string) {
	f.inos++
	f.files[path] = &pidlockFakeFile{data: []byte(text), ino: f.inos}
}

// text is path's bytes, and false for no file.
func (f *pidlockFake) text(path string) (string, bool) {
	file, ok := f.files[path]
	if !ok {
		return "", false
	}
	return string(file.data), true
}

func (f *pidlockFake) there(path string) bool {
	_, ok := f.files[path]
	return ok || f.dirs[path]
}

func (f *pidlockFake) MkdirAll(path string) error {
	for p := path; !f.dirs[p]; p = filepath.Dir(p) {
		f.dirs[p] = true
	}
	return nil
}

func (f *pidlockFake) WriteFile(path string, data []byte) error {
	f.writes = append(f.writes, path)
	if f.unwritable[filepath.Dir(path)] {
		return &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
	}
	f.plant(path, string(data))
	return nil
}

func (f *pidlockFake) Stat(path string) (fs.FileInfo, error) {
	if !f.there(path) {
		return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}
	return nil, nil
}

func (f *pidlockFake) ReadFile(path string) ([]byte, error) {
	text, ok := f.text(path)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return []byte(text), nil
}

func (f *pidlockFake) Remove(path string) error {
	if f.failRemove[path] > 0 {
		f.failRemove[path]--
		return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrPermission}
	}
	if _, ok := f.files[path]; !ok {
		return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrNotExist}
	}
	delete(f.files, path)
	return nil
}

func (f *pidlockFake) MakeDir(path string) error {
	f.makeDirs = append(f.makeDirs, path)
	if f.onMakeDir != nil {
		f.onMakeDir(path)
	}
	if f.there(path) {
		return &fs.PathError{Op: "mkdir", Path: path, Err: fs.ErrExist}
	}
	f.dirs[path] = true
	return nil
}

func (f *pidlockFake) RemoveDir(path string) error {
	delete(f.dirs, path)
	return nil
}

func (f *pidlockFake) Inode(path string) (uint64, error) {
	file, ok := f.files[path]
	if !ok {
		return 0, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}
	return file.ino, nil
}

// moveNew is store.Files' MoveNew over the fake: a link refused over anything, then the removal of
// oldpath, whose error comes back with the link kept.
func (f *pidlockFake) moveNew(oldpath, newpath string) error {
	if f.there(newpath) {
		return &fs.PathError{Op: "link", Path: newpath, Err: fs.ErrExist}
	}
	file, ok := f.files[oldpath]
	if !ok {
		return &fs.PathError{Op: "link", Path: oldpath, Err: fs.ErrNotExist}
	}
	f.files[newpath] = file
	f.moves = append(f.moves, oldpath+" -> "+newpath)
	return f.Remove(oldpath)
}

// command is the process read: none for a pid with no process, and for a cut read what ps printed
// before its bound, with the error.
func (f *pidlockFake) command(pid int) (string, error) {
	cmd, ok := f.procs[pid]
	if !ok {
		return "", nil // ps lists no such pid
	}
	if f.cutReads[pid] {
		return cmd, errors.New("ps: cut at its bound")
	}
	return cmd, nil
}

func (f *pidlockFake) sleep(d time.Duration) {
	f.now += d
	f.sleeps++
	if f.onSleep != nil {
		f.onSleep(f.sleeps)
	}
}

// pidlockTestHolds fails the test unless path holds want, and the temp file is gone.
func pidlockTestHolds(t *testing.T, f *pidlockFake, path, want string) {
	t.Helper()
	if got, ok := f.text(path); !ok || got != want {
		t.Errorf("%s holds %q (there: %v), want %q", path, got, ok, want)
	}
	if f.there(pidlockTestTmp) {
		t.Errorf("the temp file %s is still there", pidlockTestTmp)
	}
}

// If Take wrote the pid file in place, or left its temp file, a reader could see a half-written line
// and the folder would fill with temp files: this goes red.
func TestTakeLinksTheLineIntoAFreeLock(t *testing.T) {
	f := pidlockTestFake()
	held, err := Take(f.deps(), pidlockTestFile, "7777 - /p/.swarm/upgrade.log", UpgradeHolder)
	if held || err != nil {
		t.Fatalf("Take of a free lock = held %v, %v; want taken", held, err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "7777 - /p/.swarm/upgrade.log\n")
	if want := []string{pidlockTestTmp + " -> " + pidlockTestFile}; !slices.Equal(f.moves, want) {
		t.Errorf("moves = %q, want %q", f.moves, want)
	}
	if want := []string{pidlockTestTmp}; !slices.Equal(f.writes, want) {
		t.Errorf("writes = %q, want only the temp file %q", f.writes, want)
	}
}

// If Take reclaimed a file whose holder runs, two wait --lead runs would both think they lead: this
// goes red.
func TestTakeReportsHeldAndLeavesALiveHoldersFile(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "4242\n")
	f.procs[pidlockTestEarlier] = pidlockTestLeadCmd
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	if !held || err != nil {
		t.Fatalf("Take over a live lead holder = held %v, %v; want held", held, err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "4242\n")
	if len(f.makeDirs) != 0 {
		t.Errorf("Take made %q, want no reclaim while the holder runs", f.makeDirs)
	}
}

// If Take left a dead holder's file, or the reclaim folder, no later run could take the lock: this
// goes red.
func TestTakeReclaimsADeadHoldersFile(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "999\n")
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	if held || err != nil {
		t.Fatalf("Take over a dead holder = held %v, %v; want taken", held, err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "7777\n")
	if f.there(pidlockTestFile + ".reclaim") {
		t.Error("the reclaim folder is still there")
	}
}

// If the reclaim removed the file without checking it still holds what was read before its holder
// was found dead, it would remove a newer run's file, linked in between, and both runs would lead:
// this goes red.
func TestTakeLeavesAFileAnotherRunRelinkedBeforeTheReclaim(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "999\n")
	f.onMakeDir = func(string) {
		if f.procs[pidlockTestNewer] == "" { // the newer run reclaims and links its own first, once
			f.procs[pidlockTestNewer] = pidlockTestLeadCmd
			f.plant(pidlockTestFile, "5151\n")
		}
	}
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	if !held || err != nil {
		t.Fatalf("Take after another run relinked = held %v, %v; want held", held, err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "5151\n")
}

// If a held reclaim folder made Take wait for ever, report held, or keep its temp file, a killed
// reclaimer would hang every later run or hide behind a lock that nobody holds: this goes red.
func TestTakeGivesUpOnAHeldReclaimFolderAfter50Tries(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "999\n")
	f.dirs[pidlockTestFile+".reclaim"] = true
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	want := "/p/.swarm/lead/pid.reclaim stays; remove it if nothing holds /p/.swarm/lead/pid"
	if held || err == nil || err.Error() != want {
		t.Fatalf("Take with the reclaim folder held = held %v, %v; want the error %q", held, err, want)
	}
	if len(f.makeDirs) != 50 || f.sleeps != 49 || f.now != 4900*time.Millisecond {
		t.Errorf("%d reclaim tries, %d sleeps, %v slept; want 50 tries, 49 sleeps of 0.1 s", len(f.makeDirs), f.sleeps, f.now)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "999\n")
}

// If a folder Take cannot write in read as held, upgrade's callers would print that an upgrade runs
// and exit 0 where nothing runs: this goes red.
func TestTakeInAnUnwritableFolderIsAnErrorNotHeld(t *testing.T) {
	f := pidlockTestFake()
	f.dirs["/p/.swarm/lead"] = true
	f.unwritable["/p/.swarm/lead"] = true
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	if want := "cannot write " + pidlockTestTmp; held || err == nil || err.Error() != want {
		t.Fatalf("Take in an unwritable folder = held %v, %v; want the error %q", held, err, want)
	}
	if f.there(pidlockTestFile) || f.there(pidlockTestTmp) {
		t.Error("Take left a file in the unwritable folder")
	}
}

// If Take read a link that went through, with only the temp name's removal failed, as a failed link,
// it would find its own line in the pid file and give held, or give the removal's error: this goes red.
func TestTakeCountsALinkWhoseTempRemovalFailedAsTaken(t *testing.T) {
	f := pidlockTestFake()
	f.procs[pidlockTestPid] = pidlockTestLeadCmd // this run: its own line would read as a live holder
	f.failRemove[pidlockTestTmp] = 1
	held, err := Take(f.deps(), pidlockTestFile, "7777", holdersLeadTake)
	if held || err != nil {
		t.Fatalf("Take whose temp removal failed = held %v, %v; want taken", held, err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "7777\n")
}

// If a process read that failed, such as one cut at its bound, read as no upgrade, a second upgrade
// would take a live one's pid file, and two would move the same agents: this goes red. Take gives the
// read's error, never held or taken, and leaves the file, with no temp file and no reclaim.
func TestTakeRefusesWhenTheUpgradeHoldersReadFails(t *testing.T) {
	f := pidlockTestFake()
	const holds = "4242 - /p/.swarm/upgrade.log\n"
	f.procs[pidlockTestEarlier] = pidlockTestUpgradeCmd
	f.cutReads[pidlockTestEarlier] = true
	f.plant(pidlockTestFile, holds)
	held, err := Take(f.deps(), pidlockTestFile, "7777 - /p/.swarm/upgrade.log", UpgradeHolder)
	want := "upgrade: ps could not say whether pid 4242 in " + pidlockTestFile + " still runs an upgrade (ps: cut at its bound), " +
		"so nothing was started: run it again, or remove that file if none runs"
	if held || err == nil || err.Error() != want {
		t.Errorf("Take with the holder's read cut = held %v, %v; want the error %q", held, err, want)
	}
	pidlockTestHolds(t, f, pidlockTestFile, holds)
	if len(f.makeDirs) != 0 {
		t.Errorf("Take made %q, want no reclaim", f.makeDirs)
	}
}

// If a process read that failed, such as one cut at its bound, named a wait --lead, a hung ps would keep
// the lead's lock held for ever; if UpgradeHolder gave no error for it, upgrade could not refuse: this
// goes red.
func TestAFailedProcessReadNamesNoHolder(t *testing.T) {
	f := pidlockTestFake()
	f.procs[pidlockTestEarlier] = pidlockTestUpgradeCmd + " " + pidlockTestLeadCmd
	f.cutReads[pidlockTestEarlier] = true
	f.plant(pidlockTestFile, "4242 - /p/.swarm/upgrade.log\n")
	if got, err := UpgradeHolder(f.deps(), pidlockTestFile); got != "" || err == nil {
		t.Errorf("UpgradeHolder with the read cut = %q, %v; want none and an error", got, err)
	}
	f.plant(pidlockTestFile, "4242\n")
	if got := LeadHolder(f.deps(), pidlockTestFile); got != "" {
		t.Errorf("LeadHolder with the read cut = %q, want none", got)
	}
	f.cutReads[pidlockTestEarlier] = false
	if got := LeadHolder(f.deps(), pidlockTestFile); got != "4242" {
		t.Errorf("LeadHolder with the read whole = %q, want 4242", got)
	}
}

// Each want is what bash 3.2's upgrade_holder printed for the same file, with ps answering an
// upgrade's command line: none where it failed. If UpgradeHolder split the line otherwise, or took a
// line with no newline that read refuses, upgrade would name the wrong run: this goes red.
func TestUpgradeHolderMatchesTheBashLine(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"  4242\t ep  /tmp/a b.log  \n", "ep pid 4242, log /tmp/a b.log"},
		{"4242 - /x.log\nmore\n", "- pid 4242, log /x.log"},
		{"4242\n", " pid 4242, log "},
		{"4242  ep\t\tlog\\n x \n", `ep pid 4242, log log\n x`},
		{"4242 ep", ""},
		{"\n4242 ep x\n", ""},
		{"42a - /x\n", ""},
	} {
		f := pidlockTestFake()
		f.procs[pidlockTestEarlier] = pidlockTestUpgradeCmd
		f.plant(pidlockTestFile, c.file)
		if got, err := UpgradeHolder(f.deps(), pidlockTestFile); got != c.want || err != nil {
			t.Errorf("UpgradeHolder of %q = %q, %v; want %q", c.file, got, err, c.want)
		}
	}
	f := pidlockTestFake()
	f.procs[pidlockTestEarlier] = pidlockTestLeadCmd
	f.plant(pidlockTestFile, "4242 - /x.log\n")
	if got, err := UpgradeHolder(f.deps(), pidlockTestFile); got != "" || err != nil {
		t.Errorf("UpgradeHolder of a pid that runs wait --lead = %q, %v; want none", got, err)
	}
}

// If Lead sent no USR1, waited other than 5 s, or sent KILL to a pid that no longer held the file (it
// may be another run's now), it would stop the wrong run or wait wrong: this goes red.
func TestLeadSignalsTheHolderAndKillsItOnlyWhileTheSamePidHolds(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "4242\n")
	f.procs[pidlockTestEarlier] = pidlockTestLeadCmd // ignores USR1 and KILL
	err := Lead(f.deps(), pidlockTestFile)
	if want := "wait --lead: the earlier run (pid 4242) did not stop"; err == nil || err.Error() != want {
		t.Fatalf("Lead over a holder that never stops = %v, want %q", err, want)
	}
	if want := "swarm: wait --lead: stopping the earlier run (pid 4242); this one watches now\n"; f.stderr.String() != want {
		t.Errorf("stderr = %q, want %q", f.stderr.String(), want)
	}
	if !slices.Equal(f.usr1, []int{pidlockTestEarlier}) || !slices.Equal(f.kill, []int{pidlockTestEarlier}) {
		t.Errorf("USR1 to %v, KILL to %v; want each once to 4242", f.usr1, f.kill)
	}
	if !slices.Equal(f.killAt, []time.Duration{5 * time.Second}) || f.now != 10*time.Second {
		t.Errorf("KILL at %v, gave up at %v; want KILL 5 s after USR1 and the error 5 s later", f.killAt, f.now)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "4242\n")

	f = pidlockTestFake()
	f.plant(pidlockTestFile, "4242\n")
	f.procs[pidlockTestEarlier] = pidlockTestLeadCmd
	f.onSleep = func(n int) {
		if n == 25 { // a newer run takes the file over mid-wait, and ignores signals too
			f.procs[pidlockTestNewer] = pidlockTestLeadCmd
			f.plant(pidlockTestFile, "5151\n")
		}
	}
	if err := Lead(f.deps(), pidlockTestFile); err == nil {
		t.Fatal("Lead while a newer run holds the file = nil, want the did not stop error")
	}
	if len(f.kill) != 0 {
		t.Errorf("KILL to %v, want none once another pid holds the file", f.kill)
	}
}

// If Lead gave up, or did not take the file, once its holder stopped (on USR1, or on KILL after 5 s),
// the newer run would not lead: this goes red.
func TestLeadTakesTheFileOnceTheHolderStops(t *testing.T) {
	for _, onKill := range []bool{false, true} {
		f := pidlockTestFake()
		f.plant(pidlockTestFile, "4242\n")
		f.procs[pidlockTestEarlier] = pidlockTestLeadCmd
		d := f.deps()
		stop := func(int) error { delete(f.procs, pidlockTestEarlier); return nil }
		if onKill {
			d.Kill = stop
		} else {
			d.Usr1 = stop
			d.Kill = func(pid int) error { t.Errorf("KILL to %d after it stopped on USR1", pid); return nil }
		}
		if err := Lead(d, pidlockTestFile); err != nil {
			t.Fatalf("Lead over a holder that stops on KILL %v = %v, want nil", onKill, err)
		}
		pidlockTestHolds(t, f, pidlockTestFile, strconv.Itoa(pidlockTestPid)+"\n")
	}
}

// If Release removed a file naming another pid, an older run's exit would free a newer run's lock:
// this goes red.
func TestReleaseRemovesOnlyThisRunsFile(t *testing.T) {
	f := pidlockTestFake()
	f.plant(pidlockTestFile, "5151\n")
	if err := Release(f.deps(), pidlockTestFile); err != nil {
		t.Fatalf("Release of another run's file = %v, want nil", err)
	}
	pidlockTestHolds(t, f, pidlockTestFile, "5151\n")
	f.plant(pidlockTestFile, "7777\n")
	if err := Release(f.deps(), pidlockTestFile); err != nil || f.there(pidlockTestFile) {
		t.Errorf("Release of this run's file = %v, there %v; want it gone", err, f.there(pidlockTestFile))
	}
}
