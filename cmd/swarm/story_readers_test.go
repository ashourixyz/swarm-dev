package main

import (
	"os"
	"path/filepath"
	"testing"
)

// storyReadersFrame is a frame over dir, with a die file there, so a read failure that wrote it shows.
func storyReadersFrame(dir string) []string {
	return []string{"PATH=/usr/bin", "SWARMDEV_HOME=" + dir, "SWARMDEV_PROJECT=" + dir, "SWARMDEV_BOARD=" + dir + "/docs",
		"SWARMDEV_DIE_FILE=" + filepath.Join(dir, "die"), "SWARMDEV_FIELDS_FILE="}
}

// If _story-items or _security-story exits other than bash's story_items and security_story did (0
// with the items; 0 picked, 1 not; awk's 2 on a story it cannot read, with no die file, as awk wrote
// none; 2 for a wrong argument count), prints other than the items, or writes a file, this goes red.
func TestStoryReadersEntries(t *testing.T) {
	dir := t.TempDir()
	story := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	picked := story("picked.md", "---\nrisk: high\ntouches: [a.go]\n---\n\n**Done when:** one\n- two\n")
	plain := story("plain.md", "---\ntouches: [a.go]\n---\n\nThe author field.\n\n**Done when:**\n- the token check\n")
	missing := filepath.Join(dir, "missing.md")
	for _, c := range []struct {
		args   []string
		code   int
		stdout string
	}{
		{[]string{"_story-items", picked, "Done when"}, 0, "one\n- two\n"},
		{[]string{"_story-items", plain, "From review"}, 0, ""},
		{[]string{"_security-story", picked}, 0, ""},
		{[]string{"_security-story", plain}, storyReadersNotPicked, ""},
	} {
		got := runFixture(t, storyReadersFrame(dir), "", c.args...)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" || len(got.writes) != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, writes %q; want exit %d, stdout %q and nothing else",
				c.args, got.code, got.stdout, got.stderr, got.writes, c.code, c.stdout)
		}
	}
	for _, args := range [][]string{{"_story-items", missing, "Done when"}, {"_security-story", missing}} {
		got := runFixture(t, storyReadersFrame(dir), "", args...)
		if got.code != storyReadersFailed || got.stdout != "" || got.stderr == "" || len(got.writes) != 0 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, writes %q; want exit %d, one line on stderr and no die file",
				args, got.code, got.stdout, got.stderr, got.writes, storyReadersFailed)
		}
	}
	for _, args := range [][]string{{"_story-items", picked}, {"_story-items", picked, "a", "b"}, {"_security-story"}, {"_security-story", picked, plain}} {
		if got := runFixture(t, storyReadersFrame(dir), "", args...); got.code != exitUsage || got.stderr == "" {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and one line", args, got.code, got.stderr, exitUsage)
		}
	}
}
