package sqlite

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadagents"
)

// repairTestJunk is a store's file that SQLite cannot read.
var repairTestJunk = strings.Repeat("no SQLite file ", 1000)

// repairTestLeft is a journal that SQLite leaves alone, as its first byte is 0.
const repairTestLeft = "\x00what a write left in its journal"

// errRepairTest is the error of a repairTestFiles that fails.
var errRepairTest = errors.New("the disk refused")

// repairTestFiles is store.Files, but a rename or a remove of a path that fails names gives errRepairTest.
type repairTestFiles struct {
	store.Files
	fails func(path string) bool
}

func (f repairTestFiles) Rename(oldpath, newpath string) error {
	if f.fails(oldpath) {
		return errRepairTest
	}
	return f.Files.Rename(oldpath, newpath)
}

func (f repairTestFiles) Remove(path string) error {
	if f.fails(path) {
		return errRepairTest
	}
	return f.Files.Remove(path)
}

// repairTestKilled is the Files of a Mend that is killed after its first rename: everything after it fails.
func repairTestKilled() repairTestFiles {
	calls := 0
	return repairTestFiles{fails: func(string) bool { calls++; return calls > 1 }}
}

// repairTestWrite writes text to name, a path from r's project.
func repairTestWrite(t *testing.T, r Record, name, text string) {
	t.Helper()
	path := filepath.Join(r.Project, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

// repairTestStore is a project whose store is garbage, with repairTestLeft beside it.
func repairTestStore(t *testing.T) Record {
	t.Helper()
	r := testRecord(t, "p")
	repairTestWrite(t, r, File, repairTestJunk)
	repairTestWrite(t, r, fileJournal, repairTestLeft)
	return r
}

// repairTestAll is what each file and folder of r's project holds, by its path there, but for the lock.
func repairTestAll(t *testing.T, r Record) map[string]string {
	t.Helper()
	all := map[string]string{}
	if err := filepath.WalkDir(r.Project, func(path string, d fs.DirEntry, err error) error {
		name, relErr := filepath.Rel(r.Project, path)
		if err := errors.Join(err, relErr); err != nil || name == lockFile {
			return err
		}
		if d.IsDir() {
			all[name] = "a folder"
			return nil
		}
		data, err := os.ReadFile(path)
		all[name] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return all
}

// repairTestSame fails unless r's project holds what before says and no more.
func repairTestSame(t *testing.T, r Record, before map[string]string) {
	t.Helper()
	after := repairTestAll(t, r)
	for name, text := range after {
		if was, ok := before[name]; !ok || text != was {
			t.Errorf("%s is new or changed", name)
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			t.Errorf("%s is gone", name)
		}
	}
}

// repairTestMoves runs Mend on r, whose store holds text and whose journal holds journal, "" for none. It
// fails unless both end at one new name with the stamp of now, and the lead and the user get one line each.
// It gives the stamp.
func repairTestMoves(t *testing.T, r Record, text, journal string) (stamp string) {
	t.Helper()
	var said bytes.Buffer
	r.Notices = &said
	start := time.Now().UTC().Truncate(time.Second)
	if err := r.Mend(); err != nil {
		t.Fatalf("Mend gives %v, want no error", err)
	}
	end := time.Now().UTC()
	for at := start; !at.After(end); at = at.Add(time.Second) {
		if _, err := os.Lstat(filepath.Join(r.Project, repairAside+at.Format(repairStamp))); err == nil {
			stamp = at.Format(repairStamp)
		}
	}
	if stamp == "" {
		t.Fatalf("no store is aside under a stamp of now: %q", repairTestNames(t, r))
	}
	aside := repairAside + stamp
	all := repairTestAll(t, r)
	if all[aside] != text {
		t.Errorf("%s holds %d bytes, want the %d of the damaged store", aside, len(all[aside]), len(text))
	}
	if all[aside+"-journal"] != journal {
		t.Errorf("%s-journal holds %q, want %q", aside, all[aside+"-journal"], journal)
	}
	for _, name := range []string{File, fileJournal} {
		if _, ok := all[name]; ok {
			t.Errorf("%s is still there", name)
		}
	}
	if line := said.String(); strings.Count(line, "\n") != 1 || !strings.HasPrefix(line, "store: ") || !strings.Contains(line, aside+",") {
		t.Errorf("Notices got %q, want one line that names %s", line, aside)
	}
	note := ".swarm/inbox/to-lead-store-" + stamp + ".md"
	var lines []string
	for _, line := range leadagents.ToLeadLines(store.Files{}, r.Project) {
		if strings.Contains(line, note) {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], aside+",") {
		t.Errorf("the lead's lines from %s are %q, want one that names %s", note, lines, aside)
	}
	if !strings.Contains(all[note], "a later note holds") {
		t.Errorf("the note is %q, want it to say what holds when its file is missing", all[note])
	}
	return stamp
}

// repairTestNames is the name of each file of r's store.
func repairTestNames(t *testing.T, r Record) []string {
	t.Helper()
	return slices.Sorted(maps.Keys(fileBytes(t, r)))
}

// repairTestNotes fails unless the lead has want lines from notes.
func repairTestNotes(t *testing.T, r Record, want int) {
	t.Helper()
	if lines := leadagents.ToLeadLines(store.Files{}, r.Project); len(lines) != want {
		t.Errorf("the lead has the lines %q, want %d", lines, want)
	}
}

// repairTestPage overwrites a page of the table rows.
func repairTestPage(t *testing.T, r Record) {
	t.Helper()
	page := checkTestPage(t, r, "SELECT pageno FROM dbstat WHERE name = 'rows' AND pagetype = 'leaf' ORDER BY pageno LIMIT 1 OFFSET 4")
	checkTestOverwrite(t, r, (page-1)*checkTestPageSize, []byte(strings.Repeat("overwritten ", checkTestPageSize/12)))
}

// If a damaged store stayed, changed a byte, went unsaid or was told in more than one line, or if Mend used
// the check that misses a damaged index, this goes red.
func TestMendMovesADamagedStore(t *testing.T) {
	for name, build := range map[string]func(*testing.T) Record{
		"garbage bytes": func(t *testing.T) Record {
			r := testRecord(t, "p")
			repairTestWrite(t, r, File, repairTestJunk)
			return r
		},
		"a zeroed header": func(t *testing.T) Record {
			r := checkTestStore(t)
			checkTestOverwrite(t, r, 0, make([]byte, 100))
			return r
		},
		"a file cut in half": func(t *testing.T) Record {
			r := checkTestStore(t)
			if err := os.Truncate(r.filePath(), int64(len(writeTestBytes(t, r))/2)); err != nil {
				t.Fatal(err)
			}
			return r
		},
		"an overwritten page": func(t *testing.T) Record {
			r := checkTestStore(t)
			repairTestPage(t, r)
			return r
		},
		"a damaged index": func(t *testing.T) Record { return checkTestStaleIndex(t, "v", "0.2") },
		"a damaged index whose name has a line break": func(t *testing.T) Record {
			r := testRecord(t, "p")
			checkTestExec(t, r, "CREATE TABLE rows (v REAL); CREATE INDEX \"by\nv\" ON rows (v); INSERT INTO rows VALUES (0.1), (0.5)")
			from := (checkTestPage(t, r, "SELECT rootpage FROM sqlite_schema WHERE type = 'index'") - 1) * checkTestPageSize
			before := writeTestBytes(t, r)[from : from+checkTestPageSize]
			checkTestExec(t, r, "UPDATE rows SET v = 0.2 WHERE rowid = 1")
			checkTestOverwrite(t, r, from, before)
			return r
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := build(t)
			repairTestMoves(t, r, string(writeTestBytes(t, r)), "")
			repairTestNotes(t, r, 1)
		})
	}
}

// If the journal stayed behind, or went after the store, this goes red.
func TestMendMovesTheJournalFirst(t *testing.T) {
	r := repairTestStore(t)
	repairTestMoves(t, r, repairTestJunk, repairTestLeft)

	r = repairTestStore(t)
	r.Files = repairTestKilled()
	if err := r.Mend(); !errors.Is(err, errRepairTest) {
		t.Errorf("Mend gives %v, want %v", err, errRepairTest)
	}
	files := fileBytes(t, r)
	if _, ok := files["store.db-journal"]; ok || files["store.db"] != repairTestJunk || len(files) != 2 {
		t.Errorf("after the first rename the files are %q, want store.db and a journal that moved", repairTestNames(t, r))
	}
}

// If Mend moved a store it was not sure is damaged, or one a later build wrote, or made a file for one that
// is not there, this goes red.
func TestMendLeavesAlone(t *testing.T) {
	for name, c := range map[string]struct {
		build func(*testing.T) Record
		want  string // what the error says; "" is no error
	}{
		"a healthy store": {checkTestStore, ""},
		"an empty store": {func(t *testing.T) Record {
			r := testRecord(t, "p")
			repairTestWrite(t, r, File, "")
			return r
		}, ""},
		"no store": {func(t *testing.T) Record { return testRecord(t, "p") }, ""},
		"a folder": {func(t *testing.T) Record {
			r := testRecord(t, "p")
			if err := os.Mkdir(r.filePath(), 0o700); err != nil {
				t.Fatal(err)
			}
			return r
		}, "not a regular file"},
		"a row that breaks a CHECK": {func(t *testing.T) Record {
			r := checkTestStore(t)
			checkTestExec(t, r, "PRAGMA ignore_check_constraints = ON; INSERT INTO rows VALUES ('')")
			return r
		}, "CHECK constraint failed in rows"},
		"an index that rounds a float otherwise": {func(t *testing.T) Record {
			return checkTestStaleIndex(t, "v + 0", "0.10000000000000002")
		}, "imprecise floating-point value"},
		"a store that SQLite finds locked": {func(t *testing.T) Record {
			r := lockStore(t)
			r.Wait = 50 * time.Millisecond
			t.Cleanup(lockStart(t, r, lockWrites).end)
			return r
		}, "SQLITE_BUSY"},
	} {
		t.Run(name, func(t *testing.T) {
			r := c.build(t)
			var said bytes.Buffer
			r.Notices = &said
			before := repairTestAll(t, r)
			if err := r.Mend(); (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("Mend gives %v, want an error with %q, or none for \"\"", err, c.want)
			}
			repairTestSame(t, r, before)
			if said.Len() != 0 {
				t.Errorf("Mend says %q, want nothing", said.String())
			}
		})
	}
}

// If Mend moved a damaged store that a later build wrote, this goes red.
func TestMendLeavesANewerStoreAlone(t *testing.T) {
	r := checkTestStore(t)
	checkTestExec(t, r, "PRAGMA user_version = 2")
	repairTestPage(t, r)
	r.steps = writeTestSteps(1)
	before := repairTestAll(t, r)
	if err := r.Mend(); err != nil {
		t.Errorf("Mend gives %v, want no error", err)
	}
	repairTestSame(t, r, before)
	r.steps = writeTestSteps(2) // this build knows the number, so it is the number alone that saved the store
	repairTestMoves(t, r, before[File], "")
}

// If Mend looked at the store before it held the lock, it would move a store that another process had just
// repaired, or make one where there is none: this goes red.
func TestMendLooksUnderTheLock(t *testing.T) {
	good := checkTestStore(t)
	for name, change := range map[string]func(Record) error{
		"a healthy store":      func(r Record) error { return os.WriteFile(r.filePath(), writeTestBytes(t, good), 0o600) },
		"a store that is gone": func(r Record) error { return os.Remove(r.filePath()) },
	} {
		t.Run(name, func(t *testing.T) {
			r := testRecord(t, "p")
			repairTestWrite(t, r, File, repairTestJunk)
			holder := lockStart(t, r, lockAlone)
			mended := make(chan error, 1)
			go func() { mended <- r.Mend() }()
			time.Sleep(200 * time.Millisecond) // long enough for a Mend that takes no lock to look
			select {
			case err := <-mended:
				t.Fatalf("Mend ended with %v while another process held the lock", err)
			default:
			}
			if err := change(r); err != nil {
				t.Fatal(err)
			}
			before := repairTestAll(t, r)
			holder.end()
			if err := <-mended; err != nil {
				t.Errorf("Mend gives %v, want no error", err)
			}
			repairTestSame(t, r, before)
		})
	}
}

// If the wait for SQLite's own lock had a limit of its own, this goes red.
func TestMendWaitsShareOneLimit(t *testing.T) {
	const wait, held, most = time.Second, 800 * time.Millisecond, 1500 * time.Millisecond
	r := lockStore(t)
	r.Wait = wait
	other, holder := lockStart(t, r, lockWrites), lockStart(t, r, lockAlone)
	start := time.Now()
	mended := make(chan error, 1)
	go func() { mended <- r.Mend() }()
	time.Sleep(held)
	holder.end()
	err := <-mended
	if took := time.Since(start); err == nil || took > most {
		t.Errorf("Mend gives %v after %s, want an error in less than %s", err, took, most)
	}
	other.end()
}

// If a Mend that fails moved a file, wrote over one or left its note, this goes red.
func TestMendThatFailsMovesNothing(t *testing.T) {
	failing := func(name string) func(*testing.T, *Record) {
		return func(_ *testing.T, r *Record) {
			path := filepath.Join(r.Project, name)
			r.Files = repairTestFiles{fails: func(p string) bool { return p == path }}
		}
	}
	taken := func(before, after string) func(*testing.T, *Record) {
		return func(t *testing.T, r *Record) {
			for s := range int(fileBound / time.Second) { // Mend's stamp is one of these
				repairTestWrite(t, *r, before+time.Now().UTC().Add(time.Duration(s)*time.Second).Format(repairStamp)+after, "the user's own")
			}
		}
	}
	for name, c := range map[string]struct {
		spoil func(*testing.T, *Record)
		want  error
	}{
		"an inbox that is a plain file":    {func(t *testing.T, r *Record) { repairTestWrite(t, *r, ".swarm/inbox", "a file") }, syscall.ENOTDIR},
		"a store that cannot be renamed":   {failing(File), errRepairTest},
		"a journal that cannot be renamed": {failing(fileJournal), errRepairTest},
		"a store at the new name":          {taken(repairAside, ""), nil},
		"a journal at the new name":        {taken(repairAside, "-journal"), nil},
		"a note at the new name":           {taken(repairNote, ".md"), fs.ErrExist},
	} {
		t.Run(name, func(t *testing.T) {
			r := repairTestStore(t)
			c.spoil(t, &r)
			_ = os.MkdirAll(filepath.Join(r.Project, ".swarm/inbox"), 0o700) // Mend may leave it, empty
			before := repairTestAll(t, r)
			err := r.Mend()
			if err == nil || c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("Mend gives %v, want an error that is %v", err, c.want)
			}
			repairTestSame(t, r, before)
		})
	}
}

// repairTestCut is a project whose Mend was killed after it moved the journal, whose note the lead has read.
// It returns once a Mend takes another stamp.
func repairTestCut(t *testing.T) Record {
	t.Helper()
	r := repairTestStore(t)
	killed := r
	killed.Files = repairTestKilled()
	if err := killed.Mend(); !errors.Is(err, errRepairTest) {
		t.Fatalf("the first Mend gives %v, want %v", err, errRepairTest)
	}
	repairTestNotes(t, r, 1)
	if err := os.RemoveAll(filepath.Join(r.Project, ".swarm/inbox")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	return r
}

// If a journal that a killed Mend had moved stayed apart from its store, this goes red.
func TestMendPairsAMovedJournalAgain(t *testing.T) {
	r := repairTestCut(t)
	stamp := repairTestMoves(t, r, repairTestJunk, repairTestLeft)
	if names, want := repairTestNames(t, r), []string{"store.db.damaged-" + stamp, "store.db.damaged-" + stamp + "-journal"}; !slices.Equal(names, want) {
		t.Errorf("the files are %q, want the one pair %q", names, want)
	}
	repairTestNotes(t, r, 1)
}

// If Mend paired the store with a journal that is not its own, which SQLite could roll back into it, this
// goes red: one moved before the last write to the store, in the same second too, and one of a whole pair.
func TestMendLeavesAnothersJournal(t *testing.T) {
	r := repairTestCut(t)
	info, err := os.Stat(r.filePath())
	if err != nil {
		t.Fatal(err)
	}
	written := info.ModTime().Add(time.Millisecond)
	pair := repairAside + "20260301T000000Z"
	repairTestWrite(t, r, pair, "another store")
	repairTestWrite(t, r, pair+"-journal", "its journal")
	for _, path := range []string{r.filePath(), filepath.Join(r.Project, pair+"-journal")} {
		if err := os.Chtimes(path, written, written); err != nil {
			t.Fatal(err)
		}
	}
	before := repairTestAll(t, r)
	repairTestMoves(t, r, repairTestJunk, "")
	after := repairTestAll(t, r)
	for name, text := range before {
		if got, ok := after[name]; name != File && (!ok || got != text) {
			t.Errorf("%s holds %q (there: %v), want it left alone", name, got, ok)
		}
	}
}

// If Mend moved the store of the project that SWARM_FORBID_PROJECT names, this goes red.
func TestMendInTheForbiddenProject(t *testing.T) {
	r := repairTestStore(t)
	before := repairTestAll(t, r)
	t.Setenv(fileForbidVar, r.Project)
	if err := r.Mend(); err == nil || !strings.Contains(err.Error(), fileForbidVar) {
		t.Errorf("Mend gives %v, want an error that names %s", err, fileForbidVar)
	}
	repairTestSame(t, r, before)
}

// If a store went aside under the stamp of an old note whose file is gone, this goes red: its age is told by it.
func TestMendTakesANewStamp(t *testing.T) {
	r := repairTestStore(t)
	old := time.Now().UTC().AddDate(0, 0, -31).Format(repairStamp)
	repairTestWrite(t, r, repairNote+old+".md", "an old note\n")
	if stamp := repairTestMoves(t, r, repairTestJunk, repairTestLeft); stamp == old {
		t.Errorf("the store is aside under the old note's stamp, %s", stamp)
	}
	repairTestNotes(t, r, 2)
}

// If the note or the line on Notices quoted a row, which SQLite's own error does when a page of rows lands
// among the tables' names, this goes red.
func TestMendTellsNoRow(t *testing.T) {
	const secret = "the text of a row"
	r := testRecord(t, "p")
	statements := "CREATE TABLE rows (id TEXT, v TEXT); INSERT INTO rows VALUES ('1', '" + secret + "');"
	for i := range 60 { // the tables' names and SQL then fill more than one page
		statements += fmt.Sprintf("CREATE TABLE t%d (%s TEXT);", i, strings.Repeat("v", 200))
	}
	checkTestExec(t, r, statements)
	from := (checkTestPage(t, r, "SELECT rootpage FROM sqlite_schema WHERE name = 'rows'") - 1) * checkTestPageSize
	to := checkTestPage(t, r, "SELECT pageno FROM dbstat WHERE name = 'sqlite_schema' AND pagetype = 'leaf' ORDER BY pageno LIMIT 1")
	checkTestOverwrite(t, r, (to-1)*checkTestPageSize, writeTestBytes(t, r)[from:from+checkTestPageSize])
	if _, _, err := r.Tables(); err != nil {
		t.Fatalf("Tables gives %v, want the damage in the tables' names alone", err)
	}
	db, err := r.open(openRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkTestAnswer(db, checkWhole); err == nil || !strings.Contains(err.Error(), secret) {
		t.Fatalf("SQLite says %v, which quotes no row, so this test shows nothing", err)
	}
	var said bytes.Buffer
	r.Notices = &said
	if err := r.Mend(); err != nil {
		t.Fatal(err)
	}
	notes := leadagents.ToLeadLines(store.Files{}, r.Project)
	if text := said.String() + strings.Join(notes, "\n"); strings.Contains(text, secret) || strings.Count(text, "SQLITE_CORRUPT") != 2 {
		t.Errorf("Mend says %q, want SQLITE_CORRUPT twice and no row", text)
	}
}

var _ iface.Store = repairTestFiles{}
