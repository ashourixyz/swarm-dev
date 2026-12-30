// Package gocache holds the rules for Go's build cache: what a trim removes once the cache passes the
// go_cache_gb setting or the disk runs low, and the lines that say so. swarm.sh tidy --yes
// runs it in swarm-dev's own project (cmd/swarm's goCacheTrim), and doctor reads the cache's size through it. It reaches the cache only
// through iface.GoCacheStore.
package gocache

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

const (
	gb = 1 << 30
	kb = 1 << 10

	// InUse is how long after its last recorded use an entry is kept, whatever the size: a build going
	// now may be reading it, and removing it then fails that build. go records a use at most once an
	// hour, so an entry this old has gone unused for an hour or more.
	InUse = 2 * time.Hour
	// LowDisk is the free space under which a trim removes every entry not in use, whatever the
	// cache's size.
	LowDisk = 10 * gb
	// maxGB is the most go_cache_gb counts as, a petabyte, so a longer number cannot overflow.
	maxGB = 1 << 20
	// A trim over the limit goes on to trimPercent of it, so the next tidy has room before it trims again.
	trimPercent = 75
)

// Size is the entries' size on disk, in bytes.
func Size(entries []iface.GoCacheEntry) int64 {
	var n int64
	for _, e := range entries {
		n += e.Bytes
	}
	return n
}

// Plan gives the entries a trim removes, the longest unused first: none while the cache is at or under
// limit bytes and the disk has LowDisk free. Over the limit it takes the cache down to trimPercent of it,
// and on a low disk it takes every entry. Neither takes one used within InUse of now.
func Plan(entries []iface.GoCacheEntry, limit, free int64, now time.Time) []iface.GoCacheEntry {
	size, target := Size(entries), limit*trimPercent/100
	switch {
	case free < LowDisk:
		target = 0
	case size <= limit:
		return nil
	}
	oldest := slices.Clone(entries)
	slices.SortFunc(oldest, func(a, b iface.GoCacheEntry) int { return a.Used.Compare(b.Used) })
	for i, e := range oldest {
		if size <= target || now.Sub(e.Used) < InUse {
			return oldest[:i]
		}
		size -= e.Bytes
	}
	return oldest
}

// Trim trims the cache at dir as Plan says, with limitGB the go_cache_gb setting, and gives the line that
// says what it freed, or that nothing could go. The line is empty when the cache needs no trim, which a
// limit of 0 always gives. An entry used since it was listed is kept. The error is for a cache or a disk
// that could not be read, or the first entry that could not be removed; the line is then still what was
// freed.
func Trim(st iface.GoCacheStore, dir string, limitGB int64, now time.Time) (string, error) {
	if limitGB == 0 {
		return "", nil
	}
	entries, err := st.GoCacheEntries(dir)
	if len(entries) == 0 {
		return "", err
	}
	free, freeErr := st.DiskFree(dir)
	if freeErr != nil {
		return "", errors.Join(err, freeErr)
	}
	limit, size := min(limitGB, maxGB)*gb, Size(entries)
	if size <= limit && free >= LowDisk {
		return "", err
	}
	gone, freed, removeErr := remove(st, Plan(entries, limit, free, now))
	why := fmt.Sprintf("over go_cache_gb = %d", limitGB)
	if free < LowDisk {
		why = "with only " + human(free) + " of disk free"
	}
	line := fmt.Sprintf("go cache: %s in %s, %s: ", human(size), dir, why)
	if gone == 0 {
		return line + "freed nothing, as no entry could go (each used in the last 2 hours is kept)", errors.Join(err, removeErr)
	}
	return line + fmt.Sprintf("freed %s (%d entries, the longest unused first), leaving %s", human(freed), gone, human(size-freed)),
		errors.Join(err, removeErr)
}

// remove removes each entry whose mtime is still the one listed, and gives how many went, their size and
// the first error. One that another trim removed first counts for that trim.
func remove(st iface.GoCacheStore, entries []iface.GoCacheEntry) (gone int, freed int64, first error) {
	for _, e := range entries {
		info, err := st.Lstat(e.Path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !info.ModTime().Equal(e.Used) {
			continue
		}
		if err == nil {
			err = st.RemoveAll(e.Path)
		}
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		gone++
		freed += e.Bytes
	}
	return gone, freed, first
}

// human is n bytes as swarm.sh tidy prints a size.
func human(n int64) string { return tidy.KBSize(n / kb) }
