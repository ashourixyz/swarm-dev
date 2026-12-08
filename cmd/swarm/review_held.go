package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// reviewHeldArgs is how many arguments _review-held takes to write a record:
// <slug> <head> <parents> <url>.
const reviewHeldArgs = 4

// reviewHeldDropArgs is how many arguments its --drop form takes: --drop <slug>.
const reviewHeldDropArgs = 2

// reviewHeldDrop is the flag that removes a story's held record.
const reviewHeldDrop = "--drop"

// reviewHeldUsage names _review-held's two forms in its usage line.
const reviewHeldUsage = "_review-held takes <slug> <head> <parents> <url>, or --drop <slug>"

// reviewHeldDir is the folder of held records, under the project: one file per story slug.
const reviewHeldDir = ".swarm/review-held"

// reviewHeldFailed is _review-held's exit code when it cannot write or remove the record.
const reviewHeldFailed = 1

func init() {
	// mark_review (bin/lib/board.sh) runs it when a --head review is held, and with --drop on a pass.
	register("_review-held", entry{needsFrame: true, run: reviewHeld})
}

// reviewHeld is the _review-held entry, which bash's mark_review runs as
// `binary_run _review-held <slug> <head> <parents> <url>` before it dies on a held --head review. It
// writes review.Held's record to .swarm/review-held/<slug> under the project, through a temp file in
// that folder renamed over it, making the folder when it is missing. Parts Held refuses write nothing.
// `binary_run _review-held --drop <slug>`, which mark_review runs on a pass while the record is there,
// removes it; a record that is already gone is no failure. A slug that is not a board slug, and any
// other arguments, fail with one line and touch nothing.
func reviewHeld(c *call) int {
	if len(c.args) == reviewHeldDropArgs && c.args[0] == reviewHeldDrop {
		return reviewHeldRemove(c, c.args[1])
	}
	if len(c.args) != reviewHeldArgs {
		return c.die(exitUsage, reviewHeldUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, head, parents, url := c.args[0], c.args[1], c.args[2], c.args[3]
	text, err := review.Held(slug, url, head, parents)
	if err != nil {
		return c.die(exitUsage, "_review-held: "+err.Error())
	}
	dir := filepath.Join(c.frame.project, reviewHeldDir)
	if err := c.store.MkdirAll(dir); err != nil {
		return c.die(reviewHeldFailed, "_review-held: cannot make "+dir+": "+err.Error())
	}
	path := filepath.Join(dir, slug)
	if err := c.store.WriteAtomic(path, []byte(text)); err != nil {
		return c.die(reviewHeldFailed, "_review-held: cannot write "+path+": "+err.Error())
	}
	return 0
}

// reviewHeldRemove is _review-held's --drop form: it removes slug's held record, if there is one.
func reviewHeldRemove(c *call, slug string) int {
	if err := review.HeldSlug(slug); err != nil {
		return c.die(exitUsage, "_review-held --drop: "+err.Error())
	}
	path := filepath.Join(c.frame.project, reviewHeldDir, slug)
	if err := c.store.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return c.die(reviewHeldFailed, "_review-held --drop: cannot remove "+path+": "+err.Error())
	}
	return 0
}
