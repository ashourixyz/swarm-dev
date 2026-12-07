package main

import (
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/review"
)

// nameSlugArgs is how many arguments _name-slug takes: <name> <prefix>.
const nameSlugArgs = 2

// nameSlugNone is _name-slug's exit code when no slug, or more than one, has <name> as its agent name,
// and when it cannot read its stdin or write the slug.
const nameSlugNone = 1

// boardFileExt is the end of a board file's name, which a line of the slug list may carry.
const boardFileExt = ".md"

func init() {
	// bash's name_to_slug (bin/lib/agents.sh) runs it.
	register("_name-slug", entry{run: nameSlug})
}

// nameSlug is the _name-slug entry, which bash's name_to_slug runs as
// `binary_run _name-slug <name> <prefix>` with the slugs on stdin, one a line: a slug, or a board file
// (<board>/epics/<slug>.md, as `board epics` lists them), read as its name without .md. It prints
// review.NameSlug's slug and a newline, and exits 0. When none matches, or two share <name>, it prints
// nothing and exits nameSlugNone, and so it does when stdin cannot be read. With any other number of
// arguments it exits exitUsage with one line.
func nameSlug(c *call) int {
	if len(c.args) != nameSlugArgs {
		return c.die(exitUsage, "_name-slug takes <name> <prefix>, and was given "+
			strconv.Itoa(len(c.args))+" argument(s)")
	}
	data, err := io.ReadAll(c.stdin)
	if err != nil {
		return c.die(nameSlugNone, "cannot read the slugs: "+err.Error())
	}
	var slugs []string
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" {
			slugs = append(slugs, strings.TrimSuffix(path.Base(line), boardFileExt))
		}
	}
	slug, ok := review.NameSlug(c.args[0], c.args[1], slugs)
	if !ok {
		return nameSlugNone
	}
	if _, err := io.WriteString(c.stdout, slug+"\n"); err != nil {
		return c.die(nameSlugNone, "cannot write the slug: "+err.Error())
	}
	return 0
}
