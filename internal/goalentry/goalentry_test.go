package goalentry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// since is 2026-10-16T10:00:00Z in epoch seconds, as bash's date +%s gives it.
const since = "1792144800"

// The condition every case's goal file holds, and the log lines the cases put together.
const (
	cond        = "do the thing"
	setLine     = `{"type":"attachment","timestamp":"2026-10-16T10:00:00.000Z","attachment":{"type":"goal_status","sentinel":true,"met":false,"condition":"do  the\nthing"}}`
	otherLine   = `{"type":"attachment","timestamp":"2026-10-16T10:00:01Z","attachment":{"type":"goal_status","sentinel":true,"condition":"another condition"}}`
	judgeLine   = `{"type":"attachment","timestamp":"2026-10-16T10:00:02Z","attachment":{"type":"goal_status","met":false,"condition":"do the thing"}}`
	metLine     = `{"type":"attachment","timestamp":"2026-10-16T10:00:03Z","attachment":{"type":"goal_status","met":true,"condition":"do the thing"}}`
	beforeLine  = `{"type":"attachment","timestamp":"2026-10-16T09:59:59.999Z","attachment":{"type":"goal_status","sentinel":true,"condition":"do the thing"}}`
	offsetLine  = `{"type":"attachment","timestamp":"2026-10-16T11:00:00+01:00","attachment":{"type":"goal_status","sentinel":true,"condition":"do the thing"}}`
	earlyOffset = `{"type":"attachment","timestamp":"2026-10-16T10:59:59+01:00","attachment":{"type":"goal_status","sentinel":true,"condition":"do the thing"}}`
	pastedLine  = `{"type":"attachment","timestamp":"2026-10-16T10:00:00Z","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"<pasted_content id=\"p1\">\n/goal do the thing\n</pasted_content>"}}`
	pastedList  = `{"type":"attachment","timestamp":"2026-10-16T10:00:00Z","attachment":{"type":"queued_command","prompt":[{"type":"text","text":"<pasted_content>/goal do"},"x",{"text":" the thing, more</pasted_content>"}]}}`
	pastedEarly = `{"type":"attachment","timestamp":"2026-10-16T09:00:00Z","attachment":{"type":"queued_command","prompt":"/goal do the thing"}}`
	pastedOther = `{"type":"attachment","timestamp":"2026-10-16T10:00:00Z","attachment":{"type":"queued_command","prompt":"/goal do another thing"}}`
	refusedLine = `{"type":"system","subtype":"local_command","timestamp":"2026-10-16T10:00:00Z","content":"<local-command-stdout>/goal can't run while  hooks\nare restricted.</local-command-stdout>"}`
	badTime     = `{"type":"attachment","timestamp":"not a time","attachment":{"type":"goal_status","sentinel":true,"condition":"do the thing"}}`
)

// If Kind took a goal_status for another condition, kept an entry from before since, misread a
// timestamp's offset or its Z, missed a queued /goal paste or let it win over a goal entry, or
// dropped the refusal's reason, a case here would go red.
func TestKind(t *testing.T) {
	for _, c := range []struct {
		name    string
		lines   []string
		hasWant bool
		want    string
	}{
		{"a goal_status with sentinel, its Z time at since, is set", []string{setLine}, true, KindSet},
		{"a goal_status for another condition is skipped", []string{setLine, otherLine}, true, KindSet},
		{"only another condition's goal_status gives none", []string{otherLine}, true, ""},
		{"with no goal file, another condition's goal_status counts", []string{setLine, otherLine}, false, KindSet},
		{"the judge's met false after the sentinel is continuing", []string{setLine, judgeLine}, true, KindContinuing},
		{"the judge's met true is met", []string{setLine, judgeLine, metLine}, true, KindMet},
		{"an entry a millisecond before since is skipped", []string{beforeLine}, true, ""},
		{"an entry before since leaves the one after it", []string{setLine, beforeLine}, true, KindSet},
		{"a time with an offset at since counts", []string{offsetLine}, true, KindSet},
		{"a time with an offset a second before since is skipped", []string{earlyOffset}, true, ""},
		{"a time that does not read is skipped", []string{badTime}, true, ""},
		{"a queued /goal paste of the condition is pasted", []string{pastedLine}, true, KindPasted},
		{"a queued prompt list's texts are joined", []string{pastedList}, true, KindPasted},
		{"a goal_status after the paste is set", []string{pastedLine, setLine}, true, KindSet},
		{"a goal_status before the paste is still set", []string{setLine, pastedLine}, true, KindSet},
		{"a paste before since is skipped", []string{pastedEarly}, true, ""},
		{"a paste of another condition is skipped", []string{pastedOther}, true, ""},
		{"with no goal file, a paste is never read", []string{pastedLine}, false, ""},
		{"a /goal refusal gives its reason, whitespace squeezed", []string{refusedLine}, true,
			"refused: /goal can't run while hooks are restricted."},
		{"the newest entry wins", []string{refusedLine, setLine}, true, KindSet},
		{"a line that is no JSON object is skipped", []string{"goal_status {", `["goal_status"]`, setLine}, true, KindSet},
	} {
		got, err := Kind(c.lines, since, cond, c.hasWant)
		if err != nil || got != c.want {
			t.Errorf("%s: Kind = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// If Kind read since before an entry needed it, or let one it cannot read through, or a queued
// prompt's text that is no string, a case here would go red.
func TestKindFails(t *testing.T) {
	if got, err := Kind([]string{otherLine}, "soon", cond, true); err != nil || got != "" {
		t.Errorf("a since that is no number, with no entry to compare: Kind = %q, %v; want \"\", nil", got, err)
	}
	if _, err := Kind([]string{setLine}, "soon", cond, true); !errors.Is(err, ErrSince) {
		t.Errorf("a since that is no number, with an entry to compare: err = %v; want ErrSince", err)
	}
	numText := `{"type":"attachment","timestamp":"2026-10-16T10:00:00Z","attachment":{"type":"queued_command","prompt":[{"text":5}]}}`
	if _, err := Kind([]string{numText}, since, cond, true); !errors.Is(err, ErrPromptText) {
		t.Errorf("a queued prompt text that is no string: err = %v; want ErrPromptText", err)
	}
}

// If Kind read since other than float() reads it, a case here would go red.
func TestKindSince(t *testing.T) {
	for _, c := range []struct{ since, want string }{
		{" 1792144800.5 ", ""}, // half a second after setLine
		{"1_792_144_800", KindSet},
		{"1.7921448e9", KindSet},
		{"-inf", KindSet},
		{"nan", ""}, // no time compares at or after a NaN
	} {
		if got, err := Kind([]string{setLine}, c.since, cond, true); err != nil || got != c.want {
			t.Errorf("since %q: Kind = %q, %v; want %q", c.since, got, err, c.want)
		}
	}
	for _, s := range []string{"_1", "1__0", "0x10", ""} {
		if _, err := Kind([]string{setLine}, s, cond, true); !errors.Is(err, ErrSince) {
			t.Errorf("since %q: err = %v; want ErrSince", s, err)
		}
	}
}

// If Entry missed the builder's session, read another agent's, or squeezed the goal file's
// whitespace other than the condition's, a case here would go red.
func TestEntry(t *testing.T) {
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	agents := filepath.Join(root, "agents.tsv")
	write(agents, "d\tbuilder\tb1\tclaude\tm\te\tsid1\nd\tbuilder\tb2\tclaude\tm\te\tsid2\n")
	write(filepath.Join(root, "projects", "p", "sid1.jsonl"), strings.Join([]string{pastedLine, setLine}, "\n")+"\n")
	write(filepath.Join(root, "projects", "p", "sid2.jsonl"), pastedLine+"\n")
	write(filepath.Join(root, "goal.md"), "do the\n  thing\n")
	for _, c := range []struct {
		name, agent, goal, want string
	}{
		{"b1's log, its goal set", "b1", filepath.Join(root, "goal.md"), KindSet},
		{"b2's log, its /goal pasted", "b2", filepath.Join(root, "goal.md"), KindPasted},
		{"b2's log with no goal file", "b2", "", ""},
		{"an agent agents.tsv does not name", "b3", filepath.Join(root, "goal.md"), ""},
	} {
		got, err := Entry(store.Files{}, Goal{AgentsLog: agents, Name: c.agent, Projects: filepath.Join(root, "projects"),
			Since: since, GoalFile: c.goal})
		if err != nil || got != c.want {
			t.Errorf("%s: Entry = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if _, err := Entry(store.Files{}, Goal{AgentsLog: agents, Name: "b1", Since: since, GoalFile: filepath.Join(root, "none")}); err == nil {
		t.Error("a goal file that is not there: Entry gave no error")
	}
}
