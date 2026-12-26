package main

// drop.go is swarm.sh drop, which takes an escalated story off the board, or a fix-main story swarm.sh
// wrote that no build has started: internal/boarditem's Drop over the board finish acts on
// (finishBoard), so a board in the repo loses the story through its board PR, never the main checkout.

import (
	"context"
	"fmt"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
)

// dropUnbuiltName is what newFixMain's lock would name, and what a failed read of the fix-main story
// says it came from.
const dropUnbuiltName = "drop"

func init() {
	register("drop", entry{needsFrame: true, run: runDrop})
}

// runDrop is `drop <slug> <reason>`: boarditem's Drop, the reason every argument after the slug joined
// with a space, as bash's drop arm joined "${*:2}". It prints the deleted: or moved: line, a board PR's
// merge --board line and dropped:. A refusal or a failure dies with its line and exits finishFailed, and
// so does a superseded lead's (finishSuperseded); a TERM, HUP or INT exits as finish's does (refsStopped).
func runDrop(c *call) int {
	if line := finishSuperseded(c); line != "" {
		return c.die(finishFailed, line)
	}
	slug, reason := "", ""
	if len(c.args) > 0 {
		slug, reason = c.args[0], strings.Join(c.args[1:], " ")
	}
	return refsStopped(func(stop context.Context) int {
		b := finishBoard(c, stop)
		b.FixUnbuilt = func(slug string) bool { return dropFixUnbuilt(c, stop, slug) }
		if err := b.Drop(slug, reason); err != nil {
			return c.die(finishFailed, err.Error())
		}
		return 0
	})
}

// dropFixUnbuilt is Drop's FixUnbuilt, bash's `fix_main_wrote <slug> && fix_unstarted <short sha>`:
// events.tsv has the main-red line swarm.sh logs once it writes the fix-main story slug (fixmain.Wrote;
// a log it cannot read names no story), and no build of it has begun (fixmain.Reds' FixUnstarted). A
// read that fails counts as begun, and says why on stderr.
func dropFixUnbuilt(c *call, stop context.Context, slug string) bool {
	events, err := c.store.ReadFile(c.frame.eventsLog)
	if err != nil {
		events = nil
	}
	if !fixmain.Wrote(slug, events) {
		return false
	}
	f, err := newFixMain(c, stop, dropUnbuiltName)
	unstarted := false
	if err == nil {
		unstarted, err = f.reds.FixUnstarted(strings.TrimPrefix(slug, fixmain.Prefix))
	}
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, finishDieMark+dropUnbuiltName+": "+err.Error())
	}
	return unstarted
}
