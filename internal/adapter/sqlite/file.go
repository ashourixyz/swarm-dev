package sqlite

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	driver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// fileMode is the mode of the store's file: its owner's alone. SQLite gives its side files the same one.
const fileMode fs.FileMode = 0o600

// fileJournal is the journal SQLite keeps beside the store while a write is open.
const fileJournal = File + "-journal"

// fileForbidVar names the checkout the tests run from, whose store no call opens.
const fileForbidVar = "SWARM_FORBID_PROJECT"

// fileMaking holds a write back while another in this process makes the file: the close of the descriptor
// it was made with drops every lock this process has on the file, SQLite's too.
var fileMaking sync.Mutex

// filePath is the store's absolute path.
func (r Record) filePath() string { return filepath.Join(r.Project, File) }

// fileAllowed is the error of a call on the project fileForbidVar names, or on a worktree of it.
func (r Record) fileAllowed() error {
	if events.New(r.Files, r.Project, "", io.Discard).Forbidden() {
		return fmt.Errorf("%s: %s is the checkout the tests run from, or a worktree of it; its store is not opened", fileForbidVar, r.Project)
	}
	return nil
}

// fileInfo is the file name, a path from the project's root, a symlink followed. Anything else there is an
// error, since SQLite would wait on a pipe, and a write would take a folder's search bit.
func (r Record) fileInfo(name string) (fs.FileInfo, error) {
	info, err := r.Files.Stat(filepath.Join(r.Project, name))
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	return info, err
}

// filePrivate makes the store's file when it is missing, and leaves it and its journal at fileMode. It
// opens no file that is there, for fileMaking's reason.
func (r Record) filePrivate() error {
	fileMaking.Lock()
	defer fileMaking.Unlock()
	if _, err := r.fileInfo(File); errors.Is(err, fs.ErrNotExist) {
		if err := r.Files.MkdirAll(filepath.Dir(r.filePath())); err != nil {
			return err
		}
		// Another process can make the file first. It is then there, as after a create of our own.
		if err := createStoreFile(r.filePath()); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	if err := r.fileTighten(File); err != nil {
		return err
	}
	// SQLite can write on in a journal that a write cut short left behind, and keeps that file's mode.
	if err := r.fileTighten(fileJournal); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// fileTighten sets the file name to fileMode when it has another mode, and says so on Notices when there is one.
func (r Record) fileTighten(name string) error {
	info, err := r.fileInfo(name)
	if err != nil || info.Mode() == fileMode {
		return err
	}
	if err := r.Files.Chmod(filepath.Join(r.Project, name), fileMode); err != nil {
		return err
	}
	if r.Notices != nil {
		_, _ = fmt.Fprintf(r.Notices, "store: set %s from mode %04o to %04o, so that only its owner can read it\n", name, info.Mode().Perm(), fileMode)
	}
	return nil
}

// createStoreFile makes the file path empty at fileMode, where SQLite would make it 0644. It fails with an
// error wrapping fs.ErrExist when anything is there.
func createStoreFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	return f.Close()
}

// fileDamage is err, the error of a damaged store, in the words of connectDamage, which quote no row.
type fileDamage struct{ err error }

func (e fileDamage) Error() string { return connectDamage(e.err) }
func (e fileDamage) Unwrap() error { return e.err }

// fileUnread is the error of a read that failed for err. For a write that was cut short SQLite says
// "attempt to write a readonly database", so fileUnread says what happened in its place. For a damaged store
// it gives a fileDamage.
func fileUnread(err error) error {
	var from *driver.Error
	if errors.As(err, &from) && from.Code() == sqlite3.SQLITE_READONLY_ROLLBACK {
		return fmt.Errorf("%w: a write to it was cut short, and the next write repairs it", iface.ErrRecordUnread)
	}
	if checkMeansDamage(err) {
		err = fileDamage{err}
	}
	return fmt.Errorf("%w: %w", iface.ErrRecordUnread, err)
}
