package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

// requestsTestAt is when a test's first request was made, to the millisecond the store keeps.
var requestsTestAt = time.UnixMilli(1_798_000_000_123)

// requestsTestRecord is testRecord with the binary's own steps, and no store yet.
func requestsTestRecord(t *testing.T) Record {
	t.Helper()
	r := testRecord(t, "p")
	r.steps = nil
	return r
}

// requestsTestAdd records a request for each of lines, a minute apart, and gives them as the store has them.
func requestsTestAdd(t *testing.T, r Record, lines ...string) []requests.Request {
	t.Helper()
	for i, line := range lines {
		if _, err := r.RequestAdd(line, false, requestsTestAt.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	return requestsTestAll(t, r)
}

// requestsTestAll is every request another Record of r's project reads.
func requestsTestAll(t *testing.T, r Record) []requests.Request {
	t.Helper()
	all, err := Record{Project: r.Project, Files: store.Files{}, Release: testRelease}.Requests()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// requestsTestFiles is the name of each file in r's .swarm/, the store's lock too.
func requestsTestFiles(t *testing.T, r Record) (names []string) {
	t.Helper()
	files, err := os.ReadDir(fileDir(r))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

// requestsTestPoint points q at the story a through the helper every change goes through, and gives it as it then is.
func requestsTestPoint(t *testing.T, r Record, q requests.Request) requests.Request {
	t.Helper()
	q2 := q
	q2.Points, q2.PointsTo, q2.Pointed = requests.Story, "a", requestsTestAt.Add(time.Hour)
	if err := r.requestsChange(q, true, "UPDATE requests SET points = ?, points_to = ?, pointed = ?", string(q2.Points), q2.PointsTo, q2.Pointed.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	return q2
}

// If the table took a row that is no request, this goes red: each case breaks one rule of a row it takes.
func TestRequestsTableRefuses(t *testing.T) {
	r := requestsTestRecord(t)
	columns := []string{"line", "owner", "standing", "opened", "points", "points_to", "pointed", "ended", "end"}
	insert := func(change map[string]any) error {
		row := map[string]any{"line": "a line", "owner": "lead", "standing": 0, "opened": 1, "points": "story", "points_to": "a", "pointed": 2, "ended": 3, "end": "done"}
		maps.Copy(row, change)
		var values []any
		for _, c := range columns {
			values = append(values, row[c])
		}
		return r.write(func(conn *sql.Conn) error {
			_, err := conn.ExecContext(context.Background(), "INSERT INTO requests ("+strings.Join(columns, ", ")+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", values...)
			return err
		})
	}
	for _, change := range []map[string]any{
		{},
		{"standing": 1, "end": "dropped"},
		{"points": "epic"},
		{"points": "pr"},
		{"points": nil, "points_to": nil, "pointed": nil},
		{"ended": nil, "end": nil},
	} {
		if err := insert(change); err != nil {
			t.Errorf("a row with %v gives %v, want it taken", change, err)
		}
	}
	taken := len(requestsTestAll(t, r))
	for _, c := range []struct {
		change map[string]any
		want   string // what SQLite's error names
	}{
		{map[string]any{"line": nil}, "requests.line"},
		{map[string]any{"owner": nil}, "requests.owner"},
		{map[string]any{"standing": nil}, "requests.standing"},
		{map[string]any{"opened": nil}, "requests.opened"},
		{map[string]any{"standing": 2}, "standing IN"},
		{map[string]any{"points": "task"}, "points IN"},
		{map[string]any{"end": "merged"}, "end IN"},
		{map[string]any{"points": nil}, "points_to IS NULL"},
		{map[string]any{"points_to": nil}, "points_to IS NULL"},
		{map[string]any{"pointed": nil}, "points_to IS NULL"},
		{map[string]any{"points": nil, "points_to": nil}, "points_to IS NULL"},
		{map[string]any{"points": nil, "pointed": nil}, "points_to IS NULL"},
		{map[string]any{"points_to": nil, "pointed": nil}, "points_to IS NULL"},
		{map[string]any{"ended": nil}, "ended IS NULL"},
		{map[string]any{"end": nil}, "ended IS NULL"},
		{map[string]any{"opened": requestsTestAt}, "requests.opened"},
	} {
		if err := insert(c.change); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("a row with %v gives %v, want an error that names %q", c.change, err, c.want)
		}
	}
	if got := len(requestsTestAll(t, r)); got != taken {
		t.Errorf("the table has %d rows, want the %d it took", got, taken)
	}
}

// If the newest request's id went to the next one once its row is deleted, this goes red.
func TestRequestAddGivesNoIDTwice(t *testing.T) {
	r := requestsTestRecord(t)
	requestsTestAdd(t, r, "one", "two", "three")
	checkTestExec(t, r, "DELETE FROM requests WHERE id = 3")
	if id, err := r.RequestAdd("four", false, requestsTestAt); id != 4 || err != nil {
		t.Errorf("the next request gets the id %d (%v), want 4", id, err)
	}
}

// If a request came back from another Record with a field lost or in another's place, this goes red.
func TestRequestsGivesEachField(t *testing.T) {
	r := requestsTestRecord(t)
	if id, err := r.RequestAdd("keep the docs short", true, requestsTestAt.Add(-time.Hour)); id != 1 || err != nil {
		t.Fatalf("RequestAdd gives %d, %v; want 1 and no error", id, err)
	}
	all := requestsTestAdd(t, r, "pointed", "done", "dropped")
	want := []requests.Request{
		{ID: 1, Line: "keep the docs short", Owner: "lead", Standing: true, Opened: requestsTestAt.Add(-time.Hour)},
		requestsTestPoint(t, r, all[1]),
		requestsTestPoint(t, r, all[2]),
		all[3],
	}
	want[2].Ended, want[2].End = requestsTestAt.Add(2*time.Hour), requests.Done
	want[3].Ended, want[3].End = requestsTestAt.Add(3*time.Hour), requests.Dropped
	for _, q := range want[2:] {
		open := q
		open.Ended, open.End = time.Time{}, ""
		if err := r.RequestEnd(open, q.End, q.Ended); err != nil {
			t.Errorf("RequestEnd of %q gives %v", q.Line, err)
		}
	}
	for i, line := range []string{"pointed", "done", "dropped"} {
		want[i+1].ID, want[i+1].Line, want[i+1].Owner = int64(i+2), line, "lead"
		want[i+1].Opened = requestsTestAt.Add(time.Duration(i) * time.Minute)
	}
	if got := requestsTestAll(t, r); !slices.Equal(got, want) {
		t.Errorf("Requests gives\n     %+v\nwant %+v", got, want)
	}
}

// If a store with no requests yet failed a read or gave one, or RequestEnd made or changed a file beside it,
// this goes red.
func TestRequestsWhereThereAreNone(t *testing.T) {
	for name, build := range map[string]func(Record){
		"no store":     func(Record) {},
		"an empty one": func(r Record) { repairTestWrite(t, r, File, "") },
		"one at number 0": func(r Record) {
			r.steps = writeTestSteps(0)
			if err := testAdd(r, "one", nil); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(r.Project, lockFile)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := requestsTestRecord(t)
			build(r)
			names, before := requestsTestFiles(t, r), repairTestAll(t, r)
			if all, err := r.Requests(); len(all) != 0 || err != nil {
				t.Errorf("Requests gives %v, %v; want none and no error", all, err)
			}
			const want = "request 1 changed or is not there; nothing was stored"
			if err := r.RequestEnd(requests.Request{ID: 1, Opened: requestsTestAt}, requests.Dropped, requestsTestAt); err == nil || err.Error() != want {
				t.Errorf("RequestEnd gives %v, want %s", err, want)
			}
			repairTestSame(t, r, before)
			if after := requestsTestFiles(t, r); !slices.Equal(after, names) {
				t.Errorf("the files are %q, want %q", after, names)
			}
		})
	}
}

// If the requests in a store of a later build, or in one at a number no build gives, read as none, or the
// error did not say what to install, this goes red. A read's error says nothing of storing; an end's does.
func TestRequestsOfAStoreItDoesNotKnow(t *testing.T) {
	r := requestsTestRecord(t)
	q := requestsTestAdd(t, r, "one")[0]
	checkTestExec(t, r, "PRAGMA user_version = 999; PRAGMA application_id = 60000")
	before := fileBytes(t, r)
	const newer = ".swarm/store.db was written by swarm-dev 0.60.0, and this is 0.57.0, which "
	const install = " Install 0.60.0 or later: swarm.sh update"
	all, err := r.Requests()
	if want := newer + "does not read it." + install; len(all) != 0 || err == nil || err.Error() != want {
		t.Errorf("Requests gives %v, %v; want %s", all, err, want)
	}
	err = r.RequestEnd(q, requests.Dropped, requestsTestAt)
	if want := newer + "does not write to it. Nothing was stored." + install; err == nil || err.Error() != want {
		t.Errorf("RequestEnd gives %v, want %s", err, want)
	}
	if !maps.Equal(fileBytes(t, r), before) {
		t.Error("the store's bytes changed")
	}

	low := requestsTestRecord(t)
	requestsTestAdd(t, low, "one")
	checkTestExec(t, low, "PRAGMA user_version = -1")
	if all, err := low.Requests(); len(all) != 0 || !errors.Is(err, iface.ErrRecordUnread) || !strings.Contains(err.Error(), "number -1") {
		t.Errorf("at number -1 Requests gives %v, %v; want ErrRecordUnread, which names the number", all, err)
	}
}

// requestsTestBetween is store.Files, but it runs between once, as a write starts and before it takes a lock. A
// read makes no folder, so what between does comes after RequestEnd's read.
type requestsTestBetween struct {
	store.Files
	between func()
}

func (f *requestsTestBetween) MkdirAll(path string) error {
	if run := f.between; run != nil {
		f.between = nil
		run()
	}
	return f.Files.MkdirAll(path)
}

// If RequestEnd ended a request that another process changed after the read, or another request that has its
// id by then, this goes red.
func TestRequestEndAfterAnotherChange(t *testing.T) {
	lost := func(t *testing.T, r Record) {
		repairTestWrite(t, r, File, repairTestJunk)
		if err := r.Mend(); err != nil {
			t.Fatal(err)
		}
	}
	for name, change := range map[string]func(*testing.T, Record){
		"dropped": func(t *testing.T, r Record) {
			checkTestExec(t, r, "UPDATE requests SET ended = 9, end = 'dropped'")
		},
		"deleted": func(t *testing.T, r Record) { checkTestExec(t, r, "DELETE FROM requests") },
		"pointed at an epic of that name": func(t *testing.T, r Record) {
			checkTestExec(t, r, "UPDATE requests SET points = 'epic'")
		},
		"pointed at another story": func(t *testing.T, r Record) {
			checkTestExec(t, r, "UPDATE requests SET points_to = 'b'")
		},
		"pointed at the same one again": func(t *testing.T, r Record) {
			checkTestExec(t, r, "UPDATE requests SET pointed = pointed + 1")
		},
		"lost to a repair": lost,
		"lost to a repair, and its id is another's of the same millisecond": func(t *testing.T, r Record) {
			lost(t, r)
			requestsTestPoint(t, r, requestsTestAdd(t, r, "another")[0])
		},
		"lost to a repair, and its id is another's of a later time": func(t *testing.T, r Record) {
			lost(t, r)
			requestsTestPoint(t, r, requestsTestAdd(t, r, "one")[0])
			checkTestExec(t, r, "UPDATE requests SET opened = opened + 1")
		},
		"lost to a repair, and its id is a standing one's": func(t *testing.T, r Record) {
			lost(t, r)
			requestsTestPoint(t, r, requestsTestAdd(t, r, "one")[0])
			checkTestExec(t, r, "UPDATE requests SET standing = 1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := requestsTestRecord(t)
			q := requestsTestPoint(t, r, requestsTestAdd(t, r, "one")[0])
			var before []requests.Request
			ends := r
			ends.Files = &requestsTestBetween{between: func() {
				change(t, r)
				before = requestsTestAll(t, r)
			}}
			const want = "request 1 changed or is not there; nothing was stored"
			if err := ends.RequestEnd(q, requests.Done, requestsTestAt); err == nil || err.Error() != want {
				t.Errorf("RequestEnd gives %v, want %s", err, want)
			}
			if after := requestsTestAll(t, r); !slices.Equal(after, before) {
				t.Errorf("the requests are\n     %+v\nwant %+v, as the other process left them", after, before)
			}
		})
	}
}

// If RequestEnd gave up where its read fails on a write that was cut short, this goes red.
func TestRequestEndAfterAWriteCutShort(t *testing.T) {
	source := requestsTestRecord(t)
	q := requestsTestAdd(t, source, "one")[0]
	r := fileCutShort(t, source)[0]
	r.steps = nil
	if all, err := r.Requests(); !errors.Is(err, iface.ErrRecordUnread) {
		t.Fatalf("Requests gives %v, %v; want ErrRecordUnread, or this store shows nothing", all, err)
	}
	if err := r.RequestEnd(q, requests.Dropped, requestsTestAt); err != nil {
		t.Errorf("RequestEnd gives %v", err)
	}
	if all := requestsTestAll(t, r); len(all) != 1 || all[0].End != requests.Dropped {
		t.Errorf("the requests are %+v, want the one, dropped", all)
	}
}

// If a request with no end of its own could be done, this goes red: nothing says that its work has ended.
func TestRequestEndRefusesDone(t *testing.T) {
	r := requestsTestRecord(t)
	if _, err := r.RequestAdd("standing", true, requestsTestAt); err != nil {
		t.Fatal(err)
	}
	all := requestsTestAdd(t, r, "points to nothing")
	requestsTestPoint(t, r, all[0])
	all = requestsTestAll(t, r)
	for _, q := range all {
		want := fmt.Sprintf("request %d is a standing one or points to nothing, so it cannot be done; nothing was stored", q.ID)
		if err := r.RequestEnd(q, requests.Done, requestsTestAt); err == nil || err.Error() != want {
			t.Errorf("RequestEnd of %q gives %v, want %s", q.Line, err, want)
		}
	}
	if got := requestsTestAll(t, r); !slices.Equal(got, all) {
		t.Errorf("the requests are %+v, want %+v", got, all)
	}
}

// If RequestAdd stored a line that the rule refuses, or made a store for one, this goes red.
func TestRequestAddRefusesALine(t *testing.T) {
	r := requestsTestRecord(t)
	for name, line := range map[string]string{
		"a raw 0x9b byte": "a\x9b31mb",
		"U+2028":          "a\u2028b",
		"U+202E":          "a\u202eb",
		"a line break":    "a\nb",
		"2,001 bytes":     strings.Repeat("a", 2001),
		"blanks":          " \u00a0 ",
	} {
		if id, err := r.RequestAdd(line, false, requestsTestAt); id != 0 || err == nil {
			t.Errorf("%s: RequestAdd gives %d, %v; want an error", name, id, err)
		}
	}
	if files := requestsTestFiles(t, r); len(files) != 0 {
		t.Errorf("RequestAdd left %q, want no file", files)
	}
}

// If a call on a damaged store told a row, as SQLite's own error does when one lands among the tables' names,
// or RequestEnd did not repair the store, this goes red.
func TestRequestsTellNoRow(t *testing.T) {
	const secret = "the text of a row"
	r := requestsTestRecord(t)
	q := requestsTestAdd(t, r, "one")[0]
	checkTestExec(t, r, "PRAGMA writable_schema = ON; UPDATE sqlite_schema SET name = '"+secret+"', sql = 'none' WHERE name = 'requests'")
	wants := func(call string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%s gives %v, want %q and no row", call, err, want)
		}
	}
	_, err := r.Requests()
	wants("Requests", err, "SQLITE_CORRUPT")
	if !checkMeansDamage(err) || !errors.Is(err, iface.ErrRecordUnread) {
		t.Errorf("Requests gives %#v, want an error that unwraps to SQLite's and to ErrRecordUnread", err)
	} else if quoted := (fileDamage{}); !errors.As(err, &quoted) || !strings.Contains(quoted.err.Error(), secret) {
		t.Fatalf("SQLite says %v, which quotes no row, so this test shows nothing", quoted.err)
	}
	state, _, why := r.State()
	if state != StateDamaged || !checkMeansDamage(why) {
		t.Errorf("State gives %q and %#v, want %q and an error that unwraps to SQLite's", state, why, StateDamaged)
	}
	wants("State", why, "SQLITE_CORRUPT")

	repairTestWrite(t, r, ".swarm/inbox", "a file") // so the store cannot be moved
	wants("RequestEnd", r.RequestEnd(q, requests.Dropped, requestsTestAt), "SQLITE_CORRUPT")
	if err := os.Remove(filepath.Join(r.Project, ".swarm/inbox")); err != nil {
		t.Fatal(err)
	}
	wants("RequestEnd", r.RequestEnd(q, requests.Dropped, requestsTestAt), "request 1 changed or is not there; nothing was stored")
	if all := requestsTestAll(t, r); len(all) != 0 {
		t.Errorf("the repaired store holds %+v, want none", all)
	}
}

// If processes that start together with no .swarm/ lost a request, gave an id twice or failed, this goes red.
func TestRequestAddFromFourProcesses(t *testing.T) {
	const children, rows = 4, 10
	r := Record{Project: t.TempDir(), Files: store.Files{}}
	var begins []func()
	var ends []func() (int, string)
	for i := range children {
		// The wait is long, so a busy machine fails no write.
		begin, end := writeStart(t, writeChild{Project: r.Project, Name: fmt.Sprintf("p%d", i), Rows: rows, Wait: writeBound, Requests: true})
		begins, ends = append(begins, begin), append(ends, end)
	}
	for _, begin := range begins {
		begin()
	}
	for i, end := range ends {
		if code, said := end(); code != 0 || said != "" {
			t.Errorf("process %d exits %d and prints %q, want 0 and nothing", i, code, said)
		}
	}
	lines, ids := map[string]bool{}, map[int64]bool{}
	for _, q := range requestsTestAll(t, r) {
		lines[q.Line], ids[q.ID] = true, true
	}
	if want := children * rows; len(lines) != want || len(ids) != want {
		t.Errorf("the store has %d lines and %d ids, want %d of each", len(lines), len(ids), want)
	}
}
