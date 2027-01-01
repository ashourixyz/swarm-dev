package questionwaits

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// questionsDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one row
// a case, <case> TAB <stdout>, the stdout Go-quoted without its quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/questionwaits/testdata/record.sh
const questionsDir = "testdata"

// questionsCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var questionsCases = []string{
	"past-limit", "under-limit", "at-limit", "working", "worked-since", "same-work", "seen-exit",
	"no-stuck", "empty-stuck", "not-json", "no-agents", "rows-mix", "co-writer", "other-pane", "not-own",
	"two",
}

// questionsLoad is expected.tsv's rows, by case.
func questionsLoad(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(questionsDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		name, quoted, found := strings.Cut(l, "\t")
		if !found {
			t.Fatalf("expected.tsv row %q has no tab", l)
		}
		v, err := strconv.Unquote(`"` + quoted + `"`)
		if err != nil {
			t.Fatalf("expected.tsv row %q: %v", l, err)
		}
		rows[name] = v
	}
	return rows
}

// questionsStub is the value of the case's stub line <key>.
func questionsStub(t *testing.T, dir, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "stub"))
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, found := strings.CutPrefix(l, key+" "); found {
			return v
		}
	}
	t.Fatalf("%s/stub has no %s line", dir, key)
	return ""
}

// questionsInput is the case's Input, as status hands question_waits its agent list: the text of a
// $(...), with its trailing newlines cut.
func questionsInput(t *testing.T, dir string) Input {
	t.Helper()
	agents, err := os.ReadFile(filepath.Join(dir, "agents"))
	if err != nil {
		t.Fatal(err)
	}
	minutes, err := strconv.Atoi(questionsStub(t, dir, "minutes"))
	if err != nil {
		t.Fatal(err)
	}
	return Input{
		Store:     store.Files{},
		Agents:    []byte(strings.TrimRight(string(agents), "\n")),
		Own:       questionsStub(t, dir, "own"),
		Roles:     "hld epic",
		AgentsLog: filepath.Join(dir, "swarm", "agents.tsv"),
		Projects:  filepath.Join(dir, "projects"),
		Stuck:     filepath.Join(dir, "swarm", "lead", "stuck"),
		Seen:      filepath.Join(dir, "swarm", "lead", "seen"),
		Minutes:   minutes,
	}
}

// If someone drops the question_minutes check, keeps an agent herdr shows working, or keeps one whose
// session did work since its record, a case here prints a line the bash did not, and goes red.
func TestQuestionsMatchBash(t *testing.T) {
	rows := questionsLoad(t)
	var names []string
	for name := range rows {
		names = append(names, name)
	}
	slices.Sort(names)
	want := slices.Clone(questionsCases)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("expected.tsv holds cases %q, want %q", names, want)
	}
	for _, name := range questionsCases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(questionsDir, name)
			t.Setenv("SWARM_DASH_NOW", questionsStub(t, dir, "now"))
			got, err := Questions(questionsInput(t, dir))
			if err != nil {
				t.Fatal(err)
			}
			if out := strings.Join(got, "\n"); out != rows[name] {
				t.Errorf("Questions printed %q, the bash %q", out, rows[name])
			}
		})
	}
}

// If a re-recording loses its lines (say its stuck rows failed in it, which question_waits hides), a
// Questions that prints nothing would match every case: these cases must each hold a recorded line.
func TestQuestionsSomeCasesPrint(t *testing.T) {
	rows := questionsLoad(t)
	for _, name := range []string{"past-limit", "at-limit", "same-work", "seen-exit", "rows-mix", "two"} {
		if rows[name] == "" {
			t.Errorf("case %s recorded no line; the recording lost its positive cases", name)
		}
	}
}

// If someone lets a bad pin through as the real time, Questions would print against the wrong now.
func TestQuestionsClockError(t *testing.T) {
	dir := filepath.Join(questionsDir, "past-limit")
	t.Setenv("SWARM_DASH_NOW", "not a time")
	if got, err := Questions(questionsInput(t, dir)); err == nil {
		t.Errorf("Questions with a bad clock pin gave %q and no error", got)
	}
}

// Stops gives a question and an expired login from the moment each was found, and says when it could not read, where
// Questions gives none. If it kept question_minutes, left out the login, or took a failed read for nobody waiting, a
// notification would be late, missing or sent again: this goes red.
func TestStops(t *testing.T) {
	dir := t.TempDir()
	stuck := filepath.Join(dir, "stuck")
	in := Input{Store: store.Files{}, Own: "w:1 w:2 w:3", Roles: "hld epic", AgentsLog: filepath.Join(dir, "agents.tsv"), Projects: dir, Stuck: stuck,
		Minutes: 30, Agents: []byte(`{"result":{"agents":[{"name":"bob","pane_id":"w:1","agent_status":"blocked"},` +
			`{"name":"al","pane_id":"w:2","agent_status":"idle"},{"name":"cy","pane_id":"w:3","agent_status":"working"}]}}`)}
	if got, err := Stops(in); err != nil || got != nil {
		t.Errorf("with no stuck file: %v, %v; want none and no error", got, err)
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	lines := "bob\tw:1\tblocked:-\tprompt\t" + now + "\t" + now + "\nal\tw:2\tidle:-\tlogin\t" + now + "\n" +
		"al\tw:2\tidle:-\tmanual\t" + now + "\ncy\tw:3\tblocked:-\tprompt\t" + now + "\t" + now + "\n"
	if err := os.WriteFile(stuck, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	since, _ := strconv.ParseInt(now, 10, 64)
	want := []Stop{{Agent: "bob", Pane: "w:1", Kind: KindPrompt, Since: time.Unix(since, 0)}, {Agent: "al", Pane: "w:2", Kind: KindLogin}}
	if got, err := Stops(in); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	if got, err := Questions(in); err != nil || got != nil {
		t.Errorf("Questions before question_minutes: %v, %v; want none", got, err)
	}
	for name, broken := range map[string]func(Input) Input{
		"no agent list":   func(in Input) Input { in.Agents = nil; return in },
		"a list not JSON": func(in Input) Input { in.Agents = []byte("x"); return in },
		"an unread stuck": func(in Input) Input { in.Stuck = dir; return in }, // a folder: no read of it works
	} {
		if got, err := Stops(broken(in)); err == nil || got != nil {
			t.Errorf("%s: %v, %v; want an error", name, got, err)
		}
		if got, err := Questions(broken(in)); err != nil || got != nil {
			t.Errorf("%s: Questions gave %v, %v; want none", name, got, err)
		}
	}
}

// A session log that cannot be read makes the list partial: its agent's question may still wait, and the others are
// given. If Stops hid that failure, the record of a question already shown would go, and it would be shown again: red.
func TestStopsUnreadSessionLog(t *testing.T) {
	dir := t.TempDir()
	session := "11111111-2222-3333-4444-555555555555"
	in := Input{Store: store.Files{}, Own: "w:1 w:2", AgentsLog: filepath.Join(dir, "agents.tsv"), Projects: filepath.Join(dir, "projects"),
		Stuck: filepath.Join(dir, "stuck"), Agents: []byte(`{"result":{"agents":[{"name":"bob","pane_id":"w:1","agent_status":"blocked"},` +
			`{"name":"al","pane_id":"w:2","agent_status":"blocked"}]}}`)}
	// The log is a folder, so no read of it works, for root too.
	if err := os.MkdirAll(filepath.Join(in.Projects, "p", session+".jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		in.AgentsLog: "2026-12-01\tcode\tbob\tclaude\topus\thigh\t" + session + "\n",
		in.Stuck:     "bob\tw:1\tblocked:5\tprompt\t6\t6\nal\tw:2\tblocked:-\tprompt\t6\t6\n",
	} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Stops(in)
	if want := []Stop{{Agent: "al", Pane: "w:2", Kind: KindPrompt, Since: time.Unix(6, 0)}}; err == nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v; want %v and an error", got, err, want)
	}
	if got, err := Questions(in); err != nil || len(got) != 1 {
		t.Errorf("Questions gave %q, %v; want al's alone and no error", got, err)
	}
}
