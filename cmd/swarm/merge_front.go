package main

// merge_front.go is merge's front over internal/merge's Route Go: the arguments, the claim, the PR read
// and pin (RouteStart), the item lookup, --lead's and --board's and --release's checks (RouteItem), and
// the release check after them (internal/release's Check), each read assigned or wrapped once.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

// mergeFrontState is the board-state folder under the project, whose stories/ and epics/ hold the prs: lines
// swarm.sh writes over the board's own.
const mergeFrontState = "/.swarm/board-state/"

// mergeFetchWait is DROPPED_FETCH_WAIT unless the test's SWARM_DROPPED_FETCH_WAIT is set: the pin's
// fetch of the PR's head and base, and the rounds' Union.
func mergeFetchWait() string { return mergeOr(os.Getenv(droppedCmdFetchEnv), droppedCmdFetchDefault) }

// parse is RouteParse, then the read of --asked-file's words, before the claim and any gh read.
func (m *mergeRun) parse(args []string) (route, url, repo, target, refusal string) {
	a, target, why := merge.RouteParse(args)
	m.a, m.target = a, target
	if why == "" && a.Asked != "" {
		why = m.readAsked()
	}
	return a.Only, a.URL, a.Repo, target, why
}

// readAsked reads the user's words from --asked-file's file, or stdin for -, and keeps the field every
// merge line of the run carries from now; it gives the refusal of a file that cannot be read or holds no
// words, or "".
func (m *mergeRun) readAsked() string {
	read := func() ([]byte, error) { return m.c.store.ReadFile(m.a.Asked) }
	if m.a.Asked == merge.AskedStdin {
		read = func() ([]byte, error) { return io.ReadAll(m.c.stdin) }
	}
	text, err := read()
	if err != nil {
		var p *fs.PathError
		if errors.As(err, &p) {
			err = p.Err // the refusal names the file itself
		}
		return merge.AskedUnread(m.a.Asked, err.Error())
	}
	words, why := merge.AskedWords(m.a.Asked, string(text))
	if why == "" {
		m.asked = merge.AskedField(words)
	}
	return why
}

// start is RouteStart, then the board reads of this PR, which the guard, the grant and the rounds take.
func (m *mergeRun) start(ctx context.Context) (claimed bool, head, base, refusal string) {
	s := merge.RouteStart(m.routeDeps(ctx), m.a)
	m.pr, m.since, m.head = s.PR, s.Since, s.PR.Head
	m.board = newMergeBoardReads(m.c, waitGithubHost(m.c, mergeHost), git.Repo{}, epicguard.MergeReader{GHRepo: m.a.Repo, PR: m.a.N,
		BaseBranch: s.PR.Base, HeadSHA: s.PR.Head, Board: m.a.Only != "", Wait: mergeWhole(mergeMovedWaitVar, 60),
		ReadWait: mergeSeconds(m.readWait)})
	return s.Claimed, s.PR.Head, s.PR.Base, s.Why
}

// itemStep is RouteItem: the target merge's lines go under from now, and the item in review, its epic
// and the files --board and --release read, kept for the steps after it. A PR an --asked-file run found
// unlisted goes on only when the whole board says so (mergeFrontUnlisted), with its line said and logged.
func (m *mergeRun) itemStep(ctx context.Context) (target, refusal string) {
	found := merge.RouteItem(m.routeDeps(ctx), m.a, m.pr)
	if found.Unlisted {
		found.Why = m.mergeFrontUnlisted()
	}
	if found.Target != "" {
		m.target = found.Target
	}
	if found.Why != "" {
		m.item = ""
	}
	m.epic, m.files = found.Epic, found.Files
	if m.unlisted = found.Unlisted && found.Why == ""; m.unlisted {
		line := merge.AskedUnlistedLine(m.a.URL)
		m.say(line)
		m.record(mergeName, m.target, line)
	}
	return found.Target, found.Why
}

// mergeFrontUnlisted is why the PR may not merge as one no story or epic lists, "" when it may
// (AskedUnlistedWhy), over a read of the board that fails where the lookup's reads say nothing: each
// folder of items and of their state listed, then each item's prs: line (leadPRListed).
func (m *mergeRun) mergeFrontUnlisted() string {
	f, in := m.c.frame, merge.AskedUnlisted{URL: m.a.URL, HeadRef: m.pr.HeadRef}
	for _, root := range []string{f.board + "/", f.project + mergeFrontState} {
		for _, kind := range leadPRFolders {
			if dir := root + kind[0]; in.Unread == "" && !m.canList(dir) {
				in.Unread = dir
			}
		}
	}
	if in.Unread != "" {
		return merge.AskedUnlistedWhy(in)
	}
	listed, err := leadPRListed(m.c, m.a.URL)
	var item *leadPRUnread
	switch {
	case errors.As(err, &item):
		in.Unread = item.item + " (" + item.err.Error() + ")"
	case err != nil:
		in.Unread = "the board (" + err.Error() + ")"
	}
	in.Listed = listed
	return merge.AskedUnlistedWhy(in)
}

// routeDeps is what the front reads through, under ctx.
func (m *mergeRun) routeDeps(ctx context.Context) merge.RouteDeps {
	c, f := m.c, m.c.frame
	paths, _ := f.boardPaths()
	return merge.RouteDeps{
		Caller: m.caller, Waiter: m.wait, Pid: m.pid, Command: os.Getenv(stateCallLineVar),
		Superseded: func() string { return nextLeadSuperseded(c, mergeName, nextLeadPs(c)) },
		Gh: func(args ...string) ([]byte, bool) {
			r := waitGithubHost(c, mergeHost).Run(ctx, args...)
			_, _ = c.stderr.Write(r.Stderr)
			return r.Stdout, mergeRan(r.NoStart, r.CutShort, r.Signal, r.Exit)
		},
		MergesOnly: func(repo, n, reviewed, head, into string) ([]string, bool, string, error) {
			return m.mergesOnly(ctx, repo, n, reviewed, head, into)
		},
		Say: m.say, Record: m.recordFields,
		Board: f.board, Project: f.project, BoardInRepo: f.boardInRepo, BoardPaths: paths,
		List: func(dir string) []string {
			files, _ := graph.BoardFiles(c.store, f.board, dir)
			return files
		},
		Field:   m.field,
		CanList: m.canList,
		LeadPR:  m.leadPR,
		Origin: func() (string, bool) {
			own, cause := merge.OriginRepo(m.originReads(ctx), f.project, mergeSeconds(m.movedWait))
			if cause != nil {
				return cause.Words(m.movedWait), false
			}
			return own, true
		},
		Files: func(repo, n, changed string) (string, bool) {
			out, code := m.gate(ctx, "files", repo, n, changed)
			return out, code == 0
		},
	}
}

// field is fm <file> <key>. The lookup's item in review is the file whose status: it reads as review,
// as the lookup stops there (merge_pr's f).
func (m *mergeRun) field(file, key string) string {
	v, _ := m.board.FM(file, key)
	if key == "status" && v == "review" {
		m.item = file
	}
	return v
}

// mergeRan says a gh run started, ended on its own and exited 0.
func mergeRan(noStart error, cut bool, signal, exit int) bool {
	return noStart == nil && !cut && signal == 0 && exit == 0
}

// caller is merge_caller (CallerWhy) over the frame's state dir; false when the frame names none.
func (m *mergeRun) caller(url, only string) (string, bool) {
	state, err := m.c.frame.stateDir()
	if err != nil {
		return "", false
	}
	r := m.reads
	return merge.CallerWhy(merge.CallerIn{URL: url, Flag: only, Asked: m.a.Asked != "", HerdrEnv: os.Getenv(mergeHerdrEnv),
		PaneID: os.Getenv("HERDR_PANE_ID"), Merge: m.c.frame.setting(mergeKey), StateDir: state},
		merge.CallerReads{Store: m.c.store, Agents: r.agents, OwnPanes: r.ownPanes, ReviewPane: r.reviewPane, PRStories: r.prStories}), true
}

// mergesOnly is base_merges_only for the pin (MergesOnly), its fetch within DROPPED_FETCH_WAIT and its
// compares within BASE_MOVED_WAIT, its refs named for this process.
func (m *mergeRun) mergesOnly(ctx context.Context, repo, n, reviewed, head, into string) ([]string, bool, string, error) {
	spec := mergeFetchWait()
	fetch := func() time.Duration {
		bound, ok := reportwindow.Bound(spec, clock.Real())
		if !ok {
			return 0
		}
		return bound
	}
	got, err := merge.MergesOnly(merge.PRFetchDeps{
		Repo: prFetchRepo(ctx), Drop: prFetchRepo(context.Background()), Host: waitGithubHost(m.c, prFetchHost), Nap: clock.Nap, Stop: ctx,
		RepoDir: m.repoDir,
	}, merge.MergesOnlyArgs{Reviewed: reviewed, GitMin: droppedCmdGitMin, Fetch: merge.PRFetchArgs{Repo: repo, N: n, Head: head,
		Base: into, ID: strconv.Itoa(m.pid), Fetch: fetch, FetchSpec: spec, Moved: mergeWhole(mergeMovedWaitVar, 60)}})
	return got.Merges, got.Carried, got.Why, err
}

// repoDir is repo_dir <name>: the folder of a story's repo.
func (m *mergeRun) repoDir(name string) (string, error) {
	return base.RepoDir(m.c.store, m.c.frame.project, m.c.frame.setting(reposDirKey), name)
}

// originReads is origin_repo's reads under ctx, with red_scan.go's memory of names.
func (m *mergeRun) originReads(ctx context.Context) merge.OriginReads {
	c := m.c
	return merge.OriginReads{Repo: originRepo(ctx), Host: waitGithubHost(c, originHost), Stop: ctx,
		Kept: func(origin string) string { return redScanKept(c, origin) },
		Keep: func(origin, own string) { redScanKeep(c, origin, own) }}
}

// canList says a folder is not there, or is there and can be listed and searched, as
// [[ ! -e d || ( -r d && -x d ) ]]. A folder whose Stat fails any other way, such as one under a folder
// this user cannot search, may be there, so it cannot be listed.
func (m *mergeRun) canList(dir string) bool {
	if _, err := m.c.store.Stat(dir); err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	if _, err := m.c.store.Stat(dir + "/."); err != nil { // -x: an item in a folder with none reads as gone
		return false
	}
	_, err := m.c.store.ReadDir(dir)
	return err == nil
}

// leadPR is leadPR (lead_pr.go) on <url> <head branch> with stdout and stderr as one: its output and exit.
func (m *mergeRun) leadPR(url, headRef string) (string, int) {
	var out bytes.Buffer
	sub := *m.c
	sub.args, sub.stdout, sub.stderr = []string{url, headRef}, &out, &out
	sub.kept = nil
	code := leadPR(&sub)
	return strings.TrimRight(out.String(), "\n"), code
}

// releaseCheck is release_check, or with moved release_moved over what it last read, on head: its lines
// printed, and the refusal, --release: and why, or "". A pass keeps the base, tag and version it read.
func (m *mergeRun) releaseCheck(moved bool, head string) string {
	d, in, err := m.releaseIn(head)
	if err != nil {
		return readerReleaseRefused + err.Error()
	}
	var out release.CheckOut
	if moved {
		out, err = d.Moved(in, m.rel)
	} else {
		out, err = d.Check(in)
	}
	for _, l := range out.Lines {
		m.say(l)
	}
	if err != nil {
		return readerReleaseRefused + strings.TrimPrefix(err.Error(), readerReleaseRefused)
	}
	m.rel = out
	return ""
}

// releaseIn is the release reads release_reader handed _reader release-check, in process: the non-fix
// wait, no report deadline, REPORT_SECONDS and board_excludes' lines, with no stdin.
func (m *mergeRun) releaseIn(head string) (release.Deps, release.CheckIn, error) {
	ex, err := mergeReadsExcludes(m.c.frame)
	if err != nil {
		return release.Deps{}, release.CheckIn{}, err
	}
	paths, err := m.c.frame.boardPaths()
	if err != nil {
		return release.Deps{}, release.CheckIn{}, err
	}
	sub := *m.c
	sub.args = append([]string{os.Getenv(nextNonFixWait), releaseReadsNoDeadline,
		strconv.Itoa(reportwindow.Seconds(os.Getenv(nextEnvSeconds))), releaseReadsSeparator}, ex...)
	sub.stdin = strings.NewReader("")
	sub.kept = nil
	d, _, err := releaseDeps(&sub)
	if err != nil {
		return release.Deps{}, release.CheckIn{}, err
	}
	in := readerReleaseIn(&sub, d.ProjectDir, []string{m.a.Repo, m.pr.Base, head, m.a.N, m.target, m.c.frame.setting(mergeKey)}, paths)
	return d, in, nil
}
