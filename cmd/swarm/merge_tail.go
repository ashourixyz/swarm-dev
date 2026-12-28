package main

// merge_tail.go is merge's end once the PR has merged, or merged elsewhere, over internal/merge's After
// Go: the merged-elsewhere end (AfterLanded), the wait for CI on the base (AfterWait), the story
// route's tail (AfterStory) and the other routes' (AfterRouteTail), which a PR no story lists takes too,
// each step merge_after_steps.go's.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/fixmain"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// mergeTailUpgradeYes is the release upgrade's <upgrade> word with --upgrade.
const mergeTailUpgradeYes = "yes"

func (m *mergeRun) landed(ctx context.Context, line string) (int, string) {
	e := merge.AfterLanded(m.afterPR("", m.queued), line, m.afterSteps(ctx))
	return e.Exit, e.Die
}

func (m *mergeRun) waitBase(ctx context.Context, _ string, oid string, queued bool) (int, string, int) {
	v := merge.AfterWait(m.afterPR(oid, queued), m.afterSteps(ctx))
	return v.Code, v.Why, v.Stop
}

// tailRoute is the route the steps after the merge go by: --lead's for a PR no story lists, which has no
// item to reconcile.
func (m *mergeRun) tailRoute() string {
	if m.unlisted {
		return merge.LeadFlag
	}
	return m.a.Only
}

// storyTail is AfterStory, or on an unlisted PR --lead's tail (tailRoute).
func (m *mergeRun) storyTail(ctx context.Context, oid string, rc int, why string) (int, string) {
	if m.unlisted {
		if die := m.routeTail(ctx, m.tailRoute(), oid, rc, why); die != "" {
			return 1, die
		}
		return 0, ""
	}
	e := merge.AfterStory(m.afterPR(oid, m.queued), merge.AfterVerdict{Code: rc, Why: why}, m.afterSteps(ctx))
	return e.Exit, e.Die
}

func (m *mergeRun) routeTail(_ context.Context, route, oid string, rc int, why string) string {
	upgrade := ""
	if m.a.Upgrade {
		upgrade = mergeTailUpgradeYes
	}
	return merge.AfterRouteTail(merge.AfterRouteIn{Route: route, URL: m.a.URL, Repo: m.a.Repo, N: m.a.N, Base: m.pr.Base,
		HeadRef: m.pr.HeadRef, Method: m.method, Oid: oid, Moid: m.queue.Own, Files: m.files, Ready: m.ready,
		Version: m.rel.Version, Upgrade: upgrade, Herdr: os.Getenv(mergeHerdrEnv) == mergeHerdrOn, RC: rc, Why: why,
		QueueBad: m.queue.Bad}, m.routeSteps())
}

// afterPR is the PR as the steps after its merge read it, oid the commit CI on the base is read at.
func (m *mergeRun) afterPR(oid string, queued bool) merge.AfterPR {
	return merge.AfterPR{Route: m.tailRoute(), Queue: queued, Repo: m.a.Repo, N: m.a.N, Base: m.pr.Base, Changed: m.pr.Changed,
		Oid: oid, Target: m.target, URL: m.a.URL, Grp: m.epic, QueueBad: m.queue.Bad, Project: m.c.frame.project,
		CISeconds: m.ciSeconds, Poll: m.poll, Grace: m.grace, PollMax: m.pollMax}
}

// afterSteps are the wait's and the story tail's steps, ci_gate in process under ctx.
func (m *mergeRun) afterSteps(ctx context.Context) merge.AfterSteps {
	s := m.after
	return merge.AfterSteps{
		Gate: merge.AfterGate(m.gateDeps(ctx)), MainNotes: s.MainNotes, MainKey: fixmain.MainKey, ClearRed: s.ClearRed,
		FixMain: s.FixMain, CIData: fixmain.CIData,
		Reconcile: func() (int, string) { return s.Reconcile(m.ppid) },
		StoryNote: s.StoryNote, Release: m.releaseClaim,
		Record: func(command, target, outcome string) { m.record(command, target, outcome) },
		Say:    m.say,
	}
}

// routeSteps are --board's, --release's and --lead's steps after the wait.
func (m *mergeRun) routeSteps() merge.AfterRouteSteps {
	s := m.after
	return merge.AfterRouteSteps{
		Say: m.say, Record: m.recordFields, Commits: m.commits,
		ReadyTell: func(url, commit, files, ready, prev string) int {
			return s.ReadyTell(m.ppid, url, commit, files, ready, prev)
		},
		Conductor: s.Conductor, PaneID: s.AgentPane,
		CloseWhenIdle: func(name, pane string) { s.CloseIdleStart(name, pane, m.ppid) },
		ReleaseParent: func(repo, commit, base string) (string, int) {
			if why := s.ReleaseParent(repo, commit, base, m.rel.Base); why != "" {
				return why, 1
			}
			return "", 0
		},
		ReleaseUpgrade: func(repo, commit, version string, rc int, base, parent, upgrade string) {
			resume, _ := m.c.frame.resumeDir()
			s.ReleaseUpgrade([]string{repo, commit, version, strconv.Itoa(rc), base, parent, upgrade, m.queue.Exact,
				os.Getenv(mergeReleaseWait), os.Getenv(mergeUpgradeWait), m.poll, os.Getenv(mergeEnvPlugin), os.Getenv(mergeEnvMarket),
				os.Getenv(mergeEnvCached), resume, upgradePathFrom(m.c, m.c.frame.home), os.Getenv(mergeEnvStdinTTY), os.Getenv(mergeEnvErrTTY)})
		},
		CIData:  fixmain.CIData,
		Release: m.releaseClaim,
		Reconcile: func() int {
			code, _ := s.Reconcile(m.ppid)
			return code
		},
	}
}

// commits is `gh pr view <n> --repo <repo> --json commits | json "len(d['commits'])"`: how many commits
// the PR has, gh's stderr passed on.
func (m *mergeRun) commits(n, repo string) (string, error) {
	r := mergeHost.Run(m.c.readCtx(), "pr", "view", n, "--repo", repo, "--json", "commits")
	_, _ = m.c.stderr.Write(r.Stderr)
	if !mergeRan(r.NoStart, r.CutShort, r.Signal, r.Exit) {
		return "", errors.New("gh pr view " + n + " --repo " + repo + " failed")
	}
	var v struct {
		Commits []json.RawMessage `json:"commits"`
	}
	if err := json.Unmarshal(r.Stdout, &v); err != nil {
		return "", err
	}
	return strconv.Itoa(len(v.Commits)), nil
}
