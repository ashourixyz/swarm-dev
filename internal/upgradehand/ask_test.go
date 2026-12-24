package upgradehand

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
)

// The rounds read the handovers through upgrade.RoundHandovers.
var _ upgrade.RoundHandovers = (*AskHandovers)(nil)

// askCase is one case of testdata/ask.json: the scene the recorder gave bash's stubs, its steps, and
// what each step left.
type askCase struct {
	Case      string
	Env       map[string]string
	Handovers []string
	Stories   [][]string
	Queues    map[string][]string
	Steps     []askStep
	Got       []askGot
}

// askStep is one call: ask, say, request, gone or env, or write, which writes the conductor's handover.
type askStep struct {
	Do, Name, Pane, Epic, Version, Text, Role string
}

// askGot is what a step left: the stubs' calls in order, what it printed, its exit code, the run's
// files (hand-, asked-, ready-), the conductors paused, the summary and whether .swarm/inbox is there.
type askGot struct {
	Log, Out, Summary string
	Code              int
	Files, Paused     []string
	Inbox             bool
}

// askScene is one case's run over fakes, logging each call as the recorder's stubs did.
type askScene struct {
	c      askCase
	p      string
	log    strings.Builder
	queues map[string][]string
	sum    strings.Builder
}

// errAskRefused is the fakes' refusal: a failed prompt or note.
var errAskRefused = errors.New("refused")

func (s *askScene) pop(q string) string {
	v := s.queues[q]
	if len(v) == 0 {
		return ""
	}
	if len(v) > 1 {
		s.queues[q] = v[1:]
	}
	return v[0]
}

func (s *askScene) logf(format string, a ...any) {
	s.log.WriteString(strings.ReplaceAll(fmt.Sprintf(format, a...), s.p, "$P") + "\n")
}

// fails says whether the env names name in key's space-separated list, as the stubs' PROMPT_FAIL and
// NOTE_FAIL do.
func (s *askScene) fails(key, name string) bool {
	return slices.Contains(strings.Fields(s.c.Env[key]), name)
}

func (s *askScene) envRead(call, key, arg string) (string, error) {
	s.logf("[%s %s]", call, arg)
	if e := s.c.Env[key+"_ERR"]; e != "" {
		return "", errors.New(e)
	}
	return s.c.Env[key+"_NAMES"], nil
}

func (s *askScene) deps(t *testing.T) AskDeps {
	return AskDeps{
		Store: store.Files{}, Hand: NewAskHandovers(store.Files{}, upgrade.NewRecord(upgrade.RecordDeps{})), Project: s.p, Board: filepath.Join(s.p, "board"),
		BuilderRoles: []string{"code", "docs", "verify"},
		Day:          func() string { return askDay },
		State: func(name, pane string) string {
			st := s.pop("state-" + name)
			s.logf("[state %s %s] %s", name, pane, st)
			return st
		},
		Unanswered: func(name, state string) bool {
			a := s.pop("unanswered-" + name)
			s.logf("[unanswered %s %s] %s", name, state, a)
			return a == "yes"
		},
		Prompt: func(name, pane, text string) error {
			s.logf("[prompt %s %s] %s", name, pane, text)
			if s.fails("PROMPT_FAIL", name) {
				return errAskRefused
			}
			return nil
		},
		Note: func(name, text string) error {
			s.logf("[note %s] %s", name, text)
			if s.fails("NOTE_FAIL", name) {
				return errAskRefused
			}
			return nil
		},
		Left:     func(name, why string) { s.logf("[left %s] %s", name, why) },
		Closed:   func(name, pane string) { s.logf("[closed %s %s]", name, pane) },
		Summary:  func(line string) { s.sum.WriteString(line + "\n") },
		EpicEnv:  func(epic string) (string, error) { return s.envRead("epic-env", "EPIC_ENV", epic) },
		StoryEnv: func(story string) (string, error) { return s.envRead("story-env", "STORY_ENV", story) },
		Story: func(name string) string {
			for _, r := range s.c.Stories {
				if r[1] == name {
					return r[0]
				}
			}
			return ""
		},
	}
}

// askDay is the date the recorder's date +%F gave.
const askDay = "2026-12-24"

// run runs one step and gives its exit code and what it printed.
func (s *askScene) run(t *testing.T, d AskDeps, st askStep) (int, string) {
	code := func(ok bool) int {
		if ok {
			return 0
		}
		return 1
	}
	switch st.Do {
	case "ask":
		return code(d.Ask(st.Name, st.Pane, st.Epic, st.Version)), ""
	case "say":
		return code(d.Say(st.Name, st.Pane, st.Text) == nil), ""
	case "request":
		return code(d.Request(st.Name, st.Pane, st.Version) == nil), ""
	case "gone":
		d.ConductorGone(st.Name, st.Pane)
		return 0, ""
	case "env":
		names, err := d.Env(st.Name, st.Role, st.Epic)
		if err != nil {
			return 1, err.Error()
		}
		return 0, names
	}
	t.Fatalf("unknown step %q", st.Do)
	return 0, ""
}

// left is what the run left after a step, as the recorder read it from bash's run folder.
func (s *askScene) left(t *testing.T, d AskDeps) askGot {
	g := askGot{Files: []string{}, Paused: []string{}}
	for n := range d.Hand.names {
		if f, ok := d.Hand.Record.Kept(upgrade.ListMarkHand, n); ok {
			g.Files = append(g.Files, "hand-"+n+"="+strings.ReplaceAll(f, s.p, "$P"))
		}
		if how, ok := d.Hand.Record.Kept(upgrade.ListMarkAsked, n); ok {
			g.Files = append(g.Files, "asked-"+n+"="+how)
		}
		if d.Hand.Ready(n) {
			g.Files = append(g.Files, "ready-"+n+"=")
		}
	}
	slices.Sort(g.Files)
	inbox := filepath.Join(s.p, ".swarm", "inbox")
	paused, err := filepath.Glob(filepath.Join(inbox, "*"+askPaused))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range paused {
		g.Paused = append(g.Paused, strings.TrimSuffix(filepath.Base(f), askPaused))
	}
	_, err = os.Stat(inbox)
	g.Inbox = err == nil
	g.Summary = s.sum.String()
	return g
}

// askMust stops the test on a setup step that failed.
func askMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestAskRecorded replays each case of testdata/ask.json and checks every step's calls, texts, exit
// code, kept handovers, pause markers and summary against bash's.
func TestAskRecorded(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "ask.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Cases []askCase }
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("testdata/ask.json: %v", err)
	}
	if len(rec.Cases) == 0 {
		t.Fatal("testdata/ask.json has no cases")
	}
	for _, c := range rec.Cases {
		t.Run(c.Case, func(t *testing.T) {
			s := &askScene{c: c, p: filepath.Join(t.TempDir(), "p"), queues: map[string][]string{}}
			for k, v := range c.Queues {
				s.queues[k] = slices.Clone(v)
			}
			askMust(t, os.MkdirAll(filepath.Join(s.p, ".swarm"), 0o755))
			for _, f := range c.Handovers {
				askMust(t, os.WriteFile(filepath.Join(s.p, ".swarm", f), nil, 0o644))
			}
			d := s.deps(t)
			if len(c.Got) != len(c.Steps) {
				t.Fatalf("%d steps but %d recorded", len(c.Steps), len(c.Got))
			}
			for i, st := range c.Steps {
				if st.Do == "write" {
					askMust(t, os.WriteFile(d.Hand.Kept(st.Name), []byte("notes\n"), 0o644))
					continue
				}
				s.log.Reset()
				code, out := s.run(t, d, st)
				want := c.Got[i]
				g := s.left(t, d)
				g.Log, g.Code, g.Out = s.log.String(), code, strings.ReplaceAll(out, s.p, "$P")
				want.Out = strings.TrimSuffix(want.Out, "\n") // bash's $( ) drops the line end the stub printed
				if !reflect.DeepEqual(g, want) {
					t.Errorf("step %d (%s %s):\n got %+v\nwant %+v", i, st.Do, st.Name, g, want)
				}
			}
		})
	}
}

// TestAskHandoversNames checks Names gives the asked conductors in name order, whatever the order
// they were asked in.
func TestAskHandoversNames(t *testing.T) {
	h := NewAskHandovers(store.Files{}, upgrade.NewRecord(upgrade.RecordDeps{}))
	for _, n := range []string{"d", "b", "e", "a", "c"} {
		h.askHand(n, "/h/"+n)
	}
	if got, want := h.Names(), []string{"a", "b", "c", "d", "e"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
}

// The handovers live in the run's record under bash's file names, the one store bash had: if they
// kept their own copy, the list would never read a paused conductor's hand- (so one whose epic left
// the board would be skipped as gone, and one that left herdr's list would not be named as paused),
// and the closed check's reopen, which drops hand-, asked- and ready-, would leave a new conductor
// under a closed one's name never asked for its own handover: this goes red.
func TestAskHandoversInRecord(t *testing.T) {
	rec := upgrade.NewRecord(upgrade.RecordDeps{})
	h := NewAskHandovers(store.Files{}, rec)
	h.askHand("conduct-e", "/h/e.md")
	rec.Keep(upgrade.ListMarkAsked, "conduct-e", AskNote)
	rec.Mark(upgrade.ListMarkReady, "conduct-e")
	if !rec.Marked(upgrade.ListMarkHand, "conduct-e") || h.Kept("conduct-e") != "/h/e.md" || h.How("conduct-e") != AskNote || !h.Ready("conduct-e") {
		t.Fatalf("after an ask: record hand %v, Kept %q, How %q, Ready %v; want the record to hold all three",
			rec.Marked(upgrade.ListMarkHand, "conduct-e"), h.Kept("conduct-e"), h.How("conduct-e"), h.Ready("conduct-e"))
	}
	for _, m := range []string{upgrade.ListMarkHand, upgrade.ListMarkAsked, upgrade.ListMarkReady} {
		rec.Unmark(m, "conduct-e") // as the closed check's reopen drops them
	}
	if h.Asked("conduct-e") || h.Kept("conduct-e") != "" || h.How("conduct-e") != "" || h.Ready("conduct-e") || len(h.Names()) != 0 {
		t.Errorf("after the reopen: Asked %v, Kept %q, How %q, Ready %v, Names %v; want none, so it is asked again",
			h.Asked("conduct-e"), h.Kept("conduct-e"), h.How("conduct-e"), h.Ready("conduct-e"), h.Names())
	}
}
