package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// A watch logs pr-opened for a story whose builder may have stopped, so the line is no sign of life. If
// _stall's age read another file, or counted that line, it would not be the build's 40 minutes.
func TestStallAgeSkipsAnOpenedPR(t *testing.T) {
	events := t.TempDir() + "/events.tsv"
	nextTestWrite(t, events, stallsEvent("story", "y", 40*time.Minute)+stallsEvent("pr-opened", "y", time.Minute))
	var out, errs bytes.Buffer
	c := &call{args: []string{events, stallAge, "y", "y"}, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	if code := stallCmd(c); code != 0 || out.String() != "40\n" {
		t.Errorf("_stall age: exit %d, stdout %q, stderr %q; want 0 and 40", code, out.String(), errs.String())
	}
}
