package main

// The tests of next's request lines run swarm.sh's commands as processes of their own, over a real store.

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

const (
	// nextRequestsTestMark is in every request's line, and never in next's output.
	nextRequestsTestMark = "marker-of-a-request"
	nextRequestsTestExit = ", exit: carry on with it, or tell the user where it stands; swarm.sh work prints its words\n"
	// nextRequestsTestFront starts the front line of the fixture's held story.
	nextRequestsTestFront = "held h (paused), exit: "
)

// nextRequestsTestFx is a project with a held story, so next has a front line, and no store yet.
type nextRequestsTestFx struct{ root, project string }

func newNextRequestsTestFx(t *testing.T) nextRequestsTestFx {
	t.Helper()
	root := movedReportsRoot(t)
	f := nextRequestsTestFx{root: root, project: root + "/proj"}
	tellWrite(t, f.project+"/.claude/swarm/config", "board_dir = docs\n")
	tellWrite(t, f.project+"/docs/stories/h.md", "---\nkind: code\nstatus: ready\nheld_for: paused\n---\n# h\n")
	tellMust(t, os.MkdirAll(f.project+"/.swarm", 0o755))
	tellMust(t, os.MkdirAll(root+"/bin", 0o755))
	for name, body := range map[string]string{"herdr": "#!/bin/sh\nexit 1\n", "gh": "#!/bin/sh\nexit 1\n", "ps": movedLeadFilePs} {
		writeExecutable(t, root+"/bin/"+name, body)
	}
	return f
}

// add records a request made ago before now, as sqlite's own call does.
func (f nextRequestsTestFx) add(t *testing.T, standing bool, ago time.Duration) {
	t.Helper()
	r := sqlite.Record{Project: f.project, Files: store.Files{}, Release: "0.0.1"}
	_, err := r.RequestAdd("do it, "+nextRequestsTestMark, standing, time.Now().Add(-ago))
	tellMust(t, err)
}

// sql runs statements on the store, and keeps the connection, with what they locked, until the test ends or
// the returned func is called.
func (f nextRequestsTestFx) sql(t *testing.T, statements string) (done func()) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.project, sqlite.File)) // the driver cmd/swarm links
	tellMust(t, err)
	db.SetMaxOpenConns(1)
	_, err = db.Exec(statements)
	tellMust(t, err)
	done = func() { _ = db.Close() }
	t.Cleanup(done)
	return done
}

// store is the store's bytes.
func (f nextRequestsTestFx) store(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.project, sqlite.File))
	tellMust(t, err)
	return string(data)
}

// run runs command as the session with pid, and gives what it printed. It fails on any exit but 0, and on the
// words of a request.
func (f nextRequestsTestFx) run(t *testing.T, session, pid, command string) string {
	t.Helper()
	env := movedReportsEnv(t, f.root, leadfile.EnvSession+"="+session, leadfile.EnvPid+"="+pid)
	code, out := movedReportsRun(t, f.project, env, command)
	if code != 0 {
		t.Errorf("%s: exit %d, want 0; it printed\n%s", command, code, out)
	}
	if strings.Contains(out, nextRequestsTestMark) {
		t.Errorf("%s prints a request's words:\n%s", command, out)
	}
	return out
}

// next is run's next with no session of its own.
func (f nextRequestsTestFx) next(t *testing.T) string { return f.run(t, "", "", "next") }

// If a request were lost when another session takes the lead, came after a front line, reached the superseded
// session or _step, or the takeover wrote to the store, this goes red.
func TestNextRequestsOutliveTheLead(t *testing.T) {
	t.Parallel()
	f := newNextRequestsTestFx(t)
	f.run(t, "sess-a", "4242", "lead")
	f.add(t, false, 50*time.Hour)
	before := f.store(t)
	if out := f.run(t, "sess-b", "6161", "lead"); !strings.Contains(out, "took the lead from session sess-a") {
		t.Fatalf("the second session's lead prints %q, want that it took the lead", out)
	}
	if f.store(t) != before {
		t.Error("the takeover changed the store")
	}
	want := "request 1 is open (2 d)" + nextRequestsTestExit + nextRequestsTestFront
	if out := f.run(t, "sess-b", "6161", "next"); !strings.HasPrefix(out, want) {
		t.Errorf("the new lead's next prints\n%s\nwant it to start\n%s", out, want)
	}
	if out := f.run(t, "sess-a", "4242", "next"); !strings.HasPrefix(out, "superseded: ") || strings.Count(out, "\n") != 1 {
		t.Errorf("the first session's next prints\n%s\nwant its superseded: line alone", out)
	}
	if out := f.run(t, "sess-b", "6161", "_step"); strings.Contains(out, "request") {
		t.Errorf("_step prints\n%s\nwant no request line", out)
	}
	if f.store(t) != before {
		t.Error("next changed the store")
	}
}

// If a standing request lost its mark, or a done or a dropped one were named, this goes red.
func TestNextRequestsNamesTheOpenOnes(t *testing.T) {
	t.Parallel()
	f := newNextRequestsTestFx(t)
	bare := f.next(t)
	for _, standing := range []bool{false, false, true} {
		f.add(t, standing, 3*time.Hour+time.Minute)
	}
	f.sql(t, `UPDATE requests SET points = 'story', points_to = 'a', pointed = 1, ended = 2, end = 'done' WHERE id = 1;
		UPDATE requests SET ended = 2, end = 'dropped' WHERE id = 2`)()
	if out, want := f.next(t), "request 3 is open (standing, 3 h)"+nextRequestsTestExit+bare; out != want {
		t.Errorf("next prints\n%s\nwant\n%s", out, want)
	}
	f.sql(t, "UPDATE requests SET ended = 2, end = 'dropped' WHERE id = 3")()
	if out := f.next(t); out != bare {
		t.Errorf("with no open request next prints\n%s\nwant it as with no store\n%s", out, bare)
	}
}

// If next said nothing of a store it cannot read, changed its other lines or its exit for one, wrote to it or
// told what it holds, this goes red.
func TestNextRequestsUnread(t *testing.T) {
	t.Parallel()
	const unread = "requests could not be read ("
	for name, c := range map[string]struct {
		statements string // run on a store with one open request
		garbage    bool   // the store is then no SQLite file
		held       bool   // the statements' connection stays open while next runs
		want       string // what next's first line starts with
	}{
		"no SQLite file":              {garbage: true, want: unread + "the store cannot be read: "},
		"damaged, its schema's words": {statements: "PRAGMA writable_schema = ON; UPDATE sqlite_schema SET name = '" + nextRequestsTestMark + "', sql = 'none' WHERE name = 'requests'", want: unread + "the store cannot be read: "},
		"damaged, its columns moved":  {statements: "PRAGMA writable_schema = ON; UPDATE sqlite_schema SET sql = replace(replace(replace(sql, 'line TEXT', 'x TEXT'), 'opened INTEGER', 'line INTEGER'), 'x TEXT', 'opened TEXT') WHERE name = 'requests'", want: unread + "the store cannot be read: a row of its requests cannot be read), "},
		"a newer version's":           {statements: "PRAGMA user_version = 999; PRAGMA application_id = 999000000", want: unread + ".swarm/store.db was written by swarm-dev 999.0.0, "},
		"locked by a write":           {statements: "BEGIN EXCLUSIVE", held: true, want: unread + "the store cannot be read: database is locked"},
		"a write open, not locked":    {statements: "BEGIN IMMEDIATE", held: true, want: "request 1 is open (1 min)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newNextRequestsTestFx(t)
			bare := f.next(t)
			f.add(t, false, time.Minute)
			before := f.store(t) // not while the test holds a lock: closing the file would drop it
			if c.garbage {
				tellMust(t, os.WriteFile(filepath.Join(f.project, sqlite.File), []byte(nextRequestsTestMark), 0o600))
			} else if done := f.sql(t, c.statements); !c.held {
				done()
			}
			if !c.held {
				before = f.store(t)
			}
			line, rest, _ := strings.Cut(f.next(t), "\n")
			if !strings.HasPrefix(line, c.want) {
				t.Errorf("next's first line is\n%s\nwant one that starts\n%s", line, c.want)
			}
			if rest != bare {
				t.Errorf("after that line next prints\n%s\nwant it as with no store\n%s", rest, bare)
			}
			if f.store(t) != before {
				t.Error("next changed the store")
			}
			if _, err := os.Stat(filepath.Join(f.project, sqlite.File+"-journal")); !c.held && !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the journal's stat gives %v, want none there", err)
			}
		})
	}
}
