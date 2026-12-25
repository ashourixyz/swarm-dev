package frontmatter

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// decisionsStory is a kind: lead story with numbered **You:** steps (3 twice, 6, and one under 9),
// a step in no numbered list (you-1), a prose line that only names the mark, a fenced one, which
// counts (you-2), step 12 after it, step 14 with a 14) marker, a nested list's step in 15, step 16
// indented two spaces, and step 17 after a line that only looks like a fence. Its front matter's block
// goes where %s is.
const decisionsStory = "---\nkind: lead\nstatus: ready\n%s---\n\n# A lead story\n\n" +
	"Its **You:** steps are below.\n\n" +
	"1. Lead: start.\n" +
	"3. Lead: the trial.\n   **You:** restart.\n   **You:** name the trial story.\n" +
	"6. **You:** switch the second Mac.\n" +
	"9. Lead: run it.\n   **You:** run the three commands.\n\n" +
	"- **You:** set the floor.\n\n" +
	"```\n**You:** in a fence, still a step\n```\n" +
	"12. **You:** a step after the fence.\n" +
	"14) **You:** a step with a ) marker.\n" +
	"15. Lead: a nested list.\n    1. **You:** a step in 15's nested list.\n" +
	"  16. **You:** a step indented less than 15's text, so its own.\n" +
	"```example```\n" +
	"17. **You:** a step after it.\n"

// decisionsWith is decisionsStory with block in its front matter.
func decisionsWith(block string) []byte {
	return []byte(strings.Replace(decisionsStory, "%s", block, 1))
}

// If the step ids moved (a prose mention counted, an indented step not under its number, a repeat
// listed twice), a decision would name a step the user did not mean; if a step went uncounted (a fenced
// one, or one after a line that looks like a fence), a story would read as decided with it open.
func TestYouSteps(t *testing.T) {
	if got, want := YouSteps(decisionsWith("")), []string{"3", "6", "9", "you-1", "you-2", "12", "14", "15", "16", "17"}; !reflect.DeepEqual(got, want) {
		t.Errorf("YouSteps = %q, want %q", got, want)
	}
}

// If the block's reading drifted, a decision would be lost, or a malformed one taken as an answer.
func TestDecisions(t *testing.T) {
	// A blank line inside the block, and a line at the margin, are still the block's.
	ds, err := Decisions(decisionsWith("decisions:\n  - 6 2026-12-18 user: yes, switch it\n\n  - you-1 2026-12-19 user: 20\n" +
		"- 99 2026-12-19 user: go\nepic: e\n"))
	want := []Decision{
		{Step: "6", Date: "2026-12-18", Who: "user", Answer: "yes, switch it"},
		{Step: "you-1", Date: "2026-12-19", Who: "user", Answer: "20"},
		{Step: "99", Date: "2026-12-19", Who: "user", Answer: "go"},
	}
	if err != nil || !reflect.DeepEqual(ds, want) {
		t.Errorf("Decisions = %q, %v; want %q", ds, err, want)
	}
	if ds, err := Decisions(decisionsWith("")); err != nil || len(ds) != 0 {
		t.Errorf("Decisions with no block = %q, %v; want none", ds, err)
	}
	for _, bad := range []string{
		"decisions: [6]\n",
		"decisions:\n  6 2026-12-18 user: yes\n",
		"decisions:\n  - 6 18-12-2026 user: yes\n",
		"decisions:\n  - 6 2026-12-18: yes\n",
		"decisions:\n  - 6 2026-12-18 user:\n",
		"decisions:\n  - 6 2026-12-18 user: yes\n  - 6 2026-12-19 user: no\n",
		"decisions:\n  - 6 2026-12-18 user: yes\n\n  nonsense\n",
	} {
		if _, err := Decisions(decisionsWith(bad)); err == nil {
			t.Errorf("Decisions read %q with no error", bad)
		}
	}
}

// If a decision named no step and passed, next would never find its answer; DecisionsUnknown names it.
func TestDecisionsUnknown(t *testing.T) {
	ds := []Decision{{Step: "6"}, {Step: "7"}, {Step: "you-3"}}
	steps := YouSteps(decisionsWith(""))
	want := "decisions: step 7 is no **You:** step; decisions: step you-3 is no **You:** step"
	if got := DecisionsUnknown(ds, steps); got != want {
		t.Errorf("DecisionsUnknown = %q, want %q", got, want)
	}
	if got := DecisionsUnknown(ds[:1], steps); got != "" {
		t.Errorf("DecisionsUnknown of a known step = %q, want none", got)
	}
}

// If Decided named a story with a step undecided, the user's stop would be skipped; if it missed a
// fully decided one, the stop would stay after the user answered.
func TestDecided(t *testing.T) {
	all := "decisions:\n  - 3 2026-12-18 user: trial is order-board\n  - 6 2026-12-18 user: done\n" +
		"  - 9 2026-12-18 user: go\n  - you-1 2026-12-19 lead: 20\n  - you-2 2026-12-19 user: x\n  - 12 2026-12-19 user: ok\n  - 14 2026-12-19 user: yes\n" +
		"  - 15 2026-12-19 user: a\n  - 16 2026-12-19 user: b\n  - 17 2026-12-19 user: c\n"
	dir := t.TempDir()
	cases := []struct{ name, text, want string }{
		{"every step decided", string(decisionsWith(all)),
			"decided: 3 (user, 2026-12-18): trial is order-board; 6 (user, 2026-12-18): done; 9 (user, 2026-12-18): go; you-1 (lead, 2026-12-19): 20; you-2 (user, 2026-12-19): x; 12 (user, 2026-12-19): ok; " +
				"14 (user, 2026-12-19): yes; 15 (user, 2026-12-19): a; 16 (user, 2026-12-19): b; 17 (user, 2026-12-19): c"},
		{"a step undecided", string(decisionsWith("decisions:\n  - 3 2026-12-18 user: x\n  - 6 2026-12-18 user: done\n  - 9 2026-12-18 user: go\n  - you-1 2026-12-19 lead: 20\n")), ""},
		{"no block", string(decisionsWith("")), ""},
		{"a block that does not read", string(decisionsWith(all + "  - nonsense\n")), ""},
		{"no **You:** step", "---\nkind: lead\ndecisions:\n  - 1 2026-12-18 user: x\n---\n\nNo steps.\n", ""},
	}
	r := Reader{Store: store.Files{}, Board: dir, ProjectDir: dir}
	for _, c := range cases {
		p := filepath.Join(dir, "s.md")
		if err := os.WriteFile(p, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := r.Decided(p); err != nil || got != c.want {
			t.Errorf("%s: Decided = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if got, err := r.Decided(filepath.Join(dir, "gone.md")); err != nil || got != "" {
		t.Errorf("a gone story: Decided = %q, %v; want none", got, err)
	}
}
