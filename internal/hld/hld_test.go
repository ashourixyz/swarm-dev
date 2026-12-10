package hld

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// hldTestBoard is the board every ItemHLD case reads, under <root>/board, with a view of other epics
// and HLDs under <root>/view: each path's text.
var hldTestBoard = map[string]string{
	// A story under an epic under an agreed HLD.
	"board/stories/direct.md": "---\nepic: top\n---\n# direct\n",
	"board/epics/top.md":      "---\nstatus: active\nhld: [plan] # the plan\n---\n# top\n",
	"board/hld/plan.md":       "---\nstatus: agreed\n---\n# plan\n",
	// A story under an epic whose parent: chain reaches top.
	"board/stories/chained.md": "---\nepic: leaf\n---\n",
	"board/epics/leaf.md":      "---\nparent: mid\n---\n",
	"board/epics/mid.md":       "---\nparent: [top]\n---\n",
	// A story under an epic under a draft HLD.
	"board/stories/drafted.md": "---\nepic: early\n---\n",
	"board/epics/early.md":     "---\nhld: rough\n---\n",
	"board/hld/rough.md":       "---\nstatus: draft\n---\n",
	// A story under two epics whose parent: names each other.
	"board/stories/looped.md": "---\nepic: ping\n---\n",
	"board/epics/ping.md":     "---\nparent: pong\n---\n",
	"board/epics/pong.md":     "---\nparent: ping\n---\n",
	// A story with no epic, and one under an epic whose hld: has a /.
	"board/stories/loose.md":   "---\nstatus: ready\n---\n",
	"board/stories/escaped.md": "---\nepic: sly\n---\n",
	"board/epics/sly.md":       "---\nhld: ../hld/plan\n---\n",
	// A view of the head's epics: top there is under another agreed HLD of the board's.
	"view/epics/top.md":  "---\nhld: next\n---\n",
	"board/hld/next.md":  "---\nstatus: agreed\n---\n",
	"view/epics/leaf.md": "---\nhld: rough\n---\n",
	// A view of the HLDs: rough is agreed there.
	"view/hld/rough.md": "---\nstatus: agreed\n---\n",
}

// newHLDTestBoard writes hldTestBoard under a temp root and returns the root and a Reader of its board.
func newHLDTestBoard(t *testing.T) (string, frontmatter.Reader) {
	t.Helper()
	root := t.TempDir()
	for p, text := range hldTestBoard {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, frontmatter.Reader{Store: store.Files{}, Board: root + "/board", ProjectDir: root}
}

func TestItemHLD(t *testing.T) {
	root, r := newHLDTestBoard(t)
	view := root + "/view"
	cases := []struct {
		name, item, epics, hlds, want string
	}{
		// If the story's epic: is not followed, this goes red.
		{"story under an epic under an HLD", "board/stories/direct.md", "", "", "board/hld/plan.md"},
		// If an epic item is read as a story, or its hld: is not read, this goes red.
		{"an epic itself", "board/epics/top.md", "", "", "board/hld/plan.md"},
		// If parent: is not followed up to the epic with hld:, this goes red.
		{"parent chain", "board/stories/chained.md", "", "", "board/hld/plan.md"},
		// If a draft HLD is taken as agreed, this goes red.
		{"draft HLD", "board/stories/drafted.md", "", "", ""},
		// If the seen set is dropped, this case never ends.
		{"loop in parent", "board/stories/looped.md", "", "", ""},
		{"story with no epic", "board/stories/loose.md", "", "", ""},
		// If an hld: name with a / is let through, this answers board/hld/plan.md.
		{"hld name with a slash", "board/stories/escaped.md", "", "", ""},
		// If the epics dir argument is ignored, these answer board/hld/plan.md.
		{"epics dir over the board's", "board/stories/direct.md", view + "/epics", "", "board/hld/next.md"},
		{"parent chain in the epics dir", "board/stories/chained.md", view + "/epics", "", ""},
		// If the hld dir argument is ignored, these answer "" (rough is a draft on the board).
		{"hld dir other than the board's", "board/stories/drafted.md", "", view + "/hld", "view/hld/rough.md"},
		{"both dirs given", "board/stories/chained.md", view + "/epics", view + "/hld", "view/hld/rough.md"},
		// If the hld dir argument is ignored, this answers board/hld/plan.md.
		{"hld dir without the HLD", "board/stories/direct.md", "", view + "/hld", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := c.want
			if want != "" && want[0] != '/' {
				want = root + "/" + want
			}
			got, err := ItemHLD(r, root+"/"+c.item, c.epics, c.hlds)
			if err != nil {
				t.Fatalf("ItemHLD: %v", err)
			}
			if got != want {
				t.Errorf("ItemHLD(%s, %q, %q) = %q, want %q", c.item, c.epics, c.hlds, got, want)
			}
		})
	}
}

// If ItemHLD drops the error of an HLD it cannot read, or takes that HLD, this goes red: bash
// prints the read's error and answers nothing.
func TestItemHLDUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file with no read bits")
	}
	root, r := newHLDTestBoard(t)
	if err := os.Chmod(root+"/board/hld/plan.md", 0); err != nil {
		t.Fatal(err)
	}
	got, err := ItemHLD(r, root+"/board/stories/direct.md", "", "")
	if got != "" || err == nil {
		t.Errorf("ItemHLD under an unreadable HLD = %q, %v; want no HLD and the read's error", got, err)
	}
}

func TestGrants(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
		die        string // the DieError's text after "<file>:", or "" for none
	}{
		{"one-line list", "---\nstatus: agreed\ngrants: [epics, merge] # ok\n---\n", []string{"epics", "merge"}, ""},
		{"bare words", "---\ngrants: stories release\n---\n", []string{"stories", "release"}, ""},
		{"no grants line", "---\nstatus: agreed\n---\ngrants: [merge]\n", nil, ""},
		{"empty value, no list", "---\ngrants:\nstatus: agreed\n---\n", nil, ""},
		// If a bad value is let through, these go red.
		{"bad value", "---\nstatus: agreed\ngrants: [epics, deploy]\n---\n", []string{"epics"}, "3: " + errBadGrant},
		{"bad value only", "---\ngrants: [Merge]\n---\n", nil, "2: " + errBadGrant},
		// If a block list is read as no grants, these go red.
		{"block list", "---\ngrants:\n  - merge\n---\n", nil, "2: " + errBlockList},
		{"block list past blank and comment lines", "---\nx: 1\ngrants: # the grants\n\n  # merge first\n- merge\n---\n", nil, "3: " + errBlockList},
		{"open bracket", "---\ngrants: [epics,\n  merge]\n---\n", nil, "2: " + errBlockList},
		// A - after the front matter is the body's, not a list.
		{"dash after the front matter", "---\ngrants:\n---\n- merge\n", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "plan.md")
			if err := os.WriteFile(file, []byte(c.text), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Grants(frontmatter.Reader{Store: store.Files{}}, file)
			if !slices.Equal(got, c.want) {
				t.Errorf("Grants = %q, want %q", got, c.want)
			}
			var die *DieError
			switch {
			case c.die == "" && err != nil:
				t.Errorf("Grants error = %v, want none", err)
			case c.die != "" && (!errors.As(err, &die) || die.Msg != file+":"+c.die):
				t.Errorf("Grants error = %v, want die %q", err, file+":"+c.die)
			}
		})
	}
}

// If a file Grants cannot read dies, or gives grants, this goes red: bash reads it as none.
func TestGrantsUnreadable(t *testing.T) {
	got, err := Grants(frontmatter.Reader{Store: store.Files{}}, filepath.Join(t.TempDir(), "gone.md"))
	var die *DieError
	if got != nil || err == nil || errors.As(err, &die) {
		t.Errorf("Grants of a missing file = %q, %v; want no grants and a read error that is no die", got, err)
	}
}

func TestOneHLD(t *testing.T) {
	cases := []struct {
		name    string
		answers []string
		want    string
	}{
		{"all the same", []string{"a.md", "a.md"}, "a.md"},
		{"one", []string{"a.md"}, "a.md"},
		// If an item under no HLD is skipped, this answers a.md.
		{"one under none", []string{"a.md", ""}, ""},
		// If only the first answer is read, this answers a.md.
		{"two HLDs", []string{"a.md", "b.md"}, ""},
		{"none", nil, ""},
		{"only empty", []string{""}, ""},
	}
	for _, c := range cases {
		if got := OneHLD(c.answers); got != c.want {
			t.Errorf("%s: OneHLD(%q) = %q, want %q", c.name, c.answers, got, c.want)
		}
	}
}
