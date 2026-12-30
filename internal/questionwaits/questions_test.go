package questionwaits

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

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
