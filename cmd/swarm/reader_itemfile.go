package main

import (
	"io"
	"regexp"
	"strconv"
)

// readerItemFile is the form's name: bash's item_file (bin/lib/board.sh) runs it, for finish_item and
// mark_review, and the grants entry (grants.go) calls its rule directly.
const readerItemFile = "item-file"

// The board folders item_file looks in, in its order, and the end of an item's file name.
const (
	readerItemFileStories = "stories"
	readerItemFileEpics   = "epics"
	readerItemFileExt     = ".md"
)

// readerItemFileSlug is item_file's slug: a-z, 0-9 and -, nothing else. grants takes a name as an HLD
// only when it is such a slug, so the two read one pattern.
var readerItemFileSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

func init() {
	registerReader(readerItemFile, readerForm{run: readerItemFileRun})
}

// readerItemFileRun is `_reader item-file <slug>`: it prints the story or epic file for slug
// (readerItemFilePath) and a LF, and exits 0. A bad slug, or a slug with no story or epic on the
// board, exits 1 with item_file's die line on stderr. Any other number of arguments, or a frame with no
// board, exits exitUsage with one line; a stdout that fails to take the line exits 1.
func readerItemFileRun(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader item-file takes a slug, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	if c.frame.board == "" {
		return c.die(exitUsage, "_reader item-file needs the frame's board (SWARMDEV_BOARD), the board it looks in")
	}
	file, msg := readerItemFilePath(c, c.args[0])
	if msg != "" {
		return c.die(1, msg)
	}
	if _, err := io.WriteString(c.stdout, file+"\n"); err != nil {
		return c.die(1, "_reader item-file: cannot print: "+err.Error())
	}
	return 0
}

// readerItemFilePath is item_file <slug>: the board's stories/<slug>.md when it is a regular file
// (bash's -f, its symlinks followed), else its epics/<slug>.md, else none. With none it gives "" and
// the line item_file died with: "bad slug '<slug>'" for a slug readerItemFileSlug refuses, and
// "no story or epic '<slug>' in <board>" for one the board lacks.
func readerItemFilePath(c *call, slug string) (file, msg string) {
	if !readerItemFileSlug.MatchString(slug) {
		return "", "bad slug '" + slug + "'"
	}
	for _, dir := range []string{readerItemFileStories, readerItemFileEpics} {
		if f := c.frame.board + "/" + dir + "/" + slug + readerItemFileExt; c.store.IsFile(f) {
			return f, ""
		}
	}
	return "", "no story or epic '" + slug + "' in " + c.frame.board
}
