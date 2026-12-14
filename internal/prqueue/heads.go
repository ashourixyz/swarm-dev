package prqueue

// The heads pass's reads, rule for rule from bin/lib/lifecycle.sh's heads_green, pr_head and
// held_heads: a PR's head as gh reads it (PRHead), whether every head of a story's PRs is green
// (HeadsGreen), and the heads of the PRs a protected hold names (HeldHeads). cmd/swarm/lead_heads.go's
// entries run them, and bash's copies are gone.

import (
	"context"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// HeadsGreen's codes, as heads_green returns them.
const (
	HeadsAllGreen = 0 // at least one PR, and every head green
	HeadsNotGreen = 1 // a head red or pending, a URL that is not a PR, or no PR at all
	HeadsUnread   = 2 // none red, but gh or ci_gate could not read one
)

// The gh read pr_head makes: `gh pr view <n> --repo <owner/repo> --json <fields> --jq <filter>`.
const (
	headsPRFields = "headRefOid,state,baseRefName,changedFiles"
	headsPRFilter = `[.headRefOid, .state, .baseRefName, (.changedFiles | tostring)] | join(" ")`
)

const (
	// headsMerged is the state a merged PR reads as, which gets a G line in the merges file.
	headsMerged = "MERGED"
	// headsGTag starts the merges file's line for a PR a heads pass read as merged.
	headsGTag = "G"
	// headsGTime is the G line's time, as `date -u +%Y-%m-%dT%H:%M:%SZ` prints it.
	headsGTime = "2006-01-02T15:04:05Z"
	// headsNewSuffix names the file each green head goes to, beside the green file, when HeadsDeps has
	// no New: _heads-green's green.new. Heads' own file for them starts with it too.
	headsNewSuffix = ".new"
	// headsTmpSuffix starts the name of the temp file each of the lead's files is written through
	// (reviewReplace), before the random part the store adds.
	headsTmpSuffix = ".tmp"
	// headsGateMode is ci_gate's mode for one head: `head <owner/repo> <sha> <base> <pr> <changed>`.
	headsGateMode = "head"
	// headsGateError is ci_gate's exit for a run that ended in error, such as a gh read that failed.
	headsGateError = 3
	// headsMinWait is within's floor: a wait under a second is a second.
	headsMinWait = time.Second
	// headsSep splits a head line's fields, as bash's read splits them.
	headsSep = " \t"
)

var (
	// headsPRURL is a PR's URL: its owner/repo, then its number.
	headsPRURL = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$`)
	// headsSHA is a head ci_gate can judge.
	headsSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// headsBase and headsCount are the base branch and changed file count ci_gate head takes.
	headsBase  = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	headsCount = regexp.MustCompile(`^[0-9]+$`)
)

// HeadsDeps is what the heads pass's reads work through.
type HeadsDeps struct {
	Host iface.CodeHost
	// Store is the store the files are read and written through. It makes each temp file the pass
	// writes through (CreateTemp), so two passes at once never share one.
	Store iface.StampStore
	// Now is the real clock, which the wiring passes as clock.Real, as bash's date reads it: the G
	// line's time, and the held file's epoch.
	Now func() time.Time
	// Wait is how long one gh read, or one ci_gate head with all its reads, may take: LEAD_PRS_WAIT,
	// whose one default bash keeps. Under a second counts as a second, as within has it.
	Wait time.Duration
	// Merges, Green and Held are the lead's files: LEAD_MERGES, LEAD_GREEN and LEAD_HELD.
	Merges, Green, Held string
	// New is the file each green head goes to. Empty is the green file's .new, which _heads-green
	// appends to; Heads sets a temp file of its own.
	New string
	// Fresh runs ci_gate on every head, the green file's too: LEAD_FRESH.
	Fresh bool
	// Gate is the rest of ci_gate's Deps (Getenv, Now, Sleep, Pid, StopContext, IgnoreStops), as the
	// _ci-gate entry fills them. Its Host, Store, Stdout and Stderr are not used: each ci_gate head
	// runs on Host under the pass's wait, on Store, with its output dropped, as bash drops it.
	Gate merge.Deps
}

// HeadsResult is heads_green's answer.
type HeadsResult struct {
	// Code is HeadsAllGreen, HeadsNotGreen or HeadsUnread.
	Code int
	// Cached says a head was taken from the green file without ci_gate: LEAD_CACHED.
	Cached bool
	// Red is "<PR URL> <head>" for the red or pending head the pass stopped at, else empty: LEAD_RED.
	Red string
}

// HeadsKnownHead is one PR whose head this pass has read: its URL, and its line as PRHead gave it.
type HeadsKnownHead struct{ URL, Line string }

// HeadsKnown is the heads this pass has read already, in the order it read them: LEAD_KNOWN.
type HeadsKnown []HeadsKnownHead

// line is url's line, from the first entry that names it, and false when none does.
func (k HeadsKnown) line(url string) (string, bool) {
	for _, h := range k {
		if h.URL == url {
			return h.Line, true
		}
	}
	return "", false
}

// PRHead is pr_head: "<head SHA> <base branch> <changed file count>", the PR's as gh reads them, for
// HeadsGreen's ci_gate head. Each field gh did not give is left out, so the line can be shorter, or
// empty. The read runs within d.Wait: a hung gh must not stall the poll, and what it printed before
// the cut is all it gave. The same read gives the PR's state: one that reads MERGED gets a
// `G <time> <PR URL>` line in d.Merges, which covers a merge made on GitHub, with no merge event. A
// URL that is not a PR's reads nothing, and false says PRHead printed no line.
func PRHead(d HeadsDeps, url string) (string, bool) {
	m := headsPRURL.FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), headsWait(d.Wait))
	defer cancel()
	res := d.Host.Run(ctx, "pr", "view", m[2], "--repo", m[1], "--json", headsPRFields, "--jq", headsPRFilter)
	// bash's $( ) drops NUL bytes, and its read takes the first line.
	f := headsFields(strings.ReplaceAll(string(res.Stdout), "\x00", ""), 4)
	head, state, base, changed := f[0], f[1], f[2], f[3]
	if state == headsMerged {
		headsAppend(d.Store, d.Merges, headsGTag+"\t"+d.Now().UTC().Format(headsGTime)+"\t"+url)
	}
	line := head
	if base != "" {
		line += " " + base
	}
	if changed != "" {
		line += " " + changed
	}
	return line, true
}

// HeadsGreen is heads_green: HeadsAllGreen when there is at least one PR in urls and every one's head
// is green, HeadsNotGreen when one is not or a URL is not a PR, HeadsUnread when none is red but gh or
// ci_gate could not read one. A head known holds is taken from it, with its base and count, and not
// read again; any other is read by PRHead. ci_gate head is skipped for a head the green file holds,
// setting Cached, unless d.Fresh is set; each green head goes to d.New (headsNew).
// ci_gate head gets the PR's base, number and changed file count, as wait-pr passes them, so a
// workflow its pull_request runs with no run on the head yet is pending, not green; a PR whose base or
// count gh did not give is unread. ci_gate head runs within d.Wait, all its gh reads together, so a
// read that hangs cannot stall the poll; one cut short there is unread, never red, as is one whose
// read failed (ci_gate's 3). A red or pending head is read again each time: a re-run can turn it
// green with no new SHA. Red names the head it stopped at.
func HeadsGreen(d HeadsDeps, urls []string, known HeadsKnown) HeadsResult {
	r := HeadsResult{Code: HeadsAllGreen}
	if len(urls) == 0 {
		r.Code = HeadsNotGreen
		return r
	}
	for _, url := range urls {
		m := headsPRURL.FindStringSubmatch(url)
		if m == nil {
			r.Code = HeadsNotGreen
			return r
		}
		line, ok := known.line(url)
		if !ok {
			line, _ = PRHead(d, url)
		}
		f := headsFields(line, 3)
		head, base, changed := f[0], f[1], f[2]
		if !headsSHA.MatchString(head) {
			r.Code = HeadsUnread
			continue
		}
		if !d.Fresh && headsHasLine(d.Store, d.Green, url+" "+head) {
			r.Cached = true
		} else {
			if !headsBase.MatchString(base) || !headsCount.MatchString(changed) {
				r.Code = HeadsUnread
				continue
			}
			code, cut := headsGate(d, m[1], head, base, m[2], changed)
			switch {
			case cut || code == headsGateError:
				r.Code = HeadsUnread
				continue
			case code != 0:
				r.Code, r.Red = HeadsNotGreen, url+" "+head
				return r
			}
		}
		headsAppend(d.Store, headsNew(d), url+" "+head)
	}
	return r
}

// headsNew is the file d's green heads go to: d.New, or the green file's .new when d has none.
func headsNew(d HeadsDeps) string {
	if d.New != "" {
		return d.New
	}
	return d.Green + headsNewSuffix
}

// HeldHeads is held_heads, the heads pass's first read: the head of each PR in urls (the PRs a
// protected hold names, story PR or not) to d.Held as `<PR URL> <head> <epoch>`, which the protected
// holds weigh a hold against, and to the known heads it returns with their base and changed file count
// (PRHead), so HeadsGreen reads none of them twice. <epoch> is the second the pass began, before any
// read, so a read it stamps later than a hold came after that hold. A PR whose head cannot be read is
// left out: its hold stands. The file is written through a temp file of this call's own beside it
// (reviewReplace), so a pass that overlaps another never renames the other's; the error is that
// write's, or the rename's, and bash ignores it.
func HeldHeads(d HeadsDeps, urls []string) (HeadsKnown, error) {
	at := strconv.FormatInt(d.Now().Unix(), 10)
	var known HeadsKnown
	var held strings.Builder
	for _, u := range urls {
		h, _ := PRHead(d, u)
		head, _, _ := strings.Cut(h, " ")
		if !headsSHA.MatchString(head) {
			continue
		}
		known = append(known, HeadsKnownHead{URL: u, Line: h})
		held.WriteString(u + " " + head + " " + at + "\n")
	}
	return known, reviewReplace(d.Store, d.Held, held.String())
}

// headsGate runs ci_gate head in-process for one head, within d.Wait: its exit, and true when the wait
// ran out, which makes the run's answer no answer, as within's cut is. bash's within kills the whole
// run at the deadline. In-process, every gh read runs under the wait (headsBoundHost), and a wait on
// another reader's poll cache lock ends there too (headsBoundStore), so the run returns soon after.
func headsGate(d HeadsDeps, repo, head, base, n, changed string) (int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), headsWait(d.Wait))
	defer cancel()
	g := d.Gate
	g.Host, g.Store = headsBoundHost{host: d.Host, ctx: ctx}, headsBoundStore{Store: d.Store, ctx: ctx}
	g.Stdout, g.Stderr = io.Discard, io.Discard
	if sleep := g.Sleep; sleep != nil {
		g.Sleep = func(t time.Duration) {
			if ctx.Err() == nil {
				sleep(t)
			}
		}
	}
	code := merge.CIGate(g, []string{headsGateMode, repo, head, base, n, changed})
	return code, ctx.Err() != nil
}

// headsBoundHost runs each gh call under one context, the pass's wait for a ci_gate head, so all its
// reads together are bounded. ci_gate's head mode passes a context with no deadline, which this one
// stands in for.
type headsBoundHost struct {
	host iface.CodeHost
	ctx  context.Context
}

// Run runs gh with args on the host, under h's context.
func (h headsBoundHost) Run(_ context.Context, args ...string) iface.GhResult {
	return h.host.Run(h.ctx, args...)
}

// headsBoundStore is the store a ci_gate head runs on: once the pass's wait has run out, it makes no
// new file only where none is. The poll cache takes its locks that way, and a reader that waits on
// another's lock loops until the cache's max age passes on the real clock, which no context reaches.
// A lock it cannot make ends that wait: it reads for itself, and that gh read is cut short at once.
type headsBoundStore struct {
	iface.Store
	ctx context.Context
}

// CreateExclusive makes path holding data, as the store does, while the wait lasts; after it, it
// fails with the context's error, which is not fs.ErrExist.
func (s headsBoundStore) CreateExclusive(path string, data []byte) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	return s.Store.CreateExclusive(path, data)
}

// headsWait is w with within's floor of a second.
func headsWait(w time.Duration) time.Duration {
	return max(w, headsMinWait)
}

// headsFields is what bash's `read -r` gives n names from s with the default IFS: s's first line, its
// leading blanks dropped, split at runs of spaces and tabs, the last name taking the rest of the line
// without its trailing blanks. A name past the line's fields is empty.
func headsFields(s string, n int) []string {
	s, _, _ = strings.Cut(s, "\n")
	out := make([]string, n)
	for i := range out {
		s = strings.TrimLeft(s, headsSep)
		if i == n-1 {
			out[i] = strings.TrimRight(s, headsSep)
			break
		}
		j := strings.IndexAny(s, headsSep)
		if j < 0 {
			out[i], s = s, ""
			continue
		}
		out[i], s = s[:j], s[j:]
	}
	return out
}

// headsHasLine reports whether file holds line as one whole line, as grep -qxF does: false for a file
// it cannot read.
func headsHasLine(st iface.Store, file, line string) bool {
	data, err := st.ReadFile(file)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(data), "\n") {
		if l == line {
			return true
		}
	}
	return false
}

// headsAppend adds line to file, as bash's `>> file` does: it makes no folder, so with file's folder
// missing nothing is written. A write that fails is dropped, as bash drops it.
func headsAppend(st iface.Store, file, line string) {
	if fi, err := st.Stat(path.Dir(file)); err != nil || !fi.IsDir() {
		return
	}
	_ = st.AppendLine(file, line)
}
