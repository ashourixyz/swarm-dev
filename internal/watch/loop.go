package watch

// watch's poll loop, bin/lib/merge.sh's watch_prs rule for rule, which the binary's watch entry
// (cmd/swarm/watch.go) runs. The rules other stories own come in as functions: the
// red scan, the queued line, the merged read, a story's epic, the epic's work left and repos, a repo's
// resolve and the waiting agents.

import (
	"context"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// loopSay starts each line the loop says on stderr.
const loopSay = "swarm: watch: "

// loopWaitingKind starts watch-seen's record of an agent that waits; loopWaitingLine starts the line
// that says the agents waiting now.
const (
	loopWaitingKind = "waiting "
	loopWaitingLine = "agent(s) waiting: "
)

// The pr-opened events line: its command, outcome and url= field, as record_event writes it.
const (
	loopOpenedEvent   = "pr-opened"
	loopOpenedOutcome = "ok"
	loopOpenedURL     = "url=" + mergedPullPrefix + "%s/pull/%d"
)

// loopPauseDigits is how many decimals a scaled pause is written with, as scaled's printf "%.3f".
const loopPauseDigits = 3

// LoopReads is what a watch's poll reads GitHub through: Reads, or a test's fake.
type LoopReads interface {
	GraphQL(ctx context.Context, repo string, bound time.Duration) (GraphQLList, error)
	REST(repo string) ([]Row, error)
	EpicList(repo string) ([]Row, error)
	CheckRuns(repo, sha string) (Runs, error)
	Mergeable(repo string, n int) (string, bool)
}

// Loop is one watch, as watch_prs runs it once watch_scope and watch_repos have set it up.
type Loop struct {
	Repos []string // WATCH_REPOS: the owner/names it polls, each once
	Names []string // WATCH_NAMES: the repos as the board names them, epic-done's resolved names at the start
	// Heads is WATCH_HEADS' words: "-" first for a watch with --epic or --backlog, then each of its
	// story/<slug> branches; empty for the lead's bare watch, which watches every story/* PR.
	Heads []string
	// Rescope is the Heads read again, from the board's files: asked at the start of each poll, so a story
	// filed mid-run is watched from that poll and a story removed no longer is. Nil keeps Heads as given.
	Rescope func() []string
	Scope   string // the epic's slug, or - for the backlog: merged records are keyed by it
	Epic    string // the epic of a `watch --epic` given no repos, which may say epic-done; "" otherwise
	Poll    int    // WATCH_POLL, in seconds: a GraphQL read's bound, and the pause before it is scaled
	// Until is WATCH_UNTIL's epoch second, nil when unset: the first poll past it ends the watch with
	// no line, and no pause runs past it.
	Until *int64
	Seen  string // watch-seen's path
	// Rule is Head's rule with AgentKinds, StallSecs, Kind, Reviews and BaseMerged set; the loop sets
	// Scoped from Heads, and the reads, for each PR.
	Rule HeadRule
	// Home is the repo a story is built in (its repo:, resolved) for the ladder's red scan, false when
	// it cannot be resolved; nil when the watch runs no ladder (escalate_ladder unset). It is asked
	// once per head, at the start.
	Home func(slug string) (string, bool)
	// Red is the red scan of a story's head in its own repo (_ci-red-scan): true when it said a step-up.
	Red func(repo, sha, slug string) bool
	// Queued is queued_line: the PR's queued: or not checked: line, or "".
	Queued func(repo string, n int, sha, branch string) string
	// MergedState is the merged read of a PR Merged asks for: merged, open or closed, false on a failure.
	MergedState func(repo string, n int) (string, bool)
	// StoryEpic is the epic: of a story's file, "" when it has none or there is no file.
	StoryEpic func(slug string) string
	// WorkLeft is agent_work_left: the epic still has work an agent does.
	WorkLeft func(epic string) bool
	// EpicNames is epic_repo_names: the repos the epic's stories name, as the board names them.
	EpicNames func(epic string) ([]string, error)
	// Resolve is repo_slug: a repo name's owner/name, the error its reason.
	Resolve func(name string) (string, error)
	// BaseRefusals is events.tsv's stories whose last merge was refused for a red base (BaseRefusals), read
	// once for each repo a poll lists PRs of; nil says no base-green line. The three after it are asked only
	// for such a story: BaseShut is merge's own rule, why no story PR may merge into the repo's base now, ""
	// when one may; StoryPRs the story's prs: URLs; and ReviewPassed whether its review is a pass on a head.
	BaseRefusals func() map[string]BaseRefusal
	BaseShut     func(repo, base string) string
	StoryPRs     func(slug string) []string
	ReviewPassed func(slug, sha string) bool
	// Waiting is the agents of this project waiting now, "<name> (<why>)" each, false when a read
	// failed; nil when HERDR_ENV is not 1.
	Waiting func(ctx context.Context) ([]string, bool)
	Reads   LoopReads
	Rate    *ghrate.Loop // the budget file's reads, with what they have said
	Store   iface.Store
	Events  *events.Appender
	// Sleep is AgentRunner.Sleep: a pause of arg seconds, cut when ctx ends.
	Sleep  func(ctx context.Context, arg string) error
	Now    func() time.Time
	Stdout io.Writer
	Stderr io.Writer
}

// loopState is what a watch keeps from one poll to the next, and what one poll has found.
type loopState struct {
	homes    map[string]string // the ladder's story homes: slug to owner/name
	homed    map[string]bool   // the slugs whose home was asked, once each
	gqlSaid  map[string]bool   // the repos whose failed GraphQL read is said, until one succeeds
	unlisted map[string]bool   // the repos whose failed list is said, until one succeeds
	unread   map[string]bool   // the PRs (<repo>#<n>) whose failed check-runs read is said, likewise
	shut     map[string]string // why each <repo> <base> that PRs wait on takes no merge, as last said
	epic     epicState

	warned   bool // a mergeable read failed this poll, said once
	listed   bool // every repo's list was read this poll
	epicOpen bool // a PR of the epic is open
	gql      bool // the poll spent GraphQL points
	rest     bool // the poll made a REST read
}

// Run polls until a PR or an agent needs the lead, saying which on Stdout, and returns nil; or until
// the first poll past Until, with no line; or until ctx ends, between reads or during the pause, when
// it returns ctx's error and writes nothing more to watch-seen. A pause that cannot sleep, or a scale
// that fails bin/swarm.sh's check, ends it with that error.
func (l *Loop) Run(ctx context.Context) error {
	s := l.loopStart()
	for {
		if done, err := l.loopPoll(ctx, s); done || err != nil {
			return err
		}
		if done, err := l.loopPause(ctx, s); done || err != nil {
			return err
		}
	}
}

// loopStart resolves the ladder's homes, once, and makes watch-seen's folder where there is none.
func (l *Loop) loopStart() *loopState {
	s := &loopState{homes: map[string]string{}, homed: map[string]bool{}, gqlSaid: map[string]bool{}, unlisted: map[string]bool{}, unread: map[string]bool{}, shut: map[string]string{},
		epic: epicState{known: map[string]bool{}, said: map[string]bool{}}}
	for _, name := range l.Names {
		s.epic.known[name] = true
	}
	l.loopHomes(s)
	// bash's touch is left out: every read of watch-seen takes a missing file as empty, and its first
	// record makes it.
	_ = l.Store.MkdirAll(path.Dir(l.Seen))
	return s
}

// loopHomes asks the ladder's home of each head not asked yet.
func (l *Loop) loopHomes(s *loopState) {
	if l.Home == nil || !l.loopScoped() {
		return
	}
	for _, h := range l.Heads[1:] {
		slug := strings.TrimPrefix(h, mergedBranchPrefix)
		if s.homed[slug] {
			continue
		}
		s.homed[slug] = true
		if home, ok := l.Home(slug); ok {
			s.homes[slug] = home
		}
	}
}

// loopScoped is a watch with --epic or --backlog: one with heads.
func (l *Loop) loopScoped() bool { return len(l.Heads) > 0 }

// loopPoll is one poll: each repo's list, rows and base-green line, then the waiting agents, then epic-done. It is done
// when it said a line or a red scan stepped up.
func (l *Loop) loopPoll(ctx context.Context, s *loopState) (bool, error) {
	s.warned, s.listed, s.epicOpen, s.gql, s.rest = false, true, false, false, false
	if l.Rescope != nil {
		l.Heads = l.Rescope()
		l.loopHomes(s)
	}
	for _, repo := range l.Repos {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		rows, ok, err := l.loopList(ctx, s, repo)
		if err != nil {
			return true, err
		}
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return true, err
		}
		if done, err := l.loopMerged(ctx, s, repo, rows); done || err != nil {
			return true, err
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return true, err
			}
			if done, err := l.loopRow(ctx, s, repo, row); done || err != nil {
				return true, err
			}
		}
		if done, err := l.baseGreen(ctx, s, repo, rows); done || err != nil {
			return true, err
		}
	}
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if done, err := l.loopWaiting(ctx); done || err != nil {
		return true, err
	}
	if l.Epic != "" && s.listed && !s.epicOpen && !l.WorkLeft(l.Epic) && l.epicUnlisted(ctx, s) {
		l.loopPrint("epic-done: " + l.Epic + " has no agent work left")
		return true, nil
	}
	return false, ctx.Err()
}

// loopList is pr_poll_graphql open and its fallback: repo's GraphQL list when gh_api's rule gives it, its
// budget kept, else the REST list. A failed GraphQL read is said once until one succeeds, and a failed
// list likewise, until either list succeeds; the poll then has no list for the repo (false). The
// error is ctx's.
func (l *Loop) loopList(ctx context.Context, s *loopState, repo string) ([]Row, bool, error) {
	rows, ok, err := l.loopRead(ctx, s, repo)
	if ok {
		delete(s.unlisted, repo)
	}
	return rows, ok, err
}

// loopRead is loopList's reads.
func (l *Loop) loopRead(ctx context.Context, s *loopState, repo string) ([]Row, bool, error) {
	if l.Rate.GraphQLDue() {
		list, err := l.Reads.GraphQL(ctx, repo, time.Duration(l.Poll)*time.Second)
		if err != nil {
			return nil, false, err
		}
		if len(list.Budget) == 3 {
			l.Rate.File.KeepGraphQL(list.Budget[0], list.Budget[1], list.Budget[2])
		}
		if list.Why == "" {
			delete(s.gqlSaid, repo)
			s.gql = true
			return list.Rows, true, nil
		}
		// A reply past one page spent points all the same.
		s.gql = s.gql || list.Budget != nil
		if !s.gqlSaid[repo] {
			s.gqlSaid[repo] = true
			l.loopWarn("the GraphQL read of %s failed (%s), so polls read it by REST until one succeeds", repo, list.Why)
		}
	}
	s.rest = true
	rows, err := l.Reads.REST(repo)
	if err != nil {
		s.listed = false
		if !s.unlisted[repo] {
			s.unlisted[repo] = true
			l.loopWarn("gh cannot list %s's open PRs: %s", repo, err)
		}
		return nil, false, nil
	}
	return rows, true, nil
}

// loopMerged is watch_merged for a scoped watch: Merged over repo's rows, its records added, and done
// when it said a merged line. A read it made counts toward the pause as a REST read. Once ctx ends it
// reads no more PRs, and ends with ctx's error, nothing written.
func (l *Loop) loopMerged(ctx context.Context, s *loopState, repo string, rows []Row) (bool, error) {
	if !l.loopScoped() {
		return false, nil
	}
	merges := make([]MergeRow, 0, len(rows))
	for _, r := range rows {
		merges = append(merges, MergeRow{Number: r.Number, Branch: r.Branch})
	}
	read := false
	lines, add := Merged(MergeWatch{Repo: repo, Scope: l.Scope, Heads: l.Heads}, merges, l.loopSeen(),
		func(n int) (string, bool) {
			if ctx.Err() != nil {
				return "", false
			}
			read = true
			return l.MergedState(repo, n)
		})
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if !l.loopAdd(add) {
		return false, nil
	}
	s.rest = s.rest || read
	for _, line := range lines {
		l.loopPrint(line)
	}
	return len(lines) > 0, nil
}

// loopRow judges one row in watch_prs' order: whether it is the epic's open PR, whether it is one of
// the watch's heads, then Head's rules (opened, conflict, the red scan, done and queued, check runs,
// finished, stall). It says Head's line, adds its records and logs an opened line's pr-opened event,
// and is done when Head returns. A ctx that ended during Head's reads ends it with ctx's error, and
// nothing written.
func (l *Loop) loopRow(ctx context.Context, s *loopState, repo string, row Row) (bool, error) {
	if l.Epic != "" && l.epicPR(row.Branch) {
		s.epicOpen = true
	}
	if l.loopScoped() && !slices.Contains(l.Heads, row.Branch) {
		return false, nil
	}
	res := Head(l.loopRule(ctx, s, repo, row), HeadPR{Repo: repo, Number: row.Number, Sha: row.Head, Branch: row.Branch, Age: int(row.Age)}, l.loopSeen())
	if err := ctx.Err(); err != nil {
		return true, err
	}
	l.loopAdd(res.Add)
	if res.Line != "" {
		l.loopPrint(res.Line)
	}
	if res.Opened {
		_ = l.Events.Append(l.Now(), loopOpenedEvent, strings.TrimPrefix(row.Branch, mergedBranchPrefix), loopOpenedOutcome,
			fmt.Sprintf(loopOpenedURL, repo, row.Number))
	}
	return res.Return, nil
}

// loopRule is Head's rule for one row: its mergeable state and check runs from the row when the
// GraphQL list gave them, else read by REST; the queued line; and the ladder for a story whose home is
// repo, on a head no base merge made. Once ctx ends, each reads and scans nothing: the mergeable state
// is Unknown, the check runs unread, and there is no queued line and no step-up.
func (l *Loop) loopRule(ctx context.Context, s *loopState, repo string, row Row) HeadRule {
	r := l.Rule
	r.Scoped = l.loopScoped()
	key := repo + "#" + strconv.Itoa(row.Number)
	r.Mergeable = func() string {
		if ctx.Err() != nil {
			return Unknown
		}
		if slices.Contains([]string{Mergeable, Conflicting, Unknown}, row.Mergeable) {
			return row.Mergeable
		}
		if m, ok := l.Reads.Mergeable(repo, row.Number); ok {
			return m
		}
		if !s.warned {
			l.loopWarn("gh cannot read %s #%d's mergeable state; reading it as UNKNOWN this poll", repo, row.Number)
		}
		s.warned = true
		return Unknown
	}
	r.Runs = func() (int, int, bool) {
		if ctx.Err() != nil {
			return 0, 0, false
		}
		total, unrun := row.Runs, row.Unrun
		if !row.Counted {
			s.rest = true
			runs, err := l.Reads.CheckRuns(repo, row.Head)
			if err != nil {
				if !s.unread[key] {
					s.unread[key] = true
					l.loopWarn("gh cannot read %s #%d's check runs (%s); counting them as unknown until a read succeeds", repo, row.Number, err)
				}
				return 0, 0, false
			}
			total, unrun = runs.Total, runs.Unrun
		}
		delete(s.unread, key)
		return total, unrun, true
	}
	r.Queued = func() string {
		if ctx.Err() != nil {
			return ""
		}
		return l.Queued(repo, row.Number, row.Head, row.Branch)
	}
	r.Ladder = nil
	slug := strings.TrimPrefix(row.Branch, mergedBranchPrefix)
	if home, ok := s.homes[slug]; ok && home == repo {
		r.Ladder = func() bool { return ctx.Err() == nil && !r.BaseMerged(slug, row.Head) && l.Red(repo, row.Head, slug) }
	}
	return r
}

// loopWaiting is the waiting agents' check, under HERDR_ENV=1: watch-seen's waiting records become
// the agents waiting now, rewritten whole when they change, so an agent that stopped waiting is said
// again when it next waits; and done, said, when an agent waits that watch-seen did not hold. A read
// that failed changes nothing; a ctx that ended during it ends the watch with its error.
func (l *Loop) loopWaiting(ctx context.Context) (bool, error) {
	if l.Waiting == nil {
		return false, nil
	}
	now, ok := l.Waiting(ctx)
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if !ok {
		return false, nil
	}
	seen := l.loopSeen()
	news := false
	for _, e := range now {
		news = news || !slices.Contains(seen, loopWaitingKind+e)
	}
	var kept, was []string
	for _, line := range seen {
		if w, ok := strings.CutPrefix(line, loopWaitingKind); ok {
			was = append(was, w)
			continue
		}
		kept = append(kept, line)
	}
	if !slices.Equal(loopSorted(was), loopSorted(now)) {
		for _, e := range now {
			kept = append(kept, loopWaitingKind+e)
		}
		text := strings.Join(kept, "\n")
		if len(kept) > 0 {
			text += "\n"
		}
		if err := l.Store.WriteAtomic(l.Seen, []byte(text)); err != nil {
			l.loopWarn("%s", err)
		}
	}
	if news {
		l.loopPrint(loopWaitingLine + strings.Join(now, ", "))
	}
	return news, nil
}

// loopSorted is a sorted copy of s.
func loopSorted(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

// loopPause is the pause after a poll: the budget's wait for its reset, unscaled, else Poll times the
// back-off's intervals, scaled and written as scaled writes it. The budget judged is the one the poll
// spent: GraphQL's, REST's or both. Under Until, the first poll past it is done, and a pause that
// would run past it sleeps only what is left. The error is ctx's when it ended, or the sleep's.
func (l *Loop) loopPause(ctx context.Context, s *loopState) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	via := ghrate.ViaREST
	switch {
	case s.gql && s.rest:
		via = ghrate.ViaBoth
	case s.gql:
		via = ghrate.ViaGraphQL
	}
	times, wait := l.Rate.Backoff(via)
	arg := strconv.FormatInt(wait, 10)
	if l.Until != nil {
		left := *l.Until - l.Now().Unix()
		if left <= 0 {
			return true, nil
		}
		if wait > left || (wait <= 0 && int64(l.Poll*times) > left) {
			wait, arg = left, strconv.FormatInt(left, 10)
		}
	}
	if wait <= 0 {
		d, err := clock.Scaled(float64(l.Poll * times))
		if err != nil {
			return true, err
		}
		arg = strconv.FormatFloat(d.Seconds(), 'f', loopPauseDigits, 64)
	}
	if err := l.Sleep(ctx, arg); err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		return true, err
	}
	return false, nil
}

// loopSeen is watch-seen's lines, none when it is empty or cannot be read.
func (l *Loop) loopSeen() []string {
	data, err := l.Store.ReadFile(l.Seen)
	text := strings.TrimSuffix(string(data), "\n")
	if err != nil || text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// loopAdd appends records to watch-seen, saying a write that failed; false then.
func (l *Loop) loopAdd(add []string) bool {
	if len(add) == 0 {
		return true
	}
	if err := l.Store.AppendLines(l.Seen, add); err != nil {
		l.loopWarn("%s", err)
		return false
	}
	return true
}

// loopPrint says a line on Stdout.
func (l *Loop) loopPrint(line string) { _, _ = fmt.Fprintln(l.Stdout, line) }

// loopWarn says a line on Stderr, after loopSay.
func (l *Loop) loopWarn(format string, args ...any) {
	_, _ = fmt.Fprintf(l.Stderr, loopSay+format+"\n", args...)
}
