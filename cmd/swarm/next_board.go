package main

// next_board.go is next's board reads: main_red's line, no_agent_lines', costs_tag, has_records and
// merge_rows. Each runs its own rule in process, over the board as it is now (live), never the run's
// snapshot, as the bash that ran them read it. next_queued.go has the queued: lines, the one read here
// that asks gh.

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/panes"
)

// errNextBoardCut is the error for a read still running nextLiveGrace past the report's deadline: what
// it gave is not read, as a read cut at a report's deadline gives nothing.
var errNextBoardCut = errors.New("a read of the board was cut at the report's deadline")

// nextBoardRed is main_red's line: the newest red base with a fix-main ready to build.
type nextBoardRed struct {
	Sha    string
	Checks string // its red checks as ci_data makes them, fit to quote as data
}

// live runs read over a copy of the call whose store is the files as they are now, whose dies name no
// outcome and whose bash reads get bridgeEnv. Under a report the copy's context ends nextLiveGrace past
// the deadline, and a TERM, HUP or INT ends it too, in a run with no signal catch of its own (next). It
// is false once that context ended, and then what read gave is not taken.
func (w *nextWire) live(read func(c *call)) bool {
	c := *w.c
	c.store, c.frame.dieFile, c.bridgeEnv = w.base, "", w.bridgeEnv()
	if !w.bounded {
		read(&c)
		return true
	}
	end, err := releaseReadsDeadline(w.window.End)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithDeadline(c.readCtx(), end.Add(nextLiveGrace))
	defer cancel()
	if c.ctx == nil {
		caught, done := signalsWaitCatch(ctx, func() {}, os.Exit)
		defer done()
		ctx = caught
	}
	if ctx.Err() != nil {
		return false
	}
	c.ctx = ctx
	read(&c)
	return ctx.Err() == nil
}

// redMain is main_red's line, nil for none, read once a run. It reads files alone, no herdr or gh:
// next reads it for its front lines, before any read of either.
func (w *nextWire) redMain() *nextBoardRed {
	if !w.redRead {
		w.redRead = true
		w.live(func(c *call) { w.red = nextBoardMainRed(c) })
	}
	return w.red
}

// nextBoardMainRed is `read -r sha repo base checks <<< "$(main_red)"`, the checks through ci_data: the
// _main-red and _ci-data entries' answers. A read that failed says why on stderr, and gives the red it
// found all the same.
func nextBoardMainRed(c *call) *nextBoardRed {
	out, _ := nextEntry(c, fixReadsMainRed, "")
	line, _, _ := strings.Cut(out, "\n")
	f := strings.SplitN(line, " ", 4) // <sha> <owner/repo> <base> <checks>
	if f[0] == "" {
		return nil
	}
	red := &nextBoardRed{Sha: f[0]}
	checks := ""
	if len(f) == 4 {
		checks = strings.TrimSpace(f[3])
	}
	text, _ := nextEntry(c, fixReadsCIData, checks+"\n")
	red.Checks = strings.TrimRight(text, "\n")
	return red
}

// mainRed is the step's read of main_red. Unless next's front lines read it, or the caller handed the
// no-agent lines in, herdr's agent list is read before it and the no-agent lines right after it, a red
// base or none.
func (w *nextWire) mainRed() *nextBoardRed {
	if w.redRead || w.given != nil {
		return w.redMain()
	}
	_, listed := w.agentList()
	red := w.redMain()
	if listed {
		w.noAgentLines()
	}
	return red
}

// noAgentLines is no_agent_lines over the run's one agent list, read once a run: the _no-agent-lines
// entry's lines, and false when it could not check.
func (w *nextWire) noAgentLines() ([]string, bool) {
	if !w.noAgentRead {
		w.noAgentRead = true
		per, err := w.c.frame.startsPerReview()
		if err != nil {
			w.warnNow(nextWarnHead + "next: " + err.Error())
			return nil, false
		}
		var lines []string
		code := noAgentUnchecked
		done := w.live(func(c *call) {
			var out string
			out, code = nextEntry(c, noAgentLinesCmd, w.listing+"\n", noAgentListed, strings.Join(w.ownPanes(), "\n"),
				leadWaitAsks, strconv.Itoa(per))
			lines = nextLines(out)
		})
		if done && code == 0 {
			w.noAgentGot, w.noAgentOK = lines, true
		}
	}
	return w.noAgentGot, w.noAgentOK
}

// costsTag is costs_tag <file>, each file's read once: one cut past the deadline costs money, as a PR
// prs_held gave no line for does.
func (w *nextWire) costsTag(file string) (string, error) {
	if t, ok := w.costs[file]; ok {
		return t, nil
	}
	tag := ""
	if !w.live(func(c *call) {
		_, tags := nextReadsRowsTags(c, nextReadsRowsReader(c), []string{file})
		tag = tags[0]
	}) {
		return boardstate.CostsMoneyTag, errNextBoardCut
	}
	w.costs[file] = tag
	return tag, nil
}

// hasRecords is has_records <label>: a tab record of it, or of its numbered overflow, is there now.
func (w *nextWire) hasRecords(label string) bool {
	return panes.HasRecords(w.base, w.c.frame.project+nextTabRecords, label)
}

// mergeRows is merge_rows for every review item: each item's rows joined by newlines, "" for one with
// none. holds is protected_holds' text when the caller read it (given), else read here.
func (w *nextWire) mergeRows(files []string, holds string, given bool) ([]string, error) {
	var h *string
	if given {
		h = &holds
	}
	var rows []string
	if !w.live(func(c *call) { rows = nextReadsRowsMerge(c, files, h) }) {
		return nil, errNextBoardCut
	}
	return rows, nil
}

// readFailed counts a queued read cut past the deadline, so conduct_ready's cut check sees it and
// starts no conductor, and names it in the skip file.
func (w *nextWire) readFailed(name string) {
	w.failures++
	w.cut(name)
}
