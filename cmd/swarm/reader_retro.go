package main

import (
	"io"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// readerRetroDone is the form's name.
const readerRetroDone = "retro-done"

// readerRetroArgs is how many arguments the form takes: the ref, the version and the tag.
const readerRetroArgs = 3

func init() {
	registerReader(readerRetroDone, readerForm{run: readerRetro})
}

// readerRetro is `_reader retro-done <ref> <version> <tag>`, which no bash runs since merge
// --release's check moved to Go (reader_release.go): release's RetroDone over git in the frame's
// project, with the frame's board, board rel and in-repo, so the outside-the-repo line names the frame's board and an empty board rel reads the
// retro file from the repo root. It prints RetroDone's line and a LF on stdout, as retro_done did, and
// exits 0 on a pass and 1 on a fail. It writes nothing. Any number of arguments but three exits
// exitUsage with one line on stderr, which every caller reads as no done retro; a stdout that fails to
// take the line exits 1.
func readerRetro(c *call) int {
	if len(c.args) != readerRetroArgs {
		return c.die(exitUsage, "_reader "+readerRetroDone+" takes a ref, a version and a tag, and was given "+strconv.Itoa(len(c.args)))
	}
	d := release.Deps{
		Repo: git.Repo{}, ProjectDir: c.frame.project, Board: c.frame.board,
		BoardRel: c.frame.boardRel, BoardInRepo: c.frame.boardInRepo,
	}
	line, done := d.RetroDone(c.args[0], c.args[1], c.args[2])
	if _, err := io.WriteString(c.stdout, line+"\n"); err != nil {
		return c.die(1, "_reader "+readerRetroDone+": cannot print: "+err.Error())
	}
	if !done {
		return 1
	}
	return 0
}
