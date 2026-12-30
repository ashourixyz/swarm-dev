package main

// This test covers which PRs in review the swarm merges itself (next_reads_rows.go), on next_arms_test.go's
// fixture project. next's TestMergeRowsSelf holds the rows given that answer.

import (
	"io"
	"os"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If an epic, a story with two PRs, or one swarm.sh merge handed to the user since its review, loses its row, no
// one is asked to merge it. If a grant over the story is not read, or merge_costs is not, the user is asked for a merge the swarm makes.
// If a story whose costs cannot be read counts as free, a PR that may cost money has no row. Each goes red.
func TestNextReadsRows(t *testing.T) {
	const pull = "https://github.com/o/svc/pull/"
	const row, costly = "  awaiting your merge: s " + pull, "  awaiting your merge (costs money): s " + pull
	for _, tc := range []struct {
		name, merge, front string // front is the item's front matter past its status and kind
		costs              string // merge_costs
		epic               bool   // the item is epic s, not story s
		granted, locked    bool   // s's HLD grants merge; another story on the board cannot be read
		events             string
		self               bool
		want               []string
	}{
		{name: "merge = agent, one PR", merge: "agent", front: "prs: " + pull + "7\n", self: true},
		{name: "merge = agent, two PRs", merge: "agent", front: "prs: " + pull + "7 " + pull + "8\n", want: []string{row + "7 " + pull + "8"}},
		{name: "merge = agent, an epic", merge: "agent", front: "prs: " + pull + "7\n", epic: true, want: []string{"  awaiting your merge: epic s " + pull + "7"}},
		{name: "merge = agent, merge_costs = on, costs money", merge: "agent", costs: "on", front: "costs: money\nprs: " + pull + "7\n", self: true},
		{name: "merge = human, no grant", merge: "human", front: "prs: " + pull + "7\n", want: []string{row + "7"}},
		{name: "merge = human, granted", merge: "human", front: "epic: g\nprs: " + pull + "7\n", granted: true, self: true},
		{name: "merge = human, granted, costs money", merge: "human", front: "epic: g\ncosts: money\nprs: " + pull + "7\n", granted: true,
			self: true, want: []string{costly + "7"}},
		{name: "merge = agent, held since its review", merge: "agent", front: "prs: " + pull + "7\n",
			events: "2026-11-01T10:00:00Z\treview\ts\t-\tok\n2026-11-01T10:05:00Z\tmerge\ts\t-\theld: it waits on the user's merge\n",
			want:   []string{row + "7"}},
		{name: "merge = agent, a story that cannot be read", merge: "agent", front: "prs: " + pull + "7\n", locked: true,
			self: true, want: []string{costly + "7"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.locked && os.Geteuid() == 0 {
				t.Skip("root reads a file whatever its mode")
			}
			fx := nextArmsSetup(t)
			t.Setenv("PATH", fx.root+"/bin:"+os.Getenv("PATH"))
			t.Setenv("NEXT_ARMS_ROOT", fx.root)
			s := fx.proj + "/docs/stories/s.md"
			if tc.epic {
				s = fx.proj + "/docs/epics/s.md"
			}
			nextArmsWrite(t, s, "---\nstatus: review\nkind: code\n"+tc.front+"---\n")
			nextArmsWrite(t, fx.proj+"/.swarm/events.tsv", tc.events)
			if tc.granted {
				nextArmsWrite(t, fx.proj+"/docs/hld/h.md", "---\nstatus: agreed\ngrants: [merge]\n---\n")
				nextArmsWrite(t, fx.proj+"/docs/epics/g.md", "---\nstatus: active\nhld: h\n---\n")
			}
			if tc.locked {
				o := fx.proj + "/docs/stories/o.md"
				nextArmsWrite(t, o, "---\nstatus: ready\nkind: code\nprs: "+pull+"9\n---\n")
				if err := os.Chmod(o, 0); err != nil {
					t.Fatal(err)
				}
			}
			c := &call{stdout: io.Discard, stderr: io.Discard, store: store.Files{}, frame: frame{project: fx.proj, board: fx.proj + "/docs",
				env: statusArmsFrameEnv(fx), eventsLog: fx.proj + "/.swarm/events.tsv", settings: []setting{{key: mergeKey, value: tc.merge}, {key: mergeCostsKey, value: tc.costs}}}}
			if got := nextReadsRowsSelf(c, nextReadsRowsReader(c), s); got != tc.self {
				t.Errorf("the swarm merges s's PRs: %v; want %v", got, tc.self)
			}
			// nextReadsRowsMerge gives one text per file, "" for a file with no row.
			want := []string{""}
			if tc.want != nil {
				want = tc.want
			}
			if got := nextReadsRowsMerge(c, []string{s}, nil); !slices.Equal(got, want) {
				t.Errorf("rows %q; want %q", got, want)
			}
		})
	}
}
