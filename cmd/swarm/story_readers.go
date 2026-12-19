package main

import (
	"fmt"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/brief"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// storyReadersNotPicked is _security-story's exit code for a story the security pass leaves out, as
// security_story's failed grep was.
const storyReadersNotPicked = 1

// storyReadersFailed is the exit code of either entry for a story it cannot read, as awk's on a file
// it could not open.
const storyReadersFailed = 2

// storyReadersFail ends an entry on a story it cannot read, or items it cannot write: msg on stderr
// after "swarm: ", and storyReadersFailed. It writes no die file, so a caller that goes on past it
// (bash's security_story reads it as a story not picked, as its awk's failure was) keeps its own outcome.
func storyReadersFail(c *call, msg string) int {
	_, _ = fmt.Fprintln(c.stderr, "swarm: "+msg)
	return storyReadersFailed
}

func init() {
	// bash's story_items (bin/swarm.sh) and security_story (bin/lib/build.sh) run them in place of
	// their awk, sed and grep.
	register("_story-items", entry{needsFrame: true, run: storyReadersItems})
	register("_security-story", entry{needsFrame: true, run: storyReadersSecurity})
}

// storyReadersItems is `_story-items <story> <heading>`: brief.Items of the story's text, read
// through the store, on stdout. A story it cannot read fails (storyReadersFail), and any other number
// of arguments dies, each with one line.
func storyReadersItems(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_story-items takes <story> <heading>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	text, err := c.store.ReadFile(c.args[0])
	if err != nil {
		return storyReadersFail(c, "cannot read "+c.args[0]+": "+err.Error())
	}
	if _, err := c.stdout.Write(brief.Items(text, c.args[1])); err != nil {
		return storyReadersFail(c, "cannot write the items: "+err.Error())
	}
	return 0
}

// storyReadersSecurity is `_security-story <story>`: it exits 0 when brief.SecurityStory picks the
// story, over its risk: and touches: as fm reads them (internal/frontmatter's FM) and its text, and
// storyReadersNotPicked when it does not. It prints nothing. A story it cannot read fails
// (storyReadersFail), and any other number of arguments dies, each with one line.
func storyReadersSecurity(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_security-story takes <story>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	file := c.args[0]
	text, err := c.store.ReadFile(file)
	if err != nil {
		return storyReadersFail(c, "cannot read "+file+": "+err.Error())
	}
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	risk, _, err := r.FM(file, "risk")
	if err != nil {
		return storyReadersFail(c, "cannot read "+file+"'s risk: "+err.Error())
	}
	touches, _, err := r.FM(file, "touches")
	if err != nil {
		return storyReadersFail(c, "cannot read "+file+"'s touches: "+err.Error())
	}
	if !brief.SecurityStory(risk, touches, text) {
		return storyReadersNotPicked
	}
	return 0
}
