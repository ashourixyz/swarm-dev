package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If the story entry stops refusing a run outside herdr first, or reads its arguments other than the
// story arm did (three of them, an unknown second one, no slug, or an empty slug before --strict, which
// goes on to Build's "no story"), each with exit 1, its line on stderr and as the die file's one line,
// and nothing on stdout, this goes red.
func TestStoryRefusals(t *testing.T) {
	inHerdr := []string{"HERDR_ENV=1"}
	for _, c := range []struct {
		name    string
		environ []string
		args    []string
		want    string
	}{
		{"outside herdr", nil, []string{"s"}, "not running inside a herdr pane (HERDR_ENV != 1)"},
		{"outside herdr, before the arguments", []string{"HERDR_ENV=0"}, []string{"a", "b", "c"}, "not running inside a herdr pane (HERDR_ENV != 1)"},
		{"three arguments", inHerdr, []string{"a", "--strict", "c"}, "story: too many arguments: a --strict c"},
		{"an unknown second argument", inHerdr, []string{"s", "--fast"}, "story: unknown argument '--fast'"},
		{"no slug", inHerdr, nil, storyNoSlug},
		{"an empty slug", inHerdr, []string{""}, storyNoSlug},
		{"--strict and no slug", inHerdr, []string{"--strict"}, storyNoSlug},
		{"an empty slug before --strict", inHerdr, []string{"", "--strict"}, "no story /proj/docs/stories/.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			die := filepath.Join(t.TempDir(), "die")
			var stdout, stderr bytes.Buffer
			call := &call{args: c.args, stdout: &stdout, stderr: &stderr, store: store.Files{},
				frame: readFrame(append(handoff(die, ""), "SWARMDEV_STARTS_PER_REVIEW=3"))}
			code := storyRun(call, c.environ)
			if code != 1 || stdout.String() != "" || stderr.String() != "swarm: "+c.want+"\n" {
				t.Errorf("story %q: code %d, stdout %q, stderr %q; want 1, nothing and %q", c.args, code, stdout.String(), stderr.String(),
					"swarm: "+c.want+"\n")
			}
			if data, err := os.ReadFile(die); err != nil || string(data) != c.want+"\n" {
				t.Errorf("story %q's die file: %q, %v; want %q", c.args, data, err, c.want+"\n")
			}
		})
	}
}
