package sqlite

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	copyBatch  = 10                   // how many rows each of the child's transactions stores
	copyHalf   = "half a write"       // the child says it once half of a transaction's rows are in the store's file
	copyStored = "stored "            // starts the line on which the child says how many rows it has stored
	copyPause  = 2 * time.Millisecond // between two of a transaction's rows
	copyPage   = 4096                 // SQLite's page size

	// copyIndex is a second step. Each row of random text then changes old pages of the file as well, so its
	// bytes are torn while a write is open.
	copyIndex  = "CREATE INDEX by_v ON rows (v);"
	copyNumber = 2 // the number the tables are at with it
)

// copyRows stores n rows in one write, each of random text. SQLite keeps few of the changed pages in
// memory, so the store's file is half-written while the write is open. after runs once the row i is in.
func copyRows(r Record, n int, after func(i int)) error {
	return r.write(func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(context.Background(), "PRAGMA cache_size = 1"); err != nil {
			return err
		}
		for i := range n {
			if _, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES (hex(randomblob(700)))"); err != nil {
				return err
			}
			after(i)
		}
		return nil
	})
}

// copyTestStore is a store that holds n of copyRows' rows, its tables at copyNumber.
func copyTestStore(t *testing.T, n int) Record {
	t.Helper()
	r := testRecord(t, "p")
	r.steps = writeTestSteps(1, copyIndex)
	if err := copyRows(r, n, func(int) {}); err != nil {
		t.Fatal(err)
	}
	return r
}

// copyState is what SQLite's own check says of the store at path, how many rows it holds and the number its
// tables are at, read on a connection of its own.
func copyState(t *testing.T, path string) (check string, rows, number int) {
	t.Helper()
	db, err := sql.Open(driverName, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := sqliteRun(db, func(conn *sql.Conn) error {
		return conn.QueryRowContext(context.Background(),
			"SELECT (SELECT group_concat(integrity_check) FROM pragma_integrity_check), (SELECT count(*) FROM rows), (SELECT user_version FROM pragma_user_version)").
			Scan(&check, &rows, &number)
	}); err != nil {
		t.Errorf("%s does not open: %v", filepath.Base(path), err)
	}
	return check, rows, number
}

// copyLeft fails when dir holds a file.
func copyLeft(t *testing.T, dir string) {
	t.Helper()
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("the copy left %v (%v), want no file", left, err)
	}
}

// copyChildStores stores copyBatch rows over and over until its stdin ends. It says when each write is half
// done, and after it how many rows it has stored.
func copyChildStores(t *testing.T, r Record) {
	t.Helper()
	stop := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(stop)
	}()
	for stored := copyBatch; ; stored += copyBatch {
		if err := copyRows(r, copyBatch, func(i int) {
			if i == copyBatch/2 {
				fmt.Println(copyHalf)
			}
			time.Sleep(copyPause)
		}); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%s%d\n", copyStored, stored)
		select {
		case <-stop:
			return
		case <-time.After(copyBatch * copyPause): // lets a copy have its turn
		}
	}
}

// If a copy taken while another process writes were torn, held half a write or lost the number the tables are
// at, or made that process's write fail or lose a row, this goes red.
func TestCopyToWhileAnotherProcessWrites(t *testing.T) {
	if project := os.Getenv(fileChildVar); project != "" {
		r := testRecord(t, "p")
		r.Project, r.Wait, r.steps = project, fileBound, writeTestSteps(1, copyIndex)
		copyChildStores(t, r)
		return
	}
	r := testRecord(t, "p")
	r.Wait = fileBound
	child := fileChild(t, r)
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	lines, stored := bufio.NewScanner(stdout), 0
	next := func() bool {
		if !lines.Scan() {
			return false
		}
		_, _ = fmt.Sscanf(lines.Text(), copyStored+"%d", &stored)
		return true
	}
	seen := 0
	wrote := func() { // waits until the child has written since the last copy, and is halfway through a write
		for stored <= seen || lines.Text() != copyHalf {
			if !next() {
				t.Fatalf("the child ended early: %v", child.Wait())
			}
		}
	}
	wrote()
	for i := range 3 {
		path := filepath.Join(t.TempDir(), "copy.db")
		if there, err := r.CopyTo(path); !there || err != nil {
			t.Fatalf("copy %d: CopyTo gives %v, %v; want true and no error", i, there, err)
		}
		check, rows, number := copyState(t, path)
		if check != "ok" || rows == 0 || rows%copyBatch != 0 || number != copyNumber {
			t.Errorf("copy %d: the check says %q, with %d rows and the tables at %d; want ok, a multiple of %d and %d", i, check, rows, number, copyBatch, copyNumber)
		}
		seen = rows
		wrote()
	}
	if err := stdin.Close(); err != nil {
		t.Error(err)
	}
	for next() {
	}
	if err := child.Wait(); err != nil {
		t.Errorf("the child: %v", err)
	}
	if check, rows, _ := copyState(t, r.filePath()); check != "ok" || rows != stored || rows <= seen {
		t.Errorf("the store: the check says %q, with %d rows; want ok and the %d the child stored, more than the last copy's %d", check, rows, stored, seen)
	}
}

// If others could read a copy, which SQLite itself makes at 0644 or wider, this goes red.
func TestCopyToIsPrivate(t *testing.T) {
	project := os.Getenv(fileChildVar)
	if project == "" {
		out, err := fileChild(t, copyTestStore(t, 1)).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Errorf("the process with umask 0: %v\n%s", err, out)
		}
		return
	}
	syscall.Umask(0)
	path := filepath.Join(t.TempDir(), "a b?mode=memory#c%41.db")
	if there, err := (Record{Project: project, Files: store.Files{}}).CopyTo(path); !there || err != nil {
		t.Fatalf("CopyTo gives %v, %v; want true and no error", there, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode() != fileMode || info.Size() == 0 {
		t.Errorf("the copy is %v (%v), want a file with rows at 0600", info, err)
	}
}

// If a project with no store gave an error, or a file at the path, this goes red.
func TestCopyToNoStore(t *testing.T) {
	dir := t.TempDir()
	if there, err := testRecord(t, "p").CopyTo(filepath.Join(dir, "copy.db")); there || err != nil {
		t.Errorf("CopyTo gives %v, %v; want false and no error", there, err)
	}
	copyLeft(t, dir)
}

// If a store with any one page overwritten were copied with no error, or its copy stayed, this goes red.
// SQLite itself copies some such pages and says nothing.
func TestCopyToOfADamagedStore(t *testing.T) {
	r := copyTestStore(t, 5)
	sound := []byte(fileBytes(t, r)[filepath.Base(File)])
	dir := t.TempDir()
	for page := range len(sound) / copyPage {
		damaged := slices.Clone(sound)
		copy(damaged[page*copyPage:], bytes.Repeat([]byte{0xff}, copyPage))
		if err := os.WriteFile(r.filePath(), damaged, fileMode); err != nil {
			t.Fatal(err)
		}
		if there, err := r.CopyTo(filepath.Join(dir, "copy.db")); !there || !errors.Is(err, iface.ErrRecordUnread) {
			t.Errorf("page %d: CopyTo gives %v, %v; want true and ErrRecordUnread", page+1, there, err)
		}
		copyLeft(t, dir)
	}
}

// copyOwnError checks that a copy of r's store to path fails with an error that names path and does not say
// the store cannot be read.
func copyOwnError(t *testing.T, r Record, path string) {
	t.Helper()
	if _, err := r.CopyTo(path); err == nil || errors.Is(err, iface.ErrRecordUnread) || !strings.Contains(err.Error(), path) {
		t.Errorf("CopyTo gives %v, want an error that names %s and is no ErrRecordUnread", err, path)
	}
}

// If a copy that could not be made read as a store that cannot be read, or wrote over or removed a file that
// was at the path, this goes red.
func TestCopyToAPathItCannotMake(t *testing.T) {
	r := copyTestStore(t, 1)
	taken := filepath.Join(t.TempDir(), "taken.db")
	if err := os.WriteFile(taken, []byte("another's"), 0o600); err != nil {
		t.Fatal(err)
	}
	copyOwnError(t, r, taken)
	if data, err := os.ReadFile(taken); string(data) != "another's" {
		t.Errorf("the file at the path holds %q (%v), want what it held", data, err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder whatever its mode")
	}
	dir := t.TempDir()
	fileChmod(t, dir, fs.FileMode(0o500))
	copyOwnError(t, r, filepath.Join(dir, "copy.db"))
	copyLeft(t, dir)
}

// If a copy that SQLite could not write to its end, here past the process's limit on a file's size, read as a
// store that cannot be read or stayed, this goes red.
func TestCopyToThatCannotBeWritten(t *testing.T) {
	project := os.Getenv(fileChildVar)
	if project == "" {
		out, err := fileChild(t, copyTestStore(t, 20)).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Errorf("the process with a limit on a file's size: %v\n%s", err, out)
		}
		return
	}
	signal.Ignore(syscall.SIGXFSZ)
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	limit.Cur = 2 * copyPage
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	copyOwnError(t, Record{Project: project, Files: store.Files{}}, filepath.Join(dir, "copy.db"))
	copyLeft(t, dir)
}
