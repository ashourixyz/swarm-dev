package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const requestPointTestPR = "https://github.com/o/r/pull/12"

// requestPointTestBetween is store.Files, but it runs between once, as a write starts and after the
// command's read, which makes no folder.
type requestPointTestBetween struct {
	store.Files
	between func()
}

func (f *requestPointTestBetween) MkdirAll(path string) error {
	if run := f.between; run != nil {
		f.between = nil
		run()
	}
	return f.Files.MkdirAll(path)
}

// requestPointTestProject is requestTestProject with a request stored for each of lines, and a board.
func requestPointTestProject(t *testing.T, lines ...string) string {
	t.Helper()
	proj := requestTestProject(t)
	for path, text := range map[string]string{
		"stories/a-story": "status: marked-4711", "stories/a-done-one": "status: done", "stories/ended-in-its-state": "status: ready",
		"stories/shared": "status: ready", "epics/shared": "status: active",
		"epics/an-epic": "status: active", "epics/a-done-epic": "status: done",
	} {
		leadStopWrite(t, proj+"/docs/"+path+".md", "---\n"+text+"\n---\n")
	}
	leadStopWrite(t, proj+"/.swarm/board-state/stories/ended-in-its-state", "status: done\n")
	for _, line := range lines {
		if got := requestTestRun(t, proj, "add", requestTestFile(t, proj, line)); got.code != 0 {
			t.Fatalf("code %d, stderr %q", got.code, got.stderr)
		}
	}
	return proj
}

// requestPointTestRun is requestTestRun with the board docs/ in the frame. between, when it is not nil, runs
// after the command's read and before its write.
func requestPointTestRun(t *testing.T, proj string, between func(), args ...string) result {
	t.Helper()
	env := []string{envProject + "=" + proj, envBoard + "=" + proj + "/docs", envHome + "=" + tellRepo(t)}
	return runFunc(t, env, "", func(c *call) int {
		record := recordStore(c)
		record.Wait = requestTestWait
		record.Files = &requestPointTestBetween{between: between}
		return requestCmd(c, record)
	}, args...)
}

// requestPointTestNoGh puts a gh first on PATH that leaves a file, and fails the test when it ran.
func requestPointTestNoGh(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, dir+"/gh", "#!/bin/sh\n: > '"+dir+"/ran'\n")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Cleanup(func() {
		if (store.Files{}).IsFile(dir + "/ran") {
			t.Error("a verb ran gh")
		}
	})
}

// If point lost the kind, the name or the time, stored how the item stands, refused to point a request again,
// or ran gh, this goes red.
func TestRequestPointStoresWhereItPoints(t *testing.T) {
	requestPointTestNoGh(t)
	proj := requestPointTestProject(t, "one", "two")
	for _, to := range []struct{ kind, name string }{{"story", "a-story"}, {"epic", "an-epic"}, {"pr", requestPointTestPR}} {
		want := requestTestAll(t, proj)
		before := clock.Real().Truncate(time.Millisecond)
		requestTestWant(t, requestPointTestRun(t, proj, nil, "point", "2", to.kind, to.name), 0, "request 2: points to "+to.kind+" "+to.name+"\n", "")
		got := requestTestAll(t, proj)
		if at := got[1].Pointed; at.Before(before) || at.After(clock.Real()) {
			t.Errorf("request 2 was pointed at %s, want %s or just after", at, before)
		}
		want[1].Points, want[1].PointsTo, want[1].Pointed = requests.Kind(to.kind), to.name, got[1].Pointed
		if !slices.Equal(got, want) {
			t.Errorf("the store holds\n     %+v\nwant %+v", got, want)
		}
		if holds := requestTestHolds(t, proj+"/.swarm", "marked-4711"); len(holds) != 0 {
			t.Errorf("the story's status is in %q", holds)
		}
	}
}

// If point took something that no request can point to, or refused it in words that quote it, this goes red.
func TestRequestPointRefusesWhatIsNotThere(t *testing.T) {
	requestPointTestNoGh(t)
	proj := requestPointTestProject(t, "one")
	before := handoverRead(t, filepath.Join(proj, sqlite.File))
	const form = "the PR's URL is not of the form https://github.com/<owner>/<repo>/pull/<number>"
	const shared, slug = "the board has a story and an epic with that slug, and nothing could tell which of them finished", "the slug is empty or has a character other than a-z, 0-9 and -"
	for _, tc := range []struct{ kind, to, want string }{
		{"story", "no-file", "the board has no story with that slug"},
		{"epic", "no-file", "the board has no epic with that slug"},
		{"epic", "a-story", "that slug is a story's, not an epic's"},
		{"story", "an-epic", "that slug is an epic's, not a story's"},
		{"story", "shared", shared},
		{"epic", "shared", shared},
		{"story", "a-done-one", "that story is done"},
		{"story", "ended-in-its-state", "that story is done"},
		{"epic", "a-done-epic", "that epic is done"},
		{"story", "../stories/a-story", slug},
		{"story", "", slug},
		{"story", requestPointTestPR, slug},
		{"pr", "a-story", form},
		{"pr", requestPointTestPR + "/files", form},
		{"pr", "https://github.com/o/r/issues/12", form},
	} {
		requestTestWant(t, requestPointTestRun(t, proj, nil, "point", "1", tc.kind, tc.to), 1, "", "swarm: request: "+tc.want+"; nothing was stored\n")
	}
	for _, args := range [][]string{{"1"}, {"1", "story"}, {"1", "a-story"}, {"1", "task", "a-story"}, {"1", "Story", "a-story"}, {"1", "story", "a", "b"}} {
		requestTestWant(t, requestPointTestRun(t, proj, nil, append([]string{"point"}, args...)...), exitUsage, "", requestTestUsage+"\n")
	}
	if handoverRead(t, filepath.Join(proj, sqlite.File)) != before {
		t.Error("a refusal changed the store's bytes")
	}
}

// If drop left a request open, a standing one too, or gave it no date or another end, this goes red.
func TestRequestDropEndsARequest(t *testing.T) {
	requestPointTestNoGh(t)
	proj := requestPointTestProject(t, "one")
	requestTestWant(t, requestTestRun(t, proj, "add", requestStanding, requestTestFile(t, proj, "two")), 0, "request 2: recorded\n", "")
	want := requestTestAll(t, proj)
	before := clock.Real().Truncate(time.Millisecond)
	for i, q := range want {
		requestTestWant(t, requestPointTestRun(t, proj, nil, "drop", fmt.Sprint(q.ID)), 0, fmt.Sprintf("request %d: dropped\n", q.ID), "")
		got := requestTestAll(t, proj)
		if at := got[i].Ended; at.Before(before) || at.After(clock.Real()) {
			t.Errorf("request %d ended at %s, want %s or just after", q.ID, at, before)
		}
		want[i].End, want[i].Ended = requests.Dropped, got[i].Ended
		if !slices.Equal(got, want) {
			t.Errorf("the store holds\n     %+v\nwant %+v", got, want)
		}
	}
}

// If a verb took an id that is not there or is only part of one, or changed a request that has ended, this
// goes red.
func TestRequestPointNamesTheID(t *testing.T) {
	proj := requestPointTestProject(t, "one", "two")
	requestTestWant(t, requestPointTestRun(t, proj, nil, "drop", "1"), 0, "request 1: dropped\n", "")
	before := handoverRead(t, filepath.Join(proj, sqlite.File))
	verbs := map[string][]string{"point": {"story", "a-story"}, "drop": nil, "forget": nil}
	for verb, rest := range verbs {
		refused := func(id, want string) {
			t.Helper()
			requestTestWant(t, requestPointTestRun(t, proj, nil, append([]string{verb, id}, rest...)...), 1, "", "swarm: request: "+want+"; nothing was stored\n")
		}
		refused("21", "request 21 is not there")
		for _, id := range []string{"", "2x", "02", "+2", " 2", "2.0", "99999999999999999999"} {
			refused(id, "the id is not a whole number, such as the 3 of request 3")
		}
		if verb != "forget" {
			refused("1", "request 1 has ended already (dropped)")
		}
	}
	if handoverRead(t, filepath.Join(proj, sqlite.File)) != before {
		t.Error("a refusal changed the store's bytes")
	}
}

// If forget left the words in a file of .swarm/, events.tsv too, while another process has the store open, or
// kept a request that has ended, this goes red. The command runs in a process of its own, and this one holds
// the store open.
func TestRequestForgetLeavesNoWords(t *testing.T) {
	const marker = "zebra-4711"
	requestPointTestNoGh(t)
	proj := requestPointTestProject(t, "kept")
	env := append(os.Environ(), "SWARM_PROJECT="+proj)
	run := func(want string, args ...string) {
		t.Helper()
		if code, out := requestTestProcess(t, env, "", args...); code != 0 || out != want {
			t.Errorf("%q: code %d and %q, want 0 and %q", args, code, out, want)
		}
	}
	file := requestTestFile(t, proj, "please fix "+marker)
	run("request 2: recorded\n", "add", file)
	run("request 3: recorded\n", "add", file)
	tellMust(t, os.Remove(file))
	run("request 3: dropped\n", "drop", "3")
	if holds := requestTestHolds(t, proj+"/.swarm", marker); !slices.Equal(holds, []string{filepath.Join(proj, sqlite.File)}) {
		t.Fatalf("the words are in %q before the forget, want the store alone", holds)
	}

	db, err := sql.Open("sqlite", filepath.Join(proj, sqlite.File))
	tellMust(t, err)
	defer func() { tellMust(t, db.Close()) }()
	db.SetMaxOpenConns(1)
	var rows int
	tellMust(t, db.QueryRow("SELECT count(*) FROM requests").Scan(&rows)) // the connection stays open, and holds no lock
	run("request 2: removed from the store\n", "forget", "2")
	run("request 3: removed from the store\n", "forget", "3")
	if holds := requestTestHolds(t, proj+"/.swarm", marker); len(holds) != 0 {
		t.Errorf("the words are still in %q", holds)
	}
	if lines := requestTestLines(t, proj); !slices.Equal(lines, []string{"kept"}) {
		t.Errorf("the store holds %q, want the other request", lines)
	}
}

// If a verb changed a request that another process changed after the verb read it, this goes red.
func TestRequestPointAfterTheReadChanged(t *testing.T) {
	for _, args := range [][]string{{"point", "1", "story", "a-story"}, {"drop", "1"}, {"forget", "1"}} {
		proj := requestPointTestProject(t, "one")
		var before []requests.Request
		got := requestPointTestRun(t, proj, func() {
			requestTestWant(t, requestPointTestRun(t, proj, nil, "point", "1", "epic", "an-epic"), 0, "request 1: points to epic an-epic\n", "")
			before = requestTestAll(t, proj)
		}, args...)
		requestTestWant(t, got, 1, "", "swarm: request: request 1 changed or is not there; nothing was stored\n")
		if after := requestTestAll(t, proj); len(before) != 1 || !slices.Equal(after, before) {
			t.Errorf("%q leaves %+v, want %+v, as the other process left it", args, after, before)
		}
	}
}

// If an agent's session could point, drop or forget a request, this goes red.
func TestRequestPointRefusesAnAgent(t *testing.T) {
	proj := requestPointTestProject(t, "one")
	before := handoverRead(t, filepath.Join(proj, sqlite.File))
	t.Setenv(leadCmdEnvAgent, "builder-a")
	for _, args := range [][]string{{"point", "1", "story", "a-story"}, {"drop", "1"}, {"forget", "1"}} {
		requestTestWant(t, requestPointTestRun(t, proj, nil, args...), 1, "", requestTestAgent)
	}
	if handoverRead(t, filepath.Join(proj, sqlite.File)) != before {
		t.Error("an agent's run changed the store's bytes")
	}
}

// If a damaged store left a verb with SQLite's error alone, where a write moves the store aside and tells the
// lead, this goes red: no verb but add could then repair it.
func TestRequestPointMovesADamagedStoreAside(t *testing.T) {
	proj := requestPointTestProject(t, "one")
	leadStopWrite(t, filepath.Join(proj, sqlite.File), strings.Repeat("no SQLite file ", 1000))
	got := requestPointTestRun(t, proj, nil, "drop", "1")
	moved, err := filepath.Glob(filepath.Join(proj, sqlite.File) + ".damaged-*")
	tellMust(t, err)
	if len(moved) != 1 || got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "It is now .swarm/"+filepath.Base(moved[0])+",") ||
		!strings.HasSuffix(got.stderr, "swarm: request: request 1 is not there; nothing was stored\n") {
		t.Errorf("code %d, stdout %q, stderr %q and the files %q; want 1, nothing, where the store is and that request 1 is not there", got.code, got.stdout, got.stderr, moved)
	}
}
