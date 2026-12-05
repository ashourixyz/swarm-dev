package review

import (
	"strings"
	"testing"
)

// row joins cells into one findings.tsv row.
func row(cells ...string) string { return strings.Join(cells, "\t") }

const pr12 = "https://github.com/o/r/pull/12"

// If Declines stops matching a row's PR by its key (a URL, owner/repo#N, a case change), takes
// pull/123 for pull/12, lists a row that is not declined, drops the empty-cell words, shows a because
// part with no because, reads a short row's missing cells as anything but empty, or loses the file's
// order: this goes red.
func TestDeclinesListsTheRowsDeclinedOnThePR(t *testing.T) {
	findings := strings.Join([]string{
		row("2026-10-01", "k", pr12, "as a URL", "declined", "codex", "nit", "1", "covered"),
		row("2026-10-02", "k", "O/R#12", "as owner/repo#N", "declined", "fallback", "wrong", "2", ""),
		row("2026-10-02", "k", "https://github.com/o/r/pull/123", "another PR", "declined", "codex", "nit", "1", "x"),
		row("2026-10-02", "k", pr12, "fixed, not declined", "fixed", "codex", "", "2"),
		row("2026-10-03", "k", pr12, "empty round and reason", "declined", "codex", "", "", ""),
		row("2026-10-03", "k", pr12, "short", "declined"),
		row("2026-10-03", "k", pr12),
		"",
	}, "\n")
	want := "- round 1, declined as nit: as a URL (because: covered)\n" +
		"- round 2, declined as wrong: as owner/repo#N\n" +
		"- round unknown, declined as (no reason): empty round and reason\n" +
		"- round unknown, declined as (no reason): short\n"
	if got := Declines([]byte(findings), pr12); got != want {
		t.Errorf("Declines =\n%s\nwant\n%s", got, want)
	}
}

// If Declines drops a bad byte instead of replacing it, as DecodeReplace does, or splits on \r\n and
// so cuts a \r a cell holds: this goes red. It returns "" for no file's bytes or no match.
func TestDeclinesKeepsTheBytesAsPythonReadThem(t *testing.T) {
	findings := row("d", "k", pr12, "bad \xff byte", "declined", "codex", "nit", "1", "a") + "\r\n"
	want := "- round 1, declined as nit: bad � byte (because: a\r)\n"
	if got := Declines([]byte(findings), pr12); got != want {
		t.Errorf("Declines = %q, want %q", got, want)
	}
	for _, in := range []string{"", row("d", "k", pr12, "fixed", "fixed")} {
		if got := Declines([]byte(in), pr12); got != "" {
			t.Errorf("Declines(%q) = %q, want \"\"", in, got)
		}
	}
}
