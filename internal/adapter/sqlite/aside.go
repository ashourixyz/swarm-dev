package sqlite

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

// asideDays is how many days a store that was moved aside stays. Mend's note tells the lead.
const asideDays = 30

// asideDay is one of asideDays.
const asideDay = 24 * time.Hour

// AsideRemove removes each store that Mend moved aside asideDays or longer before now, with its journal and
// the lead's note of it. It writes a line on said for each store and journal as it goes. It takes a file by
// its name alone, and only a name that Mend makes: the stamp there is the time of the move, where the file's
// own time is that of the last write. It removes nothing in the project that fileForbidVar names. A store
// that cannot be removed does not keep the others, and the error has each failure.
func (r Record) AsideRemove(now time.Time, said io.Writer) error {
	if err := r.fileAllowed(); err != nil {
		return err
	}
	moved := filepath.Join(r.Project, repairAside)
	paths, err := r.Files.Glob(filepath.Dir(moved), filepath.Base(moved)+"*")
	if err != nil {
		return err
	}
	var failed error
	last := "" // a store and its journal come one after the other, as Glob sorts
	for _, path := range paths {
		stamp := strings.TrimSuffix(strings.TrimPrefix(path, moved), repairJournal)
		at, err := time.Parse(repairStamp, stamp)
		// Parse also takes a stamp with a part of a second, which Mend never makes.
		if err != nil || at.Format(repairStamp) != stamp || stamp == last {
			continue
		}
		last = stamp
		if days := int(now.Sub(at) / asideDay); days >= asideDays {
			failed = errors.Join(failed, r.asideRemoveOne(stamp, days, said))
		}
	}
	return failed
}

// asideRemoveOne removes the files with stamp in their names, which were moved days ago. It stops at the
// first that fails. The journal goes first, since a repair could pair one that is left alone with another
// store, and the note last. A file that is already gone is no failure and gets no line.
func (r Record) asideRemoveOne(stamp string, days int, said io.Writer) error {
	aside := repairAside + stamp
	for _, name := range []string{aside + repairJournal, aside} {
		err := r.Files.Remove(filepath.Join(r.Project, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(said, "store: removed %s, moved aside %d days ago\n", name, days)
	}
	if err := r.Files.Remove(filepath.Join(r.Project, repairNote+stamp+".md")); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
