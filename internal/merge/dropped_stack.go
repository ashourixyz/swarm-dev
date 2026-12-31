package merge

// A stacked build's merge of its parent's branch that no merged PR lists. gh's list of the PRs that
// hold the merge's second parent (merged_parent in bin/lib/merge.sh) names no merged PR whose squash
// is on the base, as after the parent's branch was rewritten: gh lists no PR at all for a commit
// force-pushed off one. With --pr, the check reads that PR's body for the PRs it is stacked on (its
// Merge after line). One of them stands for the merge when it has merged, its squash is on the base,
// and that squash holds every file the merge brought in, as the merge's second parent has it. The
// merge is then checked against the squashes that stand for it, as a merge of a parent's branch that
// gh lists is checked against that PR's squash, and each later merge counts the pair as a twin, as it
// counts a --merged pair (twinsOf). Otherwise the check stops, naming the second parent,
// the PRs gh lists for it and why none of the stacked PRs stands for it. While every stacked PR is
// still open the stop starts with droppedStackWait: a wait for them to merge. gh is read only on this
// path, each read within droppedStackGhBound and never tried again: a read that fails leaves the stop.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	droppedStackGhBound = 60 * time.Second      // the longest one gh read may run, as merge's BASE_MOVED_WAIT bounds its own
	droppedStackMerged  = "MERGED"              // gh pr view's state for a merged PR
	droppedStackOpen    = "OPEN"                // gh pr view's state for an open PR
	droppedStackPage    = "?per_page=100"       // the one page of commits/<sha>/pulls read, as merged_parent reads it
	droppedStackGitHub  = "https://github.com/" // what the URL of a PR gh lists starts with

	// droppedStackWait starts the stop when every stacked PR is still open: it clears once they merge. The
	// review brief's dropped-lines rule (internal/brief) names it, and waits on it.
	droppedStackWait = "stacked parent open: "
)

// droppedPRURL is a GitHub PR URL, its owner/repo the first group. The names allow only what bash's
// dropped_lines allows in <owner/repo>, so --pr reaches gh as a URL and nothing else.
var droppedPRURL = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/[0-9]+$`)

// droppedStackSHA is a full commit id, as gh names a merge commit.
var droppedStackSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// droppedOrphan is sides' stop for a merge with neither parent on the base whose second parent no
// --merged pair names. Its text is the stop the check prints without --pr. droppedStack.sides reads
// the merge and its parents from it.
type droppedOrphan struct {
	stop    droppedStop
	merge   string
	parents []string // the merge's two parents, first then second
}

func (o *droppedOrphan) Error() string { return o.stop.why }

// Unwrap gives the stop, so errors.As finds a *droppedStop in an orphan.
func (o *droppedOrphan) Unwrap() error { return &o.stop }

// droppedStack checks, for one run of the check, the merges of a parent's branch that no merged PR
// lists. It reads the PRs the PR is stacked on from gh once, at the first such merge, and keeps them.
type droppedStack struct {
	deps    DroppedDeps
	git     droppedGit
	base    string
	pr      string // --pr's URL; empty: gh is not read, and each such merge stops as sides gives it
	read    bool   // parents and why have been read
	parents []droppedStackParent
	why     string              // why there is no parent to try: the body cannot be read, or names none
	found   map[string][]string // each merge's second parent to the squashes that stand for it, added to as sides finds them
}

// droppedStackParent is one PR the PR's body says it is stacked on.
type droppedStackParent struct {
	url    string
	squash string // its merge commit, which is on the base; empty where it has none there
	why    string // with no squash, why not, as the stop names it
	open   bool   // gh says it is still open
}

// sides gives the sides of orphan o's merge, checked against the squashes that stand for it
// (standing), or stops naming its second parent, what gh lists for it (listed) and why no stacked PR
// stands for it, after droppedStackWait when every stacked PR is still open. Without --pr it gives o
// itself, the stop sides gave, and reads nothing.
func (s *droppedStack) sides(o *droppedOrphan) (droppedSides, error) {
	if s.pr == "" {
		return droppedSides{}, o
	}
	if s.deps.Host == nil || s.deps.Parents == nil {
		return droppedSides{}, fmt.Errorf("--pr %s needs gh and a Merge after reader, and the check was given none", s.pr)
	}
	s.readParents()
	why := s.why
	var squashes []string
	if why == "" {
		var err error
		if squashes, why, err = s.standing(o); err != nil {
			return droppedSides{}, err
		}
	}
	if len(squashes) > 0 {
		s.found[o.parents[1]] = append(s.found[o.parents[1]], squashes...) // a repeat only repeats a twin, and twice takes the most
		return s.git.stacked(o.merge, s.base, o.parents, squashes)
	}
	wait := ""
	if len(s.parents) > 0 && !slices.ContainsFunc(s.parents, func(p droppedStackParent) bool { return !p.open }) {
		wait = droppedStackWait
	}
	return droppedSides{}, droppedStopf("%smerge %s is unchecked: neither parent is on %s, and %s; %s",
		wait, droppedShort(o.merge), s.base, s.listed(o.parents[1]), why)
}

// readParents reads, once, the PRs the body of --pr's PR names after Merge after, each with its squash
// on the base or why it has none (parent). Where gh cannot give the body, or it names no PR, why says so.
func (s *droppedStack) readParents() {
	if s.read {
		return
	}
	s.read = true
	out, why := s.gh("pr", "view", s.pr, "--json", "body")
	if why != "" {
		s.why = "gh cannot read the body of " + s.pr + ": " + why
		return
	}
	var view struct {
		Body string `json:"body"` // a PR with no body is null, which leaves it empty
	}
	if err := json.Unmarshal(out, &view); err != nil {
		s.why = "gh's answer for the body of " + s.pr + " is not JSON: " + err.Error()
		return
	}
	urls := s.deps.Parents(view.Body, s.pr)
	if len(urls) == 0 {
		s.why = "the body of " + s.pr + " names no PR it is stacked on (no Merge after line)"
		return
	}
	for _, url := range urls {
		s.parents = append(s.parents, s.parent(url))
	}
}

// parent reads one stacked PR from gh: its merge commit where it has merged and that commit is on the
// base, else why not, and whether it is still open.
func (s *droppedStack) parent(url string) droppedStackParent {
	p := droppedStackParent{url: url}
	if !droppedPRURL.MatchString(url) { // Parents' own pattern allows more, so gh gets only what --pr may be
		p.why = url + " is not a PR URL the check reads"
		return p
	}
	out, why := s.gh("pr", "view", url, "--json", "state,mergeCommit")
	if why != "" {
		p.why = "gh cannot read " + url + ": " + why
		return p
	}
	var view struct {
		State       string `json:"state"`
		MergeCommit *struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if err := json.Unmarshal(out, &view); err != nil {
		p.why = "gh's answer for " + url + " is not JSON: " + err.Error()
		return p
	}
	switch {
	case view.State == "":
		p.why = "gh gives no state for " + url
	case view.State != droppedStackMerged:
		p.open = view.State == droppedStackOpen
		p.why = url + " has not merged (gh says " + strings.ToLower(view.State) + ")"
	case view.MergeCommit == nil || !droppedStackSHA.MatchString(view.MergeCommit.OID):
		p.why = url + " has merged, but gh names no merge commit for it"
	default:
		sq := view.MergeCommit.OID
		r := s.git.run("merge-base", "--is-ancestor", sq, s.base)
		switch r.code {
		case droppedGitYes:
			p.squash = sq
		case droppedGitNo:
			p.why = url + "'s squash " + droppedShort(sq) + " is not on " + s.base
		default:
			p.why = "git cannot tell whether " + url + "'s squash " + droppedShort(sq) + " is on " + s.base + ": " + r.errLine
		}
	}
	return p
}

// standing gives the squashes of the stacked PRs that stand for o's merge: each holds every file the
// merge brought in as the merge's second parent has it. With none, the reason gives each PR's. A git
// read that fails is the stop.
func (s *droppedStack) standing(o *droppedOrphan) ([]string, string, error) {
	var squashes, whys []string
	var brought [][]byte // what the merge brought in: from the merge base of its parents to its second parent
	read := false
	for _, p := range s.parents {
		if p.squash == "" {
			whys = append(whys, p.why)
			continue
		}
		if !read {
			names, line, ok := s.names(o.parents[0] + "..." + o.parents[1])
			if !ok {
				return nil, "", droppedStopf("cannot list the files merge %s brought in: %s", droppedShort(o.merge), line)
			}
			brought, read = names, true
		}
		differs, line, ok := s.names(o.parents[1], p.squash)
		if !ok {
			return nil, "", droppedStopf("cannot compare merge %s's second parent with %s's squash %s: %s",
				droppedShort(o.merge), p.url, droppedShort(p.squash), line)
		}
		if at := droppedStackFirstIn(brought, differs); at != nil {
			whys = append(whys, fmt.Sprintf("%s's squash %s does not hold %s as the merge brought it in",
				p.url, droppedShort(p.squash), at))
			continue
		}
		squashes = append(squashes, p.squash)
	}
	return squashes, "of the PRs it is stacked on, " + strings.Join(whys, "; "), nil
}

// names lists the paths git diff names for revs, as git has them, with no rename paired and every
// submodule change counted. Where git fails it gives git's line and false.
func (s *droppedStack) names(revs ...string) ([][]byte, string, bool) {
	args := append([]string{"diff", "--name-only", "-z", "--no-renames", "--ignore-submodules=none", "--no-ext-diff",
		"--end-of-options"}, revs...)
	r := s.git.run(append(args, "--")...)
	if r.code != 0 {
		return nil, r.errLine, false
	}
	var paths [][]byte
	for _, p := range bytes.Split(r.stdout, []byte{0}) {
		if len(p) > 0 {
			paths = append(paths, p)
		}
	}
	return paths, "", true
}

// droppedStackFirstIn is the first path of brought that differs also lists, or nil when none is.
func droppedStackFirstIn(brought, differs [][]byte) []byte {
	in := make(map[string]bool, len(differs))
	for _, p := range differs {
		in[string(p)] = true
	}
	for _, p := range brought {
		if in[string(p)] {
			return p
		}
	}
	return nil
}

// listed says what gh lists for the second parent p2, for the stop: each PR that holds it, by URL,
// with its merge commit where it merged, else its state; "no PR" where gh lists none.
func (s *droppedStack) listed(p2 string) string {
	repo := droppedPRURL.FindStringSubmatch(s.pr)[1]
	short := droppedShort(p2)
	out, why := s.gh("api", "repos/"+repo+"/commits/"+p2+"/pulls"+droppedStackPage)
	if why != "" {
		return "gh cannot list the PRs that hold its second parent " + short + ": " + why
	}
	var prs []struct {
		Number      int     `json:"number"`
		State       string  `json:"state"`
		MergedAt    *string `json:"merged_at"`
		MergeCommit string  `json:"merge_commit_sha"`
	}
	if err := json.Unmarshal(out, &prs); err != nil {
		return "gh's list of the PRs that hold its second parent " + short + " is not JSON: " + err.Error()
	}
	names := make([]string, 0, len(prs))
	for _, p := range prs {
		state := p.State
		switch {
		case p.MergedAt != nil && p.MergeCommit != "":
			state = "merged as " + droppedShort(p.MergeCommit)
		case p.MergedAt != nil:
			state = "merged"
		case state == "":
			state = "not merged"
		}
		names = append(names, droppedStackGitHub+repo+"/pull/"+strconv.Itoa(p.Number)+" ("+state+")")
	}
	what := "no PR"
	if len(names) > 0 {
		what = strings.Join(names, ", ")
	}
	return "gh lists " + what + " for its second parent " + short
}

// gh runs gh with args within droppedStackGhBound and gives its stdout, or why it gave none: gh did
// not start, did not answer in time, was killed, or exited non-zero, with its last stderr line.
func (s *droppedStack) gh(args ...string) ([]byte, string) {
	ctx, cancel := context.WithTimeout(context.Background(), droppedStackGhBound)
	defer cancel()
	res := s.deps.Host.Run(ctx, args...)
	switch {
	case res.NoStart != nil:
		return nil, "gh did not start: " + res.NoStart.Error()
	case res.CutShort:
		return nil, fmt.Sprintf("gh did not answer within %d s", droppedStackGhBound/time.Second)
	case res.Signal != 0:
		return nil, "gh was killed by signal " + strconv.Itoa(res.Signal)
	case res.Exit != 0:
		if line, ok := lastLine(string(res.Stderr)); ok {
			return nil, line
		}
		return nil, "gh exited " + strconv.Itoa(res.Exit)
	}
	return res.Stdout, ""
}
