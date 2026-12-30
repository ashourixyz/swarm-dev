package layers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mergeDocsOneLine is text on one line, each run of blanks one space, so a phrase may wrap in the doc.
func mergeDocsOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// mergeDocsHolds reports whether text holds each of parts, in that order.
func mergeDocsHolds(text string, parts []string) bool {
	for _, p := range parts {
		_, rest, ok := strings.Cut(text, p)
		if !ok {
			return false
		}
		text = rest
	}
	return true
}

// If commands/swarm.md's release arm, which the lead cuts a release by, or the reference's merging section lost
// one of these rules, the lead would merge by hand, bump past the version next named, cut a minor next held, or
// drop a refused release: the row named for the rule goes red.
func TestMergeDocsPhrases(t *testing.T) {
	root, _ := moduleRoot(t)
	read := func(path string) string {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return "\n" + string(text)
	}
	swarm := read(filepath.Join(root, "commands", "swarm.md"))
	_, arm, start := strings.Cut(swarm, "\n   - `release`:")
	arm, _, end := strings.Cut(arm, "\n   - `gate`:")
	if !start || !end {
		t.Fatal("commands/swarm.md has no `release` step followed by a `gate` step")
	}
	refs, err := filepath.Glob(filepath.Join(root, "docs", "reference*.md"))
	if err != nil {
		t.Fatal(err)
	}
	merging := ""
	for _, ref := range refs {
		_, section, _ := strings.Cut(read(ref), "\n## Merging\n")
		section, _, _ = strings.Cut(section, "\n## ")
		merging += section
	}
	swarm, arm, merging = mergeDocsOneLine(swarm), mergeDocsOneLine(arm), mergeDocsOneLine(merging)

	for _, c := range []struct {
		name, text string
		parts      []string // in this order
	}{
		{"swarm.md merges with swarm.sh merge", swarm, []string{"swarm.sh merge"}},
		{"the reference's merging section merges with swarm.sh merge", merging, []string{"swarm.sh merge"}},
		{"a docs PR lands before the bump", arm, []string{"land a docs PR ", " Then make a worktree of a new branch `release/v<new>`"}},
		{"the release PR names the docs PR", arm, []string{"and naming the docs PR"}},
		{"merge --release runs under merge = human too", arm, []string{"under `merge = human` too"}},
		{"the release-grant refusal is quoted", arm, []string{`"waits on the user's merge"`}},
		{"the outcome goes by merged:, and a refused PR waits on the user", arm, []string{"by whether merge printed `merged:`,",
			" Any other refusal: under `merge = human` the release-grant refusal ", " Tell the user what the refusal printed and that the PR waits on their merge"}},
		{"a stage release is a minor", arm, []string{"A stage release is a minor: cut it only when"}},
		{"<new> is next's version without the v", arm, []string{"make `<new>` that number without the `v`"}},
		{"the bump is to the version next named", arm, []string{"to `<new>`: the version `next` named, either the stage"}},
		{"a bare release bumps the minor", arm, []string{"Only when `next` printed a bare `release`, bump to the next minor version"}},
		{"<new> is a patch step's number alone", arm, []string{"without the `v` and without ` (patch)`"}},
		{"a stage is cut on release v<S> alone", arm, []string{"cut it only when `next` prints `release v<S>`"}},
		{"no minor is cut under release-held:", arm, []string{"While `next` prints a `release-held:` line, cut no minor"}},
		{"the release lists the behaviour changes", arm, []string{"lists the behaviour changes every project gets on upgrade"}},
		{"the release names the infrafactory build", arm, []string{"names the infrafactory build they were tried on, or says none"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !mergeDocsHolds(c.text, c.parts) {
				t.Errorf("the docs do not say %q", c.parts)
			}
		})
	}
	t.Run("merge --release is not kept to merge = agent", func(t *testing.T) {
		if old := "If `swarm.sh config merge` is `agent`, run"; strings.Contains(arm, old) {
			t.Errorf("commands/swarm.md's release step says %q again", old)
		}
	})
}
