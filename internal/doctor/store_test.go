package doctor

import (
	"strings"
	"testing"
)

// If a form of the store's line changes, fails doctor when nothing is wrong or passes when something is, or
// gives a size or a 0 for a store that cannot be read, this goes red.
func TestStoreLine(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		name string
		s    Store
		exit int
		want string
	}{
		{"none", Store{}, 0, "ok: store: not made yet (.swarm/store.db)"},
		{"fine", Store{Bytes: 40 << 10}, 0, "ok: store: fine, 40 KB (.swarm/store.db)"},
		{"fine and large", Store{Bytes: 1.5 * gb}, 0, "ok: store: fine, 1.5 GB (.swarm/store.db)"},
		{"damaged", Store{Damaged: "file is not a database (26)"}, 1,
			"missing: store: .swarm/store.db is damaged (file is not a database (26)). Fix: none by hand: the next command that writes to it moves it aside, starts a new one and tells the lead where the old one is"},
		{"newer", Store{Newer: &StoreRelease{Wrote: "0.60.0", This: "0.58.1"}}, 1,
			"missing: store: .swarm/store.db was written by swarm-dev 0.60.0, and this is 0.58.1, which does not write to it. Fix: install 0.60.0 or later: swarm.sh update"},
		{"newer, with no release to name", Store{Newer: &StoreRelease{This: "0.58.1"}}, 1,
			"missing: store: .swarm/store.db was written by a later build of swarm-dev than this one, and this is 0.58.1, which does not write to it. Fix: install the latest release: swarm.sh update"},
		{"newer than a copy with no release", Store{Newer: &StoreRelease{Wrote: "0.60.0"}}, 1,
			"missing: store: .swarm/store.db was written by swarm-dev 0.60.0, and this is a build that gives no release, which does not write to it. Fix: install 0.60.0 or later: swarm.sh update"},
		{"unread", Store{Unread: "permission denied"}, 1,
			"missing: store: .swarm/store.db cannot be read: permission denied. Fix: see that you may read it and that nothing holds it, then run swarm.sh doctor again"},
		{"cut short", Store{CutShort: true}, 1,
			"missing: store: .swarm/store.db cannot be read: a write to it was cut short. Fix: none by hand: the next command that writes to it puts it right"},
	} {
		got := checkStore(c.s)
		if exit := Exit([]Result{got}); got.Line() != c.want || exit != c.exit {
			t.Errorf("%s: exit %d and\n%s\nwant exit %d and\n%s", c.name, exit, got.Line(), c.exit, c.want)
		}
		if unread := c.s.Unread != "" || c.s.CutShort; unread && strings.ContainsAny(got.Line(), "0123456789") {
			t.Errorf("%s: the line has a number, which a store that cannot be read has none of: %s", c.name, got.Line())
		}
	}
}
