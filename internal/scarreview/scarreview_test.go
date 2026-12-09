package scarreview

import (
	"strings"
	"testing"
)

// If a ref matches by a likeness (#7 against #70, or the same number on another repo), a note is
// called covered by a change that names something else: this goes red.
func TestReviewMatchesExactRecordsOnly(t *testing.T) {
	items := []Item{
		{ID: "memory:a.md", Source: SourceMemory, Text: "swarm-dev: see https://github.com/o/r/issues/7"},
		{ID: "memory:b.md", Source: SourceMemory, Text: "swarm-dev: see other/r#70 and o/x#70"},
	}
	changes := []Change{
		{Where: "https://github.com/o/r/pull/70", Line: "v1.0.0: - fixes https://github.com/o/r/issues/70", Release: true},
		{Where: "https://github.com/o/r/pull/71", Line: "v1.0.0: - see https://github.com/other/r/issues/7", Release: true},
	}
	for _, r := range Review(items, changes, "o/r", Words{}) {
		if r.Verdict != StillNeeded {
			t.Errorf("%s: %s by %q, want still needed", r.Item.ID, r.Verdict, r.By.Where)
		}
	}
	if got := Review(items[:1], []Change{{Where: "w", Line: "r#7 closed", Release: true}}, "o/r", Words{}); got[0].Verdict != Covered {
		t.Errorf("r#7 on o/r: %s, want covered", got[0].Verdict)
	}
}

// If a doc line that names the note's PR calls it covered (a doc names PRs as history too), or a
// shared issue named first hides the shared PR the line names, this goes red.
func TestReviewDocPRIsUnclearAndNamesThePR(t *testing.T) {
	it := Item{ID: "memory:a.md", Source: SourceMemory, Text: "swarm-dev https://github.com/o/r/issues/7 then https://github.com/o/r/pull/8"}
	docs := DocChanges("AGENTS.md", []byte("Issue https://github.com/o/r/issues/7 is fixed by https://github.com/o/r/pull/8.\n"), "o/r")
	got := Review([]Item{it}, docs, "o/r", Words{})[0]
	if got.Verdict != Unclear || got.Shared != "https://github.com/o/r/pull/8" {
		t.Errorf("issue and PR both shared by a doc line: %+v, want unclear, naming the PR", got)
	}
}

// If a doc line that names only the issue a note names counts as covering it, a doc that still lists
// the issue as open retires the note: this goes red.
func TestReviewDocIssueIsUnclear(t *testing.T) {
	it := Item{ID: "memory:a.md", Source: SourceMemory, Text: "swarm-dev o/r#7"}
	docs := DocChanges("AGENTS.md", []byte("x\nIssue https://github.com/o/r/issues/7 asks for it.\n"), "o/r")
	got := Review([]Item{it}, docs, "o/r", Words{})[0]
	if got.Verdict != Unclear || got.By.Where != "AGENTS.md:2" {
		t.Errorf("doc naming the issue: %+v, want unclear by AGENTS.md:2", got)
	}
}

// If ParseNotes takes a release _whats-new could not read (its unindented line) as a change, takes a
// line before any version, or loses the PR a line names, this goes red.
func TestParseNotes(t *testing.T) {
	block := "What changed from 1.0.0 to 1.2.0:\n\n## v1.2.0\n\nNot read (gh failed): see https://github.com/o/r/releases/tag/v1.2.0\n\n" +
		"## v1.1.0\n\n  - A (https://github.com/o/r/pull/5).\n  - B, with no PR.\n\nRelease pages: x\n"
	from, ch := ParseNotes([]byte(block), "o/r")
	want := []Change{
		{Where: "https://github.com/o/r/pull/5", Line: "v1.1.0: - A (https://github.com/o/r/pull/5).", Release: true},
		{Where: "https://github.com/o/r/releases/tag/v1.1.0", Line: "v1.1.0: - B, with no PR.", Release: true},
	}
	if from != "1.0.0" || len(ch) != len(want) || ch[0] != want[0] || ch[1] != want[1] {
		t.Errorf("ParseNotes: %q %+v, want 1.0.0 %+v", from, ch, want)
	}
}

// If DropLine takes out more than line n, or loses the file's last line when it has no newline, or
// DropIndex takes out a line that only names a note with a longer name, a delete changes more than
// it showed: this goes red.
func TestDropLineAndIndex(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
		ok   bool
	}{
		{"a\nb\nc\n", 2, "a\nc\n", true},
		{"a\nb\nc", 3, "a\nb\n", true},
		{"a\r\nb\r\n", 1, "b\r\n", true},
		{"a\n", 2, "a\n", false},
	} {
		got, ok := DropLine([]byte(c.in), c.n)
		if string(got) != c.want || ok != c.ok {
			t.Errorf("DropLine(%q, %d) = %q %v, want %q %v", c.in, c.n, got, ok, c.want, c.ok)
		}
	}
	got, n := DropIndex([]byte("- [A](a.md) x\n- [AB](xa.md) y\n- [A2](a.md.bak) z\n"), "a.md")
	if string(got) != "- [AB](xa.md) y\n- [A2](a.md.bak) z\n" || n != 1 {
		t.Errorf("DropIndex: %q %d", got, n)
	}
}

// If Names stops marking a setting key with an underscore, or a board folder, or starts marking a
// bare common key such as merge, this goes red.
func TestNames(t *testing.T) {
	w := Words{Board: []string{"board/stories/"}, Settings: []string{"merge", "queue_minutes"}}
	for text, want := range map[string]bool{
		"Use Swarm.sh tidy":         true,
		"set queue_minutes low":     true,
		"edit board/stories/x.md":   true,
		"merge the branch by hand":  false,
		"nothing about the project": false,
	} {
		if got := Names(text, w); got != want {
			t.Errorf("Names(%q) = %v, want %v", text, got, want)
		}
	}
}

// If ReadManifest stops reading a repository object's url, or keeps the repo's case or .git, an
// issue is filed on a repo that does not match: this goes red.
func TestReadManifest(t *testing.T) {
	m, err := ReadManifest([]byte(`{"version": "1.2.3", "repository": {"url": "git@github.com:Own/Name.git"}}`))
	if err != nil || m.Version != "1.2.3" || m.Repo != "own/name" {
		t.Errorf("ReadManifest: %+v %v", m, err)
	}
	if !Yes(" YES\n") || Yes("yess") || Yes("") {
		t.Error("Yes takes only y or yes")
	}
	title, body := Draft(Item{Source: SourceUser, Name: strings.Repeat("x", 100), Text: "line"}, "1.2.3")
	if !strings.HasSuffix(title, strings.Repeat("x", titleMax)+"...") || !strings.Contains(body, "this CLAUDE.md line") {
		t.Errorf("Draft: %q %q", title, body)
	}
}
