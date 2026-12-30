package main

// base_union.go is the wiring of merge's own merge of the base on a conflict only in list files,
// internal/merge's Union, which merge runs in-process as BaseUpdate's resolver, through baseUnionDeps.

import (
	"context"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/listfile"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// baseUnionDeps is what merge.Union reads through for the frame's project: git through repo under
// stop, the refs dropped through a git no stop ends, so a signal's stop still leaves no ref, gh
// through host, the clone repos_dir names, and listfile.Is as the list-file test. BaseUpdate's
// resolver runs Union through it too.
func baseUnionDeps(c *call, repo func(context.Context) iface.Repo, host iface.CodeHost, stop context.Context) merge.UnionDeps {
	return merge.UnionDeps{
		Fetch: merge.PRFetchDeps{Repo: repo(stop), Drop: repo(context.Background()), Host: host, Nap: clock.Nap, Stop: stop,
			RepoDir: func(name string) (string, error) {
				return base.RepoDir(c.store, c.frame.project, c.frame.setting(reposDirKey), name)
			}},
		Store: c.store, IsList: listfile.Is,
	}
}
