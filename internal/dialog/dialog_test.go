package dialog

import "testing"

// dialogFiles is a Files whose regular files are the set it holds.
type dialogFiles map[string]bool

func (f dialogFiles) IsFile(path string) bool { return f[path] }

// TestAnswered pins each check's line and its order: the slug's shape before the story, the story
// before the result.
func TestAnswered(t *testing.T) {
	fs := dialogFiles{"/b/stories/s1.md": true}
	cases := []struct{ name, slug, result, line, err string }{
		{"accepted", "s1", "accepted", "logged: dialog s1 accepted", ""},
		{"dismissed", "s1", "dismissed", "logged: dialog s1 dismissed", ""},
		{"bad result", "s1", "maybe", "", "dialog: the result must be accepted or dismissed, not 'maybe'"},
		{"empty result", "s1", "", "", "dialog: the result must be accepted or dismissed, not ''"},
		{"no story before the result", "nosuch", "maybe", "", "dialog: no story /b/stories/nosuch.md"},
		{"bad slug before the story", "S1", "accepted", "", "dialog: bad slug 'S1': swarm.sh dialog <slug> <accepted|dismissed>"},
		{"empty slug", "", "", "", "dialog: bad slug '': swarm.sh dialog <slug> <accepted|dismissed>"},
		{"a path is no slug", "../s1", "accepted", "", "dialog: bad slug '../s1': swarm.sh dialog <slug> <accepted|dismissed>"},
	}
	for _, c := range cases {
		line, err := Answered(fs, "/b", c.slug, c.result)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if line != c.line || got != c.err {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, line, got, c.line, c.err)
		}
	}
}
