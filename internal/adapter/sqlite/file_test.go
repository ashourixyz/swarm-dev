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
	"maps"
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
)

// fileChildVar holds the project a test's second process works on. It is set in that process alone.
const fileChildVar = "STORE_FILE_CHILD"

// fileBound bounds each program a test starts.
const fileBound = 30 * time.Second

// fileHolds is what TestDeletedIsOverwritten's second process prints once it has the store open.
const fileHolds = "the store is open"

// fileChild is this test again, in a process of its own on r's project.
func fileChild(t *testing.T, r Record) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), fileBound)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), fileChildVar+"="+r.Project)
	return cmd
}

// fileDir is the folder of r's store.
func fileDir(r Record) string { return filepath.Dir(r.filePath()) }

// fileChmod sets path to mode until the test ends, then lets its owner in again so it can be removed.
func fileChmod(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}

// fileBytes is what each file of r's store holds, by name: every file that starts store.db.
func fileBytes(t *testing.T, r Record) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(r.filePath() + "*")
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		all[filepath.Base(path)] = string(data)
	}
	return all
}

// fileModesInAWrite checks that the store and its journal are 0600 while a write is open.
func fileModesInAWrite(t *testing.T, r Record) {
	t.Helper()
	if err := r.write(func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(context.Background(), "CREATE TABLE IF NOT EXISTS rows (v TEXT); INSERT INTO rows VALUES ('open')"); err != nil {
			return err
		}
		for _, path := range []string{r.filePath(), r.filePath() + "-journal"} {
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if info.Mode() != 0o600 {
				t.Errorf("%s has mode %v while a write is open, want its owner's alone, 0600", filepath.Base(path), info.Mode())
			}
		}
		return nil
	}); err != nil {
		t.Errorf("the write fails: %v", err)
	}
}

// If the store or its journal could be read by others under a umask that takes nothing, or the store left
// rollback-journal mode, this goes red.
func TestStoreIsPrivate(t *testing.T) {
	project := os.Getenv(fileChildVar)
	if project == "" {
		out, err := fileChild(t, testRecord(t, "p")).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Errorf("the process with umask 0: %v\n%s", err, out)
		}
		return
	}
	syscall.Umask(0)
	r := Record{Project: project, Files: store.Files{}, Release: testRelease}
	fileModesInAWrite(t, r)
	var mode string
	if err := r.write(func(conn *sql.Conn) error {
		return conn.QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&mode)
	}); err != nil || mode != "delete" {
		t.Errorf("PRAGMA journal_mode gives %q (%v), want delete", mode, err)
	}
}

// If a write left a store that others can read as it was, or did not say once that it changed it, this goes red.
func TestWriteMakesAnOpenStorePrivate(t *testing.T) {
	r := testRecord(t, "p")
	var said bytes.Buffer
	r.Notices = &said
	if err := testAdd(r, "one", nil); err != nil || said.Len() != 0 {
		t.Fatalf("the first write gives %v and says %q, want no error and nothing said", err, said.String())
	}
	fileChmod(t, r.filePath(), 0o644)
	fileModesInAWrite(t, r)
	fileModesInAWrite(t, r)
	if want := "store: set .swarm/store.db from mode 0644 to 0600, so that only its owner can read it\n"; said.String() != want {
		t.Errorf("two writes say %q, want %q", said.String(), want)
	}
}

// If a write went on in a journal that others can read, left by a write that was killed before SQLite had
// synced it, this goes red. SQLite takes none such for a write to roll back, and the next write reuses it.
func TestWriteMakesALeftoverJournalPrivate(t *testing.T) {
	r := testRecord(t, "p")
	var said bytes.Buffer
	r.Notices = &said
	var left string
	if err := r.write(func(conn *sql.Conn) error {
		_, err := conn.ExecContext(context.Background(), "CREATE TABLE rows (v TEXT)")
		left = fileBytes(t, r)["store.db-journal"]
		return err
	}); err != nil || left == "" {
		t.Fatalf("the open write gives %v and a journal of %d bytes, want one to leave behind", err, len(left))
	}
	journal := r.filePath() + "-journal"
	if err := os.WriteFile(journal, []byte(left), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(journal, 0o644); err != nil {
		t.Fatal(err)
	}
	fileModesInAWrite(t, r)
	if want := "store: set .swarm/store.db-journal from mode 0644 to 0600, so that only its owner can read it\n"; said.String() != want {
		t.Errorf("the write says %q, want %q", said.String(), want)
	}
}

// If a read made a file, or took a project with no store for one that has a store, this goes red.
func TestReadMakesNoFile(t *testing.T) {
	for _, mode := range []fs.FileMode{0o700, 0o500} {
		r := testRecord(t, "p")
		fileChmod(t, fileDir(r), mode)
		if number, there, err := r.Tables(); number != 0 || there || err != nil {
			t.Errorf(".swarm at %v: Tables gives %d, %v, %v; want 0, false and no error", mode, number, there, err)
		}
		if made, err := os.ReadDir(fileDir(r)); err != nil || len(made) != 0 {
			t.Errorf(".swarm at %v: the read left %v (%v), want no file", mode, made, err)
		}
	}
}

// If the empty file that a first write leaves when it is rolled back read as a store, or stopped the next
// write, this goes red.
func TestEmptyFileIsNoStore(t *testing.T) {
	r := testRecord(t, "p")
	fail := errors.New("the first write fails")
	if err := testAdd(r, "one", fail); err != fail {
		t.Fatalf("the write gives %v, want the function's own error", err)
	}
	if got := fileBytes(t, r); !maps.Equal(got, map[string]string{"store.db": ""}) {
		t.Fatalf("the write left %q, want an empty store.db alone", got)
	}
	if number, there, err := r.Tables(); number != 0 || there || err != nil {
		t.Errorf("Tables gives %d, %v, %v; want 0, false and no error", number, there, err)
	}
	if err := testAdd(r, "two", nil); err != nil {
		t.Fatal(err)
	}
	if got := testRows(t, r); !slices.Equal(got, []string{"two"}) {
		t.Errorf("the store holds %q, want the second write's row alone", got)
	}
}

// If SQLite itself could make the store's file, which it makes 0644, this goes red.
func TestSQLiteMakesNoFile(t *testing.T) {
	for _, mode := range []openMode{openRead, openWrite} {
		r := testRecord(t, "p")
		db, err := r.open(mode)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(r.filePath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if err := sqliteRun(db, func(*sql.Conn) error { return nil }); err == nil {
			t.Errorf("mode %s: a connection to a file that is gone gives no error", mode)
		}
		if got := fileBytes(t, r); len(got) != 0 {
			t.Errorf("mode %s: the connection made %q", mode, slices.Collect(maps.Keys(got)))
		}
	}
}

// fileHalfFinished is fileCutShort of a store that holds the row "one" alone.
func fileHalfFinished(t *testing.T) (copies [3]Record) {
	t.Helper()
	return fileCutShort(t, testRecord(t, "source"))
}

// fileCutShort writes the row "one" to r's store, and gives three copies of it, each taken with its journal
// while a write that has spilled to disk is open. The copying drops this process's locks on the store, which
// no other process uses.
func fileCutShort(t *testing.T, r Record) (copies [3]Record) {
	t.Helper()
	if err := testAdd(r, "one", nil); err != nil {
		t.Fatal(err)
	}
	for i := range copies {
		copies[i] = testRecord(t, fmt.Sprintf("copy%d", i))
	}
	before := fileBytes(t, r)["store.db"]
	fail := errors.New("the write is cut short")
	if err := r.write(func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(context.Background(), `PRAGMA cache_size = 1; UPDATE rows SET v = 'changed';
			WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 200) INSERT INTO rows SELECT hex(zeroblob(2000)) FROM n`); err != nil {
			return err
		}
		spilled := fileBytes(t, r)
		if len(spilled) != 2 || len(spilled["store.db"]) <= len(before) {
			t.Fatalf("the open write has %d files and a store of %d bytes, want a journal and more than %d", len(spilled), len(spilled["store.db"]), len(before))
		}
		for _, c := range copies {
			for name, data := range spilled {
				if err := os.WriteFile(filepath.Join(fileDir(c), name), []byte(data), 0o600); err != nil {
					return err
				}
			}
		}
		return fail
	}); err != fail {
		t.Fatalf("the write gives %v, want the function's own error", err)
	}
	return copies
}

// If a read met a half-finished write and gave rows, no store or SQLite's misleading words, or rolled the
// write back itself, this goes red.
func TestReadOfAHalfFinishedWrite(t *testing.T) {
	copies := fileHalfFinished(t)
	if err := testAdd(copies[0], "two", nil); err != nil {
		t.Fatal(err)
	}
	if got := testRows(t, copies[0]); !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("after a write on a copy it holds %d rows, want the two whole writes' alone: the copy was not half-finished", len(got))
	}
	for i, mode := range []fs.FileMode{0o700, 0o500} {
		r := copies[i+1]
		fileChmod(t, fileDir(r), mode)
		before := fileBytes(t, r)
		number, _, err := r.Tables()
		if !errors.Is(err, iface.ErrRecordUnread) {
			t.Errorf(".swarm at %v: Tables gives %d and %v, want ErrRecordUnread", mode, number, err)
		} else if !strings.HasSuffix(err.Error(), "a write to it was cut short, and the next write repairs it") {
			t.Errorf(".swarm at %v: the error is %q, want it to say what happened and what repairs it", mode, err)
		}
		if !maps.Equal(fileBytes(t, r), before) {
			t.Errorf(".swarm at %v: the read changed the store's files", mode)
		}
	}
}

// fileHolding is the name of each file of r's store that holds text.
func fileHolding(t *testing.T, r Record, text string) (names []string) {
	t.Helper()
	for name, data := range fileBytes(t, r) {
		if strings.Contains(data, text) {
			names = append(names, name)
		}
	}
	return names
}

// If a deleted row's text stayed in a file of the store, while another process has the store open, this goes red.
func TestDeletedIsOverwritten(t *testing.T) {
	if project := os.Getenv(fileChildVar); project != "" {
		_, err := (Record{Project: project, Files: store.Files{}}).read(func(conn *sql.Conn) error {
			var rows int
			if err := conn.QueryRowContext(context.Background(), "SELECT count(*) FROM rows").Scan(&rows); err != nil {
				return err
			}
			fmt.Println(fileHolds)
			_, err := io.Copy(io.Discard, os.Stdin)
			return err
		})
		if err != nil {
			t.Error(err)
		}
		return
	}
	r := testRecord(t, "p")
	markers := []string{"long-marker", "short-marker"}
	for _, text := range []string{"kept", strings.Repeat(markers[0]+" ", 6<<10/len(markers[0])), markers[1]} {
		if err := testAdd(r, text, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range markers {
		if len(fileHolding(t, r, m)) == 0 {
			t.Fatalf("no file of the store holds %s before the delete, so this test shows nothing", m)
		}
	}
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
	lines := bufio.NewScanner(stdout)
	for lines.Scan() && lines.Text() != fileHolds {
	}
	if lines.Text() != fileHolds {
		t.Fatalf("the second process never opened the store: %v", child.Wait())
	}
	if err := r.write(func(conn *sql.Conn) error {
		_, err := conn.ExecContext(context.Background(), "DELETE FROM rows WHERE v <> 'kept'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, m := range markers {
		if names := fileHolding(t, r, m); len(names) != 0 {
			t.Errorf("%s is still in %q after its row was deleted", m, names)
		}
	}
	if got := testRows(t, r); !slices.Equal(got, []string{"kept"}) {
		t.Errorf("the store holds %q, want the row that was kept", got)
	}
	if err := errors.Join(stdin.Close(), child.Wait()); err != nil {
		t.Errorf("the second process: %v", err)
	}
}

// fileGit runs git in dir with no config of the user's or the system's.
func fileGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), fileBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=A", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// If a read or a write reached the store of the project that SWARM_FORBID_PROJECT names, or of a worktree
// of it, this goes red.
func TestForbiddenProjectHasNoStore(t *testing.T) {
	checkout, worktree := filepath.Join(t.TempDir(), "proj"), filepath.Join(t.TempDir(), "story")
	if err := os.Mkdir(checkout, 0o700); err != nil {
		t.Fatal(err)
	}
	fileGit(t, checkout, "init", "-q")
	fileGit(t, checkout, "commit", "-q", "--allow-empty", "-m", "one")
	fileGit(t, checkout, "worktree", "add", "-q", "-b", "story", worktree)
	projects := []Record{{Project: checkout, Files: store.Files{}, Release: testRelease}, {Project: worktree, Files: store.Files{}, Release: testRelease}}
	t.Setenv("SWARM_FORBID_PROJECT", checkout)
	for _, r := range projects {
		_, _, readErr := r.Tables()
		for name, err := range map[string]error{"read": readErr, "write": testAdd(r, "one", nil)} {
			if err == nil || !strings.Contains(err.Error(), "SWARM_FORBID_PROJECT") {
				t.Errorf("a %s from %s gives %v, want an error that names SWARM_FORBID_PROJECT", name, r.Project, err)
			}
		}
		if _, err := os.Lstat(fileDir(r)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s has a .swarm (%v), want none made", r.Project, err)
		}
	}
	t.Setenv("SWARM_FORBID_PROJECT", "")
	for _, r := range projects {
		if err := testAdd(r, "one", nil); err != nil {
			t.Errorf("with no project forbidden a write from %s gives %v", r.Project, err)
		} else if got := testRows(t, r); !slices.Equal(got, []string{"one"}) {
			t.Errorf("%s holds %q, want the one row written", r.Project, got)
		}
	}
}

// If a store that may not be opened, or not be looked for, read as no store, this goes red.
func TestStoreThatMayNotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	for name, path := range map[string]func(Record) string{
		"a store at mode 0":  Record.filePath,
		"a .swarm at mode 0": fileDir,
	} {
		r := testRecord(t, "p")
		if err := testAdd(r, "one", nil); err != nil {
			t.Fatal(err)
		}
		fileChmod(t, path(r), 0)
		if number, there, err := r.Tables(); !errors.Is(err, iface.ErrRecordUnread) {
			t.Errorf("%s: Tables gives %d, %v, %v; want ErrRecordUnread", name, number, there, err)
		}
	}
}

// If a write changed the mode of a folder in the store's place, or a read took one for no store, this goes red.
func TestFolderInTheStoresPlace(t *testing.T) {
	r := testRecord(t, "p")
	if err := os.Mkdir(r.filePath(), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, there, err := r.Tables(); !errors.Is(err, iface.ErrRecordUnread) {
		t.Errorf("Tables gives %v, %v; want ErrRecordUnread", there, err)
	}
	before, err := os.Stat(r.filePath())
	if err != nil {
		t.Fatal(err)
	}
	if err := testAdd(r, "one", nil); err == nil {
		t.Error("the write gives no error")
	}
	after, err := os.Stat(r.filePath())
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode() != before.Mode() {
		t.Errorf("the write left the folder at %v, want %v", after.Mode(), before.Mode())
	}
}
