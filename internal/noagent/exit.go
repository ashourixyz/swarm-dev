package noagent

// exit.go is bin/lib/lifecycle.sh's no-agent exit and the checks beside it, rule for rule:
// no_agent_exit (Exit), no_agent_theirs (Theirs), no_agent_granted (Granted), review_brief_url
// (ReviewBriefURL) and no_review_pr (NoReviewPR). Story fields come through frontmatter's Reader, as
// fm and get_fm read them. What the bash asks the rest of swarm.sh comes in as funcs in ExitDeps:
// builder_model, the worktree check, review_pass, the repo's origin, money_walk, pr_held and the
// HLD's grants. Nothing runs it yet: the no-agent switch wires the funcs.
//
// A read the bash makes in a $( ) and a failed read it takes as no value: here it gives that value
// too, with its error beside the answer.

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The values and paths the exit compares and reads.
const (
	exitStatusReview = "review"
	exitStoriesDir   = "/stories/"
	exitItemSuffix   = ".md"
	exitReviewsDir   = "/.swarm/reviews/"
	exitBriefsDir    = "/.swarm/briefs/review-"
	exitHeadPrefix   = "head:"
	exitGrantMerge   = "merge"
	// exitNoOrigin stands for the origin URL when git cannot give it.
	exitNoOrigin = "<its repo's origin>"
	// exitThen joins one review-agent exit to the next.
	exitThen = ", then "
)

var (
	// exitFullHead is a head: value merge --head can pin: 40 lower-case hex digits.
	exitFullHead = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// exitBriefLine is review_brief's first line, `Review <PR URL>, the PR of story <slug>, ...`.
	exitBriefLine = regexp.MustCompile(`^Review (https:[^ ,]*), the PR of story .*`)
)

// ExitDeps is what the exit and its checks read: the board and project through Reader, and the rest of
// swarm.sh through funcs the caller fills.
type ExitDeps struct {
	// Reader reads a story's fields, and its Store and ProjectDir read .swarm/reviews and .swarm/briefs.
	Reader frontmatter.Reader
	// BuilderModel is builder_model <slug>: the model of the builder's newest agents.tsv line, or "".
	BuilderModel func(slug string) string
	// Worktree is true when repo_dir <repo> succeeds and worktree_for that dir and slug is a folder.
	Worktree func(repo, slug string) bool
	// ReviewPass is review_pass <slug> <head>: the story's findings file passes that head.
	ReviewPass func(slug, head string) bool
	// Origin is `git -C "$(repo_dir <repo>)" remote get-url origin`'s output; an error when git fails.
	Origin func(repo string) (string, error)
	// MoneyWalk is money_walk <slug>'s line: why the story's PRs wait for the user's merge, or "".
	MoneyWalk func(slug string) (string, error)
	// PRHeld is pr_held over each of a story's PR URLs: one line each, its reason or "". A line it
	// does not give, or an error, holds the PR, as a story that cannot be read holds it in prs_held.
	PRHeld boardstate.PRsHeld
	// ItemGrants is the binary's `_reader item-grants` line for the story: its agreed HLD's grants,
	// space-separated. An error grants nothing, as granted_merge reads a binary that cannot run.
	ItemGrants func(slug string) (string, error)
}

// Exit is `no_agent_exit <slug>`: what the lead does for a no-agent: line, never an unpinned merge.
// A story not in review gets `swarm.sh restart <slug>, or swarm.sh hold <slug> <reason>`, or only the
// hold when restart would refuse it: a held_by:, no builder model, or no worktree folder (a repo_dir
// that fails among them). A story in review with no PR gets `gh pr list -R <origin> --head
// story/<slug>` and then the review-agent exit. One with
// one PR whose findings file has a 40-hex head: line that review_pass passes gets `swarm.sh merge
// --head <sha> <pr>`; any other gets `swarm.sh review-agent <slug> <pr>` for each PR, joined by
// ", then ". A read that fails reads as no value, as in bash, and its error comes back beside the line.
func Exit(d ExitDeps, slug string) (string, error) {
	f := d.Reader.Board + exitStoriesDir + slug + exitItemSuffix
	prs, errs := boardstate.StoryPRs(d.Reader, f)
	status, err := exitValue(d.Reader.FM(f, "status"))
	errs = errors.Join(errs, err)
	if status != exitStatusReview {
		heldBy, err := exitValue(d.Reader.GetFM(f, "held_by"))
		errs = errors.Join(errs, err)
		if heldBy == "" && d.BuilderModel(slug) != "" {
			repo, err := exitValue(d.Reader.FM(f, "repo"))
			errs = errors.Join(errs, err)
			if d.Worktree(repo, slug) {
				return "swarm.sh restart " + slug + ", or swarm.sh hold " + slug + " <reason>", errs
			}
		}
		return "swarm.sh hold " + slug + " <reason>", errs
	}
	if len(prs) == 0 {
		repo, err := exitValue(d.Reader.FM(f, "repo"))
		errs = errors.Join(errs, err)
		url, err := d.Origin(repo)
		if err != nil {
			url = exitNoOrigin
		}
		return "gh pr list -R " + strings.TrimRight(url, "\n") + " --head story/" + slug +
			", then swarm.sh review-agent " + slug + " <PR URL>", errs
	}
	head, err := exitHead(d, slug)
	errs = errors.Join(errs, err)
	if exitFullHead.MatchString(head) && len(prs) == 1 && d.ReviewPass(slug, head) {
		return "swarm.sh merge --head " + head + " " + prs[0], errs
	}
	out := make([]string, 0, len(prs))
	for _, u := range prs {
		out = append(out, "swarm.sh review-agent "+slug+" "+u)
	}
	return strings.Join(out, exitThen), errs
}

// exitHead is `sed -n 's/^head: *//p' <findings file> | head -1` as $( ) gives it: the first head:
// line's value, the spaces after head: cut. A findings file that is not there gives "" and no error.
func exitHead(d ExitDeps, slug string) (string, error) {
	data, err := d.Reader.Store.ReadFile(d.Reader.ProjectDir + exitReviewsDir + slug + exitItemSuffix)
	if err != nil {
		return "", exitMissingOK(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, exitHeadPrefix); ok {
			return strings.TrimLeft(v, " "), nil
		}
	}
	return "", nil
}

// Theirs is `no_agent_theirs <slug> <status> <prs>`: true for a story in review that is the user's to
// merge: money_walk gives a reason for it (its own costs: or its parents'), which also holds one with no
// PR yet, or pr_held gives one for a PR in prs. A money_walk that fails holds it, as bash's graph_failed
// line does, and so does a PR that PRHeld gives no line for or an error over.
func Theirs(d ExitDeps, slug, status string, prs []string) (bool, error) {
	if status != exitStatusReview {
		return false, nil
	}
	why, err := d.MoneyWalk(slug)
	if err != nil || strings.TrimRight(why, "\n") != "" {
		return true, err
	}
	if len(prs) == 0 {
		return false, nil
	}
	lines, err := d.PRHeld(prs)
	for i := range prs {
		if i >= len(lines) || lines[i] != "" {
			return true, err
		}
	}
	return err != nil, err
}

// Granted is `no_agent_granted <slug>`: the agreed HLD over the story grants merge, so under merge =
// human the lead, not the user, merges its PR once it is reviewed. The grants line is matched as
// granted_merge matches it: " merge " inside the line with a space put at each end. A read that fails
// grants nothing, with its error beside the answer.
func Granted(d ExitDeps, slug string) (bool, error) {
	g, err := d.ItemGrants(slug)
	if err != nil {
		return false, err
	}
	return strings.Contains(" "+strings.TrimRight(g, "\n")+" ", " "+exitGrantMerge+" "), nil
}

// ReviewBriefURL is `review_brief_url <slug>`: the PR URL on the first line of
// .swarm/briefs/review-<slug>.md, as review_brief writes it, or "". A brief that is not there gives ""
// and no error.
func ReviewBriefURL(d ExitDeps, slug string) (string, error) {
	data, err := d.Reader.Store.ReadFile(d.Reader.ProjectDir + exitBriefsDir + slug + exitItemSuffix)
	if err != nil {
		return "", exitMissingOK(err)
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if m := exitBriefLine.FindStringSubmatch(first); m != nil {
		return m[1], nil
	}
	return "", nil
}

// NoReviewPR is `no_review_pr <slug> <wrote> <prs>`: the PR a review of slug is for when no failed
// start named one: the review brief's URL (ReviewBriefURL) when the newest start wrote that brief, else
// the one URL in prs when it holds exactly one, else "".
func NoReviewPR(d ExitDeps, slug string, wrote bool, prs []string) (string, error) {
	u := ""
	var err error
	if wrote {
		u, err = ReviewBriefURL(d, slug)
	}
	if u == "" && len(prs) == 1 {
		u = prs[0]
	}
	return u, err
}

// exitValue is a front-matter read as $( ) hands it to bash: its output with every trailing newline
// cut.
func exitValue(out []byte, _ bool, err error) (string, error) {
	return strings.TrimRight(string(out), "\n"), err
}

// exitMissingOK is err, or nil when err says the file is not there.
func exitMissingOK(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
