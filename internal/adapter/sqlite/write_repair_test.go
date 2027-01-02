package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"modernc.org/sqlite/vfs"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
)

// writeRepairGarbage is a project whose store is garbage, and whose writes make the table rows.
func writeRepairGarbage(t *testing.T) Record {
	t.Helper()
	r := testRecord(t, "p")
	r.steps = writeTestSteps(1)
	repairTestWrite(t, r, File, repairTestJunk)
	return r
}

// writeRepairRun runs statements in one write, and gives how often the write ran its function.
func writeRepairRun(r Record, statements string) (runs int, err error) {
	err = r.write(func(conn *sql.Conn) error {
		runs++
		_, err := conn.ExecContext(context.Background(), statements)
		return err
	})
	return runs, err
}

// writeRepairWant fails unless the store that held was is aside, alone and byte for byte, and the lead and
// the user, who was told said, have one line each that names it.
func writeRepairWant(t *testing.T, r Record, was, said string) {
	t.Helper()
	var aside []string
	for name, data := range fileBytes(t, r) {
		if name == filepath.Base(File) {
			continue
		}
		if aside = append(aside, name); data != was {
			t.Errorf("%s holds %d bytes, want the %d of the damaged store as they were", name, len(data), len(was))
		}
	}
	if len(aside) != 1 {
		t.Fatalf("the files beside the store are %q, want the damaged one alone", aside)
	}
	notes := leadagents.ToLeadLines(store.Files{}, r.Project)
	if len(notes) != 1 || !strings.Contains(notes[0], aside[0]+",") {
		t.Errorf("the lead has the lines %q, want one that names %s", notes, aside[0])
	}
	if strings.Count(said, "\n") != 1 || !strings.Contains(said, aside[0]+",") {
		t.Errorf("Notices got %q, want one line that names %s", said, aside[0])
	}
}

// If a write to a damaged store failed, lost its row, or left the store where it was, this goes red: with no
// second run in the first case, and in the others with no check, or none of the error its function gives.
func TestWriteRepairsADamagedStore(t *testing.T) {
	for name, c := range map[string]struct {
		build func(*testing.T) Record
		runs  int // how often the write's function runs
		// statements work in a fresh store too, and store the one row "new".
		statements string
	}{
		"garbage": {writeRepairGarbage, 1, "INSERT INTO rows VALUES ('new')"},
		"a page the write never touches": {func(t *testing.T) Record {
			r := checkTestStore(t)
			checkTestExec(t, r, "CREATE TABLE other (v TEXT)")
			repairTestPage(t, r)
			return r
		}, 1, "CREATE TABLE IF NOT EXISTS other (v TEXT); INSERT INTO other VALUES ('new'); CREATE TABLE IF NOT EXISTS rows (v TEXT); INSERT INTO rows SELECT v FROM other"},
		"an index that lost the row the write deletes": {func(t *testing.T) Record {
			return checkTestStaleIndex(t, "v", "0.2")
		}, 2, "CREATE TABLE IF NOT EXISTS rows (v); DELETE FROM rows WHERE rowid = 1; INSERT INTO rows VALUES ('new')"},
	} {
		t.Run(name, func(t *testing.T) {
			r := c.build(t)
			was := string(writeTestBytes(t, r))
			var said bytes.Buffer
			r.Notices = &said
			if runs, err := writeRepairRun(r, c.statements); err != nil || runs != c.runs {
				t.Errorf("the write gives %v and ran its function %d times, want no error and %d", err, runs, c.runs)
			}
			writeRepairWant(t, r, was, said.String())
			lockWant(t, r, "new")
		})
	}
}

// If a process that found the store damaged moved a fresh one aside, or gave up where another had repaired
// it, this goes red.
func TestWriteRepairFromFourProcesses(t *testing.T) {
	const children, rows = 4, 25
	r := writeRepairGarbage(t)
	var begins []func()
	var ends []func() (int, string)
	var want []string
	for i := range children {
		name := fmt.Sprintf("p%d", i)
		begin, end := writeStart(t, writeChild{Project: r.Project, Name: name, Rows: rows, Steps: 1, Wait: writeBound})
		begins, ends = append(begins, begin), append(ends, end)
		for n := range rows {
			want = append(want, fmt.Sprintf("%s-%02d", name, n))
		}
	}
	for _, begin := range begins {
		begin()
	}
	var all string
	for i, end := range ends {
		code, said := end()
		if code != 0 {
			t.Errorf("process %d exits %d and prints %q, want 0", i, code, said)
		}
		all += said
	}
	writeRepairWant(t, r, repairTestJunk, all)
	writeTestWant(t, r, fmt.Sprintf("number 1, tables [ran rows], ran [1], rows %s", want))
}

// writeRepairUnread is checkStore on r's store, where one read of its second page fails, the first time alone.
func writeRepairUnread(t *testing.T, r Record) func(*sql.Conn, checkStatement) (checkAnswer, error) {
	t.Helper()
	name, system, err := vfs.New(&checkTestFlaky{FS: os.DirFS(fileDir(r)), offset: checkTestPageSize})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = system.Close() })
	return func(_ *sql.Conn, which checkStatement) (checkAnswer, error) {
		db, err := sql.Open(driverName, "file:store.db?mode=ro&vfs="+name)
		if err != nil {
			return "", err
		}
		return checkTestAnswer(db, which)
	}
}

// If a write went on where its check could not be made, or had the store repaired for it, this goes red. The
// store is one that Mend would move, and the next check would find fine.
func TestWriteRepairsNoStoreItCouldNotCheck(t *testing.T) {
	r := checkTestStaleIndex(t, "v", "0.2")
	var said bytes.Buffer
	r.Notices, r.check = &said, writeRepairUnread(t, r)
	before := repairTestAll(t, r)
	runs, err := writeRepairRun(r, "INSERT INTO rows VALUES (0.9)")
	if want := "check .swarm/store.db: "; runs != 0 || err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), "get") {
		t.Errorf("the write gives %v and ran its function %d times, want %q with SQLite's words and 0", err, runs, want)
	}
	repairTestSame(t, r, before)
	if said.Len() != 0 {
		t.Errorf("the write says %q, want nothing", said.String())
	}
}

// If a write whose repair fails gave one reason of the two, quoted a row, or changed the store, this goes red.
func TestWriteRepairThatFails(t *testing.T) {
	const secret = "the text of a row"
	for name, c := range map[string]struct {
		build func(*testing.T) Record
		want  string // what the error says of the damage
	}{
		"garbage": {writeRepairGarbage, "SQLITE_NOTADB"},
		"a page the write never touches": {func(t *testing.T) Record {
			r := checkTestStore(t)
			repairTestPage(t, r)
			return r
		}, "the store is damaged: "},
		"a row among the tables' names": {func(t *testing.T) Record {
			r := testRecord(t, "p")
			checkTestExec(t, r, "CREATE TABLE rows (v TEXT); PRAGMA writable_schema = ON; UPDATE sqlite_schema SET name = '"+secret+"', sql = 'none'")
			var said error // SQLite's own, as read's error quotes no row
			if _, err := r.read(func(conn *sql.Conn) error {
				_, said = conn.ExecContext(context.Background(), "SELECT v FROM rows")
				return nil
			}); err != nil || said == nil || !strings.Contains(said.Error(), secret) {
				t.Fatalf("SQLite says %v (%v), which quotes no row, so this case shows nothing", said, err)
			}
			return r
		}, "SQLITE_CORRUPT"},
	} {
		t.Run(name, func(t *testing.T) {
			r := c.build(t)
			repairTestWrite(t, r, ".swarm/inbox", "a file")
			before := repairTestAll(t, r)
			_, err := writeRepairRun(r, "CREATE TABLE new (v TEXT)")
			if !errors.Is(err, syscall.ENOTDIR) || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), secret) {
				t.Errorf("the write gives %v, want %q and %q, and no row", err, c.want, syscall.ENOTDIR)
			}
			repairTestSame(t, r, before)
		})
	}
}

// writeRepairDamage is the error SQLite gives for a damaged page.
func writeRepairDamage(t *testing.T) (damage error) {
	t.Helper()
	r := checkTestStore(t)
	repairTestPage(t, r)
	if _, err := r.read(func(conn *sql.Conn) error {
		var n int
		damage = conn.QueryRowContext(context.Background(), "SELECT sum(length(v)) FROM rows NOT INDEXED").Scan(&n)
		return nil
	}); err != nil || !checkMeansDamage(damage) {
		t.Fatalf("the select gives %v and %v, want an error that means damage", damage, err)
	}
	return damage
}

// If a write ran a third time, gave another error than its function's last, or stored a row of a run that
// failed, this goes red.
func TestWriteRepairGoesAgainOnce(t *testing.T) {
	r := lockStore(t)
	damage, runs := writeRepairDamage(t), 0
	if err := r.write(func(conn *sql.Conn) error {
		if runs++; runs > 5 {
			return nil
		}
		_, err := conn.ExecContext(context.Background(), "INSERT INTO rows VALUES ('new')")
		return errors.Join(err, damage)
	}); !errors.Is(err, damage) || runs != 2 {
		t.Errorf("the write gives %v and ran its function %d times, want %v and 2", err, runs, damage)
	}
	lockWant(t, r, "old")
	if files := repairTestNames(t, r); !slices.Equal(files, []string{"store.db"}) {
		t.Errorf("the files are %q, want the healthy store alone", files)
	}
}

// If a write judged a later build's store before it refused it, this goes red: it would be called damaged.
func TestWriteRepairsNoLaterBuildsStore(t *testing.T) {
	r := checkTestStore(t)
	checkTestExec(t, r, "PRAGMA user_version = 2")
	repairTestPage(t, r)
	r.steps = writeTestSteps(1)
	before := repairTestAll(t, r)
	var newer *ReleaseError
	if runs, err := writeRepairRun(r, "INSERT INTO rows VALUES ('new')"); !errors.As(err, &newer) || runs != 0 {
		t.Errorf("the write gives %v and ran its function %d times, want a *ReleaseError and 0", err, runs)
	}
	repairTestSame(t, r, before)
}

// If a repair's wait had a limit of its own, and not what is left of its write's, this goes red.
func TestWriteRepairSharesTheWritesLimit(t *testing.T) {
	const wait, spent, most = time.Second, 800 * time.Millisecond, 1500 * time.Millisecond
	r := lockStore(t)
	damage := writeRepairDamage(t)
	free, err := r.lockTake(syscall.LOCK_SH) // as another write has it, so Mend waits
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	r.Wait = wait
	start := time.Now()
	err = r.write(func(*sql.Conn) error {
		time.Sleep(spent)
		return damage
	})
	if took := time.Since(start); !errors.Is(err, iface.ErrRecordBusy) || took > most {
		t.Errorf("the write gives %v after %s, want ErrRecordBusy in less than %s", err, took, most)
	}
}
