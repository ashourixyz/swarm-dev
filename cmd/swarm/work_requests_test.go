package main

// The requests' part of swarm.sh work (work_requests.go), run as work_test.go runs the rest.

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const (
	// workRequestsTestMark is in the line of each request.
	workRequestsTestMark = "zebra"
	// workRequestsTestLeads is the lead file under the root.
	workRequestsTestLeads = "proj/.swarm/lead/leads.tsv"
)

// workRequestsTestSQL runs statement on the project's store, with the driver cmd/swarm links.
func workRequestsTestSQL(f *workTestFx, statement string, args ...any) {
	f.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.proj, sqlite.File))
	tellMust(f.t, err)
	_, err = db.Exec(statement, args...)
	tellMust(f.t, errors.Join(err, db.Close()))
}

// workRequestsTestNew is a project with an open story a, which moved 10 days ago, and five requests: 1 points to
// a, 2 is a standing one, 3 points to nothing, 4 is done and 5 is dropped. Session A led when they were
// recorded, and B took the lead a day ago.
func workRequestsTestNew(t *testing.T) *workTestFx {
	t.Helper()
	f := workTestNew(t)
	f.item("stories/a", 10*24*time.Hour+time.Hour, "status: ready", "kind: code")
	r := sqlite.Record{Project: f.proj, Files: store.Files{}, Release: "1.0.0"}
	for i, line := range []string{"a story's", "standing", "nothing", "done", "dropped"} {
		_, err := r.RequestAdd(workRequestsTestMark+" "+line, line == "standing", f.now.Add(-time.Duration(7-i)*24*time.Hour-time.Hour))
		tellMust(t, err)
	}
	point := "UPDATE requests SET points = ?, points_to = ?, pointed = opened WHERE id = ?"
	workRequestsTestSQL(f, point, "story", "a", 1)
	workRequestsTestSQL(f, point, "pr", workTestPR, 4)
	all, err := r.Requests()
	tellMust(t, err)
	tellMust(t, r.RequestEnd(all[3], requests.Done, f.now.Add(-2*24*time.Hour-time.Hour)))
	tellMust(t, r.RequestEnd(all[4], requests.Dropped, f.now.Add(-24*time.Hour-time.Hour)))
	f.write(workRequestsTestLeads, "claim\tsess-A\t0\t-\t"+f.at(40*24*time.Hour)+"\nclaim\tsess-B\t0\t-\t"+f.at(24*time.Hour)+"\n")
	return f
}

// workRequestsTestPart is what work prints above the board's rows. Another exit than 0 fails the test.
func workRequestsTestPart(f *workTestFx, env ...string) string {
	f.t.Helper()
	out, code := f.run(env, "work")
	part, _, ok := strings.Cut(out, workHeading+"\n")
	if code != 0 || !ok {
		f.t.Fatalf("work exited %d and printed\n%s\nwant 0 and the board's rows", code, out)
	}
	return part
}

// Every request in the store is printed with its line, the first with its story's own last movement, and under
// them each session that led over the last 30 days. If a request were left out, the movement were the
// request's, or only the last lead were read, this goes red.
func TestWorkRequests(t *testing.T) {
	t.Parallel()
	f := workRequestsTestNew(t)
	day := func(n int) string { return f.at(time.Duration(n)*24*time.Hour + time.Hour) }
	got := workRequestsTestPart(f)
	want := workRequestsHeading + `
  request 1: owner lead, points to story a; recorded 7 d ago (` + day(7) + `), last moved 10 d ago (` + day(10) + ` board commit): zebra a story's
  request 2: owner lead, standing, points to nothing; recorded 6 d ago (` + day(6) + `), last touched then: zebra standing
  request 3: owner lead, points to nothing; recorded 5 d ago (` + day(5) + `), last touched then: zebra nothing
  request 4: owner lead, points to pr ` + workTestPR + `; recorded 4 d ago (` + day(4) + `), done 2 d ago (` + day(2) + `): zebra done
  request 5: owner lead, points to nothing; recorded 3 d ago (` + day(3) + `), dropped 1 d ago (` + day(1) + `): zebra dropped
Who led over the last 30 days, and so had the requests
  session sess-A: from `
	rest, ok := strings.CutPrefix(got, want)
	if !ok {
		t.Fatalf("work printed\n%s\nwant it to start\n%s", got, want)
	}
	from, rest, _ := strings.Cut(rest, " ")
	// 30 days before the run, which is later than the fixture's now.
	if at, err := time.Parse(time.RFC3339, from); err != nil || at.Before(f.now.Add(-30*24*time.Hour-time.Second)) || at.After(f.now.Add(-29*24*time.Hour)) {
		t.Errorf("session A led from %s (%v), want from 30 days ago", from, err)
	}
	if want := "to " + f.at(24*time.Hour) + "\n  session sess-B: since " + f.at(24*time.Hour) +
		"\n  who led before " + f.at(40*24*time.Hour) + " is not known: the lead file starts then\n\n"; rest != want {
		t.Errorf("after A's first time work printed\n%s\nwant\n%s", rest, want)
	}
}

// A lead file that cannot be read says so and why, and one that is not there says that no lead is recorded. If
// either were a list with nobody in it, this goes red.
func TestWorkRequestsNoLeads(t *testing.T) {
	t.Parallel()
	f := workRequestsTestNew(t)
	f.write(workRequestsTestLeads, "grab\n")
	if got, want := workRequestsTestPart(f), "\n  not known: "+f.proj+"/.swarm/lead/leads.tsv: line 1: 1 fields, not 5\n\n"; !strings.HasSuffix(got, want) {
		t.Errorf("with a broken lead file work printed\n%s\nwant it to end\n%s", got, want)
	}
	f.remove(workRequestsTestLeads)
	if got, want := workRequestsTestPart(f), "\n  not known: no lead is recorded on this machine\n\n"; !strings.HasSuffix(got, want) {
		t.Errorf("with no lead file work printed\n%s\nwant it to end\n%s", got, want)
	}
}

// An agent's run prints nothing of the requests, and the same as it does with no store, with a healthy store
// and with a damaged one. If either variable were not looked at, this goes red.
func TestWorkRequestsAgent(t *testing.T) {
	t.Parallel()
	f := workRequestsTestNew(t)
	agents := []string{"SWARM_AGENT=s", "SWARM_GH_CALLER=s"}
	run := func(env string) string {
		t.Helper()
		out, code := f.run([]string{env}, "work")
		if code != 0 || !strings.HasPrefix(out, workHeading+"\n  story a: ") {
			t.Errorf("with %s work exited %d and printed\n%s\nwant 0 and the board's rows alone", env, code, out)
		}
		return out
	}
	healthy := []string{run(agents[0]), run(agents[1])}
	f.write("proj/"+sqlite.File, strings.Repeat("garbage ", 1000))
	damaged := []string{run(agents[0]), run(agents[1])}
	f.remove("proj/" + sqlite.File)
	for i, env := range agents {
		if none := run(env); healthy[i] != none || damaged[i] != none || strings.Contains(healthy[i], workRequestsTestMark) {
			t.Errorf("with %s work printed\n%s\nbeside a store,\n%s\nbeside a damaged one and\n%s\nbeside none; want the same", env, healthy[i], damaged[i], none)
		}
	}
}

// A store that is damaged or that a newer version wrote says that the requests cannot be read and why, and
// never that there are none. If it failed the run, or read as an empty store, this goes red.
func TestWorkRequestsUnread(t *testing.T) {
	t.Parallel()
	f := workRequestsTestNew(t)
	const unread = workRequestsHeading + "\n  " + workRequestsUnread
	workRequestsTestSQL(f, "PRAGMA user_version = 999")
	workRequestsTestSQL(f, "PRAGMA application_id = 999000000")
	if got := workRequestsTestPart(f); !strings.HasPrefix(got, unread+".swarm/store.db was written by swarm-dev 999.0.0, and this is ") ||
		!strings.HasSuffix(got, ", which does not read it. Install 999.0.0 or later: swarm.sh update\n\n") {
		t.Errorf("beside a newer version's store work printed\n%s", got)
	}
	f.write("proj/"+sqlite.File, strings.Repeat("garbage ", 1000))
	if got, want := workRequestsTestPart(f), unread+"the store cannot be read: File opened that is not a database file (SQLITE_NOTADB)\n\n"; got != want {
		t.Errorf("beside a damaged store work printed\n%s\nwant\n%s", got, want)
	}
	f.remove("proj/" + sqlite.File)
	if got := workRequestsTestPart(f); got != workTestNoRequest {
		t.Errorf("beside no store work printed\n%s\nwant\n%s", got, workTestNoRequest)
	}
}
