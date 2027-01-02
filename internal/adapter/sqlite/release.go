package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
)

// releaseForm is a release, x.y.z, each part below releaseBase and with no leading zero.
var releaseForm = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})$`)

// releaseBase is what each part of a release counts up to in its number.
const releaseBase = 1000

// ReleaseError is the error of a write to a store whose tables are at a higher number than this binary's
// steps, so a later build wrote it. The write stored nothing. Requests gives one too, with Read set.
type ReleaseError struct {
	Wrote string // the release that wrote the store; "" when the store names none above This
	This  string // this binary's release, as its Record gives it; "" when that gives none
	Read  bool   // the call was a read, so the error does not say that nothing was stored
}

func (e *ReleaseError) Error() string {
	this := cmp.Or(e.This, "a build that gives no release")
	refuses := "does not write to it. Nothing was stored."
	if e.Read {
		refuses = "does not read it."
	}
	if e.Wrote == "" {
		return fmt.Sprintf("%s was written by a later build of swarm-dev than this one, and this is %s, which %s Install the latest release: swarm.sh update", File, this, refuses)
	}
	return fmt.Sprintf("%s was written by swarm-dev %s, and this is %s, which %s Install %s or later: swarm.sh update", File, e.Wrote, this, refuses, e.Wrote)
}

// releaseNumber is release as the store's PRAGMA application_id holds it: 57000 for 0.57.0.
func releaseNumber(release string) (int, error) {
	parts := releaseForm.FindStringSubmatch(release)
	if parts == nil {
		return 0, fmt.Errorf("this binary's release is %q, not x.y.z with each part below %d", release, releaseBase)
	}
	number := 0
	for _, part := range parts[1:] {
		n, err := strconv.Atoi(part)
		if err != nil {
			return 0, err
		}
		number = number*releaseBase + n
	}
	return number, nil
}

// releaseNewer is the error of a write by the release this to conn's store, which a later build wrote: a
// *ReleaseError, or why the store's own release could not be read. A store that recorded none holds 0.
// One that recorded this release or a lower one was written by a build made between two releases, which
// has the last one's number, so there is no release to name.
func releaseNewer(conn *sql.Conn, this string) error {
	var wrote int
	if err := conn.QueryRowContext(context.Background(), "PRAGMA application_id").Scan(&wrote); err != nil {
		return err
	}
	newer := &ReleaseError{This: this}
	own, _ := releaseNumber(this) // 0 for a release that is not x.y.z, which any recorded one is above
	if wrote > own {
		newer.Wrote = fmt.Sprintf("%d.%d.%d", wrote/releaseBase/releaseBase, wrote/releaseBase%releaseBase, wrote%releaseBase)
	}
	return newer
}
