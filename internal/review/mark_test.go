package review

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// markCase is one case of testdata/mark/mark.json: what each of mark_review's outside functions
// answers, and, under want, what bash's mark_review did with those answers (testdata/mark/record.sh
// recorded it): its exit code, stdout, stderr and each call it made, in order, as tab-separated words.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/review/testdata/mark/record.sh
type markCase struct {
	Name        string         `json:"name"`
	Args        []string       `json:"args"`
	Kind        string         `json:"kind"`
	ItemDie     string         `json:"item_die"`
	HeadsNamed  []string       `json:"heads_named"`
	HeadsAcc    []MarkAccepted `json:"heads_accepted"`
	HeadsDie    string         `json:"heads_die"`
	Threads     map[string]markThreadsCase
	Parents     string `json:"parents"`
	ParentsFail bool   `json:"parents_fail"`
	StateFail   string `json:"state_fail"`
	Round       int    `json:"round"`
	Money       string `json:"money"`
	HoldFail    string `json:"hold_fail"`
	DropFail    string `json:"drop_fail"`
	HeldFile    bool   `json:"held_file"`
	Decline     int    `json:"decline"`
	DeclineFail bool   `json:"decline_fail"`
	Merge       string `json:"merge"`
	Costs       bool   `json:"costs"`
	Epic        string `json:"epic"`
	Granted     bool   `json:"granted"`
	Want        struct {
		RC     int      `json:"rc"`
		Stdout string   `json:"stdout"`
		Stderr string   `json:"stderr"`
		Calls  []string `json:"calls"`
	} `json:"want"`
}

// markThreadsCase is one PR's threads read: the open bot threads, or why the read failed.
type markThreadsCase struct {
	Open []struct {
		ID     string `json:"id"`
		Path   string `json:"path"`
		Line   int    `json:"line"`
		Opener string `json:"opener"`
		Said   string `json:"said"`
	} `json:"open"`
	Fail string `json:"fail"`
}

// markBoard is the board record.sh's project has, under the /p it names it by.
const markBoard = "/p/docs"

// markFake is MarkDeps answering as c says, each call logged as record.sh's stubs log bash's.
func markFake(c markCase, out, errw *strings.Builder, calls *[]string) MarkDeps {
	log := func(w ...string) { *calls = append(*calls, strings.Join(w, "\t")) }
	fail := func(msg string) error {
		if msg == "" {
			return nil
		}
		return errors.New(msg)
	}
	return MarkDeps{
		Board: markBoard, Merge: c.Merge, Out: out, Err: errw,
		ItemFile: func(slug string) (string, error) {
			log("item_file", slug)
			if c.ItemDie != "" {
				return "", errors.New(c.ItemDie)
			}
			if c.Kind == "epic" {
				return markBoard + "/epics/" + slug + ".md", nil
			}
			return markBoard + "/stories/" + slug + ".md", nil
		},
		Heads: func(file, want string, urls []string) ([]string, []MarkAccepted, error) {
			log(append([]string{"review_heads", file, want}, urls...)...)
			if c.HeadsDie != "" {
				return nil, nil, errors.New(c.HeadsDie)
			}
			return c.HeadsNamed, c.HeadsAcc, nil
		},
		Threads: func(url string) (Threads, error) {
			log("threads", url)
			t := c.Threads[url]
			if t.Fail != "" {
				return Threads{}, errors.New(t.Fail)
			}
			var got Threads
			for _, o := range t.Open {
				got.Open = append(got.Open, Thread{ID: o.ID, Path: o.Path, Line: o.Line, Opener: o.Opener, Said: o.Said})
			}
			return got, nil
		},
		OpenParents: func(file string) (string, error) {
			log("open_parents", file)
			if c.ParentsFail {
				return "", errors.New("unreadable")
			}
			return c.Parents, nil
		},
		Set: func(file string, pairs []frontmatter.Pair) error {
			w := []string{"state_set", file}
			for _, p := range pairs {
				w = append(w, p.Key, p.Value)
			}
			log(w...)
			return fail(c.StateFail)
		},
		Round: func(slug string) int { log("review_round", slug); return c.Round },
		DeclineOnly: func(slug, want string) (int, error) {
			log("decline_only_round", slug, want)
			if c.DeclineFail {
				return 0, errors.New("unreadable")
			}
			return c.Decline, nil
		},
		Hold: func(slug, head, parents, url string) error {
			log("hold", slug, head, parents, url)
			return fail(c.HoldFail)
		},
		// The record's removal: one that is not there removes nothing, as bash, which checks for the
		// file first, then runs no removal.
		Unhold: func(slug string) error {
			if !c.HeldFile {
				return nil
			}
			log("unhold", slug)
			return fail(c.DropFail)
		},
		MoneyWalk: func(slugs string) string { log("money_walk", slugs); return c.Money },
		Event: func(cmd, target, outcome string, fields ...string) {
			log(append([]string{"record_event", cmd, target, outcome}, fields...)...)
		},
		Fields:     func(fields ...string) { log(append([]string{"event_fields"}, fields...)...) },
		CostsMoney: func(file string) bool { log("costs_money", file); return c.Costs },
		Epic:       func(file string) string { log("fm", file, "epic"); return c.Epic },
		Note:       func(slug, epic, prs string) { log("review_note", slug, epic, prs) },
		Granted:    func(slug string) bool { log("no_agent_granted", slug); return c.Granted },
		HandOver:   func(slug string) { log("handed_review", slug) },
	}
}

// TestMark runs Mark over each case bash's mark_review was recorded on, and wants what bash did: its
// lines on stdout and stderr (a die's line last, as die prints it), whether it died, and every call to
// the functions around it, in bash's order, so a state written, an event, a field, a note or a
// hand-over that bash did not make, or one it made that Mark leaves out, fails the case.
// review-finished's head= is the one field bash did not write: it was added to the recording by hand.
func TestMark(t *testing.T) {
	data, err := os.ReadFile("testdata/mark/mark.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []markCase
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("testdata/mark/mark.json has no cases: %v", err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var out, errw strings.Builder
			var calls []string
			err := Mark(markFake(c, &out, &errw, &calls), c.Args)
			rc := 0
			if err != nil {
				rc = 1
				errw.WriteString("swarm: " + err.Error() + "\n")
			}
			if rc != c.Want.RC {
				t.Errorf("exit %d, want %d", rc, c.Want.RC)
			}
			if got := out.String(); got != c.Want.Stdout {
				t.Errorf("stdout:\n%q\nwant:\n%q", got, c.Want.Stdout)
			}
			if got := errw.String(); got != c.Want.Stderr {
				t.Errorf("stderr:\n%q\nwant:\n%q", got, c.Want.Stderr)
			}
			if !slices.Equal(calls, c.Want.Calls) {
				t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(c.Want.Calls, "\n"))
			}
		})
	}
}

// TestMarkStateKept holds MarkState's kept: <kept>, which close fills for a PR it keeps, beside a
// story's held_by.
func TestMarkStateKept(t *testing.T) {
	var calls []string
	d := markFake(markCase{Parents: "p1"}, &strings.Builder{}, &strings.Builder{}, &calls)
	held, err := MarkState(d, markBoard+"/stories/a.md", "https://github.com/o/svc/pull/1", []string{"https://github.com/o/svc/pull/1"})
	if err != nil || held != "p1" {
		t.Fatalf("MarkState = %q, %v; want p1, nil", held, err)
	}
	want := []string{"open_parents\t/p/docs/stories/a.md",
		"state_set\t/p/docs/stories/a.md\tstatus\tblocked\tprs\thttps://github.com/o/svc/pull/1\theld_by\tp1\tkept\thttps://github.com/o/svc/pull/1"}
	if !slices.Equal(calls, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
}
