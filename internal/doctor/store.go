package doctor

import (
	"cmp"

	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// storeFile is the project's SQLite store, as the line names it.
const storeFile = ".swarm/store.db"

// Store is what doctor found of the project's SQLite store. At most one of Bytes, Damaged, Newer, CutShort
// and Unread is set; with none, no command has made the store yet.
type Store struct {
	Bytes    int64         // the size of a store with nothing wrong in it
	Damaged  string        // what SQLite says is wrong with it
	Newer    *StoreRelease // a later build than this one wrote it
	CutShort bool          // it holds a write that was cut short
	Unread   string        // why it could not be read or checked
}

// StoreRelease is the two releases of a store that a later build wrote.
type StoreRelease struct {
	Wrote string // the one that wrote it, "" when the store names none to install
	This  string // this copy's, "" when its plugin.json gives none
}

// checkStore is the line on the store. A project with none yet is ready: the first write makes it.
func checkStore(s Store) Result {
	const name = "store"
	switch {
	case s.Damaged != "":
		return missing(name, storeFile+" is damaged ("+s.Damaged+")",
			"none by hand: the next command that writes to it moves it aside, starts a new one and tells the lead where the old one is")
	case s.Newer != nil:
		by, install := "a later build of swarm-dev than this one", "the latest release"
		if s.Newer.Wrote != "" {
			by, install = "swarm-dev "+s.Newer.Wrote, s.Newer.Wrote+" or later"
		}
		this := cmp.Or(s.Newer.This, "a build that gives no release")
		return missing(name, storeFile+" was written by "+by+", and this is "+this+", which does not write to it",
			"install "+install+": swarm.sh update")
	case s.CutShort:
		return missing(name, storeFile+" cannot be read: a write to it was cut short",
			"none by hand: the next command that writes to it puts it right")
	case s.Unread != "":
		return missing(name, storeFile+" cannot be read: "+s.Unread,
			"see that you may read it and that nothing holds it, then run swarm.sh doctor again")
	case s.Bytes == 0:
		return ok(name, "not made yet ("+storeFile+")")
	}
	return ok(name, "fine, "+tidy.KBSize(s.Bytes/bytesPerKB)+" ("+storeFile+")")
}
