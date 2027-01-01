package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductor"
	"github.com/redscaresu/swarm-dev/internal/ghrest"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stalls"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// stallsUsage is stalls' usage line.
const stallsUsage = "usage: swarm.sh stalls [--ready]"

// readyFlag is stalls' one option: list the PRs that passed review and wait only on a merge.
const readyFlag = "--ready"

// The bounds of stalls' reads. Each read has its own; nothing bounds the run as a whole.
const (
	stallsGitBound   = 5 * time.Second  // one git read of a checkout, as touches_rows.py's GIT_WAIT
	stallsGhBound    = 30 * time.Second // one gh pr list of a repo, or one call of its REST form
	stallsHerdrBound = 10 * time.Second // herdr agent list
	stallsPRLimit    = "1000"           // open PRs one gh pr list reads, as open_story_prs reads them
)

// The settings stalls reads from the frame.
const (
	queueMinutesKey = "queue_minutes"
	mergeKey        = "merge"
	mergeCostsKey   = "merge_costs"
	mergeProtKey    = "merge_protected"
)

func init() {
	register("stalls", entry{needsFrame: true, run: func(c *call) int {
		return stallsCmd(c, gh.Host{}, git.Repo{}, herdr.Runner{})
	}})
}

// stallsCmd is swarm.sh stalls: it reads the board, its state, events.tsv, the findings files, the
// conductors' inboxes, the open story PRs and herdr's conductors, and prints stalls.Lines, one stall a line. It writes no file
// and takes no lock. gh is read only for a story with a findings file, and not at all while both saved
// API budgets are spent; herdr only when a ready story's conductor runs, a story's step-up failed
// with its .step-up marker left (stepUps), or a review agent may sit idle with no review file
// (reviewAgents, which also reads agents.tsv, its session log and its brief). A read that fails is said on
// stderr and leaves its stalls out. With --ready it prints stalls.ReadyLines in their place: it also
// reads the findings files of stories in review, each story's costs: and the board's HLDs, and never
// herdr. It exits 0, or 1 when the board cannot be read.
func stallsCmd(c *call, host iface.CodeHost, repo iface.Repo, runner iface.AgentRunner) int {
	ready := len(c.args) == 1 && c.args[0] == readyFlag
	if len(c.args) != 0 && !ready {
		return c.die(exitUsage, stallsUsage)
	}
	now, err := clock.Now()
	if err != nil {
		return c.die(1, "stalls: "+err.Error())
	}
	r := stallsRead{c: c, repo: repo, host: host, ready: ready}
	b, err := r.board(float64(now.UnixNano()) / float64(time.Second))
	if err != nil {
		return c.die(1, "stalls: "+err.Error())
	}
	r.prs(&b)
	if !ready {
		r.stepUps(&b, runner)
		if err := r.reviewAgents(&b, runner, func() ([]byte, error) { return runner.Agents(stallsHerdrBound) }); err != nil {
			r.warn(err.Error() + ", so no idle review agent is listed")
		}
	}
	lines := stalls.Lines(b)
	if ready {
		lines = stalls.ReadyLines(b)
	} else if conductorRuns(lines) {
		b.Conductors = r.conductors(runner)
		lines = stalls.Lines(b)
	}
	for _, l := range lines {
		if _, err := fmt.Fprintln(c.stdout, l); err != nil {
			return c.die(1, "stalls: writing the lines: "+err.Error())
		}
	}
	return 0
}

// conductorRuns reports whether a ready line names a running conductor's note, so herdr may show
// that conductor idle.
func conductorRuns(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "idle: ") && strings.Contains(l, ", exit: swarm.sh tell ") {
			return true
		}
	}
	return false
}

// stallsRead is one run's reads.
type stallsRead struct {
	c     *call
	repo  iface.Repo
	host  iface.CodeHost
	ready bool // --ready: read what stalls.ReadyLines needs too
	// unread is swarm.sh work's, nil for stalls: it is told why a file could not be read, with the item the
	// file is of ("stories/<slug>" or "epics/<slug>", "" for every item), and board goes on without it, where
	// stalls fails, or leaves out a findings file. With it, board lists no README.md as an epic and asks git
	// for no branch.
	unread func(item, why string)
}

// warn says on stderr that a read failed and what that leaves out.
func (r stallsRead) warn(msg string) { _, _ = fmt.Fprintln(r.c.stderr, "warning: stalls: "+msg) }

// What lost calls a story's or an epic's own file, and a story's worktree.
const (
	stallsBoardFile = "its board file"
	stallsWorktree  = "its worktree"
)

// lost is err, or nil once unread has it: why the file what, of item, could not be read.
func (r stallsRead) lost(item, what string, err error) error {
	if err == nil || r.unread == nil {
		return err
	}
	r.unread(item, what+": "+err.Error())
	return nil
}

// probe tells unread why it is not known whether path, what of item, is there, which exists and isDir take
// as not there.
func (r stallsRead) probe(item, what, path string) {
	if _, err := r.c.store.Stat(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_ = r.lost(item, what, err)
	}
}

// project is a path under the project.
func (r stallsRead) project(parts ...string) string {
	return filepath.Join(append([]string{r.c.frame.project}, parts...)...)
}

// board reads the stories, the epics, events.tsv with the lead's holds in it, the conductors' report
// files and the findings files into a stalls.Board at now.
func (r stallsRead) board(now float64) (stalls.Board, error) {
	st, f := r.c.store, r.c.frame
	queue, _ := strconv.Atoi(f.setting(queueMinutesKey))
	b := stalls.Board{Now: now, QueueMinutes: queue, Merge: f.setting(mergeKey), MergeCosts: f.setting(mergeCostsKey),
		MergeProtected: f.setting(mergeProtKey),
		Stories:        map[string]stalls.Story{}, Epics: map[string]string{}, EpicFM: map[string]map[string]string{},
		Reports: map[string]bool{}, HLDs: map[string]map[string]string{}, Held: r.c.nextFrontHeld()}
	events, err := touchesrows.OkEvents(st, r.project(".swarm", "events.tsv"))
	if err = r.lost("", "events.tsv", err); err != nil {
		return b, err
	}
	b.Events = events
	epics, err := st.Glob(filepath.Join(f.board, "epics"), "*.md")
	if err != nil {
		return b, err
	}
	for _, p := range epics {
		if r.unread != nil && filepath.Base(p) == "README.md" {
			continue
		}
		slug := strings.TrimSuffix(filepath.Base(p), boardFileExt)
		fm, err := touchesrows.Front(st, p, r.project(".swarm", "board-state", "epics"))
		if err = r.lost("epics/"+slug, stallsBoardFile, err); err != nil {
			return b, err
		}
		b.Epics[slug] = fm["status"]
		b.EpicFM[slug] = fm
		b.Reports[slug] = r.exists(r.project(".swarm", "conduct-"+slug+".report.md"))
	}
	b.Reports["backlog"] = r.exists(r.project(".swarm", "conduct-backlog.report.md"))
	files, err := st.Glob(filepath.Join(f.board, "stories"), "*.md")
	if err != nil {
		return b, err
	}
	branches := map[string]map[string]bool{}
	noEpic := false
	for _, p := range files {
		if filepath.Base(p) == "README.md" {
			continue
		}
		slug := strings.TrimSuffix(filepath.Base(p), boardFileExt)
		state := r.project(".swarm", "board-state", "stories", slug)
		fm, err := touchesrows.Front(st, p, filepath.Dir(state))
		if err = r.lost("stories/"+slug, stallsBoardFile, err); err != nil {
			return b, err
		}
		src := r.checkout(fm["repo"])
		tree := filepath.Join(filepath.Dir(src), filepath.Base(src)+"-wt", slug)
		if r.unread != nil {
			r.probe("stories/"+slug, "its stop note", r.project(".swarm", "reviews", slug+".stop"+boardFileExt))
			r.probe("stories/"+slug, "its review brief", r.project(".swarm", stepUpBriefsDir, reviewBriefPrefix+slug+boardFileExt))
			r.probe("stories/"+slug, stallsWorktree, tree)
		}
		s := stalls.Story{FM: fm, Entries: touchesrows.Entries(st, fm, f.project, f.setting(reposDirKey)),
			Changed:  max(r.mtime(p), r.mtime(state)),
			Worktree: r.isDir(tree)}
		if fm["status"] == "ready" && r.unread == nil {
			s.Branch = r.branched(branches, src, slug)
			noEpic = noEpic || fm["epic"] == ""
		}
		if fm["status"] == "ready" || r.ready && fm["status"] == "review" {
			if text, err := st.ReadFile(r.project(".swarm", "reviews", slug+boardFileExt)); err == nil {
				s.Review = &stalls.Review{Text: string(text), MTime: r.mtime(r.project(".swarm", "reviews", slug+boardFileExt))}
			} else if !errors.Is(err, fs.ErrNotExist) {
				_ = r.lost("stories/"+slug, "its findings file", err) // stalls leaves it out
			}
		}
		if fm["status"] == "ready" || fm["status"] == "review" {
			r.reviewIdleFiles(&s, slug)
		}
		if r.ready {
			text, err := st.ReadFile(p)
			if err = r.lost("stories/"+slug, stallsBoardFile, err); err != nil {
				return b, err
			}
			s.Costs = stalls.CostsValue(string(text))
		}
		b.Stories[slug] = s
	}
	if !r.ready {
		b.Inboxes = r.inboxes()
	}
	if !r.ready && (noEpic || backlogInbox(b.Inboxes)) {
		b.Backlog = r.backlogName()
	}
	if r.ready {
		text, err := st.ReadFile(r.project(".swarm", "events.tsv"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) && r.lost("", "events.tsv", err) != nil {
			return b, err
		}
		b.BaseMerged, b.BaseAccepted = stalls.Carried(string(text))
		return b, r.hlds(&b)
	}
	return b, nil
}

// inboxes is when the oldest note in each conductor's inbox, .swarm/inbox/<name>.md, was written
// (touchesrows.UnreadSince), by the file's name less .md. A read in progress, <name>.reading.md, is
// keyed <name>.reading, which no conductor's name matches, as names hold no dot. A file that cannot be
// read is left out.
func (r stallsRead) inboxes() map[string]float64 {
	out := map[string]float64{}
	files, err := r.c.store.Glob(r.project(".swarm", "inbox"), "*"+boardFileExt)
	if err != nil {
		r.warn("the conductors' inboxes could not be listed, so no unread note is listed: " + err.Error())
		return out
	}
	for _, p := range files {
		if text, err := r.c.store.ReadFile(p); err == nil {
			out[strings.TrimSuffix(filepath.Base(p), boardFileExt)] = touchesrows.UnreadSince(string(text), r.mtime(p))
		}
	}
	return out
}

// backlogInbox reports whether one of inboxes is the backlog conductor's, by its conduct-backlog- start.
func backlogInbox(inboxes map[string]float64) bool {
	for name := range inboxes {
		if strings.HasPrefix(name, "conduct-backlog-") {
			return true
		}
	}
	return false
}

// hlds reads the front matter of each HLD in the board's hld folder into b.HLDs, by name less .md.
func (r stallsRead) hlds(b *stalls.Board) error {
	files, err := r.c.store.Glob(filepath.Join(r.c.frame.board, "hld"), "*.md")
	if err != nil {
		return err
	}
	for _, p := range files {
		text, err := r.c.store.ReadFile(p)
		if err = r.lost("", "the HLD "+filepath.Base(p), err); err != nil {
			return err
		}
		b.HLDs[strings.TrimSuffix(filepath.Base(p), boardFileExt)] = touchesrows.FrontText(string(text))
	}
	return nil
}

// checkout is the folder a story's repo: names, as repo_dir and touches_rows.py's checkout find it:
// the project for none, or for its own name when the project is a git repo, else under repos_dir.
func (r stallsRead) checkout(name string) string {
	p := r.c.frame.project
	if name == "" || name == filepath.Base(p) && r.exists(filepath.Join(p, ".git")) {
		return p
	}
	return filepath.Join(r.c.frame.setting(reposDirKey), name)
}

// branched reports whether src has the branch story/<slug>, reading every story branch of src once
// into seen. A read that fails gives none. One past its bound counts every branch of that checkout as
// there, so its stories get no ready line, and says so on stderr; the other checkouts are still read.
func (r stallsRead) branched(seen map[string]map[string]bool, src, slug string) bool {
	got, ok := seen[src]
	if !ok {
		got = r.branches(src)
		seen[src] = got
	}
	return got == nil || got["refs/heads/"+stalls.StoryBranch+slug]
}

// branches is src's story branches, or nil when the read went past its bound.
func (r stallsRead) branches(src string) map[string]bool {
	res, err := r.repo.Run(iface.GitCall{Dir: src, Bound: stallsGitBound,
		Args: []string{"for-each-ref", "--format=%(refname)", "refs/heads/" + stalls.StoryBranch}})
	if res.TimedOut {
		r.warn("git could not list the story branches of " + src + " within " + stallsGitBound.String() +
			", so its ready stories are not listed")
		return nil
	}
	got := map[string]bool{}
	if err == nil && res.Code == 0 {
		for _, ref := range strings.Fields(res.Stdout) {
			got[ref] = true
		}
	}
	return got
}

// backlogName is the backlog conductor's name, conductor_name backlog's (conductor.Name).
func (r stallsRead) backlogName() string {
	return conductor.Name(r.c.frame.project, conductor.Backlog)
}

// prs reads the open PR of each ready story with a findings file, one list per repo, and stops once
// .swarm/gh-rate says the GraphQL and REST budgets are both spent, read again before each repo.
func (r stallsRead) prs(b *stalls.Board) {
	repos := map[string][]string{}
	for slug, s := range b.Stories {
		if s.Review != nil {
			src := r.checkout(s.FM["repo"])
			repos[src] = append(repos[src], slug)
		}
	}
	if len(repos) == 0 {
		return
	}
	srcs := make([]string, 0, len(repos))
	for src := range repos {
		srcs = append(srcs, src)
	}
	sort.Strings(srcs)
	for _, src := range srcs {
		// Read before each repo's read, as a lead's or a watch's reads may spend the budget meanwhile.
		if why := r.spent(b.Now); why != "" {
			r.warn(why + ", so no more PRs were read and a passed review nobody handed on may not be listed")
			return
		}
		open, err := r.openPRs(src)
		if err != nil {
			r.warn(err.Error() + ", so its passed reviews are not listed")
			continue
		}
		for _, slug := range repos[src] {
			if pr, ok := open[slug]; ok {
				s := b.Stories[slug]
				s.PR = &pr
				b.Stories[slug] = s
			}
		}
	}
}

// spent is why .swarm/gh-rate says the PR reads wait (stalls.Spent), or "" when it does not or
// cannot be read.
func (r stallsRead) spent(now float64) string {
	rate, err := r.c.store.ReadFile(r.project(".swarm", "gh-rate"))
	if err != nil {
		return ""
	}
	return stalls.Spent(string(rate), now)
}

// openPRs is the open story PRs of the GitHub repo src's origin names, listed by GraphQL or REST as gh_api's
// rule gives (rateBackoffREST), and by REST when GitHub's hourly limit refused the first.
func (r stallsRead) openPRs(src string) (map[string]stalls.PR, error) {
	res, err := r.repo.Run(iface.GitCall{Dir: src, Bound: stallsGitBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || res.Code != 0 || res.TimedOut {
		return nil, fmt.Errorf("%s has no origin git could read", src)
	}
	name, ok := stalls.RepoOf(res.Stdout)
	if !ok {
		return nil, fmt.Errorf("%s's origin is not on GitHub", src)
	}
	fields := "url,headRefName,headRefOid,isCrossRepository"
	if r.ready {
		fields += ",statusCheckRollup,mergeable,isDraft" // --ready lists only a green head that does not conflict, off a draft
	}
	list := ghrest.OpenPRs{Host: ghEnvConditional(r.host, r.c.frame.project), Repo: name, Fields: fields, Prefix: stalls.StoryBranch, Bound: stallsGhBound}
	got, rest := list.ListOr(context.Background(), rateBackoffREST(r.c), func() iface.GhResult {
		ctx, cancel := context.WithTimeout(context.Background(), stallsGhBound)
		defer cancel()
		return r.host.Run(ctx, "pr", "list", "-R", name, "--state", "open", "--limit", stallsPRLimit, "--json", fields)
	})
	if got.NoStart != nil || got.CutShort || got.Exit != 0 {
		if rest {
			return nil, fmt.Errorf("the open PRs of %s could not be read by REST (%s)", name, strings.TrimSpace(string(got.Stderr)))
		}
		return nil, fmt.Errorf("gh pr list -R %s failed", name)
	}
	return stalls.OpenPRs(got.Stdout)
}

// conductors is the conductors herdr lists in this project's panes, or nil when herdr cannot be read.
func (r stallsRead) conductors(runner iface.AgentRunner) []stalls.Agent {
	list, err := runner.Agents(stallsHerdrBound)
	if err == nil {
		var agents []stalls.Agent
		if agents, err = stalls.Conductors(list, r.ownPanes()); err == nil {
			return agents
		}
	}
	r.warn("herdr agent list could not be read, so no conductor is shown idle")
	return nil
}

// ownPanes is the panes this project's tab records in .swarm/state name.
func (r stallsRead) ownPanes() []string {
	files, err := r.c.store.Glob(r.project(".swarm", "state"), "*")
	if err != nil {
		return nil
	}
	var texts []string
	for _, p := range files {
		if data, err := r.c.store.ReadFile(p); err == nil {
			texts = append(texts, string(data))
		}
	}
	return stalls.OwnPanes(texts)
}

// mtime is path's modification time in epoch seconds, or 0 when it has none.
func (r stallsRead) mtime(path string) float64 {
	info, err := r.c.store.Stat(path)
	if err != nil {
		return 0
	}
	return float64(info.ModTime().UnixNano()) / float64(time.Second)
}

// exists reports whether path is there.
func (r stallsRead) exists(path string) bool {
	_, err := r.c.store.Stat(path)
	return err == nil
}

// isDir reports whether path is a folder.
func (r stallsRead) isDir(path string) bool {
	info, err := r.c.store.Stat(path)
	return err == nil && info.IsDir()
}
