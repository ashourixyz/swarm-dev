package sqlite

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// writeChildVar makes TestWriteChild write to a store: it holds a writeChild as JSON.
const writeChildVar = "STORE_WRITE_CHILD"

// writeBound is how long a child process may run.
const writeBound = 2 * time.Minute

// writeChild is what a child process writes: Rows rows, each in a write of its own, named <Name>-<n>. With
// Requests each is a request, and the steps are the binary's.
type writeChild struct {
	Project  string
	Name     string
	Rows     int
	Steps    int
	Wait     time.Duration
	Requests bool
}

// writeTestSteps is a list of n steps. The first makes the tables rows and ran, each later one a table
// t<n>, and each adds its number to ran. The steps after them hold the SQL in more.
func writeTestSteps(n int, more ...string) fstest.MapFS {
	files := fstest.MapFS{stepsDir + "/" + stepsReadme: {}}
	add := func(text string) {
		files[fmt.Sprintf("%s/%03d-step.txt", stepsDir, len(files))] = &fstest.MapFile{Data: []byte(text)}
	}
	for i := 1; i <= n; i++ {
		tables := fmt.Sprintf("CREATE TABLE t%d (v TEXT);", i)
		if i == 1 {
			tables = "CREATE TABLE rows (v TEXT); CREATE TABLE ran (v TEXT);"
		}
		add(fmt.Sprintf("%s\nINSERT INTO ran VALUES ('%d'); -- step %d\n", tables, i, i))
	}
	for _, text := range more {
		add(text)
	}
	return files
}

// writeTestRow writes one row that holds text to the table rows, then returns fail.
func writeTestRow(r Record, text string, fail error) error {
	return r.write(func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES (?)", text); err != nil {
			return err
		}
		return fail
	})
}

// writeTestColumn is the one column query gives, sorted.
func writeTestColumn(t *testing.T, r Record, query string) []string {
	t.Helper()
	var all []string
	if _, err := r.read(func(conn *sql.Conn) error {
		rows, err := conn.QueryContext(context.Background(), query)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return errors.Join(err, rows.Close())
			}
			all = append(all, v)
		}
		return rows.Err()
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(all)
	return all
}

// writeTestState is the number the store's tables are at, the tables, the steps that ran and the rows.
func writeTestState(t *testing.T, r Record) string {
	t.Helper()
	number, _, err := r.Tables()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("number %d, tables %s, ran %s, rows %s", number,
		writeTestColumn(t, r, "SELECT name FROM sqlite_schema"),
		writeTestColumn(t, r, "SELECT v FROM ran"), writeTestColumn(t, r, "SELECT v FROM rows"))
}

// writeTestWant fails unless the store's state is want.
func writeTestWant(t *testing.T, r Record, want string) {
	t.Helper()
	if got := writeTestState(t, r); got != want {
		t.Errorf("the store is at\n     %s\nwant %s", got, want)
	}
}

// writeTestBytes is the store's file.
func writeTestBytes(t *testing.T, r Record) []byte {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(r.Project, File))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// writeTestStore is a store that had one step and then one row, "old", and what its Record prints.
func writeTestStore(t *testing.T) (Record, *bytes.Buffer) {
	t.Helper()
	var notices bytes.Buffer
	r := testRecord(t, "p")
	r.Notices, r.steps = &notices, writeTestSteps(1)
	if err := writeTestRow(r, "old", nil); err != nil {
		t.Fatal(err)
	}
	writeTestWant(t, r, writeTestOld)
	if notices.Len() != 0 {
		t.Errorf("a new store printed %q, want nothing", notices.String())
	}
	return r, &notices
}

// writeTestOld is the state of a writeTestStore.
const writeTestOld = "number 1, tables [ran rows], ran [1], rows [old]"

// writeStart starts a child process that writes as c says once begin is called. end waits for it, and
// gives its exit code and what it printed to stderr.
func writeStart(t *testing.T, c writeChild) (begin func(), end func() (int, string)) {
	t.Helper()
	text, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeBound)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWriteChild$")
	cmd.Env = append(os.Environ(), writeChildVar+"="+string(text))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(stdout)
	if line, err := lines.ReadString('\n'); err != nil {
		t.Fatalf("the child said %q (%v) before it was ready: %s", line, err, stderr.String())
	}
	return func() { _ = stdin.Close() }, func() (int, string) {
		_, _ = io.Copy(io.Discard, lines)
		if err := cmd.Wait(); err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return cmd.ProcessState.ExitCode(), stderr.String()
	}
}

// TestWriteChild is the child process writeStart starts, and nothing in any other run. It says it is
// ready, waits for its stdin to end, and writes. A write that fails goes to stderr, and it exits 1.
func TestWriteChild(t *testing.T) {
	text := os.Getenv(writeChildVar)
	if text == "" {
		return
	}
	var c writeChild
	if err := json.Unmarshal([]byte(text), &c); err != nil {
		t.Fatal(err)
	}
	fmt.Println("ready")
	_, _ = io.Copy(io.Discard, os.Stdin)
	r := Record{Project: c.Project, Files: store.Files{}, Wait: c.Wait, Notices: os.Stderr, Release: testRelease, steps: writeTestSteps(c.Steps)}
	add := func(line string) error { return writeTestRow(r, line, nil) }
	if c.Requests {
		r.steps = nil
		add = func(line string) error { _, err := r.RequestAdd(line, false, time.Now()); return err }
	}
	for i := range c.Rows {
		if err := add(fmt.Sprintf("%s-%02d", c.Name, i)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// If a write skipped the steps past the store's number, ran one twice, or said so on a write that moved
// nothing, or if a read moved the tables, this goes red.
func TestWriteMovesTheTables(t *testing.T) {
	r, notices := writeTestStore(t)
	r.steps = writeTestSteps(3)
	before := writeTestBytes(t, r)
	writeTestWant(t, r, writeTestOld)
	if !bytes.Equal(writeTestBytes(t, r), before) {
		t.Error("a read changed the store's bytes")
	}
	const line = "store: updated the tables of .swarm/store.db from 1 to 3\n"
	for i, want := range []string{"[new0 old]", "[new0 new1 old]"} {
		if err := writeTestRow(r, fmt.Sprintf("new%d", i), nil); err != nil {
			t.Fatal(err)
		}
		writeTestWant(t, r, "number 3, tables [ran rows t2 t3], ran [1 2 3], rows "+want)
		if notices.String() != line {
			t.Errorf("after write %d the notices are %q, want %q", i+1, notices.String(), line)
		}
	}
}

// If the steps ran outside the write's transaction, a list whose second new step fails would leave the
// first one's table: this goes red.
func TestWriteWithAStepThatFails(t *testing.T) {
	r, notices := writeTestStore(t)
	before := writeTestBytes(t, r)
	r.steps = writeTestSteps(2, "CREATE TABLE half (v TEXT); INSERT INTO missing VALUES (1);")
	err := writeTestRow(r, "new", nil)
	if err == nil || !strings.Contains(err.Error(), "steps/003-step.txt") {
		t.Errorf("the write gives %v, want an error that names the step's file", err)
	}
	writeTestWant(t, r, writeTestOld)
	if !bytes.Equal(writeTestBytes(t, r), before) || notices.Len() != 0 {
		t.Errorf("the write changed the store's bytes or printed %q", notices.String())
	}
}

// If a write went on with a store whose number is above its steps, or below 0, or called the second one
// newer, this goes red.
func TestWriteToANumberItDoesNotKnow(t *testing.T) {
	for number, want := range map[int]string{
		2:  ".swarm/store.db was written by a later build of swarm-dev than this one, and this is 0.57.0, which does not write to it. Nothing was stored. Install the latest release: swarm.sh update",
		-1: "the tables of .swarm/store.db are at number -1, and this version knows 0 to 1",
	} {
		r, notices := writeTestStore(t)
		if err := r.write(func(conn *sql.Conn) error {
			_, err := conn.ExecContext(context.Background(), fmt.Sprintf("PRAGMA user_version = %d", number))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		before := writeTestBytes(t, r)
		if err := writeTestRow(r, "new", nil); err == nil || err.Error() != want {
			t.Errorf("a write to a store at number %d gives %v, want %s", number, err, want)
		}
		if !bytes.Equal(writeTestBytes(t, r), before) || notices.Len() != 0 {
			t.Errorf("a write to a store at number %d changed its bytes or printed %q", number, notices.String())
		}
	}
}

// If a caller's error did not undo the steps its write ran, came back as another error, or left the line
// printed, this goes red.
func TestWriteMovesNothingWhenTheCallerFails(t *testing.T) {
	r, notices := writeTestStore(t)
	before := writeTestBytes(t, r)
	r.steps = writeTestSteps(3)
	fail := errors.New("the caller's own error")
	if err := writeTestRow(r, "new", fail); err != fail {
		t.Errorf("the write gives %v, want the caller's own error, unwrapped", err)
	}
	writeTestWant(t, r, writeTestOld)
	if !bytes.Equal(writeTestBytes(t, r), before) || notices.Len() != 0 {
		t.Errorf("the write changed the store's bytes or printed %q", notices.String())
	}
}

// If a write read the store's number before it held the write lock, two of these would run the same step
// or fail at once on a lock the wait cannot help: this goes red.
func TestWriteFromFourProcesses(t *testing.T) {
	const children, rows = 4, 25
	r := testRecord(t, "p")
	var begins []func()
	var ends []func() (int, string)
	var want []string
	for i := range children {
		name := fmt.Sprintf("p%d", i)
		// The wait is long, so a busy machine fails no write: what the lock protects is the test's point.
		begin, end := writeStart(t, writeChild{Project: r.Project, Name: name, Rows: rows, Steps: 3, Wait: writeBound})
		begins, ends = append(begins, begin), append(ends, end)
		for n := range rows {
			want = append(want, fmt.Sprintf("%s-%02d", name, n))
		}
	}
	for _, begin := range begins {
		begin()
	}
	for i, end := range ends {
		if code, said := end(); code != 0 || said != "" {
			t.Errorf("process %d exits %d and prints %q, want 0 and nothing", i, code, said)
		}
	}
	writeTestWant(t, r, fmt.Sprintf("number 3, tables [ran rows t2 t3], ran [1 2 3], rows %s", want))
}

// If a write took a lock it did not get for one it did, at its BEGIN or at its COMMIT, it would say that
// it stored a row it lost: this goes red.
func TestWriteThatFindsTheLockHeld(t *testing.T) {
	const wait = 50 * time.Millisecond
	for name, hold := range map[string]string{
		"a write under way": "BEGIN IMMEDIATE",
		"a read under way":  "BEGIN; SELECT v FROM rows",
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := writeTestStore(t)
			r.Wait = wait
			if err := r.connect(func(conn *sql.Conn) error {
				if _, err := conn.ExecContext(context.Background(), hold); err != nil {
					return err
				}
				begin, end := writeStart(t, writeChild{Project: r.Project, Name: "new", Rows: 1, Steps: 3, Wait: wait})
				begin()
				want := iface.ErrRecordBusy.Error() + ": waited 50ms for the lock\n"
				if code, said := end(); code != 1 || said != want {
					t.Errorf("the process exits %d and prints %q, want 1 and %q", code, said, want)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			writeTestWant(t, r, writeTestOld)
			if err := writeTestRow(r, "after", nil); err != nil {
				t.Errorf("a write once the lock is free gives %v", err)
			}
		})
	}
}

// If a file in steps/ had a wrong name or number, or SQL that does not run in a write, or if stepsRead let
// one of the lists made up here pass, this goes red.
func TestStepsFiles(t *testing.T) {
	onDisk, err := stepsRead(os.DirFS(".")) // go:embed leaves out a name that starts with . or _
	if err != nil {
		t.Fatal(err)
	}
	if built, err := stepsRead(stepsBuiltIn); err != nil || !slices.Equal(built, onDisk) {
		t.Errorf("the binary carries the steps %v (%v), want those of the folder, %v", built, err, onDisk)
	}
	r := testRecord(t, "p")
	r.steps = nil // those of the binary
	if err := r.write(func(*sql.Conn) error { return nil }); err != nil {
		t.Errorf("a write with the steps of the folder gives %v", err)
	}
	if number, _, err := r.Tables(); number != len(onDisk) || number == 0 {
		t.Errorf("the write left the tables at number %d (%v), want the folder's %d, which is at least 1", number, err, len(onDisk))
	}
	for _, c := range []struct {
		names []string
		want  string // what the error says; "" is no error
	}{
		{[]string{"001-a.txt", "002-b-2.txt", stepsReadme}, ""},
		{[]string{"001-a.txt", "001-b.txt"}, "steps/001-b.txt comes where number 002 belongs"},
		{[]string{"001-a.txt", "003-b.txt"}, "steps/003-b.txt comes where number 002 belongs"},
		{[]string{"000-a.txt"}, "steps/000-a.txt comes where number 001 belongs"},
		{[]string{"001-a.sql"}, "steps/001-a.sql is not named <NNN>-<what>.txt"},
		{[]string{"1-a.txt"}, "steps/1-a.txt is not named <NNN>-<what>.txt"},
		{[]string{"001-.txt"}, "steps/001-.txt is not named <NNN>-<what>.txt"},
		{[]string{"001-a.txt", "notes.md"}, "steps/notes.md is not named <NNN>-<what>.txt"},
	} {
		files := fstest.MapFS{}
		for _, name := range c.names {
			files[stepsDir+"/"+name] = &fstest.MapFile{}
		}
		said := ""
		if _, err := stepsRead(files); err != nil {
			said = err.Error()
		}
		if said != c.want {
			t.Errorf("the files %q give %q, want %q", c.names, said, c.want)
		}
	}
}
