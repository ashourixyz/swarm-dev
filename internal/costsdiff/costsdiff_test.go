package costsdiff

import (
	"strings"
	"testing"
)

// The story files the diffs change.
const (
	story = "board/stories/s.md"
	other = "board/stories/t.md"
)

// longLine is a line past bufio.Scanner's 64 KB cap, as a lockfile or an SVG can hold.
var longLine = "+" + strings.Repeat("x", 1<<17)

// diffLines joins a diff's lines, each ending in a newline, as gh pr diff prints them.
func diffLines(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// changed is a diff of one file changed in place, its hunk the lines given.
func changed(path string, hunk ...string) string {
	head := []string{"diff --git a/" + path + " b/" + path, "index 1111111..2222222 100644",
		"--- a/" + path, "+++ b/" + path}
	return diffLines(append(head, hunk...)...)
}

// pathCases are the diffs Path reads and the path it gives each. Every want is what the
// awk in bash's costs_diff printed for the same diff.
var pathCases = []struct {
	name, diff, want string
}{
	// A costs: line added or removed is a change to it.
	{"a costs: line added", changed(story, "@@ -1,3 +1,4 @@", " ---", " kind: code",
		"+costs: money", " ---"), story},
	{"a costs: line removed", changed(story, "@@ -1,4 +1,3 @@", " ---", " kind: code",
		"-costs: money", " ---"), story},
	// An unchanged costs: line is context: the line changed beside it sets the key to itself.
	{"an unchanged costs: line beside a changed line", changed(story, "@@ -1,4 +1,4 @@", " ---",
		" costs: money", "-status: ready", "+status: done", " ---"), ""},
	// A block-list item carries the key above it on, so changing one under costs: is a change.
	{"a block-list item added under costs:", changed(story, "@@ -1,4 +1,5 @@", " ---",
		" costs:", "   - aws", "+  - gcp", " ---"), story},
	{"a block-list item removed under costs:", changed(story, "@@ -1,5 +1,4 @@", " ---",
		" costs:", "-  - aws", "   - gcp", " ---"), story},
	// Past the hunk's context, the key is the one git names after the second @@.
	{"a key past the context, from the @@ line", changed(story, "@@ -8,3 +8,4 @@ costs:",
		"   - aws", "   - gcp", "+  - azure"), story},
	// One space after the second @@ is git's; a second is part of the key.
	{"two spaces after the second @@", changed(story, "@@ -8,3 +8,4 @@  costs:", "   - aws",
		"+  - azure"), ""},
	// An @@ with nothing after it clears the key the hunk before left.
	{"an @@ line with no key clears the last hunk's", changed(story, "@@ -1,2 +1,2 @@", " costs:",
		"   - aws", "@@ -20,2 +20,3 @@", "   - b", "+  - c"), ""},
	// A comment or blank line between costs: and its item carries the key on.
	{"a comment line skipped", changed(story, "@@ -1,3 +1,4 @@", " costs:", " # who pays",
		"+  - aws"), story},
	{"a blank line skipped", changed(story, "@@ -1,3 +1,4 @@", " costs:", " ", "+  - aws"), story},
	// An indented comment is a comment too, so changing one under costs: is no change.
	{"an indented # comment under costs:", changed(story, "@@ -1,2 +1,3 @@", " costs:",
		"+  # who pays", "   - aws"), ""},
	// The key is read lower-cased, on its own line and carried.
	{"a costs: line in capitals", changed(story, "@@ -1,2 +1,3 @@", " ---", "+Costs: Money",
		" ---"), story},
	{"a key in capitals carried", changed(story, "@@ -1,3 +1,4 @@", " COSTS:", "   - aws",
		"+  - gcp"), story},
	// Only ASCII letters fold, as in awk: a long s is no s, though Unicode folds the two together.
	{"a long s in costs:", changed(story, "@@ -1,2 +1,3 @@", " ---", "+coſts: money", " ---"), ""},
	// A side of /dev/null names no file: the other side does.
	{"a /dev/null old side", diffLines("diff --git a/"+story+" b/"+story, "new file mode 100644",
		"index 0000000..3333333", "--- /dev/null", "+++ b/"+story, "@@ -0,0 +1,3 @@", "+---",
		"+costs: money", "+---"), story},
	{"a /dev/null new side", diffLines("diff --git a/"+story+" b/"+story, "deleted file mode 100644",
		"index 3333333..0000000", "--- a/"+story, "+++ /dev/null", "@@ -1,3 +0,0 @@", "----",
		"-costs: money", "----"), story},
	// git always writes a +++ header after a --- one, so the old side's /dev/null shows only where a
	// removed "-- /dev/null" line reads as a header: the file stays the one the headers named.
	{"a removed line that reads as --- /dev/null", changed(story, "@@ -1,2 +1,2 @@",
		"--- /dev/null", "+costs: money"), story},
	// Each side strips only its own prefix: a/ on ---, b/ on +++.
	{"a b/ path deleted keeps its b/", diffLines("diff --git a/b/x.md b/b/x.md",
		"deleted file mode 100644", "--- a/b/x.md", "+++ /dev/null", "@@ -1 +0,0 @@",
		"-costs: money"), "b/x.md"},
	{"an a/ path added keeps its a/", diffLines("diff --git a/a/y.md b/a/y.md", "new file mode 100644",
		"--- /dev/null", "+++ b/a/y.md", "@@ -0,0 +1 @@", "+costs: money"), "a/y.md"},
	// The first file with a match is the one named; one with none is passed over.
	{"two files, the match in the second", changed(story, "@@ -1,2 +1,2 @@", " costs: none",
		"-title: a", "+title: b") + changed(other, "@@ -1,2 +1,2 @@", " ---", "-costs: none",
		"+costs: money"), other},
	{"no match", changed(story, "@@ -1,2 +1,2 @@", " ---", "-title: a", "+title: b"), ""},
	// A line over 64 KB is read whole, and the file after it still read.
	{"a line over 64 KB in file 1, the match in file 2", changed("pnpm-lock.yaml", "@@ -1 +1 @@",
		"-x", longLine) + changed(other, "@@ -1,2 +1,3 @@", " ---", "+costs: money"), other},
	// The file is awk's $2: git ends a header with a tab when its path has a space, and awk's
	// fields end at the space.
	{"a path with a space", diffLines("diff --git a/board/my story.md b/board/my story.md",
		"index 1111111..2222222 100644", "--- a/board/my story.md\t", "+++ b/board/my story.md\t",
		"@@ -1 +1,2 @@", " ---", "+costs: money"), "board/my"},
}

// TestPath goes red when Path reads a diff otherwise than costs_diff's awk did: each case names the
// rule it holds.
func TestPath(t *testing.T) {
	for _, c := range pathCases {
		t.Run(c.name, func(t *testing.T) {
			if got := Path(c.diff); got != c.want {
				t.Errorf("Path() = %q, want %q", got, c.want)
			}
		})
	}
}

// deleted is a diff that deletes path, whose costs: line was money.
func deleted(path string) string {
	return diffLines("diff --git a/"+path+" b/"+path, "deleted file mode 100644", "index 1111111..0000000",
		"--- a/"+path, "+++ /dev/null", "@@ -1,3 +0,0 @@", "----", "-costs: money", "----")
}

// If more than the one deletion is passed over (a file after it or before it, an edit, a deletion of
// another file, a symlink in the file's place), or the deletion itself is not, a row goes red.
func TestWithoutDeleted(t *testing.T) {
	edit := func(path string) string {
		return changed(path, "@@ -1,3 +1,3 @@", " ---", "-costs: money", "+costs: none", " ---")
	}
	link := diffLines("diff --git a/"+story+" b/"+story, "new file mode 120000", "index 0000000..2222222",
		"--- /dev/null", "+++ b/"+story, "@@ -0,0 +1 @@", "+t.md", `\ No newline at end of file`)
	quoted := changed("docs/x.md", "@@ -1 +1,4 @@", "+diff --git a/"+story+" b/"+story, "+deleted file mode 100644",
		"+++ /dev/null", "+costs: money")
	plain := changed("bin/x", "@@ -1 +1 @@", "-x", "+y")
	for _, tc := range []struct{ name, diff, want, path string }{
		{"the deletion alone", deleted(story), "", ""},
		{"between two files", plain + deleted(story) + plain, plain + plain, ""},
		{"the last file", plain + deleted(story), strings.TrimSuffix(plain, "\n"), ""},
		{"then another story's edit", deleted(story) + edit(other), edit(other), other},
		{"then another story's deletion", deleted(story) + deleted(other), deleted(other), other},
		{"after another story's edit", edit(other) + deleted(story), strings.TrimSuffix(edit(other), "\n"), other},
		{"an edit", edit(story), edit(story), story},
		{"another story's deletion alone", deleted(other), deleted(other), other},
		{"a file of that name in another folder", deleted("x/" + story), deleted("x/" + story), "x/" + story},
		{"a symlink in its place", deleted(story) + link, deleted(story) + link, story},
		{"a hunk that quotes the deletion", quoted, quoted, "docs/x.md"},
		{"no diff", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := WithoutDeleted(tc.diff, story)
			if got != tc.want {
				t.Errorf("WithoutDeleted = %q, want %q", got, tc.want)
			}
			if p := Path(got); p != tc.path {
				t.Errorf("Path of it = %q, want %q", p, tc.path)
			}
		})
	}
}
