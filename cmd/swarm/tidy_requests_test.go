package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// tidyRequestsSaid is what tidy --yes prints when two requests were due.
const tidyRequestsSaid = "requests: removed 2 that ended 30 days ago or more\n"

// tidyRequestsStore makes proj's store with four requests opened 90 days ago: two that ended 31 days ago,
// one that ended 29 days ago and one that is open.
func tidyRequestsStore(t *testing.T, proj string) {
	t.Helper()
	ago := func(days int) time.Time { return time.Now().AddDate(0, 0, -days) }
	r := sqlite.Record{Project: proj, Files: store.Files{}, Release: "0.57.0"}
	for _, line := range []string{"done 31", "dropped 31", "dropped 29", "open"} {
		_, err := r.RequestAdd(line, false, ago(90))
		handoverMust(t, err)
	}
	path := filepath.Join(proj, sqlite.File)
	for line, set := range map[string]string{
		"done 31":    fmt.Sprintf("points = 'story', points_to = 'a', pointed = opened, end = 'done', ended = %d", ago(31).UnixMilli()),
		"dropped 31": fmt.Sprintf("end = 'dropped', ended = %d", ago(31).UnixMilli()),
		"dropped 29": fmt.Sprintf("end = 'dropped', ended = %d", ago(29).UnixMilli()),
	} {
		handoverStoreSQL(t, path, "UPDATE requests SET "+set+" WHERE line = '"+line+"'")
	}
}

// tidyRequestsLines is the line of each request in proj's store.
func tidyRequestsLines(t *testing.T, proj string) (lines []string) {
	t.Helper()
	all, err := sqlite.Record{Project: proj, Files: store.Files{}}.Requests()
	handoverMust(t, err)
	for _, q := range all {
		lines = append(lines, q.Line)
	}
	return lines
}

// tidyRequestsFiles is what each file in proj's .swarm/ holds, by name.
func tidyRequestsFiles(t *testing.T, proj string) string {
	t.Helper()
	var all strings.Builder
	dir := filepath.Join(proj, filepath.Dir(sqlite.File))
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, f := range files {
		text, err := os.ReadFile(filepath.Join(dir, f.Name()))
		handoverMust(t, err)
		fmt.Fprintf(&all, "%s: %q\n", f.Name(), text)
	}
	return all.String()
}

// tidyRequestsRun runs tidy with args on w's project, and gives its exit, stdout and stderr.
func tidyRequestsRun(w tidyCmdWorld, args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: readFrame(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1"))}
	code = runTidy(c, args, (&tidyCmdCloses{}).closers())
	return code, out.String(), errs.String()
}

// If tidy --yes took a request's age from when it was opened, removed an open one or did not say how many it
// removed, or plain tidy removed one, this goes red.
func TestTidyRemovesOldRequests(t *testing.T) {
	w := tidyCmdSetup(t)
	tidyRequestsStore(t, w.proj)
	before := tidyRequestsFiles(t, w.proj)
	if code, stdout, stderr := tidyRequestsRun(w); code != 0 || stderr != "" || strings.Contains(stdout, "requests: ") {
		t.Errorf("plain tidy: code %d, stdout %q, stderr %q; want 0 and nothing of requests", code, stdout, stderr)
	}
	if tidyRequestsFiles(t, w.proj) != before {
		t.Error("plain tidy changed the store")
	}
	if code, stdout, stderr := tidyRequestsRun(w, "--yes"); code != 0 || stderr != "" || strings.Count(stdout, tidyRequestsSaid) != 1 {
		t.Errorf("tidy --yes: code %d, stdout %q, stderr %q; want 0 and the line %q", code, stdout, stderr, tidyRequestsSaid)
	}
	if got, want := tidyRequestsLines(t, w.proj), []string{"dropped 29", "open"}; !slices.Equal(got, want) {
		t.Errorf("the store holds %q, want %q", got, want)
	}
}

// If a store that cannot be written changed tidy's exit, or was silent, lost a request or warned twice, this goes red.
func TestTidyRequestsThatFail(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(*testing.T, string) // spoils the store at a path
		why   string
	}{
		"another process holds the store's lock": {func(t *testing.T, path string) {
			lock, err := os.OpenFile(filepath.Join(filepath.Dir(path), "store.lock"), os.O_RDWR, 0)
			handoverMust(t, err)
			t.Cleanup(func() { _ = lock.Close() })
			handoverMust(t, syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
		}, "waited 5s for the lock"},
		"a damaged store": {func(t *testing.T, path string) {
			handoverMust(t, os.WriteFile(path, []byte(strings.Repeat("garbage ", 1000)), 0o600))
		}, "SQLITE_NOTADB"},
	} {
		t.Run(name, func(t *testing.T) {
			w := tidyCmdSetup(t)
			tidyRequestsStore(t, w.proj)
			c.spoil(t, filepath.Join(w.proj, sqlite.File))
			before := tidyRequestsFiles(t, w.proj)
			code, stdout, stderr := tidyRequestsRun(w, "--yes")
			if code != 0 || strings.Contains(stdout, "requests: ") {
				t.Errorf("code %d, stdout %q; want 0 and nothing of requests", code, stdout)
			}
			if strings.Count(stderr, "\n") != 1 || !strings.HasPrefix(stderr, "warning: tidy: the old requests could not be removed: ") || !strings.Contains(stderr, c.why) {
				t.Errorf("stderr %q; want one warning that says %q", stderr, c.why)
			}
			if tidyRequestsFiles(t, w.proj) != before {
				t.Error("tidy changed a file of the store")
			}
		})
	}
}

// If tidy --yes made a store or a table, changed a byte or spoke of requests where none was ever recorded, this goes red.
func TestTidyWithNoRequests(t *testing.T) {
	for name, build := range map[string]func(*testing.T, string){
		"no store": func(*testing.T, string) {},
		"a store with no requests table": func(t *testing.T, path string) {
			handoverMust(t, os.MkdirAll(filepath.Dir(path), 0o700))
			handoverStoreSQL(t, path, "CREATE TABLE rows (v TEXT)")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := tidyCmdSetup(t)
			build(t, filepath.Join(w.proj, sqlite.File))
			before := tidyRequestsFiles(t, w.proj)
			code, stdout, stderr := tidyRequestsRun(w, "--yes")
			if code != 0 || stderr != "" || strings.Contains(stdout, "requests: ") {
				t.Errorf("code %d, stdout %q, stderr %q; want 0 and nothing of requests", code, stdout, stderr)
			}
			if after := tidyRequestsFiles(t, w.proj); after != before {
				t.Errorf("the files of .swarm/ are\n%s\nwant\n%s", after, before)
			}
		})
	}
}
