package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// The forms' names.
const (
	readerListsSlugForm = "slug-list"
	readerListsFMForm   = "fm-list"
	readerListsDepsForm = "story-deps"
)

// readerListsStdin is the file name that means stdin, as get_fm reads it.
const readerListsStdin = "-"

// readerListsDependsOn is the key story_deps reads from a file of -, as graph.StoryDeps reads it first.
const readerListsDependsOn = "depends_on"

func init() {
	registerReader(readerListsSlugForm, readerForm{run: readerListsSlug})
	registerReader(readerListsFMForm, readerForm{run: readerListsFM})
	registerReader(readerListsDepsForm, readerForm{run: readerListsDeps})
}

// readerListsSlug is `_reader slug-list <value>`, which bash's slug_list (bin/lib/board.sh) runs: the
// value's slugs (graph.SlugList) and a LF, exiting 0. The value may be empty. Any number of arguments
// but one exits exitUsage with one line; a stdout that fails to take the line exits 1.
func readerListsSlug(c *call) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, "_reader slug-list takes one value, and was given "+strconv.Itoa(len(c.args)))
	}
	return readerListsPrint(c, readerListsSlugForm, []string{graph.SlugList(c.args[0])})
}

// readerListsFM is `_reader fm-list <key> <file>...`, which bash's fm_list and fm_list_each run: for
// each file in order, one line with <key>'s slugs in its front matter (graph.FMList, its state file
// first), exiting 0. A file of - is stdin, read whole, as get_fm reads it: its front matter alone, no
// state file. A file that is gone has no slugs. One that cannot be read has none either, and its error
// goes on stderr after "swarm: ", as fm_list printed its reader's error and went on with no value; the
// other files are still read. No key, a key that is not a plain name (a file passed in its place), or
// no file exits exitUsage with one line; a stdout that fails to take the lines exits 1.
func readerListsFM(c *call) int {
	if len(c.args) < 2 || !readerListsPlainKey(c.args[0]) {
		return c.die(exitUsage, "_reader fm-list takes a key (a plain name) and one or more files, and was given "+strconv.Quote(strings.Join(c.args, " ")))
	}
	key := c.args[0]
	r := readerListsReader(c)
	lines := make([]string, 0, len(c.args)-1)
	for _, f := range c.args[1:] {
		v, err := readerListsValue(c, r, f, key)
		readerListsWarn(c, err)
		lines = append(lines, v)
	}
	return readerListsPrint(c, readerListsFMForm, lines)
}

// readerListsDeps is `_reader story-deps <file>...`, which bash's story_deps runs: for each story or
// epic file in order, one line with the slugs it waits on (graph.StoryDeps: its depends_on, then the
// stacked_on: build_story wrote to its state file), exiting 0. A file of - is stdin's depends_on, as
// story_deps read it through get_fm, with no state file. A read that fails is fm-list's: its error on
// stderr, and the slugs the other read gave. No file exits exitUsage with one line; a stdout that fails
// to take the lines exits 1.
func readerListsDeps(c *call) int {
	if len(c.args) == 0 {
		return c.die(exitUsage, "_reader story-deps takes one or more story or epic files, and was given none")
	}
	r := readerListsReader(c)
	lines := make([]string, 0, len(c.args))
	for _, f := range c.args {
		var v string
		var err error
		if f == readerListsStdin {
			v, err = readerListsValue(c, r, f, readerListsDependsOn)
		} else {
			v, err = graph.StoryDeps(r, f)
		}
		readerListsWarn(c, err)
		lines = append(lines, v)
	}
	return readerListsPrint(c, readerListsDepsForm, lines)
}

// readerListsReader is the front-matter reader for the frame's board and project, as bash's
// BOARD and PROJECT_DIR name them.
func readerListsReader(c *call) frontmatter.Reader {
	return frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
}

// readerListsValue is graph.FMList of file, or for - the slugs of key in stdin's front matter, which it
// reads whole: a second - in the same call finds stdin spent, and has none.
func readerListsValue(c *call, r frontmatter.Reader, file, key string) (string, error) {
	if file != readerListsStdin {
		return graph.FMList(r, file, key)
	}
	b, err := io.ReadAll(c.stdin)
	if err != nil {
		return "", fmt.Errorf("cannot read stdin: %w", err)
	}
	v, _, _ := r.GetFMText(b, key)
	return graph.SlugList(strings.TrimRight(string(v), "\n")), nil
}

// readerListsWarn puts a read's error on stderr after "swarm: ", one line per error it joins, and does
// nothing for none. A stderr that fails to take it changes nothing: the value is already "none".
func readerListsWarn(c *call, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = fmt.Fprintln(c.stderr, "swarm: "+l)
	}
}

// readerListsPrint prints each line and a LF, and exits 0, or 1 with one line when stdout fails.
func readerListsPrint(c *call, form string, lines []string) int {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader "+form+": cannot print: "+err.Error())
	}
	return 0
}

// readerListsPlainKey says whether key is a plain name, [A-Za-z_][A-Za-z0-9_]*, the only keys a board
// item's front matter holds.
func readerListsPlainKey(key string) bool {
	if key == "" {
		return false
	}
	for i, ch := range key {
		letter := ch == '_' || ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z')
		if !letter && (i == 0 || ch < '0' || ch > '9') {
			return false
		}
	}
	return true
}
