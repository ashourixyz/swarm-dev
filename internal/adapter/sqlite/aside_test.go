package sqlite

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// asideTestNow is the time now of each test that gives one.
var asideTestNow = time.Date(2027, 3, 31, 12, 0, 0, 0, time.UTC)

// asideTestStamp is the stamp of a store that was moved aside ago before asideTestNow.
func asideTestStamp(ago time.Duration) string { return asideTestNow.Add(-ago).Format(repairStamp) }

// asideTestPair writes a store that was moved aside with stamp, its journal and the lead's note of it.
func asideTestPair(t *testing.T, r Record, stamp string) {
	t.Helper()
	repairTestWrite(t, r, repairAside+stamp, "a store")
	repairTestWrite(t, r, repairAside+stamp+"-journal", "its journal")
	repairTestWrite(t, r, repairNote+stamp+".md", "its note\n")
}

// asideTestLines is what AsideRemove says of names, which were moved days ago.
func asideTestLines(days string, names ...string) string {
	var lines strings.Builder
	for _, name := range names {
		lines.WriteString("store: removed " + name + ", moved aside " + days + " days ago\n")
	}
	return lines.String()
}

// asideTestRun runs AsideRemove on r at now. It fails unless the error is want, the lines are lines, and the
// files that are gone are those that gone names and no more.
func asideTestRun(t *testing.T, r Record, now time.Time, want error, lines string, gone ...string) {
	t.Helper()
	left := repairTestAll(t, r)
	for _, name := range gone {
		if _, ok := left[name]; !ok {
			t.Fatalf("%s is not there before the run", name)
		}
		delete(left, name)
	}
	var said bytes.Buffer
	if err := r.AsideRemove(now, &said); !errors.Is(err, want) {
		t.Errorf("AsideRemove gives %v, want %v", err, want)
	}
	if said.String() != lines {
		t.Errorf("AsideRemove says %q, want %q", said.String(), lines)
	}
	repairTestSame(t, r, left)
}

// If the age came from the file's own time, if a store went before its 30 days or stayed after them, or if
// its journal or its note stayed behind, this goes red.
func TestAsideRemovesByTheStamp(t *testing.T) {
	const day = 24 * time.Hour
	r := testRecord(t, "p")
	young, old, older, today := asideTestStamp(30*day-time.Hour), asideTestStamp(30*day), asideTestStamp(45*day+time.Hour), asideTestStamp(0)
	for _, stamp := range []string{young, old, older, today} {
		asideTestPair(t, r, stamp)
	}
	repairTestWrite(t, r, repairNote+asideTestStamp(90*day)+".md", "a note whose store is not there\n")
	written := asideTestNow.Add(-60 * day)
	for _, name := range []string{repairAside + today, repairAside + today + "-journal"} {
		if err := os.Chtimes(filepath.Join(r.Project, name), written, written); err != nil {
			t.Fatal(err)
		}
	}
	asideTestRun(t, r, asideTestNow, nil,
		asideTestLines("45", repairAside+older+"-journal", repairAside+older)+asideTestLines("30", repairAside+old+"-journal", repairAside+old),
		repairAside+older, repairAside+older+"-journal", repairNote+older+".md",
		repairAside+old, repairAside+old+"-journal", repairNote+old+".md")
}

// If a name that Mend does not make were taken by how it starts, or by a stamp that Go's parser alone
// takes, this goes red.
func TestAsideLeavesOtherNames(t *testing.T) {
	r := testRecord(t, "p")
	for _, name := range []string{
		File, fileJournal, repairAside + "mine", repairAside + "mine-journal", repairAside,
		repairAside + "20270132T000000Z", repairAside + "20260101T000000.5Z", repairAside + "20260101T000000,5Z-journal",
		repairAside + "20260101T000000Z.bak", repairAside + "20260101T000000Z-journal-journal", "old/store.db.damaged-20260101T000000Z",
	} {
		repairTestWrite(t, r, name, "the user's own")
	}
	asideTestRun(t, r, asideTestNow.AddDate(50, 0, 0), nil, "")
}

// If AsideRemove removed a file of the project that SWARM_FORBID_PROJECT names, this goes red.
func TestAsideInTheForbiddenProject(t *testing.T) {
	r := testRecord(t, "p")
	asideTestPair(t, r, "20260101T000000Z")
	before := repairTestAll(t, r)
	t.Setenv(fileForbidVar, r.Project)
	var said bytes.Buffer
	if err := r.AsideRemove(asideTestNow, &said); err == nil || !strings.Contains(err.Error(), fileForbidVar) || said.Len() > 0 {
		t.Errorf("AsideRemove gives %v and says %q, want an error that names %s and no line", err, said.String(), fileForbidVar)
	}
	repairTestSame(t, r, before)
}

// asideTestGone is store.Files, but what its Glob lists is gone once it has listed it.
type asideTestGone struct{ store.Files }

func (f asideTestGone) Glob(dir, pattern string) ([]string, error) {
	paths, err := f.Files.Glob(dir, pattern)
	for _, path := range paths {
		err = errors.Join(err, os.Remove(path))
	}
	return paths, err
}

// If a file that went between the listing and the removal gave a line or an error, this goes red.
func TestAsideGoneAlready(t *testing.T) {
	r := testRecord(t, "p")
	repairTestWrite(t, r, repairAside+"20260101T000000Z", "a store")
	r.Files = asideTestGone{}
	asideTestRun(t, r, asideTestNow, nil, "", repairAside+"20260101T000000Z")
}

// If the store went before its journal, or a failure left a journal alone, lost the note of a store that is
// still there or kept the next store, this goes red.
func TestAsideThatFails(t *testing.T) {
	const stuck, next = "20260101T000000Z", "20260102T000000Z"
	nextGone := []string{repairAside + next, repairAside + next + "-journal", repairNote + next + ".md"}
	nextLines := asideTestLines("453", repairAside+next+"-journal", repairAside+next)
	for name, c := range map[string]struct {
		fails string
		lines string
		gone  []string
	}{
		"a store that cannot be removed":   {repairAside + stuck, asideTestLines("454", repairAside+stuck+"-journal"), []string{repairAside + stuck + "-journal"}},
		"a journal that cannot be removed": {repairAside + stuck + "-journal", "", nil},
		"a note that cannot be removed": {repairNote + stuck + ".md", asideTestLines("454", repairAside+stuck+"-journal", repairAside+stuck),
			[]string{repairAside + stuck, repairAside + stuck + "-journal"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := testRecord(t, "p")
			asideTestPair(t, r, stuck)
			asideTestPair(t, r, next)
			fails := filepath.Join(r.Project, c.fails)
			r.Files = repairTestFiles{fails: func(path string) bool { return path == fails }}
			asideTestRun(t, r, asideTestNow, errRepairTest, c.lines+nextLines, append(c.gone, nextGone...)...)
		})
	}
}

// If Mend's note gave no time, or AsideRemove missed a name that Mend makes, this goes red.
func TestAsideRemovesWhatMendMoved(t *testing.T) {
	r := repairTestStore(t)
	stamp := repairTestMoves(t, r, repairTestJunk, repairTestLeft)
	note := repairNote + stamp + ".md"
	if text := repairTestAll(t, r)[note]; !strings.Contains(text, "tidy --yes, which needs herdr, removes it after 30 days") {
		t.Errorf("the note is %q, want it to say what removes the store, and when", text)
	}
	moved, err := time.Parse(repairStamp, stamp)
	if err != nil {
		t.Fatal(err)
	}
	asideTestRun(t, r, moved.AddDate(0, 0, 30).Add(-time.Second), nil, "")
	asideTestRun(t, r, moved.AddDate(0, 0, 30), nil, asideTestLines("30", repairAside+stamp+"-journal", repairAside+stamp),
		repairAside+stamp+"-journal", repairAside+stamp, note)
	if err := r.AsideRemove(moved.AddDate(1, 0, 0), io.Discard); err != nil {
		t.Errorf("a second AsideRemove gives %v, want no error", err)
	}
}
