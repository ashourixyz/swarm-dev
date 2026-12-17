package watch

import (
	"errors"
	"testing"
)

// A list that fails is said once over two polls, and no poll it failed on says epic-done, though the
// epic has no agent work left; the third lists, and epic-done follows its uncached list
// (fx_watch_list_failed).
func TestEpicFailedListBlocksEpicDone(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.reads.rest = []loopTestList{{err: errors.New("gh: HTTP 502")}, {err: errors.New("gh: HTTP 502")}, {}}
	g.stop = 3
	loopTestOK(t, g.run())
	loopTestIs(t, "epic-done: fin has no agent work left\n", g.out.String())
	loopTestIs(t, "swarm: watch: the GraphQL read of o/svc failed (stub gh: GraphQL is off), so polls read it by REST until one succeeds\n"+
		"swarm: watch: gh cannot list o/svc's open PRs: gh: HTTP 502\n", g.err.String())
	loopTestIs(t, []string{"0.120", "0.120"}, g.sleeps)
	loopTestIs(t, 1, g.reads.count("epic o/svc"), "epic-done's uncached list is read only on a poll that listed every repo")
}

// The poll's list shows no PR of the epic, but its uncached list does: no epic-done until an uncached
// list shows none (fx_watch_epic_done, its uncached list a poll later).
func TestEpicDoneAfterAnUncachedList(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.reads.gql = []GraphQLList{loopTestGQL()}
	g.reads.epic = []loopTestList{{rows: []Row{{Number: 2, Head: loopTestSha, Branch: "story/y"}}}, {}}
	g.stop = 2
	loopTestOK(t, g.run())
	loopTestIs(t, "epic-done: fin has no agent work left\n", g.out.String())
	loopTestNone(t, g.err.String())
	loopTestIs(t, []string{"0.120"}, g.sleeps)
	loopTestIs(t, []string{"graphql o/svc", "epic o/svc", "graphql o/svc", "epic o/svc"}, g.reads.calls)
}

// A story added to the epic since the watch started names another repo: it is resolved once it can
// be, and never again, and its uncached list read too; a resolve that fails is said once and holds
// epic-done. The third poll's uncached list of o/svc still shows the epic's PR, so the fourth says it.
func TestEpicDoneReadsTheEpicsNewRepos(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.reads.gql = []GraphQLList{loopTestGQL()}
	g.l.EpicNames = func(string) ([]string, error) { return []string{"svc", "api"}, nil }
	resolves := 0
	g.l.Resolve = func(name string) (string, error) {
		resolves++
		if resolves < 3 {
			return "", errors.New("no GitHub origin for /r/api")
		}
		return "o/api", nil
	}
	g.reads.epic = []loopTestList{{rows: []Row{{Number: 2, Head: loopTestSha, Branch: "story/y"}}}, {}}
	g.stop = 4
	loopTestOK(t, g.run())
	loopTestIs(t, "epic-done: fin has no agent work left\n", g.out.String())
	loopTestIs(t, "swarm: watch: repo api, which a story of epic fin names, cannot be resolved (no GitHub origin for /r/api), so whether epic fin has no agent work left is unknown; polling on\n", g.err.String())
	loopTestIs(t, 1, g.reads.count("epic o/api"))
	loopTestIs(t, 3, resolves)
}

// A list that fails again after a poll that listed the repo by GraphQL is said again: either list
// clears the said-once key.
func TestEpicListFailureSaidAgainAfterAGraphQLList(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.workFor = true
	g.reads.gql = []GraphQLList{{Why: loopTestOff}, loopTestGQL(), {Why: loopTestOff}}
	g.reads.rest = []loopTestList{{err: errors.New("gh: HTTP 502")}}
	g.stop = 3
	loopTestCanceled(t, g.run())
	off := "swarm: watch: the GraphQL read of o/svc failed (stub gh: GraphQL is off), so polls read it by REST until one succeeds\n"
	list := "swarm: watch: gh cannot list o/svc's open PRs: gh: HTTP 502\n"
	loopTestIs(t, off+list+off+list, g.err.String())
}
