package next

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// decidedBody is a lead story's body with two **You:** steps, 2 and 4.
const decidedBody = "\n1. Lead: read it.\n2. **You:** pick one.\n3. Lead: do it.\n4. **You:** say go.\n"

// decidedStory is a ready kind: lead story in epic e, its front matter lines then decidedBody.
func decidedStory(lines ...string) string {
	return "---\n" + strings.Join(append([]string{"status: ready", "kind: lead"}, lines...), "\n") + "\n---\n" + decidedBody
}

const (
	decidedBoth = "decisions:\n  - 2 2026-12-18 user: (a)\n  - 4 2026-12-18 user: go"
	decidedOne  = "decisions:\n  - 2 2026-12-18 user: (a)"
	decidedText = "decided: 2 (user, 2026-12-18): (a); 4 (user, 2026-12-18): go"
)

// If a fully decided lead story kept no line of its own, or its line did not name the decisions, the
// lead would not know it may run it; if an undecided one got that line, the lead would skip the
// user's stop.
func TestFrontLeadDecided(t *testing.T) {
	cases := []struct {
		name string
		fs   frontFiles
		want []string
	}{
		{"every step decided, holding an epic: the line names the decisions", frontFiles{
			frontEp + "e.md": frontItem("status: active"),
			frontEp + "f.md": frontItem("status: active", "depends_on: [l]"),
			frontSt + "l.md": decidedStory("epic: e", decidedBoth),
		}, []string{"lead l is ready and holds e f, " + decidedText + ", exit: do its steps, then swarm.sh finish l"}},
		{"every step decided, holding no epic: it gets a line", frontFiles{
			frontSt + "l.md": decidedStory(decidedBoth),
		}, []string{"lead l is ready, " + decidedText + ", exit: do its steps, then swarm.sh finish l"}},
		{"a step undecided, holding no epic: no line, the gate lists it", frontFiles{
			frontSt + "l.md": decidedStory(decidedOne),
		}, nil},
		{"a step undecided, holding an epic: the plain line", frontFiles{
			frontEp + "f.md": frontItem("status: active", "depends_on: [l]"),
			frontSt + "l.md": decidedStory(decidedOne),
		}, []string{"lead l is ready and holds f, exit: do its steps, then swarm.sh finish l"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := frontRun(t, c.fs); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Front = %q\nwant %q", got, c.want)
			}
		})
	}
}

// If the gate kept a fully decided lead story, next would stop on the user after they answered (the
// owner's-decision line); if it dropped one with a step undecided, the user's stop would be skipped.
func TestWaitingOnUserDecided(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"decided.md":   decidedStory(decidedBoth),
		"undecided.md": decidedStory(decidedOne),
	} {
		p := filepath.Join(root, "docs", "stories", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := WaitDeps{
		Graph:          graph.Graph{Reader: frontmatter.Reader{Store: store.Files{}, Board: root + "/docs", ProjectDir: root}},
		AgentKinds:     "code",
		MergeRows:      func(files []string, _ string, _ bool) ([]string, error) { return make([]string, len(files)), nil },
		StagedDraft:    func([]string) ([]string, error) { return nil, nil },
		StageWorktrees: func() ([]string, error) { return nil, nil },
		HLDBlocked:     func(string) (string, error) { return "", nil },
		HLDPROpen:      func(string, string) bool { return false },
		EpicHasStories: func(string) (bool, error) { return false, nil },
		IsEscalated:    func(string) (bool, error) { return false, nil },
	}
	rows, err := d.WaitingOnUser("", false)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(rows, "  lead: decided") {
		t.Errorf("the gate lists the decided story: %q", rows)
	}
	if !slices.Contains(rows, "  lead: undecided") {
		t.Errorf("the gate does not list the undecided story: %q", rows)
	}
}
