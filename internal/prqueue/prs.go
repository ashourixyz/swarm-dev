package prqueue

// prs.go is bin/lib/lifecycle.sh's findings_open, story_pr_rows and pr_lines: the open story PRs the
// last heads pass read (LEAD_PRS), joined with the board as it is now, and the lead's queue lines for
// them, conflict: and unmerged:. The binary's _pr-lines and _story-pr-rows entries run it
// (cmd/swarm/lead_lines.go), and the lead queue's _lead-queue runs _pr-lines in-process
// (cmd/swarm/lead_queue.go). It reads files through
// iface.Store and ps through iface.AgentRunner, and is given the time.

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PRsPsBound is how long PRLines' one ps read may run before it is killed and read as failed.
const PRsPsBound = 10 * time.Second

// PRsPsColumns is the column PRLines' ps read asks for: each process's whole command line.
const PRsPsColumns = "command="

// prsReviews is where a story's findings file sits under the project: <dir>/<slug>.md.
const prsReviews = ".swarm/reviews/"

// prsMinute is the seconds in a minute, which queue_minutes counts in.
const prsMinute = 60

// The heads pass's row kinds in LEAD_PRS: a repo named, a repo not read, and an open PR.
const (
	prsNamed = "="
	prsLost  = "-"
	prsOpen  = "+"
)

// The mergeable states and the checks verdict PRLines acts on, as LEAD_PRS holds them.
const (
	prsConflicting = "CONFLICTING"
	prsMergeable   = "MERGEABLE"
	prsUnknown     = "UNKNOWN"
	prsGreen       = "green"
)

// The queue's line kinds PRLines prints and keeps.
const (
	prsUnmerged = "unmerged:"
	prsConflict = "conflict:"
)

// prsItemMerge is the second field of a review item that names PRs waiting on a merge (lead_review_items).
const prsItemMerge = "merge:"

// prsMergeCmd is what a ps line holds when it is a swarm.sh merge.
const prsMergeCmd = "swarm.sh merge"

// prsProjectRepo is the repo name of a story with no repo:, the project's own.
const prsProjectRepo = "."

// prsSep splits the fields of a stories_fm line.
const prsSep = "\x1f"

// prsNone is what a findings line that lists no finding starts with, lowercased, past a list mark:
// none or no findings, then no letter.
var prsNone = regexp.MustCompile(`^(none|no findings)([^a-z]|$)`)

// prsListMark is a list item's mark and its spaces, which a findings line may start with.
var prsListMark = regexp.MustCompile(`^[-*] +`)

// prsNumber is the start of a string that perl reads as a number, which the opened time is.
var prsNumber = regexp.MustCompile(`^[ \t\n\r\f\v]*[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?`)

// PRStory is one story's fields as `stories_fm status kind kept repo` prints them.
type PRStory struct{ Slug, Status, Kind, Kept, Repo string }

// PRStories reads `stories_fm status kind kept repo`'s lines, one story a line with its fields split
// by \x1f, a field the line lacks read as empty, as awk's split gives them.
func PRStories(text string) []PRStory {
	var out []PRStory
	for _, line := range prsLines(text) {
		v := strings.Split(line, prsSep)
		for len(v) < 5 {
			v = append(v, "")
		}
		out = append(out, PRStory{Slug: v[0], Status: v[1], Kind: v[2], Kept: v[3], Repo: v[4]}) // outcome-scan: ok stories_fm's repo: field, not events.tsv's
	}
	return out
}

// FindingsOpen is findings_open: true when the ## Findings section of the review findings file at
// path lists a finding, a non-blank line that, lowercased and past a list mark, does not start with
// none or no findings. A file the store cannot read lists none.
func FindingsOpen(store iface.Store, path string) bool {
	data, err := store.ReadFile(path)
	if err != nil {
		return false
	}
	in := false
	for _, line := range prsLines(string(data)) {
		if strings.HasPrefix(line, "## ") {
			in = strings.HasPrefix(line, "## Findings")
			continue
		}
		if !in || len(prsFields(line)) == 0 {
			continue
		}
		l := prsListMark.ReplaceAllString(strings.ToLower(line), "")
		if !prsNone.MatchString(l) {
			return true
		}
	}
	return false
}

// StoryPRRows is story_pr_rows: the heads pass's LEAD_PRS text, prs, joined with the board's stories.
// A story counts when it is ready or in review, and its kind is empty or one of kinds, the
// space-separated AGENT_KINDS. Its repo is its repo: with the quotes taken out, the project's `.`
// when that is empty. It gives `<slug> -` for each such story whose repo the pass could not read, in
// the stories' order (awk's for-in order, which no awk fixes), then `<slug> <PR URL> <head>
// <mergeable> <checks> <opened> <kept 0|1>` for each open PR row, in LEAD_PRS' order, whose story
// counts, names the PR's owner/repo as its repo's and whose repo the pass read. A field the row lacks
// is empty, as awk prints it.
func StoryPRRows(stories []PRStory, prs, kinds string) []string {
	home, kept, order := map[string]string{}, map[string]bool{}, []string{}
	agent := " " + kinds + " "
	for _, s := range stories {
		if (s.Status != "ready" && s.Status != "review") || (s.Kind != "" && !strings.Contains(agent, " "+s.Kind+" ")) {
			continue
		}
		if _, seen := home[s.Slug]; !seen {
			order = append(order, s.Slug)
		}
		home[s.Slug] = prsRepo(s.Repo)
		kept[s.Slug] = s.Kept != ""
	}
	nwo, lost, rows := map[string]string{}, map[string]bool{}, [][]string{}
	for _, line := range prsLines(prs) {
		f := prsFields(line)
		if len(f) == 0 {
			continue
		}
		f = prsPad(f, 8)
		switch f[0] {
		case prsNamed:
			nwo[f[1]] = f[2]
		case prsLost:
			lost[f[1]] = true
		case prsOpen:
			rows = append(rows, f)
		}
	}
	var out []string
	for _, s := range order {
		if lost[home[s]] {
			out = append(out, s+" "+prsLost)
		}
	}
	for _, f := range rows {
		r, ok := home[f[2]]
		if !ok || nwo[r] != f[1] || lost[r] {
			continue
		}
		k := "0"
		if kept[f[2]] {
			k = "1"
		}
		out = append(out, strings.Join([]string{f[2], f[3], f[4], f[5], f[6], f[7], k}, " ")) // outcome-scan: ok LEAD_PRS' mergeable field, not events.tsv's
	}
	return out
}

// PRLinesInput is what PRLines reads. PRs and Seen are the paths of LEAD_PRS and LEAD_SEEN, and a
// story's findings file is <Project>/.swarm/reviews/<slug>.md. Stuck is bash's STUCK_PRS, the PR URLs
// the stuck: lines named this poll. Unsettled is the PR URLs of CONFLICTING heads whose conflict no
// earlier heads pass read (leadagents' stuckUnsettled); nil names none. QueueMinutes is the queue_minutes setting and Now the poll's time, in
// Unix seconds. ReviewPass is review_pass <slug> <head>, and ReviewItems lead_review_items' lines.
// Threads is the file the last heads pass wrote with PRThreads, which says whether a PR has an open
// review-bot thread at its head.
type PRLinesInput struct {
	Store        iface.Store
	Runner       iface.AgentRunner
	Project      string
	PRs, Seen    string
	Stories      []PRStory
	Kinds        string
	Stuck        []string
	Unsettled    []string
	QueueMinutes int
	Now          int64
	ReviewPass   func(slug, head string) bool
	ReviewItems  func() string
	Threads      string
	// Closed is whether swarm.sh merge would refuse slug's PR into nwo's base because that base is red or
	// a fix-main story for it is open. It reads no gh. nil closes none.
	Closed func(slug, nwo, base string) bool
}

// prsPoll is one PRLines call: its input, LEAD_SEEN's lines and the reads made once a line is due.
type prsPoll struct {
	in    PRLinesInput
	seen  []string
	read  bool   // the review items and ps were read
	items string // the review items
	ps    string // ps' lines
	psOK  bool   // ps read
	base  map[string]prsBase
}

// prsBase is what a PR merges into: its repo's owner/repo, and the branch, "" when LEAD_PRS names none.
type prsBase struct{ nwo, branch string }

// prsBases is the base of each open PR of prs, LEAD_PRS' text, by the PR's URL.
func prsBases(prs string) map[string]prsBase {
	out := map[string]prsBase{}
	for _, line := range prsLines(prs) {
		if f := prsPad(prsFields(line), 9); f[0] == prsOpen {
			out[f[3]] = prsBase{nwo: f[1], branch: f[8]}
		}
	}
	return out
}

// closed is whether the base of slug's PR url is closed to merges (PRLinesInput's Closed).
func (p *prsPoll) closed(slug, url string) bool {
	b := p.base[url]
	return p.in.Closed != nil && b.branch != "" && p.in.Closed(slug, b.nwo, b.branch)
}

// PRLines is pr_lines: the lead's queue lines for the rows StoryPRRows gives, with no gh call, or
// none when LEAD_PRS is empty or missing.
//
// A row of a repo the pass could not read keeps that story's unmerged: and conflict: lines from
// LEAD_SEEN, and so does a PR whose mergeable state is UNKNOWN. A CONFLICTING PR that Stuck does not
// name gives `conflict: <slug> <PR URL>, exit: tell its builder to merge the base in`, unless Unsettled
// names it: then, as for UNKNOWN, it keeps LEAD_SEEN's conflict: line for it and gives no new one. A MERGEABLE,
// green PR of a story not kept whose findings file is a pass on its head (ReviewPass), when both the
// file's mtime and the PR's opening are QueueMinutes or more ago, gives `unmerged: <slug> <PR URL>,
// exit: swarm.sh merge --head <sha> <PR URL>`; when that file lists findings (FindingsOpen) the exit
// is `triage .swarm/reviews/<slug>.md, then swarm.sh merge --head <sha> <PR URL> once every finding
// is declined`. Unless the threads file says a read at that head found no open review-bot thread, the
// exit asks first that each open thread it names be fixed or answered and resolved, or, with no read
// at that head, that they be read (threadsStep), and its merge waits until none is open. There is no unmerged: line for a PR a review item's merge: line names, or one a ps
// line of a swarm.sh merge names, or one whose base is closed to merges (Closed), whose mergeable state
// may be UNKNOWN: the line comes back once Closed no longer holds it. The items and ps are read once, at the first PR due a line. A ps
// read that fails keeps the PR's unmerged: line from LEAD_SEEN: a list not read says nothing about a
// running merge.
//
// As in the bash, a LEAD_PRS or LEAD_SEEN the store cannot read reads as empty.
func PRLines(in PRLinesInput) []string {
	prs, err := in.Store.ReadFile(in.PRs)
	if err != nil || len(prs) == 0 {
		return nil
	}
	p := &prsPoll{in: in, base: prsBases(string(prs))}
	if seen, err := in.Store.ReadFile(in.Seen); err == nil {
		p.seen = prsLines(string(seen))
	}
	stuck := " " + strings.Join(in.Stuck, " ") + " "
	var out []string
	for _, row := range StoryPRRows(in.Stories, string(prs), in.Kinds) {
		f := prsPad(prsFields(row), 7)
		slug, url, head, mg, ck, opened, kept := f[0], f[1], f[2], f[3], f[4], f[5], f[6] // outcome-scan: ok StoryPRRows' checks field, not events.tsv's
		if url == prsLost {
			out = append(out, p.seenOf(slug)...)
			continue
		}
		if mg == prsUnknown {
			keep := []string{prsConflict + " " + slug + " " + url + ","}
			if !p.closed(slug, url) {
				keep = append(keep, prsUnmerged+" "+slug+" "+url+",")
			}
			out = append(out, p.seenWith(keep...)...)
			continue
		}
		// A PR the stuck: lines named this poll has its stuck: line in place of this one.
		if mg == prsConflicting && !strings.Contains(stuck, " "+url+" ") {
			if slices.Contains(in.Unsettled, url) {
				out = append(out, p.seenWith(prsConflict+" "+slug+" "+url+",")...)
			} else {
				out = append(out, prsConflict+" "+slug+" "+url+", exit: tell its builder to merge the base in")
			}
		}
		if mg != prsMergeable || ck != prsGreen || kept != "0" {
			continue
		}
		if line, ok := p.unmerged(slug, url, head, opened); ok {
			out = append(out, line...)
		}
	}
	return out
}

// unmerged is the unmerged: line, or the line LEAD_SEEN keeps, for a MERGEABLE green PR not kept, and
// whether it gives any.
func (p *prsPoll) unmerged(slug, url, head, opened string) ([]string, bool) {
	if !p.in.ReviewPass(slug, head) {
		return nil, false
	}
	file := p.in.Project + "/" + prsReviews + slug + ".md"
	info, err := p.in.Store.Stat(file)
	if err != nil {
		return nil, false
	}
	age := float64(p.in.Now - info.ModTime().Unix())
	if o := float64(p.in.Now) - prsPerlNumber(opened); o < age {
		age = o
	}
	if math.Trunc(age/prsMinute) < float64(p.in.QueueMinutes) {
		return nil, false
	}
	if p.closed(slug, url) {
		return nil, false
	}
	// The reads below are the poll's, made once and only for a line that is due.
	if !p.read {
		p.read = true
		p.items = p.in.ReviewItems()
		ps, err := p.in.Runner.ProcessesWide(PRsPsColumns, PRsPsBound)
		p.ps, p.psOK = ps, err == nil
	}
	if prsNamesURL(p.items, url, func(f []string) bool { return len(f) > 1 && f[1] == prsItemMerge }, 3) {
		return nil, false
	}
	// A process list that could not be read may hide a merge of this PR: keep the line it had, and add none.
	if !p.psOK {
		return p.seenWith(prsUnmerged + " " + slug + " " + url + ","), true
	}
	if prsNamesURL(p.ps, url, nil, 0) {
		return nil, false
	}
	exit := "swarm.sh merge --head " + head + " " + url
	step := threadsStep(p.in.Store, p.in.Threads, url, head)
	switch {
	case FindingsOpen(p.in.Store, file) && step != "":
		exit = "triage " + prsReviews + slug + ".md, " + step + ", then " + exit + " once every finding is declined and " + threadsNoneOpen
	case FindingsOpen(p.in.Store, file):
		exit = "triage " + prsReviews + slug + ".md, then swarm.sh merge --head " + head + " " + url + " once every finding is declined"
	case step != "":
		exit = step + ", then " + exit + " once " + threadsNoneOpen
	}
	return []string{prsUnmerged + " " + slug + " " + url + ", exit: " + exit}, true
}

// prsNamesURL reports whether a line of text names url as one of its fields from the from-th (0 the
// first) on. With pick nil a line counts when it holds swarm.sh merge; otherwise when pick takes its
// fields.
func prsNamesURL(text, url string, pick func([]string) bool, from int) bool {
	for _, line := range prsLines(text) {
		f := prsFields(line)
		if pick == nil && !strings.Contains(line, prsMergeCmd) || pick != nil && !pick(f) {
			continue
		}
		for i := from; i < len(f); i++ {
			if f[i] == url {
				return true
			}
		}
	}
	return false
}

// seenOf is LEAD_SEEN's unmerged: and conflict: lines for slug, as awk picks them by field.
func (p *prsPoll) seenOf(slug string) []string {
	var out []string
	for _, line := range p.seen {
		f := prsPad(prsFields(line), 2)
		if (f[0] == prsUnmerged || f[0] == prsConflict) && f[1] == slug {
			out = append(out, line)
		}
	}
	return out
}

// seenWith is LEAD_SEEN's lines that hold any of subs, as grep -F picks them.
func (p *prsPoll) seenWith(subs ...string) []string {
	var out []string
	for _, line := range p.seen {
		for _, s := range subs {
			if strings.Contains(line, s) {
				out = append(out, line)
				break
			}
		}
	}
	return out
}

// prsRepo is a story's repo: as story_pr_rows reads it: quotes taken out, `.` when empty.
func prsRepo(r string) string {
	r = strings.NewReplacer(`"`, "", "'", "").Replace(r)
	if r == "" {
		return prsProjectRepo
	}
	return r
}

// prsLines splits text into its lines as awk and grep read them: by newline, a last line with no
// newline kept, and no line after a last newline.
func prsLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// prsFields splits a line into fields as awk's default field split does: by spaces and tabs.
func prsFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

// prsPad gives f with empty fields added up to n, as awk reads a field past a line's last.
func prsPad(f []string, n int) []string {
	for len(f) < n {
		f = append(f, "")
	}
	return f
}

// prsPerlNumber is s as perl reads a string as a number: its leading number, 0 for none.
func prsPerlNumber(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimLeft(prsNumber.FindString(s), " \t\n\r\f\v"), 64)
	if err != nil {
		return 0
	}
	return v
}
