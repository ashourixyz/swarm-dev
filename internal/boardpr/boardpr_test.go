package boardpr

import (
	"slices"
	"testing"
)

// If NeedsPlan dropped any one of its three exemptions (kind: lead or another kind, fix: true, an
// issue link in the body), stopped reading a missing kind as code, or read a key or link from the
// wrong part of the file, a row goes red.
func TestNeedsPlan(t *testing.T) {
	for _, tc := range []struct {
		name, story string
		want        bool
	}{
		{"a plain code story", "---\nkind: code\nstatus: ready\n---\n\n# s\n", true},
		{"a lead story", "---\nkind: lead\nstatus: ready\n---\n\n# s\n", false},
		{"a docs story", "---\nkind: docs\n---\n\n# s\n", false},
		{"a story with no kind:, built as code", "---\nstatus: ready\n---\n\n# s\n", true},
		{"a story with an empty kind:", "---\nkind:\n---\n\n# s\n", true},
		{"a fix: true story", "---\nkind: code\nfix: true\n---\n\n# s\n", false},
		{"a fix: false story", "---\nkind: code\nfix: false\n---\n\n# s\n", true},
		{"a story linking its issue", "---\nkind: code\n---\n\n# s\n\nhttps://github.com/o/r/issues/1702, ask 3.\n", false},
		{"a story linking only a PR", "---\nkind: code\n---\n\n# s\n\nhttps://github.com/o/r/pull/9\n", true},
		{"kind: lead below the front matter", "---\nkind: code\n---\n\nkind: lead\n", true},
		{"fix: true below the front matter", "---\nkind: code\n---\n\nfix: true\n", true},
		{"an issue link inside the front matter only", "---\nkind: code\nsource: https://github.com/o/r/issues/1\n---\n\n# s\n", true},
	} {
		if got := NeedsPlan([]byte(tc.story)); got != tc.want {
			t.Errorf("%s: NeedsPlan = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// If AddedStories took a modified, renamed or copied story, a file below stories/, the README, a
// non-.md file or a file outside the board, the list goes red.
func TestAddedStories(t *testing.T) {
	changes := "A\tboard/stories/new.md\nM\tboard/stories/old.md\nR100\tboard/stories/a.md\tboard/stories/b.md\n" +
		"C90\tboard/stories/c.md\tboard/stories/d.md\nA\tboard/stories/README.md\nA\tboard/stories/sub/x.md\n" +
		"A\tboard/stories/notes.txt\nA\tboard/epics/e.md\nA\tstories/root.md\nA\tboard/stories/two.md\n"
	if got, want := AddedStories([]byte(changes), "board/"), []string{"board/stories/new.md", "board/stories/two.md"}; !slices.Equal(got, want) {
		t.Errorf("board/: AddedStories = %q, want %q", got, want)
	}
	if got, want := AddedStories([]byte(changes), ""), []string{"stories/root.md"}; !slices.Equal(got, want) {
		t.Errorf("a board at the root: AddedStories = %q, want %q", got, want)
	}
}

// If Named matched a prefix or a substring, or failed open on a file that does not parse, a row goes red.
func TestNamed(t *testing.T) {
	lead := []byte(`{"stories":[{"slug":"w-planned","kind":"code"},{"slug":"other"}]}`)
	for _, tc := range []struct {
		name, slug string
		lead       []byte
		want       bool
	}{
		{"its slug", "w-planned", lead, true},
		{"a prefix of a slug", "w-plan", lead, false},
		{"a longer slug", "w-planned-2", lead, false},
		{"a file that does not parse", "w-planned", []byte("{not json"), false},
		{"an empty file", "w-planned", nil, false},
	} {
		if got := Named(tc.slug, tc.lead); got != tc.want {
			t.Errorf("%s: Named = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// If LeadPath let a path through, it could read a lead.json outside .swarm; a row goes red.
func TestLeadPath(t *testing.T) {
	for _, tc := range []struct {
		story, want string
		ok          bool
	}{
		{"---\nepic: pe-w\n---\n", "/p/.swarm/pe-w/lead.json", true},
		{"---\nepic: Pe.Dot\n---\n", "/p/.swarm/Pe.Dot/lead.json", true},
		{"---\nepic: ../x\n---\n", "", false},
		{"---\nepic: a/b\n---\n", "", false},
		{"---\nepic: ..\n---\n", "", false},
		{"---\nstatus: ready\n---\n", "", false},
	} {
		if got, ok := LeadPath("/p/.swarm", Epic([]byte(tc.story))); got != tc.want || ok != tc.ok {
			t.Errorf("LeadPath for %q = %q, %v; want %q, %v", tc.story, got, ok, tc.want, tc.ok)
		}
	}
}

// If InScope compared the epic: value as it is, a scope-pe-dot PR would warn for its own Pe.Dot
// stories; if it matched a prefix, or an empty epic, it would hide a warning. A row goes red.
func TestInScope(t *testing.T) {
	for _, tc := range []struct {
		epic, scope string
		want        bool
	}{
		{"pe-w", "pe-w", true},
		{"Pe.Dot", "pe-dot", true},
		{"--Pe..Dot__", "pe-dot", true},
		{"pe-w", "pe-w-2", false},
		{"pe-w-2", "pe-w", false},
		{"pe-other", "pe-w", false},
		{"", "-", false},
		{"-", "-", false},
		{"", "", false},
	} {
		if got := InScope(tc.epic, tc.scope); got != tc.want {
			t.Errorf("InScope(%q, %q) = %v, want %v", tc.epic, tc.scope, got, tc.want)
		}
	}
}
