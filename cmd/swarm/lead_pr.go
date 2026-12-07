package main

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// leadPRUsage names _lead-pr's two arguments in its usage line.
const leadPRUsage = "_lead-pr takes <pr-url> <head branch>"

// leadPRRefused is _lead-pr's exit when merge --lead may not take the PR. It is neither 0 (go on) nor
// exitUsage, so bash reads a refusal on this code alone, and refuses on any other non-zero exit too.
const leadPRRefused = 3

// The board folders _lead-pr reads, the kind each item is named by in a refusal, and the file it skips.
const (
	leadPRItemGlob = "*.md"
	leadPRReadme   = "README.md"
	leadPRPrsKey   = "prs"
)

// leadPRFolders is each board folder, with the kind its items are named by, in the order bash's merge
// lists them: stories, then epics.
var leadPRFolders = [][2]string{{"stories", "story"}, {"epics", "epic"}}

func init() {
	// merge_pr's --lead route (lead_pr in bin/lib/merge.sh) runs it in place of the item lookup.
	register("_lead-pr", entry{needsFrame: true, run: leadPR})
}

// leadPR is the _lead-pr entry, which bash runs as `binary_run _lead-pr <pr-url> <head branch>`. It
// reads each story and epic on the frame's board, its state file first as bash's fm does, for a prs:
// line naming the URL, and judges the PR with merge.LeadRefusal under the frame's merge setting.
// When the PR may go it prints merge.LeadRecord's line and exits 0. When it may not it prints the
// refusal and exits leadPRRefused. A board it cannot read exits 1 with the reason on stderr, which
// bash reads as a refusal too. Any other number of arguments exits exitUsage. It writes no file.
func leadPR(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, leadPRUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	url := c.args[0]
	listed, err := leadPRListed(c, url)
	if err != nil {
		return c.die(1, "_lead-pr: "+err.Error())
	}
	why := merge.LeadRefusal(merge.LeadPR{URL: url, HeadRef: c.args[1], Merge: c.frame.setting(mergeSetting), Listed: listed})
	code := 0
	if why == "" {
		why = merge.LeadRecord(url)
	} else {
		code = leadPRRefused
	}
	if _, err := fmt.Fprintln(c.stdout, why); err != nil {
		return c.die(1, "_lead-pr: writing its line: "+err.Error())
	}
	return code
}

// leadPRListed is each board item whose prs: line names url, as "<kind> <slug>", stories first. An
// item that is gone since the list was made lists nothing; one that cannot be read fails, so merge
// never takes as the lead's a PR a story it could not read may list.
func leadPRListed(c *call, url string) ([]string, error) {
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	var listed []string
	for _, f := range leadPRFolders {
		items, err := c.store.Glob(c.frame.board+"/"+f[0], leadPRItemGlob)
		if err != nil {
			return nil, fmt.Errorf("cannot list %s/%s: %w", c.frame.board, f[0], err)
		}
		for _, item := range items {
			if path.Base(item) == leadPRReadme {
				continue
			}
			prs, _, err := r.FM(item, leadPRPrsKey)
			if err != nil {
				return nil, fmt.Errorf("cannot read %s, so whether it lists %s is unknown: %w", item, url, err)
			}
			if merge.ListsPR(string(prs), url) {
				listed = append(listed, f[1]+" "+strings.TrimSuffix(path.Base(item), leadPRItemGlob[1:]))
			}
		}
	}
	return listed, nil
}
