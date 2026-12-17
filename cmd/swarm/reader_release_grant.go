package main

import (
	"errors"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// readerReleaseGrant is the grant check's form name.
const readerReleaseGrant = "release-grant"

// readerReleaseGrantArgs is how many arguments the form takes after the release head: <owner/repo>
// <base> <version> <tag> <checked>.
const readerReleaseGrantArgs = 5

// readerReleaseGrantStatusKey is the front-matter key the done stories' read takes.
const readerReleaseGrantStatusKey = "status"

func init() {
	registerReader(readerReleaseGrant, readerForm{run: readerReleaseGrantForm})
}

// readerReleaseGrantForm is `_reader release-grant <release head> <owner/repo> <base> <version> <tag>
// <checked> -- <excludes>`, which bash's release_grant (bin/lib/merge.sh) runs through release_reader
// --failed-line, with RELEASE_BASE as <checked>: release.Deps.Grant, merge --release's check under
// merge = human that agreed HLDs grant release over every story merged since origin's tag v<version>
// (<tag>, its commit). It prints Grant's why line, or nothing when they do, and exits 0. The item_hld
// and hld_grants reads go on stderr as their own _reader forms print them: each failed read's lines
// after "swarm: ", and a grants: that dies as die prints it. A release head that does not read, or
// another number of arguments, exits exitUsage with one line on stderr and nothing on stdout; a
// stdout that fails to take the line exits 1.
func readerReleaseGrantForm(c *call) int {
	d, args, err := releaseDeps(c)
	if err != nil {
		return c.die(exitUsage, "_reader "+readerReleaseGrant+": "+err.Error())
	}
	if len(args) != readerReleaseGrantArgs {
		return c.die(exitUsage, "_reader "+readerReleaseGrant+" takes <owner/repo> <base> <version> <tag> <checked> after the release head, and was given "+readerNonfixArgs(args))
	}
	board := readerHLDReader(c)
	why := d.Grant(release.GrantIn{
		Repo: args[0], Base: args[1], Version: args[2], Tag: args[3],
		Checked: args[4], // outcome-scan: ok the form's own <checked> argument, RELEASE_BASE's commit, read from no file
		Status:  func(view, file string) string { return readerReleaseGrantStatus(c, view, file) },
		ItemHLD: func(item, epicsDir, hldDir string) string {
			h, err := hld.ItemHLD(board, item, epicsDir, hldDir)
			readerReleaseGrantWarn(c, err)
			return h
		},
		Grants: func(file string) ([]string, bool) { return readerReleaseGrantGrants(c, board, file) },
	})
	if why == "" {
		return 0
	}
	if _, err := io.WriteString(c.stdout, why+"\n"); err != nil {
		return c.die(1, "_reader "+readerReleaseGrant+": cannot print: "+err.Error())
	}
	return 0
}

// readerReleaseGrantStatus is `BOARD=<view> get_fm <file> status`, its trailing newlines off: with
// the board <view> (the view's copy of origin's board) and the frame's project, so the story's own
// state file under .swarm/board-state answers before its front matter. A read that fails is "".
func readerReleaseGrantStatus(c *call, view, file string) string {
	r := frontmatter.Reader{Store: c.store, Board: view, ProjectDir: c.frame.project}
	out, _, err := r.GetFM(file, readerReleaseGrantStatusKey)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// readerReleaseGrantGrants is hld_grants <file> (hld.Grants over the frame's board): its grants, and
// false when its grants: dies, which goes on stderr as die prints it. A read that fails is no grants
// and true, its error on stderr.
func readerReleaseGrantGrants(c *call, board frontmatter.Reader, file string) ([]string, bool) {
	g, err := hld.Grants(board, file)
	var die *hld.DieError
	if errors.As(err, &die) {
		_, _ = io.WriteString(c.stderr, "swarm: "+die.Msg+"\n")
		return nil, false
	}
	readerReleaseGrantWarn(c, err)
	return g, true
}

// readerReleaseGrantWarn puts each line of err, a read the form took as no value, on stderr after
// "swarm: ", as readerHLD does; nil puts nothing.
func readerReleaseGrantWarn(c *call, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = io.WriteString(c.stderr, "swarm: "+l+"\n")
	}
}
