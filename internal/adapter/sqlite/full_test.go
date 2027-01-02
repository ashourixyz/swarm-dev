package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// fullSQL leaves its connection no page to add to the store, so SQLite itself finds the disk full. SQLite
// raises the limit to the pages the store has, and keeps it for this connection alone, not in the file.
const fullSQL = "PRAGMA max_page_count = 1; "

// fullWords is what a write says on a full disk, before SQLite's own words, fullSQLite.
const (
	fullWords  = "the disk is full, and nothing was stored: "
	fullSQLite = "database or disk is full (13)"
)

// fullSend stands in for a command that stores a text: it reads the text from file and writes it with no
// page to spare. On an error it prints the error and exits 1.
func fullSend(r Record, file string) {
	err := r.write(func(conn *sql.Conn) error {
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		_, err = conn.ExecContext(context.Background(), fullSQL+"INSERT INTO rows VALUES (?)", string(text))
		return err
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// If a write on a full disk passed for one that stored its row, did not say that nothing was stored, lost a
// row stored before it or stopped the next write, this goes red.
func TestFullDiskKeepsTheRows(t *testing.T) {
	const textFile = "text.txt"
	if project := os.Getenv(fileChildVar); project != "" {
		fullSend(Record{Project: project, Files: store.Files{}, steps: writeTestSteps(1)}, filepath.Join(project, textFile))
		return
	}
	r := testRecord(t, "p")
	r.steps = writeTestSteps(1)
	var want []string
	for i := range 20 {
		want = append(want, fmt.Sprintf("row-%02d", i))
		if err := writeTestRow(r, want[i], nil); err != nil {
			t.Fatal(err)
		}
	}
	text := strings.Repeat("a text of many pages\n", 5000)
	if err := os.WriteFile(filepath.Join(r.Project, textFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := fileChild(t, r)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 1 || stderr.String() != fullWords+fullSQLite+"\n" {
		t.Errorf("the process exits %d (%v) and prints %q, want 1 and %q", code, err, stderr.String(), fullWords+fullSQLite+"\n")
	}
	if kept, err := os.ReadFile(filepath.Join(r.Project, textFile)); err != nil || string(kept) != text {
		t.Errorf("the text's file holds %d bytes (%v), want the %d it had", len(kept), err, len(text))
	}
	if files := slices.Collect(maps.Keys(fileBytes(t, r))); !slices.Equal(files, []string{"store.db"}) {
		t.Errorf("the write left %q, want store.db alone", files)
	}
	if got := writeTestColumn(t, r, "PRAGMA integrity_check"); !slices.Equal(got, []string{"ok"}) {
		t.Errorf("PRAGMA integrity_check gives %q, want ok", got)
	}
	const state = "number 1, tables [ran rows], ran [1], rows %s"
	writeTestWant(t, r, fmt.Sprintf(state, want))

	if err := writeTestRow(r, "row-20", nil); err != nil {
		t.Errorf("the next write gives %v", err)
	}
	writeTestWant(t, r, fmt.Sprintf(state, append(want, "row-20")))
}

// If a step that finds the disk full gave other words than the caller's function does, or left the tables
// or their number moved, this goes red.
func TestFullDiskInAStep(t *testing.T) {
	r, notices := writeTestStore(t)
	before := writeTestBytes(t, r)
	r.steps = writeTestSteps(2, fullSQL+"CREATE TABLE t3 (v TEXT);")
	want := fullWords + "update the tables of .swarm/store.db with steps/003-step.txt: " + fullSQLite
	if err := writeTestRow(r, "new", nil); err == nil || err.Error() != want {
		t.Errorf("the write gives %v, want %s", err, want)
	}
	writeTestWant(t, r, writeTestOld)
	if !bytes.Equal(writeTestBytes(t, r), before) || notices.Len() != 0 {
		t.Errorf("the write changed the store's bytes or printed %q", notices.String())
	}

	r.steps = writeTestSteps(3)
	if err := writeTestRow(r, "new", nil); err != nil {
		t.Errorf("the next write gives %v", err)
	}
	writeTestWant(t, r, "number 3, tables [ran rows t2 t3], ran [1 2 3], rows [new old]")
}
