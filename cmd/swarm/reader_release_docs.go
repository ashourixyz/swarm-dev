package main

import (
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

// The forms' names.
const (
	readerReleaseDocsForm = "release-docs"
	readerReleaseDocsTag  = "release-tag"
)

// How many arguments each form takes after the release head: <owner/repo> <base> <version> <tag>
// <commit>, and <base> <version> <hint> <commit>.
const (
	readerReleaseDocsArgs    = 5
	readerReleaseDocsTagArgs = 4
)

// readerReleaseDocsRefused starts each refusal release.Deps.Docs gives. The form leaves it off its
// failed: line, and bash's release_docs puts it back, so a binary that fails reads `--release: the
// swarm binary exited <n>` too.
const readerReleaseDocsRefused = "--release: "

func init() {
	registerReader(readerReleaseDocsForm, readerForm{run: readerReleaseDocs})
	registerReader(readerReleaseDocsTag, readerForm{run: readerReleaseDocsTagForm})
}

// readerReleaseDocs is `_reader release-docs <release head> <owner/repo> <base> <version> <tag>
// <commit> -- <excludes>`, with the PR's body on stdin, which bash's release_docs (bin/lib/merge.sh)
// runs through release_reader: release.Deps.Docs, <tag> being origin's tag as the release check read
// it ("" for none, so Docs reads it) and <commit> RELEASE_BASE, the board's paths from the frame
// (board_paths' lines). It prints nothing and exits 0 when the release ships its docs; else its one
// line is `failed: <refusal>`, the refusal's --release: off, and it exits 1. The one LF a here-string
// adds to the body is taken off. It writes nothing. A release head that does not read, another number
// of arguments, or a frame with no board paths exits exitUsage with one line on stderr and nothing on
// stdout, which release_reader --failed-line turns into a failed: line, so the release is refused.
func readerReleaseDocs(c *call) int {
	body, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(1, "_reader "+readerReleaseDocsForm+": reading the PR body on stdin: "+err.Error())
	}
	// releaseDeps reads stdin as snapshot lines: the body is not one, and it has been read.
	head := *c
	head.stdin = strings.NewReader("")
	d, args, err := releaseDeps(&head)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerReleaseDocsForm+": "+err.Error())
	}
	if len(args) != readerReleaseDocsArgs {
		return c.die(exitUsage, "_reader "+readerReleaseDocsForm+" takes <owner/repo> <base> <version> <tag> <commit> after the release head, and was given "+readerNonfixArgs(args))
	}
	paths, err := c.frame.boardPaths()
	if err != nil {
		return c.die(exitUsage, "_reader "+readerReleaseDocsForm+": "+err.Error())
	}
	err = d.Docs(release.DocsInput{
		Repo: args[0], Body: strings.TrimSuffix(string(body), "\n"), Base: args[1], Version: args[2],
		Tag: args[3], Commit: args[4], BoardPaths: paths, // outcome-scan: ok the form's own arguments from release_reader, no events.tsv row
	})
	if err == nil {
		return 0
	}
	why := strings.TrimPrefix(err.Error(), readerReleaseDocsRefused)
	return readerNonfixPrint(c, readerReleaseDocsForm, []string{readerStageFailed + why}, false)
}

// readerReleaseDocsTagForm is `_reader release-tag <release head> <base> <version> <hint> <commit> --
// <excludes>`, which bash's release_tag (bin/lib/merge.sh) runs through release_reader:
// release.Deps.Tag, <commit> being RELEASE_BASE. It prints the commit of origin's tag v<version> and a
// LF, and exits 0; else its one line is `failed: <why>`, <hint> after the user's own way past it, and
// it exits 1. It writes nothing. A release head that does not read, or another number of arguments,
// exits exitUsage with one line on stderr and nothing on stdout.
func readerReleaseDocsTagForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerReleaseDocsTag+": "+err.Error())
	}
	if len(args) != readerReleaseDocsTagArgs {
		return c.die(exitUsage, "_reader "+readerReleaseDocsTag+" takes <base> <version> <hint> <commit> after the release head, and was given "+readerNonfixArgs(args))
	}
	tag, err := d.Tag(args[0], args[3], args[1], args[2])
	if err != nil {
		return readerNonfixPrint(c, readerReleaseDocsTag, []string{readerStageFailed + err.Error()}, false)
	}
	return readerNonfixPrint(c, readerReleaseDocsTag, []string{tag}, true)
}
