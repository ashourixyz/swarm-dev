package review

// heads.go is review_heads (bin/lib/board.sh), with repo_now, moved_twin and swap_current: review
// --head's check that every PR of the item is named, and that each named PR's head is the one the review
// passed, or that head plus only merges of the base that change nothing the review read. Nothing runs
// it yet; review-switch moves mark_review onto it.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// HeadsSeconds is REVIEW_HEAD_SECONDS: how long each of review --head's reads may take.
const HeadsSeconds = 60 * time.Second

// headsShort is how much of a SHA review --head's lines show.
const headsShort = 7

// headsCarried is the accepted list's merges for a head whose merges leave the PR's own diff as it was.
const headsCarried = "carried"

// The ci_gate head exits a head that is not taken can have: 1 red, 2 not finished; any other is unread.
const (
	headsRed      = 1
	headsUnfinish = 2
)

var (
	headsURL  = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/([0-9]+)$`)
	headsRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	headsSHA  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	headsBase = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

// HeadsItem is the item under review: its slug, whether it is a story (a file under the board's
// stories/), and its prs: value as the board holds it.
type HeadsItem struct {
	Slug  string
	Story bool
	PRs   string
}

// HeadsDeps are review_heads' reads. Host runs gh; Words is pr_words (storyprs.Words); MergesOnly is
// base_merges_only (merge.MergesOnly, with its own bounds); CIHead is `_ci-gate head <repo> <head>
// <base> <n> <changed>` run within ctx, giving its exit and what it printed on stdout and stderr.
// Stderr gets what bash wrote there: gh's own stderr from the list and pr view reads (repo view's is
// dropped), and the line that says why a moved head was not taken.
type HeadsDeps struct {
	Host       iface.CodeHost
	Stderr     io.Writer
	Words      func(string) []string
	MergesOnly func(repo, n, reviewed, head, base string) (merge.MergesOnlyResult, error)
	CIHead     func(ctx context.Context, repo, head, base, n string, changed int) (int, string)
}

// HeadsAccepted is a named PR whose head moved past the reviewed one by merges of its base alone and is
// green: one REVIEW_ACCEPTED line, which mark_review prints. Merges is the merges' short SHAs, or carried.
type HeadsAccepted struct {
	URL, Head, Base, Merges string
}

// String is the REVIEW_ACCEPTED line: `<url> <head> <base> <merges>`.
func (a HeadsAccepted) String() string {
	return a.URL + " " + a.Head + " " + a.Base + " " + a.Merges
}

// HeadsResult is what review_heads leaves: Named is REVIEW_NAMED, the URLs for prs:, a PR named under
// both its repo's former and current owner there once, under the current one; Accepted is
// REVIEW_ACCEPTED, in the named order.
type HeadsResult struct {
	Named    []string
	Accepted []HeadsAccepted
}

// Heads is review_heads for it, want the reviewed head and urls the PR URLs the review names. It fails,
// with the line bash died with less its `swarm: `, unless every PR of the item is named (each word of
// its prs:, and for a story each open PR of story/<slug> in each named URL's repo) and each named PR's
// head is want, or is want plus base merges only (MergesOnly) that CIHead finds green. A refused moved
// head's reason goes to Stderr first, as bash's line did.
func Heads(d HeadsDeps, it HeadsItem, want string, urls []string) (HeadsResult, error) {
	if !headsSHA.MatchString(want) {
		return HeadsResult{}, errors.New("review: --head takes a full 40-character SHA, not '" + want + "'")
	}
	for _, u := range urls {
		if !headsURL.MatchString(u) {
			return HeadsResult{}, errors.New("review: not a PR URL: " + u)
		}
	}
	h := headsRun{d: d, it: it, want: want, now: map[string]string{}}
	open, err := h.open(urls)
	if err != nil {
		return HeadsResult{}, err
	}
	var res HeadsResult
	for _, u := range urls {
		if same, ok := h.twin(u, res.Named); ok {
			res.Named = h.swap(res.Named, u, same)
			continue
		}
		res.Named = append(res.Named, u)
	}
	var others []string
	for _, u := range open {
		if _, ok := h.twin(u, res.Named); ok { // a named URL stays as named, even under the former owner
			continue
		}
		if same, ok := h.twin(u, others); ok {
			others = h.swap(others, u, same)
			continue
		}
		others = append(others, u)
	}
	if len(others) > 0 {
		return HeadsResult{}, errors.New("review: " + it.Slug + " also has " + strings.Join(others, " ") +
			", which this review did not cover; " + it.Slug + " is unchanged: once each has passed its own review, run swarm.sh review " +
			it.Slug + " with every PR URL")
	}
	for _, u := range urls {
		acc, err := h.head(u)
		if err != nil {
			return HeadsResult{}, err
		}
		if acc != nil {
			res.Accepted = append(res.Accepted, *acc)
		}
	}
	return res, nil
}

// headsRun is one review_heads: its inputs and repo_now's answers (REPO_NOW), asked once per repo.
type headsRun struct {
	d    HeadsDeps
	it   HeadsItem
	want string
	now  map[string]string
}

// headsSecs is how long a read may take, as review_heads' lines say it.
var headsSecs = strconv.Itoa(int(HeadsSeconds.Seconds())) + "s"

// open is every PR the item has: its prs: words, then, for a story, each open PR of story/<slug> in
// each repo the named URLs are in, one list read per repo, in the order the URLs first name it.
func (h headsRun) open(urls []string) ([]string, error) {
	open := h.d.Words(h.it.PRs)
	if !h.it.Story {
		return headsFields(open), nil
	}
	var repos []string
	for _, u := range urls {
		m := headsURL.FindStringSubmatch(u)
		if r := m[1] + "/" + m[2]; !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	for _, r := range repos {
		got, ok := h.list(r)
		if !ok {
			return nil, errors.New("review: gh could not list the open PRs of story/" + h.it.Slug + " in " + r + " within " + headsSecs +
				", so whether " + h.it.Slug + " has one this review did not cover is unknown; " + h.it.Slug + " is unchanged: run swarm.sh review again")
		}
		open = append(open, got)
	}
	return headsFields(open), nil
}

// headsFields splits the words as bash's unquoted ${open} does: on spaces, tabs and newlines.
func headsFields(words []string) []string { return strings.Fields(strings.Join(words, " ")) }

// list is the open PRs of story/<slug> in repo, their URLs joined by spaces, or false when gh fails or
// gives something other than a list of objects that each hold a url string.
func (h headsRun) list(repo string) (string, bool) {
	out, ok := h.read(true, "pr", "list", "--repo", repo, "--head", "story/"+h.it.Slug, "--state", "open", "--json", "url")
	if !ok {
		return "", false
	}
	var prs []map[string]any
	if json.Unmarshal(out, &prs) != nil || prs == nil { // null is no list, as Python's loop over None fails
		return "", false
	}
	urls := make([]string, 0, len(prs))
	for _, p := range prs {
		u, isStr := p["url"].(string)
		if !isStr {
			return "", false
		}
		urls = append(urls, u)
	}
	return strings.Join(urls, " "), true
}

// repoNow is repo_now: repo's name now, as gh repo view gives it, which for a former owner GitHub
// redirects is the current one's; repo itself when the read fails or gives no repo name.
func (h headsRun) repoNow(repo string) string {
	if v, ok := h.now[repo]; ok {
		return v
	}
	out, ok := h.read(false, "repo", "view", repo, "--json", "nameWithOwner", "--jq", ".nameWithOwner")
	v := strings.TrimRight(string(out), "\n")
	if !ok || !headsRepo.MatchString(v) {
		v = repo
	}
	h.now[repo] = v
	return v
}

// twin is moved_twin: the URL in list that is url itself, or the same PR under another owner (the same
// repo name and number, one owner/repo now the other's, repoNow). Only such a pair asks gh.
func (h headsRun) twin(url string, list []string) (string, bool) {
	m := headsURL.FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	o, r, n := m[1], m[2], m[3]
	for _, u := range list {
		if u == url {
			return u, true
		}
		um := headsURL.FindStringSubmatch(u)
		if um == nil || um[2] != r || um[3] != n {
			continue
		}
		if h.repoNow(o+"/"+r) == um[1]+"/"+r || h.repoNow(um[1]+"/"+r) == o+"/"+r {
			return u, true
		}
	}
	return "", false
}

// swap is swap_current: list with same, twin's match, replaced by url when url is under its repo's
// current owner; else list as it is.
func (h headsRun) swap(list []string, url, same string) []string {
	if url == same {
		return list
	}
	m := headsURL.FindStringSubmatch(url)
	if repo := m[1] + "/" + m[2]; h.repoNow(repo) != repo {
		return list
	}
	out := slices.Clone(list)
	out[slices.Index(out, same)] = url
	return out
}

// head checks one named PR's head: nil when it is want, the accepted line when it is want plus base
// merges only and green, else the refusal.
func (h headsRun) head(url string) (*HeadsAccepted, error) {
	m := headsURL.FindStringSubmatch(url)
	repo, n := m[1]+"/"+m[2], m[3]
	want7 := h.want[:headsShort]
	out, ok := h.read(true, "pr", "view", n, "--repo", repo, "--json", "headRefOid")
	head := ""
	if ok {
		head = headsField(out)
	}
	if !headsSHA.MatchString(head) {
		return nil, errors.New("review: gh could not read the head of " + url + " within " + headsSecs + ", so whether it is still " +
			want7 + " is unknown; " + h.it.Slug + " is unchanged: run swarm.sh review again")
	}
	if head == h.want {
		return nil, nil
	}
	head7 := head[:headsShort]
	base, changed, ok := h.info(repo, n)
	if !ok {
		return nil, errors.New("review: gh could not read the base branch and changed file count of " + url + " within " + headsSecs +
			", so whether its head " + head7 + " adds only merges of the base to " + want7 + " is unknown; " + h.it.Slug +
			" is unchanged: run swarm.sh review again")
	}
	acc, note := h.taken(url, repo, n, head, base, changed)
	if acc != nil {
		return acc, nil
	}
	h.say(note)
	return nil, errors.New("review: the head of " + url + " is " + head7 + ", not " + want7 +
		", the head that passed review; " + h.it.Slug + " is unchanged: the new head needs a review of its own (from review-" + h.it.Slug +
		"'s pane, swarm.sh review-agent --next " + h.it.Slug + " " + url + ", after a pass as after findings; with review-" + h.it.Slug +
		" gone, a new swarm.sh review-agent " + h.it.Slug + " " + url + ")")
}

// info is the PR's base branch and changed file count, read only for a moved head, or false when gh
// fails or gives no base branch name and whole count.
func (h headsRun) info(repo, n string) (string, int, bool) {
	out, ok := h.read(true, "pr", "view", n, "--repo", repo, "--json", "baseRefName,changedFiles")
	if !ok {
		return "", 0, false
	}
	var pr struct {
		Base    any `json:"baseRefName"`
		Changed any `json:"changedFiles"`
	}
	if json.Unmarshal(out, &pr) != nil {
		return "", 0, false
	}
	base, isStr := pr.Base.(string)
	// ponytail: Python's %d also cut a fraction or took a bool; gh gives a whole number, so only that passes.
	changed, isNum := pr.Changed.(float64)
	if !isStr || !headsBase.MatchString(base) || !isNum || changed < 0 || changed != math.Trunc(changed) {
		return "", 0, false
	}
	return base, int(changed), true
}

// taken is the accepted line for a head that is want plus base merges only (MergesOnly) and green
// (CIHead), or nil and the stderr line that says why it was not taken.
func (h headsRun) taken(url, repo, n, head, base string, changed int) (*HeadsAccepted, string) {
	head7, want7 := head[:headsShort], h.want[:headsShort]
	got, err := h.d.MergesOnly(repo, n, h.want, head, base)
	if err != nil || got.Why != "" {
		why := got.Why
		if err != nil {
			why = "swarm: " + err.Error() // the line the entry dies with, which bash read
		}
		why = strings.TrimPrefix(headsClean(headsLast(why)), "swarm: ")
		if why == "" {
			why = "the read of its merges said nothing"
		}
		return nil, "review: " + url + "'s head " + head7 + " is not " + want7 + " plus clean merges of " + base + ": " + why
	}
	merges, what := headsCarried, "only merges "+base+" in, its own diff the same as on"
	if !got.Carried {
		merges = headsShortSHAs(got.Merges)
		what = "adds only clean merges of " + base + " (" + merges + ") to"
	}
	ctx, cancel := context.WithTimeout(context.Background(), HeadsSeconds)
	defer cancel()
	rc, out := h.d.CIHead(ctx, repo, head, base, n, changed)
	if rc == 0 {
		return &HeadsAccepted{URL: url, Head: head, Base: base, Merges: merges}, ""
	}
	ci := "unread"
	switch rc {
	case headsRed:
		ci = "red"
	case headsUnfinish:
		ci = "not finished"
	}
	why, _, _ := strings.Cut(out, "\n")
	if why = headsClean(why); why == "" {
		why = "no answer within " + headsSecs
	}
	return nil, "review: " + url + "'s head " + head7 + " " + what + " " + want7 + ", but CI on it is " + ci + ": " + why +
		"; once swarm.sh wait-pr --head " + head + " " + url + " exits 0, review --head " + h.want + " takes it"
}

// read runs gh with args within HeadsSeconds, its own bound, and gives its stdout, or false when gh
// did not exit 0: a gh that did not start, ran past the bound or died of a signal has Exit -1
// (iface.GhResult). With pass, gh's stderr goes on to Stderr.
func (h headsRun) read(pass bool, args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), HeadsSeconds)
	defer cancel()
	got := h.d.Host.Run(ctx, args...)
	if pass && h.d.Stderr != nil {
		_, _ = h.d.Stderr.Write(got.Stderr) // stderr that cannot be written loses only a line
	}
	return got.Stdout, got.Exit == 0
}

// say writes line to Stderr, when there is one.
func (h headsRun) say(line string) {
	if h.d.Stderr != nil {
		_, _ = io.WriteString(h.d.Stderr, line+"\n") // stderr that cannot be written loses only the line
	}
}

// headsField is the headRefOid string of gh's object, or "" when it holds none.
func headsField(out []byte) string {
	var pr map[string]any
	if json.Unmarshal(out, &pr) != nil {
		return ""
	}
	s, _ := pr["headRefOid"].(string)
	return s
}

// headsLast is s's last line, as ${why##*$'\n'} keeps it once $( ) has dropped the trailing newlines.
func headsLast(s string) string {
	s = strings.TrimRight(s, "\n")
	return s[strings.LastIndex(s, "\n")+1:]
}

// headsDel is DEL, the one control character above the space, which tr -d '\000-\037\177' drops too.
const headsDel = 0x7f

// headsClean drops every control character, byte by byte as tr -d '\000-\037\177' does, so a byte that
// is not UTF-8 stays as it is.
func headsClean(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= ' ' && s[i] != headsDel {
			out = append(out, s[i])
		}
	}
	return string(out)
}

// headsShortSHAs is short_shas: each SHA's first seven characters, space-separated, or none.
func headsShortSHAs(shas []string) string {
	out := make([]string, 0, len(shas))
	for _, s := range shas {
		out = append(out, s[:min(headsShort, len(s))])
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, " ")
}
