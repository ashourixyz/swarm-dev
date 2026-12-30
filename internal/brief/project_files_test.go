package brief

import (
	"path/filepath"
	"strings"
	"testing"
)

// In a project that ships a plugin, no builder's brief says "review agent" and neither a builder's nor a
// conductor's names plugin.json, the release story's (whose touches name it) included. Each brief carries
// this repo's own rules.md, as every agent's does. If either named the file, a builder would bump the
// version, which the lead alone does; if a builder's named the review agent, it would wait on one.
func TestProjectFilesUnnamed(t *testing.T) {
	const manifest, reviewer = "plugin.json", "review agent"
	home, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	unnamed := func(what, text string, words ...string) {
		t.Helper()
		if !strings.Contains(text, "# swarm-dev's rules\n") {
			t.Errorf("%s has no rules.md in it:\n%s", what, text)
		}
		for _, w := range words {
			if at := strings.Index(text, w); at >= 0 {
				t.Errorf("%s names %q: ...%.200s", what, w, text[max(0, at-100):])
			}
		}
	}
	root, s, _ := storyFixture(t)
	s.Home, s.Merge = home, "human"
	shipped := map[string]string{".claude-plugin/" + manifest: `{"version": "1.0.0"}`}
	storyWrite(t, filepath.Join(root, "proj"), shipped)
	storyWrite(t, filepath.Join(root, "proj"), map[string]string{"docs/epics/e.md": "---\nstatus: active\n---\n"})
	for what, lines := range map[string][]string{
		"an epic's story":   {"epic: e"},
		"the release story": {"epic: e", "touches: [.claude-plugin/" + manifest + "]"},
		"a one-off":         nil,
	} {
		storyWrite(t, filepath.Join(root, "proj"), map[string]string{"docs/stories/s1.md": storyText(lines...)})
		unnamed("the brief of "+what, storyBrief(t, s), manifest, reviewer)
	}
	for _, epic := range []string{"e", conductMergeBacklogArg} {
		in := conductInput(t, conductCase{epic: epic})
		in.Home = home
		storyWrite(t, in.Project, shipped)
		text, _ := ConductBrief(in, epic, conductInbox(in, epic))
		unnamed("the conductor's brief for "+epic, text, manifest)
	}
}
