package main

import (
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

// The patch gate's forms' names.
const (
	readerNonfixChange = "non-fix-change"
	readerNonfixFixes  = "release-fixes"
)

// How many arguments each form takes after the release head: <owner/repo> <from> <ref>, and <tag>
// <base>.
const (
	readerNonfixChangeArgs = 3
	readerNonfixFixesArgs  = 2
)

// readerNonfixExitFailed is a form's exit code when the gate cannot answer and its last line is
// `failed: <why>`, as release_changes and release_fixes exited.
const readerNonfixExitFailed = 1

func init() {
	registerReader(readerNonfixChange, readerForm{run: readerNonfixChangeForm})
	registerReader(readerNonfixFixes, readerForm{run: readerNonfixFixesForm})
}

// readerNonfixChangeForm is `_reader non-fix-change <release head> <owner/repo> <from> <ref> --
// <excludes>`, which no bash runs since merge --release's check moved to Go (reader_release.go): the
// patch gate (release.Deps.NonFixChange) over <from>..<ref> in <owner/repo>, as release.ReleaseChanges
// gives it. It prints one line per change that is no fix, none when every change is a fix, and exits
// 0. When the gate cannot answer, its last line is `failed: <why>` and it exits 1. It reads the gate's
// cache and writes an answer there, under the gh cache's folder, and writes nothing else. A release
// head that does not read, or another number of arguments, exits exitUsage with one line on stderr
// and nothing on stdout.
func readerNonfixChangeForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixChange+": "+err.Error())
	}
	if len(args) != readerNonfixChangeArgs {
		return c.die(exitUsage, "_reader "+readerNonfixChange+" takes <owner/repo> <from> <ref> after the release head, and was given "+readerNonfixArgs(args))
	}
	lines, ok := release.ReleaseChanges(d.NonFixChange, args[0], args[1], args[2])
	return readerNonfixPrint(c, readerNonfixChange, lines, ok)
}

// readerNonfixFixesForm is `_reader release-fixes <release head> <tag> <base> -- <excludes>`, which
// bash's release_fixes (bin/lib/board.sh) ran through release_reader for next's release arm: the
// patch gate over <tag's commit>..origin/<base> in the repo the project's origin names, as
// release.Deps.ReleaseFixes gives it, with its short-lived memo. The commit is origin's for the tag
// (release.Deps.OriginTag), as next's release arm walks from it; when origin gives none on
// origin/<base>, the form fails with a failed: line naming why. It prints and exits as
// non-fix-change does. Beside the gate's cache it writes .swarm/origin-repo and .swarm/release-memo,
// where .swarm/ is there.
func readerNonfixFixesForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerNonfixFixes+": "+err.Error())
	}
	if len(args) != readerNonfixFixesArgs {
		return c.die(exitUsage, "_reader "+readerNonfixFixes+" takes <tag> <base> after the release head, and was given "+readerNonfixArgs(args))
	}
	tag, err := d.OriginTag(args[0], args[1])
	if err != nil {
		return readerNonfixPrint(c, readerNonfixFixes, []string{readerStageFailed + err.Error()}, false)
	}
	lines, ok := d.ReleaseFixes(d.NonFixChange, tag, args[1])
	return readerNonfixPrint(c, readerNonfixFixes, lines, ok)
}

// readerNonfixPrint prints lines, each with a LF, and gives 0 when ok, else readerNonfixExitFailed. A
// stdout that fails to take them dies with exit 1.
func readerNonfixPrint(c *call, form string, lines []string, ok bool) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	if !ok {
		return readerNonfixExitFailed
	}
	return 0
}

// readerNonfixArgs is how a refusal names the arguments it was given: their count, then each one
// quoted, so an empty argument shows; "none" for none.
func readerNonfixArgs(args []string) string {
	if len(args) == 0 {
		return "none"
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = strconv.Quote(a)
	}
	return strconv.Itoa(len(args)) + ": " + strings.Join(q, " ")
}
