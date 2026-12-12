package main

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/release"
)

// The form names.
const (
	readerStageDue   = "release-due"
	readerStageStage = "release-stage"
)

// readerStageArgs is how many arguments of its own release-stage takes: <tag> <base>.
const readerStageArgs = 2

// readerStageHeld is release-stage's first line when the board could not be read.
const readerStageHeld = "held"

// readerStageUnread starts the release-held: line release-stage prints when the board could not be
// read; the read's error follows it.
const readerStageUnread = "release-held: the board's epics or stories could not be read, so no release is named: "

func init() {
	registerReader(readerStageDue, readerForm{run: readerStageDueRun})
	registerReader(readerStageStage, readerForm{run: readerStageRun})
}

// readerStageDueRun is `_reader release-due <non-fix wait> <report deadline> <report seconds> --
// <excludes>...`, which bash's release_due (bin/lib/board.sh) ran through release_reader: it prints
// release.ReleaseDue's "<n> v<version> <base>" and a LF when a release is due, and nothing when none
// is, nor when origin's tags could not be read, exiting 0 either way. Arguments of its own, or a head releaseDeps refuses, exit exitUsage with
// one line; a stdout that fails to take the line exits 1.
func readerStageDueRun(c *call) int {
	d, own, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerStageDue+": "+err.Error())
	}
	if len(own) != 0 {
		return c.die(exitUsage, "_reader "+readerStageDue+" takes no arguments of its own, and was given "+strconv.Itoa(len(own)))
	}
	var lines []string
	if line := d.ReleaseDue().Line(); line != "" {
		lines = []string{line}
	}
	return readerStagePrint(c, readerStageDue, lines)
}

// readerStageRun is `_reader release-stage <non-fix wait> <report deadline> <report seconds> <tag>
// <base> -- <excludes>...`, which bash's release_stage (bin/lib/board.sh) runs through release_reader
// with board_snap_records' lines on stdin: it prints release.ReleaseStage's lines, each with a LF, and
// exits 0. The tag's commit is origin's (release.Deps.OriginTag), as next's release arm walks from it,
// found only where ReleaseStage reads anything (release.Deps.StageReads).
// Its fixes function is ReleaseFixes over NonFixChange, the patch gate's answer for that commit to
// origin/<base>, asked on the patch branch alone. When a board read fails, or origin gives no commit on
// origin/<base> for the tag, there is no answer, and reading it as "no stage" could name a release
// that a stage holds: it prints held and a release-held: line naming why instead. Not two arguments of its own, or a head releaseDeps refuses, exit
// exitUsage with one line; a stdout that fails to take the lines exits 1.
func readerStageRun(c *call) int {
	d, own, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerStageStage+": "+err.Error())
	}
	if len(own) != readerStageArgs {
		return c.die(exitUsage, "_reader "+readerStageStage+" takes <tag> <base>, and was given "+strconv.Itoa(len(own))+" argument(s)")
	}
	tag, base := release.OriginTag{Name: own[0]}, own[1]
	if d.StageReads(tag.Name) {
		if tag, err = d.OriginTag(tag.Name, base); err != nil {
			return readerStagePrint(c, readerStageStage, []string{readerStageHeld, readerStageNoTag + err.Error()})
		}
	}
	lines, err := d.ReleaseStage(tag, base, readerStageFixes(d, tag, base))
	if err != nil {
		lines = []string{readerStageHeld, readerStageUnread + err.Error()}
	}
	return readerStagePrint(c, readerStageStage, lines)
}

// readerStageFixes is release_fixes <tag> <base> as ReleaseStage's fixes function: ReleaseFixes over
// NonFixChange. On a failure, its lines but the last are the changes, and the last, past "failed: ",
// is the error's text, as release_stage read them from bash's release_fixes.
func readerStageFixes(d release.Deps, tag release.OriginTag, base string) release.StageFixes {
	return func() ([]string, error) {
		lines, ok := d.ReleaseFixes(d.NonFixChange, tag, base)
		if ok {
			return lines, nil
		}
		last := ""
		if len(lines) > 0 {
			last, lines = lines[len(lines)-1], lines[:len(lines)-1]
		}
		return lines, errors.New(strings.TrimPrefix(last, readerStageFailed))
	}
}

// readerStageNoTag starts the release-held: line when origin gives no commit for the tag.
const readerStageNoTag = "release-held: "

// readerStageFailed starts the last line of ReleaseFixes' failed answer.
const readerStageFailed = "failed: "

// readerStagePrint prints lines, each with a LF, and gives 0, or 1 with a line on stderr when stdout
// does not take them.
func readerStagePrint(c *call, form string, lines []string) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return 0
}
