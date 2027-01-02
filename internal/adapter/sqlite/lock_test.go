package sqlite

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// lockChildVar makes TestLockChild a second process: it holds what the process does, a space and its project.
const lockChildVar = "STORE_LOCK_CHILD"

// What a second process does. Each says a word, then waits for the test's turn before it goes on.
const (
	lockAlone  = "alone"  // takes the store's lock alone, says lockHeld, and frees it
	lockWriter = "writer" // connects, says lockHeld, writes a row, says lockWrote, and commits
	lockWrites = "writes" // takes SQLite's own lock as a write has it, with no lock of the store, and says lockHeld
	lockReads  = "reads"  // the same with the lock a read has
)

// The words a second process says.
const (
	lockHeld  = "held"
	lockWrote = "wrote"
)

// lockStatements is the SQL with which a second process takes SQLite's own lock.
var lockStatements = map[string]string{
	lockWrites: "BEGIN EXCLUSIVE",
	lockReads:  "BEGIN; SELECT count(*) FROM rows",
}

// lockOnce is a wait that has passed by the first try, so a call with it waits for nothing.
const lockOnce = time.Nanosecond

// lockProcess is a second process, TestLockChild.
type lockProcess struct {
	t     *testing.T
	cmd   *exec.Cmd
	turns io.WriteCloser
	words *bufio.Scanner
}

// lockStart starts a second process that does what on r's project, and waits until it says lockHeld.
func lockStart(t *testing.T, r Record, what string) *lockProcess {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), fileBound)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLockChild$")
	cmd.Env = append(os.Environ(), lockChildVar+"="+what+" "+r.Project)
	cmd.Stderr = os.Stderr
	turns, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	words, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &lockProcess{t, cmd, turns, bufio.NewScanner(words)}
	p.says(lockHeld)
	return p
}

// says waits for the process's next word, which must be want.
func (p *lockProcess) says(want string) {
	p.t.Helper()
	if p.words.Scan(); p.words.Text() != want {
		p.t.Fatalf("the second process says %q (%v), want %q", p.words.Text(), p.words.Err(), want)
	}
}

// turn lets the process go on to its next word.
func (p *lockProcess) turn() {
	p.t.Helper()
	if _, err := io.WriteString(p.turns, "\n"); err != nil {
		p.t.Fatal(err)
	}
}

// end lets the process go on to its end, which must be a good one.
func (p *lockProcess) end() {
	p.t.Helper()
	if err := errors.Join(p.turns.Close(), p.cmd.Wait()); err != nil {
		p.t.Errorf("the second process ends with %v", err)
	}
}

// TestLockChild is the process lockStart starts, and nothing in any other run.
func TestLockChild(t *testing.T) {
	text := os.Getenv(lockChildVar)
	if text == "" {
		return
	}
	what, project, _ := strings.Cut(text, " ")
	turns := bufio.NewScanner(os.Stdin)
	say := func(word string) {
		fmt.Println(word)
		turns.Scan()
	}
	r := Record{Project: project, Files: store.Files{}}.lockLimited()
	var err error
	switch what {
	case lockAlone:
		var free func()
		if free, err = r.lockTake(syscall.LOCK_EX); err == nil {
			say(lockHeld)
			free()
		}
	case lockWriter:
		err = r.connect(func(conn *sql.Conn) error {
			say(lockHeld)
			if err := r.writeLocked(conn, "BEGIN IMMEDIATE"); err != nil {
				return err
			}
			if _, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES ('child')"); err != nil {
				return err
			}
			say(lockWrote)
			return r.writeLocked(conn, "COMMIT")
		})
	default:
		statement, ok := lockStatements[what]
		if !ok {
			t.Fatalf("%s is %q, which names nothing to do", lockChildVar, text)
		}
		var db *sql.DB
		if db, err = r.open(openWrite); err == nil {
			err = sqliteRun(db, func(conn *sql.Conn) error {
				_, err := conn.ExecContext(context.Background(), statement)
				say(lockHeld)
				return err
			})
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// lockStore is a store that holds the row "old".
func lockStore(t *testing.T) Record {
	t.Helper()
	r := testRecord(t, "p")
	if err := testAdd(r, "old", nil); err != nil {
		t.Fatal(err)
	}
	return r
}

// lockWant fails unless the store holds want and no other row.
func lockWant(t *testing.T, r Record, want ...string) {
	t.Helper()
	if got := testRows(t, r); !slices.Equal(got, want) {
		t.Errorf("the store holds %q, want %q", got, want)
	}
}

// lockTakeOnce tries once to take r's lock as how says, and frees it again.
func lockTakeOnce(r Record, how int) error {
	r.Wait = lockOnce
	free, err := r.lockTake(how)
	if err == nil {
		free()
	}
	return err
}

// If a write went on while another process holds the lock alone, or did not go on once it is free, this goes red.
func TestLockHeldAloneHoldsAWriteBack(t *testing.T) {
	r := lockStore(t)
	holder := lockStart(t, r, lockAlone)
	var freed atomic.Bool
	wrote := make(chan error, 1)
	go func() {
		wrote <- r.write(func(conn *sql.Conn) error {
			if !freed.Load() {
				return errors.New("the write ran while the lock was held alone")
			}
			_, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES ('new')")
			return err
		})
	}()
	time.Sleep(200 * time.Millisecond) // long enough for a write that takes no lock to run
	freed.Store(true)
	holder.end()
	if err := <-wrote; err != nil {
		t.Errorf("the write gives %v, want no error", err)
	}
	lockWant(t, r, "old", "new")
	info, err := os.Stat(filepath.Join(r.Project, lockFile))
	if err != nil || info.Mode() != 0o600 {
		t.Errorf("the lock file: %v, %v; want it there at 0600", info, err)
	}
}

// If a write that the lock was not free for in time stored its row, or gave another error, this goes red.
func TestLockHeldAlonePastTheWait(t *testing.T) {
	r := lockStore(t)
	holder := lockStart(t, r, lockAlone)
	late := r
	late.Wait = 50 * time.Millisecond
	want := iface.ErrRecordBusy.Error() + ": waited 50ms for the lock"
	if err := testAdd(late, "new", nil); !errors.Is(err, iface.ErrRecordBusy) || err.Error() != want {
		t.Errorf("the write gives %v, want %s", err, want)
	}
	lockWant(t, r, "old")
	holder.end()
}

// If one write kept another from holding the lock too, or if the lock could be taken alone while a write
// is under way, this goes red.
func TestLockIsSharedByWrites(t *testing.T) {
	r := lockStore(t)
	writers := []*lockProcess{lockStart(t, r, lockWriter), lockStart(t, r, lockWriter)}
	for _, w := range writers {
		w.turn()
		w.says(lockWrote)
		if err := lockTakeOnce(r, syscall.LOCK_EX); !errors.Is(err, iface.ErrRecordBusy) {
			t.Errorf("the lock taken alone during a write gives %v, want ErrRecordBusy", err)
		}
		w.end()
	}
	lockWant(t, r, "old", "child", "child")
	if err := lockTakeOnce(r, syscall.LOCK_EX); err != nil {
		t.Errorf("the lock taken alone once both writes have ended gives %v", err)
	}
}

// If the lock outlived the process that held it, this goes red.
func TestLockOfAKilledProcess(t *testing.T) {
	r := lockStore(t)
	holder := lockStart(t, r, lockAlone)
	r.Wait = lockOnce
	if err := testAdd(r, "early", nil); !errors.Is(err, iface.ErrRecordBusy) {
		t.Fatalf("a write while the lock is held gives %v, want ErrRecordBusy", err)
	}
	if err := holder.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := holder.cmd.Wait(); err == nil {
		t.Fatal("the holder ended by itself, want it killed")
	}
	if err := testAdd(r, "new", nil); err != nil {
		t.Errorf("the write after the holder was killed gives %v, want no error at the first try", err)
	}
	lockWant(t, r, "old", "new")
}

// If the waits of one write had a limit each, and not one for them all, this goes red.
func TestLockWaitsShareOneLimit(t *testing.T) {
	const wait, held, most = time.Second, 800 * time.Millisecond, 1500 * time.Millisecond
	for name, what := range map[string]string{"at BEGIN": lockWrites, "at COMMIT": lockReads} {
		t.Run(name, func(t *testing.T) {
			r := lockStore(t)
			other := lockStart(t, r, what)
			holder := lockStart(t, r, lockAlone)
			late := r
			late.Wait = wait
			start := time.Now()
			wrote := make(chan error, 1)
			go func() { wrote <- testAdd(late, "new", nil) }()
			time.Sleep(held)
			holder.end()
			err := <-wrote
			if took := time.Since(start); took < wait-lockPoll || took > most {
				t.Errorf("the write took %s, want its limit of %s and less than %s", took, wait, most)
			}
			if !errors.Is(err, iface.ErrRecordBusy) {
				t.Errorf("the write gives %v, want ErrRecordBusy", err)
			}
			other.end()
			lockWant(t, r, "old")
		})
	}
}

// If a read made the lock file, or a write made it in the project that SWARM_FORBID_PROJECT names, this goes red.
func TestLockFileIsAWritesAlone(t *testing.T) {
	r := lockStore(t)
	path := filepath.Join(r.Project, lockFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	lockWant(t, r, "old")
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after a read the lock file gives %v, want none", err)
	}
	t.Setenv(fileForbidVar, r.Project)
	if err := testAdd(r, "new", nil); err == nil || !strings.Contains(err.Error(), fileForbidVar) {
		t.Errorf("the write gives %v, want an error that names %s", err, fileForbidVar)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after a write in the forbidden project the lock file gives %v, want none", err)
	}
}
