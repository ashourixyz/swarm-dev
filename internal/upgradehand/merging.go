package upgradehand

// This file holds an idle agent while a swarm.sh merge its restart would end still runs:
// upgrade_merging, upgrade_pane_merging and upgrade_merge_why.
//
// A merge claims its PR for its pid as it starts and lets go as it ends (the binary's _merge-waiter
// claim): .swarm/merge-waiters/<owner>/<repo, lower case>/<n>, "<pid> <start> <command>". A claim holds
// while its pid runs, so a pid reused after its merge died holds too, but no longer than the run's
// limit. This is bash's rule, not merge.Waiter's Waiting, which also holds a claim with no pid for a
// while and drops one past the wait limit.

import (
	"bufio"
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// MergingWalkMax is UPGRADE_WALK_MAX: how many parents PaneMerging walks up from a claim's pid before
// it stops, so a parent cycle in one ps read (pids reused while ps ran) cannot loop.
const MergingWalkMax = 64

// MergingUnread ends PaneMerging's answer when the pane's processes could not be read.
const MergingUnread = " unread"

// The paths, patterns and texts the merge holds use.
const (
	mergingWaiters  = ".swarm/merge-waiters"
	mergingClaims   = "*/*/*"
	mergingStories  = "stories"
	mergingPRsKey   = "prs"
	mergingURL      = "https://github.com/"
	mergingPull     = "/pull/"
	mergingWhy      = "its swarm.sh merge of %s still ran at the end of the wait"
	mergingWhyBlind = "a swarm.sh merge of %s still ran at the end of the wait, and its pane's processes could not be read to tell whether that merge ran there"
)

var (
	mergingPR    = regexp.MustCompile(`^https://github[.]com/([^/]+)/([^/]+)/pull/([0-9]+)$`)
	mergingClaim = regexp.MustCompile(`^([^/]+)/([^/]+)/([0-9]+)$`)
	mergingPid   = regexp.MustCompile(`^[1-9][0-9]*$`)
	mergingShell = regexp.MustCompile(`"shell_pid"[[:space:]]*:[[:space:]]*([1-9][0-9]*)`)
)

// Merging is upgrade_merging <name> <pane>: the URL of the first PR of review agent name's story (its
// row in the round's table, then its prs: line) whose claim's pid runs; else PaneMerging's for pane.
func (d Deps) Merging(name, pane string) string {
	slug := ""
	for _, r := range d.List.Rows {
		if r.Review == name {
			slug = r.Slug
			break
		}
	}
	f := d.Board + "/" + mergingStories + "/" + slug + ".md"
	if slug != "" && d.Store.IsFile(f) {
		fm := frontmatter.Reader{Store: d.Store, Board: d.Board, ProjectDir: d.Project}
		v, _, _ := fm.FM(f, mergingPRsKey)
		for _, u := range storyprs.Words(string(v)) {
			m := mergingPR.FindStringSubmatch(u)
			if m == nil {
				continue
			}
			claim := strings.ToLower(m[1]+"/"+m[2]) + "/" + m[3]
			if _, ok := d.mergingLive(filepath.Join(d.Project, mergingWaiters, claim)); ok {
				return u
			}
		}
	}
	return d.PaneMerging(pane)
}

// PaneMerging is upgrade_pane_merging <pane>: the URL of the PR a live claim names when its merge runs
// in pane, whatever the agent's role: the claim's pid, or a parent up ps's chain within MergingWalkMax
// steps, is the pane's shell (PaneInfo's shell_pid). Nothing is read past the claims while none runs.
// When the pane's info or ps cannot be read, or the info names no shell, it is the first live claim's
// URL and MergingUnread (fail closed: the merge may be this pane's). "" when no live claim is the pane's.
func (d Deps) PaneMerging(pane string) string {
	dir := filepath.Join(d.Project, mergingWaiters)
	claims, _ := d.Store.Glob(dir, mergingClaims)
	var urls []string
	var pids []int
	for _, f := range claims {
		if !d.Store.IsFile(f) {
			continue
		}
		pid, ok := d.mergingLive(f)
		if !ok {
			continue
		}
		m := mergingClaim.FindStringSubmatch(strings.TrimPrefix(f, dir+"/"))
		if m == nil {
			continue
		}
		urls = append(urls, mergingURL+m[1]+"/"+m[2]+mergingPull+m[3])
		pids = append(pids, pid)
	}
	if len(pids) == 0 {
		return ""
	}
	shell := 0
	if info, err := d.PaneInfo(pane); err == nil {
		if m := mergingShell.FindSubmatch(info); m != nil {
			shell, _ = strconv.Atoi(string(m[1]))
		}
	}
	ps, err := "", error(nil)
	if shell > 0 {
		ps, err = d.Procs()
	}
	if shell == 0 || err != nil || ps == "" {
		return urls[0] + MergingUnread
	}
	up := mergingParents(ps)
	for i, x := range pids {
		for k := 0; k <= MergingWalkMax && x > 0; k++ {
			if x == shell {
				return urls[i]
			}
			x = up[x]
		}
	}
	return ""
}

// MergeWhy is upgrade_merge_why <hold>: why an agent Merging held is left at the end of the wait, from
// its hold: a URL, or a URL and MergingUnread when its pane's processes could not be read.
func MergeWhy(hold string) string {
	if u, ok := strings.CutSuffix(hold, MergingUnread); ok {
		return fmt.Sprintf(mergingWhyBlind, u)
	}
	return fmt.Sprintf(mergingWhy, hold)
}

// mergingLive is `read -r pid _ < claim` and its checks: the claim's first line ends in a line end, its
// first word is a whole number with no leading zero, and that pid runs.
func (d Deps) mergingLive(claim string) (int, bool) {
	b, err := d.Store.ReadFile(claim)
	if err != nil {
		return 0, false
	}
	line, _, found := bytes.Cut(b, []byte("\n"))
	if !found {
		return 0, false
	}
	w := mergingFields(string(line))
	if len(w) == 0 || !mergingPid.MatchString(w[0]) {
		return 0, false
	}
	pid, err := strconv.Atoi(w[0])
	if err != nil || !d.Store.Alive(pid) {
		return 0, false
	}
	return pid, true
}

// mergingParents is ps's pid and ppid columns as awk reads them: each field as a number, 0 for one
// that is not, the last line for a pid winning.
func mergingParents(ps string) map[int]int {
	up := map[int]int{}
	sc := bufio.NewScanner(strings.NewReader(ps))
	for sc.Scan() {
		w := mergingFields(sc.Text())
		up[mergingNum(w, 0)] = mergingNum(w, 1)
	}
	return up
}

// mergingFields splits a line on blanks, as bash's read and awk's default FS do.
func mergingFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
}

// mergingNum is awk's $<i+1> + 0 for a whole number: its leading digits, 0 for none or no field.
func mergingNum(w []string, i int) int {
	if i >= len(w) {
		return 0
	}
	s := w[i]
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}
