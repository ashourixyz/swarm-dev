package leadagents

// unpushed.go is wait --lead's unpushed: line, from unpushed_lines in bin/lib/lifecycle.sh: a builder
// that sits on work it has not pushed after a clean codex round, as one sat on a slow local test run.
// The lead queue's _lead-queue entry (cmd/swarm/lead_queue.go) runs it in-process; the bash is gone.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The words the line and the events it reads are made of.
const (
	unpushedPrefix    = "unpushed: "
	unpushedEvent     = "codex-review"
	unpushedNoVerdict = "-" // a round with no verdict, never a clean one
	unpushedClean     = "0"
	unpushedNameMax   = 32 // bash's AGENT_NAME_MAX
	unpushedRef       = "refs/remotes/origin/story/"
	unpushedBranch    = "refs/heads/story/"
)

// unpushedStamp is the time column a codex-review line must have, as the bash's perl matches it.
var unpushedStamp = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$`)

// unpushedSlug is the slug= a codex-review line must name.
var unpushedSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// unpushedDigits is a findings= count, and a reflog time.
var unpushedDigits = regexp.MustCompile(`^[0-9]+$`)

// UnpushedRound is a story's last codex-review line in events.tsv: its slug, when it was logged in
// Unix seconds, and its findings count, "-" for a line that is no clean-or-not verdict.
type UnpushedRound struct {
	Slug     string
	At       int64
	Findings string
}

// UnpushedDeps is what UnpushedLines reads.
type UnpushedDeps struct {
	Store        iface.Store
	EventsLog    string // events.tsv
	LeadSeen     string // LEAD_SEEN: the queue wait --lead's last poll read
	Board        string // the board folder; a story is <Board>/stories/<slug>.md
	AgentsOK     bool   // LEAD_AGENTS_OK: the poll read herdr's agent list
	AgentKinds   string // AGENT_KINDS: the kinds an agent builds, space-separated
	QueueMinutes int64  // queue_minutes
	Now          int64  // the poll's time, in Unix seconds
	// Rounds is each story's last codex round: UnpushedRounds over EventsLog.
	Rounds func() []UnpushedRound
	// Fm is `fm <story> <key>`: the story's front-matter value, "" for none.
	Fm func(story, key string) string
	// Pane is `list_field <name> pane_id` over the poll's list: the agent's pane, "" for none.
	Pane func(name string) string
	// RepoDir is `repo_dir "$(fm <story> repo)"`: the clone the story builds in, an error when it has none.
	RepoDir func(story string) (string, error)
	// Worktree is worktree_for: the worktree of slug's build in the clone repo.
	Worktree func(repo, slug string) string
	// Git runs one git read, killing it once its Bound passes, as Repo.Run does.
	Git func(call iface.GitCall) (iface.GitResult, error)
}

// UnpushedLines gives an unpushed: line for each builder that sits on unpushed work:
//
//	unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: swarm.sh wait --idle <slug> && ...
//
// N is queue_minutes, never the minutes that passed, so the line reads the same on every poll and
// LEAD_SEEN wakes the lead once. A story gets the line when its last codex round (Rounds) is clean
// (findings 0) and queue_minutes or more old; it is on the board, ready or in review, of a kind an
// agent builds; its builder runs in a pane of the poll's herdr list under agent_name's form of the
// slug; and its worktree is there. Then origin's fetch refspec must map story/<slug> to
// refs/remotes/origin/story/<slug>, that ref must be missing or its reflog's newest entry older than
// the round, and the worktree must hold a change git status lists or commits no remote-tracking branch
// reaches. A git read that fails or is cut off, a reflog that gives no time, and a refspec that maps
// no such ref say nothing: the story keeps the line LEAD_SEEN has for it. A poll with no herdr list
// gives the unpushed: lines LEAD_SEEN has. With no events.tsv there is no line at all. The lines go
// in slug order.
func UnpushedLines(d UnpushedDeps) []string {
	if !d.Store.IsFile(d.EventsLog) {
		return nil
	}
	if !d.AgentsOK {
		var kept []string
		for _, l := range signLines(d.Store, d.LeadSeen) {
			if strings.HasPrefix(l, unpushedPrefix) {
				kept = append(kept, l)
			}
		}
		return kept
	}
	var lines []string
	for _, r := range d.Rounds() {
		if r.Findings != unpushedClean || d.Now-r.At < d.QueueMinutes*60 {
			continue
		}
		f := d.Board + "/stories/" + r.Slug + ".md"
		if !d.Store.IsFile(f) {
			continue
		}
		if st := d.Fm(f, "status"); st != "ready" && st != "review" {
			continue
		}
		if !unpushedAgentKind(d.AgentKinds, d.Fm(f, "kind")) || d.Pane(agentnames.Cut(r.Slug, unpushedNameMax)) == "" {
			continue
		}
		src, err := d.RepoDir(f)
		if err != nil {
			continue
		}
		wt := d.Worktree(src, r.Slug)
		if info, err := d.Store.Stat(wt); err != nil || !info.IsDir() {
			continue
		}
		line := unpushedPrefix + r.Slug + " (codex clean " + strconv.FormatInt(d.QueueMinutes, 10) +
			" min ago, nothing pushed), exit: swarm.sh wait --idle " + r.Slug + " && swarm.sh tell " + r.Slug +
			" nudge <file>, in the background"
		switch unpushedWorktree(d, wt, r) {
		case unpushedYes:
			lines = append(lines, line)
		case unpushedUnknown:
			lines = append(lines, unpushedSeen(d, line)...)
		}
	}
	return lines
}

// unpushedAnswer is what a builder's worktree says of its work.
type unpushedAnswer int

const (
	unpushedNo      unpushedAnswer = iota // pushed since the round, or nothing to push
	unpushedYes                           // work origin lacks, not pushed since the round
	unpushedUnknown                       // a read failed or cannot tell
)

// unpushedWorktree reads wt's git in the bash's order, stopping at the first read that answers.
func unpushedWorktree(d UnpushedDeps, wt string, r UnpushedRound) unpushedAnswer {
	ref := unpushedRef + r.Slug
	// A push moves ref only where origin's fetch refspec maps story/<slug> to it (a single-branch
	// clone's does not): with no such mapping, no ref says whether the work was pushed.
	specs, ok := unpushedGit(d, wt, "config", "--get-all", "remote.origin.fetch")
	if !ok || !unpushedMaps(specs, unpushedBranch+r.Slug, ref) {
		return unpushedUnknown
	}
	// for-each-ref prints nothing and succeeds for a ref that is not there.
	moved, ok := unpushedGit(d, wt, "for-each-ref", "--format=%(refname)", ref)
	if !ok {
		return unpushedUnknown
	}
	if moved != "" {
		// %gd with --date=unix reads `<ref>@{<epoch>}`: when the ref last moved.
		gd, _ := unpushedGit(d, wt, "reflog", "show", "--date=unix", "-1", "--format=%gd", ref, "--")
		if i := strings.LastIndex(gd, "@{"); i >= 0 {
			gd = gd[i+2:]
		}
		gd = strings.TrimSuffix(gd, "}")
		at, err := strconv.ParseInt(gd, 10, 64)
		if !unpushedDigits.MatchString(gd) || err != nil {
			return unpushedUnknown
		}
		if at >= r.At {
			return unpushedNo
		}
	}
	st, ok := unpushedGit(d, wt, "status", "--porcelain", "--untracked-files=normal")
	ahead := ""
	if ok {
		ahead, ok = unpushedGit(d, wt, "rev-list", "--count", "HEAD", "--not", "--remotes")
	}
	if !ok {
		return unpushedUnknown
	}
	if st == "" && ahead == "0" {
		return unpushedNo
	}
	return unpushedYes
}

// unpushedGit runs one git read in wt, with no optional locks and cut off after signStatusWait, and
// gives its output as $( ) does, its trailing newlines gone, and false for a read that could not
// start, failed or was cut off.
func unpushedGit(d UnpushedDeps, wt string, args ...string) (string, bool) {
	r, err := d.Git(iface.GitCall{Dir: wt, Env: []string{signNoLock}, Bound: signStatusWait, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// unpushedSeen is each line of LEAD_SEEN that is line whole, as grep -xF prints them.
func unpushedSeen(d UnpushedDeps, line string) []string {
	var kept []string
	for _, l := range signLines(d.Store, d.LeadSeen) {
		if l == line {
			kept = append(kept, l)
		}
	}
	return kept
}

// unpushedAgentKind is agent_kind: true for an empty kind (code) or one of kinds.
func unpushedAgentKind(kinds, kind string) bool {
	return kind == "" || slices.Contains(strings.Fields(kinds), kind)
}

// unpushedMaps is bash's REFSPEC_MAPS_AWK: whether the fetch refspecs, one a line, map the branch ref b to
// the ref r as git's fetch and push do. A spec src:dst (a leading + dropped) maps b when src is b and
// dst is r, or when src and dst each hold a *, the part of b the * covers put in dst's place. A ^src
// spec that matches b excludes it, whatever maps it.
func unpushedMaps(specs, b, r string) bool {
	maps, excluded := false, false
	for _, s := range strings.Split(specs, "\n") {
		s = strings.TrimPrefix(s, "+")
		if neg, ok := strings.CutPrefix(s, "^"); ok {
			if unpushedHit(neg, neg, b) == b {
				excluded = true
			}
			continue
		}
		if src, dst, ok := strings.Cut(s, ":"); ok && unpushedHit(src, dst, b) == r {
			maps = true
		}
	}
	return maps && !excluded
}

// unpushedHit is the awk's hit(): what src:dst maps b to, "" when it does not map it.
func unpushedHit(src, dst, b string) string {
	pre, suf, star := strings.Cut(src, "*")
	if !star {
		if src == b {
			return dst
		}
		return ""
	}
	if len(b) < len(pre)+len(suf) || !strings.HasPrefix(b, pre) || !strings.HasSuffix(b, suf) {
		return ""
	}
	mid := b[len(pre) : len(b)-len(suf)]
	if dpre, dsuf, ok := strings.Cut(dst, "*"); ok {
		return dpre + mid + dsuf
	}
	return ""
}

// UnpushedRounds is each story's last codex-review line in events.tsv, sorted by slug, as the bash's
// perl reads them: a line whose time column is no UTC stamp, whose tail names no slug of
// [a-z0-9-], or that has no tail is skipped. A line counts as a verdict only with codex=reviewed or
// fallback and a whole number for findings=; else its findings are "-". A stamp that is no real
// date or time (a 31st of February, a 60th second) stops the read there, as timegm dies and the
// perl's END prints what it had. None when events.tsv cannot be read.
func UnpushedRounds(store iface.Store, events string) []UnpushedRound {
	last := map[string]UnpushedRound{}
	for _, l := range signLines(store, events) {
		row := strings.Split(l, "\t")
		if len(row) < 2 || row[1] != unpushedEvent {
			continue
		}
		if !unpushedStamp.MatchString(row[0]) {
			continue
		}
		at, ok := unpushedTimegm(row[0])
		if !ok {
			break
		}
		// Fields is empty for a line with no tail, so its slug fails the check below.
		k := eventsoutcome.Fields(row)
		if !unpushedSlug.MatchString(k["slug"]) {
			continue
		}
		n := unpushedNoVerdict
		if (k["codex"] == "reviewed" || k["codex"] == "fallback") && unpushedDigits.MatchString(k["findings"]) {
			n = k["findings"]
		}
		last[k["slug"]] = UnpushedRound{Slug: k["slug"], At: at, Findings: n}
	}
	var rounds []UnpushedRound
	for _, r := range last {
		rounds = append(rounds, r)
	}
	slices.SortFunc(rounds, func(a, b UnpushedRound) int { return strings.Compare(a.Slug, b.Slug) })
	return rounds
}

// unpushedStampForm is the stamp's form, as time's layouts write it.
const unpushedStampForm = "2006-01-02T15:04:05Z"

// unpushedTimegm is timegm over a stamp unpushedStamp matched, false for one that is no real date or
// time (a 31st of February, a 60th second), which timegm refuses. The swarm writes each stamp with
// date -u, so a year before 1000, which timegm reads another way, does not come up.
func unpushedTimegm(stamp string) (int64, bool) {
	t, err := time.Parse(unpushedStampForm, stamp)
	if err != nil || t.Format(unpushedStampForm) != stamp {
		return 0, false
	}
	return t.Unix(), true
}
