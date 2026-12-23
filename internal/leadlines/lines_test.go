package leadlines

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
)

// linesTestMax is swarm.sh's AGENT_NAME_MAX, which the recording ran with.
const linesTestMax = 32

// linesTestNow is the fake clock.
const linesTestNow = 1800000000

// linesTestPending is the time the recording wrote in usage-pending.
const linesTestPending = "1700000000\n"

// linesTestRecord is testdata/bash.json: each case's input, and what bin/lib/lifecycle.sh's functions
// gave for it (lead_quiet, lead_line_slug, no_agent_name, prompt_wanted, line_holds and lead_wake's
// tail, run with herdr, own_panes, lead_merged and record_event stubbed).
type linesTestRecord struct {
	Quiet []struct {
		Line string
		Want bool
	}
	Slug   []struct{ Line, Want string }
	Name   []struct{ Name, Want string }
	Wanted []struct {
		Name, List string
		Own        []string
		Want       bool
	}
	Holds []struct {
		Name            string
		Lines           []string
		AgentsOK, Herdr bool
		List            string
		Fail            bool
		Own             []string
		Kept            []bool
		Reads           int
	}
	Fold []struct {
		Name, Lines                         string
		Quiet                               bool
		Seen                                *string
		Merged                              []string
		Pending, AgentsOK                   bool
		List, Stdout                        string
		Printed                             bool
		SeenAfter                           *string
		Events                              []string
		Warned, WarnedPending, PendingAfter bool
	}
}

func linesTestLoad(t *testing.T) linesTestRecord {
	t.Helper()
	data, err := os.ReadFile("testdata/bash.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec linesTestRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// linesTestHolds is a Holds over a fake herdr that gives list, or fails, and counts its reads.
func linesTestHolds(agentsOK, herdr bool, list string, fail bool, own []string, reads *int) Holds {
	return Holds{
		AgentsOK: agentsOK, Herdr: herdr, Wait: 5 * time.Second, NameMax: linesTestMax,
		Own: func() []string { return own },
		Agents: func(time.Duration) ([]byte, error) {
			*reads++
			if fail {
				return nil, errors.New("herdr failed")
			}
			return []byte(list), nil
		},
	}
}

// TestLinesQuietSlugName replays Quiet over each quiet kind and near misses (held:x), Slug over a
// no-agent:, a merge: and a usage: line, and Name over a plain name, upper case and one past
// AGENT_NAME_MAX, against bash's answers.
func TestLinesQuietSlugName(t *testing.T) {
	rec := linesTestLoad(t)
	for _, c := range rec.Quiet {
		if got := Quiet(c.Line); got != c.Want {
			t.Errorf("Quiet(%q) = %v; bash gave %v", c.Line, got, c.Want)
		}
	}
	for _, c := range rec.Slug {
		if got := Slug(c.Line); got != c.Want {
			t.Errorf("Slug(%q) = %q; bash gave %q", c.Line, got, c.Want)
		}
	}
	for _, c := range rec.Name {
		if got := Name(c.Name, linesTestMax); got != c.Want {
			t.Errorf("Name(%q) = %q; bash gave %q", c.Name, got, c.Want)
		}
	}
}

// TestLinesWanted replays prompt_wanted's answers: true for an idle, done, blocked or status-less own
// pane, false for a busy one, another project's idle pane or no own pane. If Wanted left done out,
// its case goes red.
func TestLinesWanted(t *testing.T) {
	for _, c := range linesTestLoad(t).Wanted {
		t.Run(c.Name, func(t *testing.T) {
			if got := Wanted([]byte(c.List), c.Own); got != c.Want {
				t.Errorf("Wanted = %v; bash gave %v", got, c.Want)
			}
		})
	}
}

// TestLinesWantedBadList: a list that is not herdr's JSON wants the prompt lines, so no candidate is
// skipped. prompt_wanted's awk scanned its text instead, so the bash has no answer to record here.
func TestLinesWantedBadList(t *testing.T) {
	if !Wanted([]byte(`{"result":{"agents":[{"pane_id":"w:1"`), []string{"w:1"}) {
		t.Error("a list cut short wants no prompt lines")
	}
	if Wanted([]byte(`{"result":{"agents":[]}}`), []string{"w:1"}) {
		t.Error("an empty list wants the prompt lines")
	}
}

// TestLinesHolds replays line_holds over its recorded polls: a no-agent: line whose review agent is
// listed drops, a no-review: `(started ` line stands with no read, two lines make one read, and a
// failed, bad-JSON or no-object read keeps the line. If Holds read herdr per line, the one-read case
// goes red.
func TestLinesHolds(t *testing.T) {
	for _, c := range linesTestLoad(t).Holds {
		t.Run(c.Name, func(t *testing.T) {
			reads := 0
			h := linesTestHolds(c.AgentsOK, c.Herdr, c.List, c.Fail, c.Own, &reads)
			var kept []bool
			for _, l := range c.Lines {
				kept = append(kept, h.Keep(l))
			}
			if !slices.Equal(kept, c.Kept) || reads != c.Reads {
				t.Errorf("kept %v with %d herdr reads; bash kept %v with %d", kept, reads, c.Kept, c.Reads)
			}
		})
	}
}

// TestLinesFold replays lead_wake's tail: a merged story's line drops but a usage: line that names it
// stays, a quiet first read saves held: and idle: lines unprinted and prints a no-agent: line, a seen
// line does not print, a held line drops from print and seen, each printed line gets one lead-woken
// event through the Appender, and a printed usage: line moves usage-pending to usage-warned. If the
// usage: exception went, the merged-drop case goes red.
func TestLinesFold(t *testing.T) {
	for _, c := range linesTestLoad(t).Fold {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			lead := filepath.Join(dir, ".swarm", "lead")
			linesTestWrite(t, lead+linesSeen, c.Seen)
			if c.Pending {
				p := linesTestPending
				linesTestWrite(t, lead+linesUsagePending, &p)
			}
			var out, errOut bytes.Buffer
			reads := 0
			asked := false
			d := Deps{
				Store: store.Files{}, Lead: lead, Stdout: &out,
				Events: events.New(store.Files{}, dir, "", &errOut),
				Now:    func() time.Time { return time.Unix(linesTestNow, 0) },
				Merged: func(slugs []string) []string {
					asked = true
					var gone []string
					for _, s := range slugs {
						if slices.Contains(c.Merged, s) {
							gone = append(gone, s)
						}
					}
					return gone
				},
				Holds: linesTestHolds(c.AgentsOK, true, c.List, false, []string{"w:1", "w:2", "w:3"}, &reads),
			}
			if got := Fold(d, c.Lines, c.Quiet); got != c.Printed {
				t.Errorf("Fold = %v; bash gave %v", got, c.Printed)
			}
			if out.String() != c.Stdout {
				t.Errorf("printed %q; bash printed %q", out.String(), c.Stdout)
			}
			if seen := linesTestRead(lead + linesSeen); !linesTestSame(seen, c.SeenAfter) {
				t.Errorf("seen holds %q; bash left %q", linesTestShow(seen), linesTestShow(c.SeenAfter))
			}
			if linesTestRead(lead+linesSeen+linesTmp) != nil {
				t.Error("seen.tmp is left")
			}
			if got := linesTestEvents(t, dir); !slices.Equal(got, c.Events) {
				t.Errorf("events %q; bash logged %q", got, c.Events)
			}
			warned := linesTestRead(lead + linesUsageWarned)
			want := strconv.Itoa(linesTestNow) + "\n"
			if c.WarnedPending {
				want = linesTestPending
			}
			if (warned != nil) != c.Warned || c.Warned && *warned != want {
				t.Errorf("usage-warned holds %q; want %q (bash left one: %v)", linesTestShow(warned), want, c.Warned)
			}
			if (linesTestRead(lead+linesUsagePending) != nil) != c.PendingAfter {
				t.Errorf("usage-pending left: want %v", c.PendingAfter)
			}
			if !asked {
				t.Error("lead_merged was not asked, as bash asks it on every poll")
			}
		})
	}
}

// linesTestEvents is each events.tsv line as the recording's stub wrote it: command, target, outcome.
func linesTestEvents(t *testing.T, dir string) []string {
	t.Helper()
	data := linesTestRead(filepath.Join(dir, events.LogFile))
	if data == nil {
		return nil
	}
	var got []string
	for _, l := range strings.Split(strings.TrimSuffix(*data, "\n"), "\n") {
		cols := strings.Split(l, "\t")
		if len(cols) != 5 {
			t.Fatalf("events.tsv line %q has %d columns", l, len(cols))
		}
		got = append(got, cols[1]+"\t"+cols[2]+"\t"+cols[4])
	}
	return got
}

// linesTestWrite writes data at path, making its folder; nil writes nothing.
func linesTestWrite(t *testing.T, path string, data *string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if data == nil {
		return
	}
	if err := os.WriteFile(path, []byte(*data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// linesTestRead is the file at path, nil when it cannot be read.
func linesTestRead(path string) *string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	s := string(data)
	return &s
}

func linesTestSame(a, b *string) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func linesTestShow(s *string) string {
	if s == nil {
		return "(no file)"
	}
	return *s
}
