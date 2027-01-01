package main

// merge_checks.go is merge's checks before its branch, each over its internal/merge Go: the release
// freeze, the money hold, the pull-forward of a head an earlier run made, the head check, an --asked-file
// run's check for the plugin's manifest, the story's files and the protected hold, the epic guard, the
// dropped-lines hold, the record of a required review's hold, the grant, the costs check of --board,
// --lead and --asked-file, the notes, port_unlisted and the draft check.

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/costsdiff"
	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// mergeChecksStories is the board's stories folder, as merge_pr's ${BOARD}/stories/ test read it.
const mergeChecksStories = "/stories/"

// mergeChecksAgent is the merge setting under which the money hold runs before the item lookup.
const mergeChecksAgent = "agent"

// mergeChecksRepoKey is the story's repo: key, which names the repo its worktree is under.
const mergeChecksRepoKey = "repo"

// mergeChecksReviewHold is the field Run gives a refusal held for a review the repo requires.
const mergeChecksReviewHold = "hold=" + merge.DirectHoldReview

// moneyHold is the money hold (HoldLifted.Money). Under merge = agent it runs before the item lookup, and
// the CostsNote step says its lifted line; under merge = human it runs after that step, so it says its own.
func (m *mergeRun) moneyHold(context.Context) (target, refusal, hold string) {
	r := m.reads
	v := m.lifted.Money(merge.HoldMoney{Board: m.c.frame.board, URL: m.a.URL, Held: r.heldRaw, Lifted: r.costsLifted, Value: r.costsValue,
		Asked: m.a.Asked != ""})
	if m.c.frame.setting(mergeKey) != mergeChecksAgent {
		m.lifted.Note(m.target, m.holdOut())
	}
	return v.Target, v.Refusal, v.Hold
}

// pullFirst is the story route's pull-forward of a head an earlier merge run made by merging the base
// in (base_merged), before any refusal: the PR's branch, then the pull from the head it was made from.
func (m *mergeRun) pullFirst(ctx context.Context) {
	m.branch = "story/" + m.target
	if m.pr.HeadRef != "-" {
		m.branch = m.pr.HeadRef
	}
	if !m.board.BaseMerged(m.target, m.head) {
		return
	}
	if from := m.board.BaseMergedFrom(m.target, m.head); from != "" {
		m.pullForward(ctx, from, m.head)
	}
}

// pullForward is pull_forward <old> <new>: DirectPullForward over the story's worktree, PullForward
// and the tell to its builder.
func (m *mergeRun) pullForward(ctx context.Context, old, next string) {
	c := m.c
	merge.DirectPullForward(c.stdout, merge.DirectPullSteps{
		Worktree: func(slug string) (string, bool) {
			story := c.frame.board + mergeChecksStories + slug + ".md"
			if info, err := c.store.Stat(story); err != nil || info.IsDir() {
				return "", false
			}
			name, _ := m.board.FM(story, mergeChecksRepoKey)
			src, err := m.repoDir(name)
			if err != nil {
				return "", false
			}
			return boardstate.WorktreeFor(src, slug), true
		},
		Pull: func(a merge.PullForwardArgs) (string, int) {
			r := merge.PullForward(merge.PullForwardDeps{Repo: pullForwardRepo(ctx), Store: c.store,
				BaseResolved: func(head string) bool {
					found, err := eventreads.BaseResolved(c.store, c.frame.eventsLog, head)
					return err == nil && found
				}}, a)
			var out bytes.Buffer
			if err := pullForwardPrint(&out, r); err != nil {
				return "", 1
			}
			return strings.TrimRight(out.String(), "\n"), 0
		},
		Nudge: func(slug, msg string, wait time.Duration) (string, int, error) {
			code, last, err := m.after.Nudge(slug, pullForwardTell+"\n"+msg, int(wait.Seconds()))
			return last, code, err
		},
	}, merge.PullForwardArgs{Slug: m.target, Old: old, New: next, Branch: m.branch, Base: m.pr.Base, Wait: mergePullWait})
}

// headCheck is head_green (HeadGreen): GraphQL first when gh_api's rule gives it, as wait-pr's poll reads,
// under merge's own rate loop, then REST.
// A refusal of its GraphQL read ends nothing, so that host is not waitGithubHost's.
func (m *mergeRun) headCheck(ctx context.Context) string { return merge.HeadGreen(m.headCall(ctx)) }

// headCall is headCheck's read of the run's head, which swarm.sh ready makes too.
func (m *mergeRun) headCall(ctx context.Context) merge.HeadGreenCall {
	c := m.c
	_, cond := ghEnvHosts(c.frame.project)
	cond.Group = true
	loop := &ghrate.Loop{Name: mergeName, Stderr: c.stderr, Mode: ghrate.Mode(c.frame.setting(rateBackoffMode)),
		File: ghrate.File{Store: c.store, Path: filepath.Join(c.frame.project, rateBackoffFile)}}
	return merge.HeadGreenCall{Repo: m.a.Repo, Head: m.head, Base: m.pr.Base, N: m.a.N, Changed: m.pr.Changed,
		Gate: m.gateDeps(ctx), PollHost: cond, Due: loop.GraphQLDue, Keep: loop.File.KeepGraphQL, Nap: clock.Nap}
}

// askedPlugin is an --asked-file run's refusal of a PR that changes the plugin's manifest (AskedPluginWhy),
// on a pinned read of its own: nothing keeps that read, so storyFiles makes it again.
func (m *mergeRun) askedPlugin(ctx context.Context) string {
	files, ok := m.pinned(ctx)
	return merge.AskedPluginWhy(m.a.URL, m.head, files, ok)
}

// storyFiles is story_files (GuardStoryFiles), its protected hold under merge = agent; the files and
// the grant's read are kept for the guard and the grant.
func (m *mergeRun) storyFiles(ctx context.Context) (target, refusal, hold string) {
	f := m.c.frame
	changed, _ := strconv.Atoi(m.pr.Changed)
	m.guard = merge.GuardStoryFiles(merge.GuardStory{URL: m.a.URL, Head: m.head, Repo: m.a.Repo, Changed: changed,
		Merge: f.setting(mergeKey), LeadEpics: f.setting(readerEpicguardLeadEpics),
		BoardInRepo: f.boardInRepo, BoardRel: f.boardRel, Item: m.item, Project: f.project, Limit: m.movedWait,
		Pinned: func() (string, bool) { return m.pinned(ctx) },
		Protected: func(ok bool, out string) (string, string) {
			o := merge.ProtectedHold(m.protectedPR(m.head, ok, out, false), m.protectedIO())
			return o.Refusal, o.Hold
		},
		StoryRepo: func(file string) string {
			v, _ := m.board.FM(file, mergeChecksRepoKey)
			return v
		},
		Origin: func() (string, *merge.OriginCause) {
			return merge.OriginRepo(m.originReads(ctx), f.project, mergeSeconds(m.movedWait))
		},
	})
	return "", m.guard.Refusal, m.guard.Hold
}

// pinned is pinned_files: the PR's files at the pinned head, within BASE_MOVED_WAIT.
func (m *mergeRun) pinned(ctx context.Context) (string, bool) {
	changed, _ := strconv.Atoi(m.pr.Changed)
	return merge.GuardPinnedFiles(merge.GuardPinnedCall{Repo: m.a.Repo, N: m.a.N, Changed: changed, Base: m.pr.Base, Head: m.head,
		Wait: mergeSeconds(m.movedWait), Limit: m.movedWait, ReadWait: m.readWait}, m.gateDeps(ctx))
}

// protectedPR is the PR as the protected hold reads it at head, with the files read (its exit 0 when
// ok) and whether story_files kept them for the grant.
func (m *mergeRun) protectedPR(head string, ok bool, files string, kept bool) merge.ProtectedHoldPR {
	exit := 1
	if ok {
		exit = 0
	}
	return merge.ProtectedHoldPR{Target: m.target, Repo: m.a.Repo, URL: m.a.URL, Head: head, Base: m.pr.Base, Item: m.item,
		Setting: m.c.frame.setting(mergeProtKey), FilesExit: exit, Files: files, Kept: kept, Asked: m.a.Asked != ""}
}

// protectedIO is the protected hold's reads and writes: own_repo, protected_record, record_event and
// the streams.
func (m *mergeRun) protectedIO() merge.ProtectedHoldIO {
	c := m.c
	return merge.ProtectedHoldIO{
		Own: func() (int, error) {
			if c.frame.home == "" {
				return readerProtectedExitUnknown, nil
			}
			switch readerProtectedState(c, m.a.Repo) {
			case merge.Own:
				return readerProtectedExitOwn, nil
			case merge.NotOwn:
				return readerProtectedExitNotOwn, nil
			}
			return readerProtectedExitUnknown, nil
		},
		Record: c.protectedRecord,
		Event:  func(fields []string) { m.recordFields(fields...) },
		Say:    m.say, Warn: m.warn,
	}
}

// epicGuard is epic_guard (Guard) over the files story_files kept, or on --board the files the route
// listed, through the run's one reader of the PR.
func (m *mergeRun) epicGuard(context.Context) string {
	files := m.guard.Files
	if m.a.Only == merge.RouteBoard {
		files = strings.Split(m.files, "\n")
	}
	said := func(s string, err error) (string, bool) {
		if err != nil {
			return err.Error(), false
		}
		return s, true
	}
	return merge.Guard(merge.GuardCall{Only: m.a.Only, URL: m.a.URL, Base: m.pr.Base, Head: m.head, BoardRel: m.c.frame.boardRel,
		AgreedMaxAge: epicguard.AgreedMaxAge, Files: files,
		Unticketed: func(path string, changed []string) (string, bool) { return said(m.board.Unticketed(path, changed)) },
		Stages:     func(paths, changed []string) (string, bool) { return said(m.board.Stage(paths, changed)) }})
}

// droppedHold is dropped_hold on head: DroppedHold over the PR's commits and the dropped-lines check,
// its outcome recorded on the item in review and turned into merge's refusal (DroppedHoldEnd).
func (m *mergeRun) droppedHold(ctx context.Context, head string) (refusal, hold string) {
	c := m.c
	wait, _ := strconv.Atoi(m.movedWait)
	pr := merge.DroppedHoldPR{Repo: m.a.Repo, N: m.a.N, Head: head, Base: m.pr.Base, URL: m.a.URL, Wait: m.movedWait}
	if strings.HasPrefix(m.item, c.frame.board+mergeChecksStories) {
		pr.Story = m.target
	}
	host := waitGithubHost(c, prFetchHost)
	d, o := droppedCmdDeps(c, prFetchRepo, host, ctx), droppedCmdOpts(c, wait)
	got := merge.DroppedHold(pr, merge.DroppedHoldReads{
		Commits: func() (string, int) { return droppedHoldCommits(ctx, host, pr, wait) },
		Head:    func() string { return droppedHoldHead(ctx, host, pr, wait) },
		Check: func(args []string) merge.DroppedHoldRun {
			res := merge.DroppedCmd(d, o, args)
			out, errs := droppedCmdText(res)
			return merge.DroppedHoldRun{Stdout: out, Stderr: errs, Exit: res.Code}
		},
	})
	got.Text = droppedBreaks.Replace(got.Text)
	if m.item != "" && got.Note {
		merge.ProtectedNote(m.protectedPR(head, true, "", false), m.protectedIO(), droppedBreaks.Replace(got.Record))
	}
	return merge.DroppedHoldEnd(got, m.target)
}

// refusal is Run's Record, the line of the refusal that ends the run. One held for a review the repo
// requires, by the direct merge or the merge queue, is recorded on the item in review too, at the head
// merge tried, as droppedHold records its own: status and wait --lead then give the PR to the user.
func (m *mergeRun) refusal(command, target, outcome string, fields ...string) {
	if slices.Contains(fields, mergeChecksReviewHold) {
		merge.ProtectedNote(m.protectedPR(m.head, true, "", false), m.protectedIO(), merge.DirectReviewWhat)
	}
	m.record(command, target, outcome, fields...)
}

// grant is merge_grant then grant_protected (ProtectedHoldGrant), on the files story_files kept, a PR no
// grant covers let past merge_grant on an --asked-file run. The money hold after them is Run's own step.
func (m *mergeRun) grant(context.Context) (target, refusal, hold string) {
	g, ok, files := m.guard.Grant, false, ""
	if g != nil {
		ok, files = g.OK, g.Out
	}
	o := merge.ProtectedHoldGrant(m.protectedPR(m.head, ok, files, g != nil), merge.ProtectedHoldGrantReads{
		HLD: m.prHLD,
		Grants: func(file string) ([]string, error) {
			g, err := m.board.Grants(file)
			if err != nil {
				m.warn(mergeBoardReadsWarn + err.Error())
			}
			return g, err
		},
		Money: func() (string, string) { return "", "" },
	}, m.protectedIO())
	return "", o.Refusal, o.Hold
}

// prHLD is merge_grant's `_reader pr-hld <url> <head> <base>`: the HLD over the PR at its pin, Find's
// reason for none and whether that is a protected path's. A read that fails says its die line on
// stderr, as the form died with it, but a moved head or base, which merge names itself.
func (m *mergeRun) prHLD() (string, string, bool, error) {
	if msg := readerPRHLDFrame(m.c, mergeBoardReadsName); msg != "" {
		m.warn(mergeBoardReadsWarn + msg)
		return "", "", false, errors.New(msg)
	}
	h, held, _, err := readerPRHLDFind(m.c, waitGithubHost(m.c, mergeHost), git.Repo{}, m.a.URL, m.head, m.pr.Base)
	var moved *merge.PRHLDMoved
	if err != nil && !errors.As(err, &moved) {
		m.warn(mergeBoardReadsWarn + err.Error())
	}
	return h, held.String(), held.ProtectedPath(), err
}

// boardCosts is the costs check of --board, --lead and an --asked-file run on the PR's diff (HoldCostsDiff).
// It passes over a listed story PR's deletion of its own story file, whose costs: the money hold has judged.
func (m *mergeRun) boardCosts(ctx context.Context) (target, refusal, hold string) {
	r, flag := m.reads, m.a.Only
	if m.a.Asked != "" {
		flag = merge.AskedFlag
	}
	v := merge.HoldCostsDiff(merge.HoldDiff{Route: flag, URL: m.a.URL,
		Diff: func() (string, error) { return r.prDiff(m.a.Repo, m.a.N) }, Lifted: r.costsLifted,
		Path: func(diff string) string {
			if r.costsPath(diff) == "" { // most diffs: origin need not be read
				return ""
			}
			return r.costsPath(costsdiff.WithoutDeleted(diff, m.ownStory(ctx)))
		}}, m.target, m.holdOut())
	return v.Target, v.Refusal, v.Hold
}

// ownStory is the path, in the PR's repo, of the file of the story in review that lists the PR. It is ""
// for an epic's PR, for one no item lists (--board, --lead and an unlisted one), and when the board is not
// in the PR's repo or origin cannot say so, as droppedCmdOwn has it: a file at that path is then another's.
func (m *mergeRun) ownStory(ctx context.Context) string {
	f := m.c.frame
	file, story := strings.CutPrefix(m.item, f.board+mergeChecksStories)
	if !story || !f.boardInRepo {
		return ""
	}
	repo, cause := merge.OriginRepo(m.originReads(ctx), f.project, mergeSeconds(m.movedWait))
	if cause != nil || !strings.EqualFold(repo, m.a.Repo) {
		return ""
	}
	return f.boardRel + strings.TrimPrefix(mergeChecksStories, "/") + file
}

// boardReady is board_ready --review, kept for the ready tell after a --board merge.
func (m *mergeRun) boardReady(context.Context) {
	lines, err := m.board.Ready()
	if err != nil {
		m.warn(mergeBoardReadsWarn + err.Error())
	}
	m.ready = strings.Join(lines, "\n")
}

// minorNote is minor_note (HoldMinorNote).
func (m *mergeRun) minorNote(ctx context.Context) {
	r, f := m.reads, m.c.frame
	paths, _ := f.boardPaths()
	merge.HoldMinorNote(merge.HoldMinor{Story: m.item, Unlisted: m.unlisted, Board: f.board, Repo: m.a.Repo, Target: m.target, Rel: f.boardRel,
		BoardPaths: paths, Text: r.storyText, IsTrue: func(text, _ string) bool { return r.fixOrPort(text) }, Own: r.pluginOwn,
		Files: func() (string, error) {
			out, ok := m.pinned(ctx)
			if !ok {
				return "", errors.New(out)
			}
			return out, nil
		}}, m.holdOut())
}

// portUnlisted is port_unlisted (HoldPortUnlisted).
func (m *mergeRun) portUnlisted(context.Context) (target, refusal, hold string) {
	v := merge.HoldPortUnlisted(merge.HoldPort{URL: m.a.URL, Repo: m.a.Repo, N: m.a.N, Head: m.head, Base: m.pr.Base,
		HeadRef: m.pr.HeadRef, Read: m.reads.portUnlisted}, m.holdOut())
	return v.Target, v.Refusal, v.Hold
}

// draft is `_pr-ready --merge <head> <url>`: what it printed on stdout, and whether it exited 0.
func (m *mergeRun) draft(context.Context) (string, bool) {
	var out bytes.Buffer
	sub := *m.c
	sub.args, sub.stdout = []string{prReadyMerge, m.head, m.a.URL}, &out
	sub.kept = nil
	code := prReady(&sub, mergeHost)
	return strings.TrimRight(out.String(), "\n"), code == 0
}

// releaseFreeze is the parse, then the release freeze (HoldRelease) on the lead's freeze file, before
// the claim and every read of GitHub, so a frozen merge changes nothing.
func (m *mergeRun) releaseFreeze(args []string) (route, url, repo, target, refusal string) {
	route, url, repo, target, refusal = m.parse(args)
	if refusal != "" {
		return route, url, repo, target, refusal
	}
	path := filepath.Join(m.c.frame.project, merge.HoldFreezeFile)
	return route, url, repo, target, merge.HoldRelease(merge.HoldFreeze{Route: route, Read: func() (string, bool, error) {
		data, err := m.c.store.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return string(data), true, err
	}})
}
