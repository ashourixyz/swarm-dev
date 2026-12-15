package main

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

const (
	readerPRStories  = "pr-stories"  // the form bash's pr_stories runs
	readerStoriesPRs = "stories-prs" // the form bash's stories_prs runs
	// readerStoryPRsGone is stories-prs' exit for a story gone between the board's list and its read:
	// bash's ITEM_GONE.
	readerStoryPRsGone = 3
)

func init() {
	registerReader(readerPRStories, readerForm{run: readerStoryPRsStories})
	registerReader(readerStoriesPRs, readerForm{run: readerStoryPRsRows})
}

// readerStoryPRsStories is `_reader pr-stories <pr-url>`, which bash's pr_stories (bin/lib/board.sh)
// runs: it prints storyprs.Stories' slugs, one a line, and exits 0, none when no story lists the PR.
// When a story or its state file cannot be read, or a story is gone on the second list too, it prints
// no slug and exits 1, so pr_stories' callers fail closed. A story it cannot read says why on stderr,
// in one line; a gone one says nothing. A URL under a moved repo's old name is origin's when GitHub
// says so (storyprsRepo). Any other number of arguments, or a frame with no board,
// exits exitUsage with one line.
func readerStoryPRsStories(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader pr-stories takes a PR URL, and was given "+strconv.Itoa(len(c.args))+" arguments")
	}
	r, ok := readerStoryPRsReader(c, readerPRStories)
	if !ok {
		return exitUsage
	}
	slugs, err := storyprs.Stories(r, c.args[0], storyprsRepo(c, gh.Host{}, git.Repo{}))
	if err != nil {
		readerStoryPRsSay(c, err)
		return 1
	}
	return readerStoryPRsPrint(c, readerPRStories, slugs)
}

// readerStoryPRsRows is `_reader stories-prs`, which bash's stories_prs (bin/lib/board.sh) runs: it
// prints storyprs.Rows' rows, one a line, and exits 0. At the first story it cannot read, it prints
// the rows before it and exits readerStoryPRsGone for one that is gone, saying nothing, and otherwise
// exits 1 with why on stderr, in one line. Any argument, or a frame with no board, exits exitUsage
// with one line.
func readerStoryPRsRows(c *call) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, "_reader stories-prs takes no arguments, and was given "+strconv.Itoa(len(c.args)))
	}
	r, ok := readerStoryPRsReader(c, readerStoriesPRs)
	if !ok {
		return exitUsage
	}
	rows, err := storyprs.Rows(r)
	if code := readerStoryPRsPrint(c, readerStoriesPRs, rows); code != 0 || err == nil {
		return code
	}
	if errors.Is(err, frontmatter.ErrGone) {
		return readerStoryPRsGone
	}
	readerStoryPRsSay(c, err)
	return 1
}

// readerStoryPRsReader is the frontmatter reader over the frame's board and project, as bash's BOARD
// and PROJECT_DIR. A frame with no board says so for form and gives false: the stories would be read
// from /stories. _reader needs the frame, so the project is never empty here.
func readerStoryPRsReader(c *call, form string) (frontmatter.Reader, bool) {
	if c.frame.board == "" {
		c.die(exitUsage, "_reader "+form+" needs the frame's board (SWARMDEV_BOARD), the board it reads")
		return frontmatter.Reader{}, false
	}
	return frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}, true
}

// readerStoryPRsSay prints err on stderr as one line, after swarm:, as die does, but writes no die
// file: bash's read printed its own error and left the caller to decide. A story gone says nothing.
func readerStoryPRsSay(c *call, err error) {
	if errors.Is(err, frontmatter.ErrGone) {
		return
	}
	line, _, _ := strings.Cut(err.Error(), "\n")
	// The exit code already says the read failed; a stderr that fails to take the line cannot change it.
	_, _ = io.WriteString(c.stderr, "swarm: "+line+"\n")
}

// readerStoryPRsPrint prints lines, one a line, and gives 0, or 1 when stdout fails to take them.
func readerStoryPRsPrint(c *call, form string, lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	if _, err := io.WriteString(c.stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return 0
}
