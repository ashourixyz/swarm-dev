package notify

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// The record and its lock, under the project.
const (
	recordPath = "/.swarm/notified.tsv"
	lockPath   = "/.swarm/notified.lock"
)

// lockStale is the age past which a lock a killed sender left is cleared.
const lockStale = time.Minute

// setRowWait is how long SetRow waits for the lock: longer than the 5 s the desktop gives a post.
const setRowWait = 10 * time.Second

// The rows doctor keeps through File.Row and File.SetRow.
const (
	RowTest = "test" // doctor posted its test notification
	RowYes  = "yes"  // the user said they saw it
)

// RowLeadGone starts the name of the row internal/outsidecheck keeps of a lead it found gone. The lead's
// session and pid follow.
const RowLeadGone = "lead-gone:"

// The rows Send keeps. rowSent and rowHeld are of one item each and end with its key.
const (
	rowSent   = "sent"   // the item was in a notification
	rowHeld   = "held"   // Check held the item back
	rowGroup  = "group"  // the last notification with a grouped item in it
	rowFailed = "failed" // the last post that failed
)

// A row is its name and its time, then, for an item's, the key's fields.
const (
	rowFields     = 2
	rowItemFields = 6
)

// File is a project's .swarm/notified.tsv: who sent what, and when. Each row holds keys and times alone.
type File struct {
	Store   iface.Store
	Now     func() time.Time
	Sleep   func(time.Duration)
	Project string // the project's folder, which must hold .swarm/
}

// Row is when the row called name was last written, zero when there is none.
func (f File) Row(name string) (time.Time, error) {
	rs, err := f.read()
	return rs.at(name, ""), err
}

// SetRow writes the row called name with the time now, and keeps every other row. Its error wraps
// dirlock.ErrHeld when a sender still holds the lock after setRowWait.
func (f File) SetRow(name string) error {
	return f.update(setRowWait, func(rs rows) error { return f.write(rs.set(name, "", f.Now())) })
}

// MoveRow drops each named row whose name starts with prefix, then writes the row called name, "" for none,
// with the time now. With no name and nothing to drop it takes no lock and writes nothing. Its error is
// SetRow's.
func (f File) MoveRow(prefix, name string) error {
	drop := func(r row) bool { return r.key == "" && r.name != "" && strings.HasPrefix(r.name, prefix) }
	rs, err := f.read()
	if err != nil {
		return err
	}
	if name == "" && !slices.ContainsFunc(rs, drop) {
		return nil
	}
	return f.update(setRowWait, func(rs rows) error {
		rs = rs.without(drop)
		if name != "" {
			rs = rs.set(name, "", f.Now())
		}
		return f.write(rs)
	})
}

// update is the way to every write of the file: it takes the lock, trying for wait, reads the file again
// and gives its rows to change, which writes what it makes of them before the lock goes.
func (f File) update(wait time.Duration, change func(rows) error) error {
	d := dirlock.Deps{Store: f.Store, Now: f.Now, Sleep: f.Sleep}
	l := dirlock.Lock{Path: f.Project + lockPath, Wait: wait, StaleAfter: lockStale}
	if err := dirlock.Take(d, l); err != nil {
		return err
	}
	defer func() { _ = dirlock.Release(f.Store, l.Path) }() // one left behind goes stale in a minute
	rs, err := f.read()
	if err != nil {
		return err
	}
	return change(rs)
}

// read gives the file's rows, none when there is no file yet.
func (f File) read() (rows, error) {
	b, err := f.Store.ReadFile(f.Project + recordPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rs rows
	for line := range strings.SplitSeq(string(b), "\n") {
		if line != "" {
			rs = append(rs, parseRow(line))
		}
	}
	return rs, nil
}

// write replaces the file whole with rs. Only a change that update runs may call it.
func (f File) write(rs rows) error {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(r.line + "\n")
	}
	return f.Store.WriteAtomic(f.Project+recordPath, []byte(b.String()))
}

// row is one line of the file. key is an item's, "" for a named row. A line this version cannot read has
// its line alone, so it is written back as it was and matches nothing.
type row struct {
	line string
	name string
	at   time.Time
	key  string
}

// parseRow reads line.
func parseRow(line string) row {
	r := row{line: line}
	f := strings.SplitN(line, keySep, rowFields+1)
	if len(f) < rowFields {
		return r
	}
	at, err := time.Parse(time.RFC3339Nano, f[1])
	if err != nil {
		return r
	}
	switch n := strings.Count(line, keySep) + 1; {
	case n == rowFields:
		r.name, r.at = f[0], at
	case n == rowItemFields && (f[0] == rowSent || f[0] == rowHeld):
		r.name, r.at, r.key = f[0], at, f[rowFields]
	}
	return r
}

// rows is the file's rows, in its order. Each method gives new rows and leaves these as they are.
type rows []row

// at is when the row with this name and key was written, zero when there is none.
func (rs rows) at(name, key string) time.Time {
	for _, r := range rs {
		if r.name == name && r.key == key {
			return r.at
		}
	}
	return time.Time{}
}

// without is rs less the rows drop picks.
func (rs rows) without(drop func(row) bool) rows {
	return slices.DeleteFunc(slices.Clone(rs), drop)
}

// set is rs with the row name and key at the time at. An item has one row, so its held row goes once it is sent.
func (rs rows) set(name, key string, at time.Time) rows {
	out := rs.without(func(r row) bool {
		if key == "" {
			return r.name == name && r.key == ""
		}
		return r.key == key
	})
	line := name + keySep + at.UTC().Format(time.RFC3339Nano)
	if key != "" {
		line += keySep + key
	}
	return append(out, parseRow(line))
}

// prune is rs less the rows of items that left the list, so one that comes back is a new wait. A row
// stays when its kind could not be read, when it was written since the list was read (another sender's),
// and when it is a merge of an item whose merge rows could not be read.
func (rs rows) prune(items []Item, read Read) rows {
	listed, unread := map[string]bool{}, map[string]bool{}
	for _, it := range items {
		listed[it.key()] = true
		if it.Kind == next.WaitMergeUnread {
			unread[clean(it.Slug)] = true
		}
	}
	return rs.without(func(r row) bool {
		if r.key == "" || listed[r.key] || !r.at.Before(read.At) {
			return false
		}
		f := strings.Split(r.key, keySep)
		kind, slug := next.WaitKind(f[0]), f[1]
		return slices.Contains(read.Kinds, kind) && !(kind == next.WaitMerge && unread[slug])
	})
}
