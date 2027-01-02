package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
)

// releaseAs is r as the release release with n steps.
func releaseAs(r Record, release string, n int) Record {
	r.Release, r.steps = release, writeTestSteps(n)
	return r
}

// releaseWrite writes one row as r, and fails the test when it cannot.
func releaseWrite(t *testing.T, r Record) {
	t.Helper()
	if err := writeTestRow(r, "row", nil); err != nil {
		t.Fatal(err)
	}
}

// releaseWant fails unless r's store is at number and recorded wrote, as PRAGMA application_id holds it.
func releaseWant(t *testing.T, r Record, number, wrote int) {
	t.Helper()
	var gotNumber, gotWrote int
	if _, err := r.read(func(conn *sql.Conn) error {
		return conn.QueryRowContext(context.Background(), "SELECT user_version, application_id FROM pragma_user_version, pragma_application_id").Scan(&gotNumber, &gotWrote)
	}); err != nil {
		t.Fatal(err)
	}
	if gotNumber != number || gotWrote != wrote {
		t.Errorf("the store is at number %d and recorded release %d, want %d and %d", gotNumber, gotWrote, number, wrote)
	}
}

// releaseRefused fails unless a write as r gives the *ReleaseError want, which says said, and leaves the
// store's bytes as they were.
func releaseRefused(t *testing.T, r Record, want ReleaseError, said string) {
	t.Helper()
	before := writeTestBytes(t, r)
	err := writeTestRow(r, "new", nil)
	var got *ReleaseError
	if !errors.As(err, &got) || *got != want || err.Error() != said {
		t.Errorf("the write gives %#v, which says\n     %v\nwant %#v, which says\n     %s", got, err, want, said)
	}
	if !bytes.Equal(writeTestBytes(t, r), before) {
		t.Error("the write that was refused changed the store's bytes")
	}
}

// If a store did not record the release that wrote it, or an older one wrote to it all the same, this
// goes red.
func TestReleaseNamesTheNewerOne(t *testing.T) {
	r := testRecord(t, "p")
	releaseWrite(t, releaseAs(r, "0.60.0", 3))
	releaseRefused(t, releaseAs(r, "0.58.1", 2), ReleaseError{Wrote: "0.60.0", This: "0.58.1"},
		".swarm/store.db was written by swarm-dev 0.60.0, and this is 0.58.1, which does not write to it. Nothing was stored. Install 0.60.0 or later: swarm.sh update")
	releaseRefused(t, releaseAs(r, "", 2), ReleaseError{Wrote: "0.60.0"},
		".swarm/store.db was written by swarm-dev 0.60.0, and this is a build that gives no release, which does not write to it. Nothing was stored. Install 0.60.0 or later: swarm.sh update")
	releaseWrite(t, releaseAs(r, "12.345.678", 4))
	releaseRefused(t, releaseAs(r, "12.345.677", 3), ReleaseError{Wrote: "12.345.678", This: "12.345.677"},
		".swarm/store.db was written by swarm-dev 12.345.678, and this is 12.345.677, which does not write to it. Nothing was stored. Install 12.345.678 or later: swarm.sh update")
}

// If a write that changes no table recorded its release, one that changes them did not, or a step that
// fails left either number moved, this goes red.
func TestReleaseIsRecordedWithTheNumber(t *testing.T) {
	r := testRecord(t, "p")
	releaseWrite(t, releaseAs(r, "0.60.0", 3))
	releaseWant(t, r, 3, 60_000)
	releaseWrite(t, releaseAs(r, "0.61.0", 3))
	releaseWant(t, r, 3, 60_000)
	fails := releaseAs(r, "0.61.0", 0)
	fails.steps = writeTestSteps(3, "INSERT INTO missing VALUES (1);")
	if err := writeTestRow(fails, "new", nil); err == nil {
		t.Error("a write whose step fails gives no error")
	}
	releaseWant(t, r, 3, 60_000)
	releaseWrite(t, releaseAs(r, "0.61.0", 4))
	releaseWant(t, r, 4, 61_000)
}

// If a store that names no release above this binary's gave 0.0.0, a number below 0 or this binary's own
// release as the one to install, this goes red.
func TestReleaseOfALaterBuild(t *testing.T) {
	for _, wrote := range []int{0, -1, 57_000, 60_000} {
		t.Run(fmt.Sprint(wrote), func(t *testing.T) {
			r := testRecord(t, "p")
			newer := releaseAs(r, "0.60.0", 3)
			releaseWrite(t, newer)
			if err := newer.write(func(conn *sql.Conn) error {
				_, err := conn.ExecContext(context.Background(), fmt.Sprintf("PRAGMA application_id = %d", wrote))
				return err
			}); err != nil {
				t.Fatal(err)
			}
			releaseWant(t, r, 3, wrote)
			releaseRefused(t, releaseAs(r, "0.60.0", 2), ReleaseError{This: "0.60.0"},
				".swarm/store.db was written by a later build of swarm-dev than this one, and this is 0.60.0, which does not write to it. Nothing was stored. Install the latest release: swarm.sh update")
		})
	}
}

// If a write changed the tables with no release to record, or with one its number cannot hold, this goes red.
func TestReleaseThatIsNone(t *testing.T) {
	for _, release := range []string{"", "1.2", "1.1000.0", "x", "1000.0.0", "0.0.1000", "v0.57.0", "0.57.0-rc1", "0.57.0\n", "0.057.0", "0.-1.0"} {
		t.Run(release, func(t *testing.T) {
			r := releaseAs(testRecord(t, "p"), release, 1)
			want := fmt.Sprintf("update the tables of .swarm/store.db: this binary's release is %q, not x.y.z with each part below 1000", release)
			if err := writeTestRow(r, "new", nil); err == nil || err.Error() != want {
				t.Errorf("the write gives %v, want %s", err, want)
			}
			if got := writeTestColumn(t, r, "SELECT name FROM sqlite_schema"); len(got) != 0 {
				t.Errorf("the write made the tables %q, want none", got)
			}
			releaseWrite(t, releaseAs(r, testRelease, 1))
			if err := writeTestRow(r, "new", nil); err != nil {
				t.Errorf("a write that changes no table gives %v, want no error", err)
			}
		})
	}
}
