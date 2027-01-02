package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	driver "modernc.org/sqlite"

	"github.com/redscaresu/swarm-dev/internal/clock"
)

// A store that is moved aside is named repairAside and the time of the move as repairStamp, in UTC. Its
// journal has the same name with repairJournal after it, so SQLite still pairs the two.
const (
	repairAside   = File + ".damaged-"
	repairStamp   = "20060102T150405Z"
	repairJournal = "-journal"
)

// repairNote and the stamp name the note to the lead, which wait --lead prints (internal/leadagents' ToLeadLines).
const repairNote = ".swarm/inbox/to-lead-store-"

// repairCutShort ends the note, which is written before the store moves.
const repairCutShort = "If that file is missing before then, the repair was cut short, and a later note holds in place of this one.\n"

// Mend moves a damaged store aside with its journal, and says so in a note to the lead and in a line on
// Notices. It deletes neither file. It holds the store's lock alone, so no write is under way. It leaves
// alone a store that is fine, missing or empty, one that a later build wrote, as its number is above this
// binary's steps, and one that could not be checked, whose error it returns.
func (r Record) Mend() error {
	r = r.lockLimited()
	free, err := r.lockTake(syscall.LOCK_EX) // refuses the project that fileForbidVar names
	if err != nil {
		return err
	}
	defer free()
	// Looked for under the lock, as another process may have moved it, and before the open, which makes one.
	switch info, err := r.fileInfo(File); {
	case errors.Is(err, fs.ErrNotExist), err == nil && info.Size() == 0:
		return nil
	case err != nil:
		return err
	}
	r.Wait = max(r.lockLeft(), time.Nanosecond) // for SQLite's own lock; 0 would be lockWait
	words, err := r.repairCheck()
	if err != nil {
		return fmt.Errorf("check %s: %w", File, err)
	}
	if words == "" {
		return nil
	}
	if err := r.repairMove(words); err != nil {
		return fmt.Errorf("move the damaged %s aside: %w", File, err)
	}
	return nil
}

// repairCheck is what SQLite says of a damaged store, in one line with no row of it, and "" for one that Mend
// leaves alone. Its error is that of a store that could not be checked.
func (r Record) repairCheck() (words string, err error) {
	steps, err := stepsRead(cmp.Or[fs.FS](r.steps, stepsBuiltIn))
	if err != nil {
		return "", err
	}
	db, err := r.open(openWrite)
	if err != nil {
		return "", err
	}
	answer := checkFine
	err = sqliteRun(db, func(conn *sql.Conn) (err error) {
		var number int
		if err := conn.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&number); err != nil || number > len(steps) {
			return err
		}
		answer, err = checkStore(conn, checkWhole)
		return err
	})
	if answer != checkDamaged && !checkMeansDamage(err) {
		return "", err
	}
	// The text of an error can quote a row that a damaged page put among the tables' names, so only its code is told.
	if failed := new(driver.Error); errors.As(err, &failed) {
		return driver.ErrorCodeString[failed.Code()&primaryCode], nil
	}
	return strings.Join(strings.Fields(err.Error()), " "), nil // an index's name can have a line break
}

// repairMove moves the store and its journal to a new name, for the damage that words tells. The note goes
// first, so nothing moves unsaid, and the journal before the store, since SQLite deletes a journal it finds
// beside an empty new store. When a move fails it takes back what it did.
func (r Record) repairMove(words string) error {
	path := func(name string) string { return filepath.Join(r.Project, name) }
	stamp := clock.Real().UTC().Format(repairStamp)
	aside := repairAside + stamp
	for _, name := range []string{aside, aside + repairJournal} {
		if _, err := r.Files.Lstat(path(name)); !errors.Is(err, fs.ErrNotExist) { // Rename would write over it
			return cmp.Or(err, fmt.Errorf("%s is already there", name))
		}
	}
	journal, err := r.repairJournalNow()
	if err != nil {
		return err
	}
	said := fmt.Sprintf("%s was damaged (%s). It is now %s, and its journal, if it had one, is beside it. What was stored is in that file, and not in the store made next. Take what you need from it: swarm.sh tidy --yes, which needs herdr, removes it after %d days.", File, words, aside, asideDays)
	note := path(repairNote + stamp + ".md")
	if err := r.Files.MkdirAll(filepath.Dir(note)); err != nil {
		return err
	}
	if err := r.Files.CreateExclusive(note, []byte(said+"\n\n"+repairCutShort)); err != nil {
		return err
	}
	if err := r.repairRename(journal, path(aside)); err != nil {
		return errors.Join(err, r.Files.Remove(note))
	}
	if r.Notices != nil {
		_, _ = fmt.Fprintf(r.Notices, "store: %s\n", said)
	}
	return nil
}

// repairRename moves journal, "" for none, and then the store to aside. When the store cannot be moved it
// puts the journal back. It first gives the journal the store's file time, by which repairJournalNow knows it.
func (r Record) repairRename(journal, aside string) error {
	if journal == "" {
		return r.Files.Rename(r.filePath(), aside)
	}
	if err := r.Files.KeepMeta(r.filePath(), journal); err != nil {
		return err
	}
	if err := r.Files.Rename(journal, aside+repairJournal); err != nil {
		return err
	}
	if err := r.Files.Rename(r.filePath(), aside); err != nil {
		return errors.Join(err, r.Files.Rename(aside+repairJournal, journal))
	}
	return nil
}

// repairJournalNow is the path of the store's journal, "" for none. It is the one beside the store, or else
// one that a repair killed between its two moves left at a new name with no store beside it. That one has the
// store's file time, unless something wrote to the store since: SQLite would then roll back the wrong pages.
func (r Record) repairJournalNow() (string, error) {
	if _, err := r.fileInfo(fileJournal); !errors.Is(err, fs.ErrNotExist) {
		return filepath.Join(r.Project, fileJournal), err
	}
	store, err := r.fileInfo(File)
	if err != nil {
		return "", err
	}
	moved := filepath.Join(r.Project, repairAside)
	journals, err := r.Files.Glob(filepath.Dir(moved), filepath.Base(moved)+"*"+repairJournal)
	if err != nil {
		return "", err
	}
	for _, journal := range slices.Backward(journals) { // the newest first
		info, err := r.Files.Lstat(journal)
		if err != nil {
			return "", err
		}
		_, err = r.Files.Lstat(strings.TrimSuffix(journal, repairJournal))
		if errors.Is(err, fs.ErrNotExist) && info.ModTime().Equal(store.ModTime()) {
			return journal, nil
		}
	}
	return "", nil
}
