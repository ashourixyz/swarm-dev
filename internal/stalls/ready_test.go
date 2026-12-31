package stalls

import "testing"

// readyBoard is a board with story s ready, its PR's head abc a pass in its findings file, in epic e
// under the agreed HLD h, which grants grants, and story p, which s depends on, costing parentCosts.
func readyBoard(merge, grants, parentCosts string) Board {
	pass := &Review{Text: "head: abc\n\n## Findings\n\nnone\n"}
	return Board{Merge: merge,
		Stories: map[string]Story{
			"s": {FM: map[string]string{"status": "ready", "kind": "code", "epic": "e", "depends_on": "[p]"},
				PR: &PR{URL: "https://github.com/o/r/pull/7", Head: "abc", Green: true}, Review: pass},
			"p": {FM: map[string]string{"status": "review", "kind": "code"}, Costs: parentCosts},
		},
		EpicFM: map[string]map[string]string{"e": {"status": "active", "hld": "h"}},
		HLDs:   map[string]map[string]string{"h": {"status": "agreed", "grants": grants}},
	}
}

// If Merger stops reading the HLD's merge grant, or stops walking a stacked PR's parents for a
// costs: hold, or lets merge_costs lift the hold under a grant, the line names the wrong merger and
// this goes red.
func TestMerger(t *testing.T) {
	for name, tc := range map[string]struct {
		b    Board
		want string
	}{
		"agent":                     {readyBoard("agent", "[]", ""), "the swarm (merge = agent)"},
		"agent, parent costs money": {readyBoard("agent", "[]", "money"), "the user (held: p costs money)"},
		"human, no grant":           {readyBoard("", "[epics]", ""), "the user (merge = human, and no HLD grants merge for it)"},
		"human, grant":              {readyBoard("", "[epics, merge]", ""), "the swarm (HLD h grants merge to its stories; swarm.sh grants https://github.com/o/r/pull/7 checks its files)"},
		"human, grant, odd costs":   {readyBoard("", "[merge]", "maybe"), "the user (held: p has costs: maybe, not money or none)"},
	} {
		if got := tc.b.Merger("s"); got != tc.want {
			t.Errorf("%s: Merger = %q, want %q", name, got, tc.want)
		}
	}
	b := readyBoard("agent", "[]", "money")
	b.MergeCosts = "on"
	if got := b.Merger("s"); got != "the swarm (merge = agent)" {
		t.Errorf("merge_costs = on: Merger = %q, want the swarm", got)
	}
	b.Merge = ""
	b.HLDs["h"]["grants"] = "[merge]"
	if got := b.Merger("s"); got != "the user (held: p costs money)" {
		t.Errorf("merge_costs = on under an HLD grant: Merger = %q, want the costs: hold", got)
	}
}

// If the protected: hold is read for an entry at another head, a hold a later push cleared still
// names the user; if it is not read at all, a held PR reads as the swarm's. Either goes red here.
func TestMergerProtectedAtHead(t *testing.T) {
	b := readyBoard("agent", "[]", "")
	s := b.Stories["s"]
	s.FM["protected"] = "https://github.com/o/r/pull/7 old 1 .github/x.yml | https://github.com/o/r/pull/7 abc 2 hooks/y.sh"
	if got := b.Merger("s"); got != "the user (held by swarm.sh merge: hooks/y.sh)" {
		t.Errorf("Merger = %q, want the hold at abc", got)
	}
	s.FM["protected"] = "https://github.com/o/r/pull/7 old 1 .github/x.yml"
	if got := b.Merger("s"); got != "the swarm (merge = agent)" {
		t.Errorf("a hold at another head: Merger = %q, want the swarm", got)
	}
}

// If CostsValue stops reading a block list, a comment or case as costs_value does, a story that
// costs money reads as free and its PR is listed as the swarm's to merge.
func TestCostsValue(t *testing.T) {
	for text, want := range map[string]string{
		"---\ncosts: [Money] # cloud\n---\n":           "money",
		"---\ncosts:\n\n  # why\n  - \"money\"\n---\n": "money",
		"---\ncosts: none\n---\ncosts: money\n":        "none",
		"---\nstatus: ready\n---\n":                    "",
	} {
		if got := CostsValue(text); got != want {
			t.Errorf("CostsValue(%q) = %q, want %q", text, got, want)
		}
	}
}

// If --ready lists a pass whose findings file still lists a finding (a stopped step-up), or a head
// whose checks are not green, or stops following a head that swarm.sh merge made by merging the base
// in back to its reviewed head, the list says the wrong PRs wait only on a merge and this goes red.
func TestReadyLinesPassOnHead(t *testing.T) {
	events := "2026-01-01T00:00:00Z\tmerge\ts\t-\tbase-merged mid from abc ~~ version=1\n" +
		"2026-01-01T00:01:00Z\tbase-accepted\ts\t-\tnew from mid\n"
	for name, tc := range map[string]struct {
		head, findings, events string
		red, listed            bool
	}{
		"pass on the head":                       {"abc", "none", "", false, true},
		"pass on a head not green":               {"abc", "none", "", true, false},
		"pass with a finding left":               {"abc", "- step-up failed: fix x", "", false, false},
		"head made from the pass by base merges": {"new", "none", events, false, true},
		"head with no such record":               {"new", "none", "", false, false},
	} {
		b := readyBoard("agent", "[]", "")
		s := b.Stories["s"]
		s.PR.Head, s.PR.Green = tc.head, !tc.red
		s.FM["depends_on"] = "" // no open parent, which would hold it for a new review
		s.Review.Text = "head: abc\n\n## Findings\n\n" + tc.findings + "\n"
		b.BaseMerged, b.BaseAccepted = Carried(tc.events)
		got := ReadyLines(b)
		if listed := len(got) == 1; listed != tc.listed {
			t.Errorf("%s: ReadyLines = %q, want listed %v", name, got, tc.listed)
		}
	}
}

// If Merger stops validating an HLD's whole grants: value, an HLD hld_grants refuses still reads as
// granting merge; if the costs: walk skips a stacked_on: parent, a stacked PR reads as free. Either
// names the swarm where swarm.sh merge leaves the PR to the user, and this goes red.
func TestMergerGrantsAndStackedOn(t *testing.T) {
	for _, g := range []string{"[merge, deploy]", "[merge", "[merge # ]"} {
		if got := readyBoard("", g, "").Merger("s"); got != "the user (merge = human, and no HLD grants merge for it)" {
			t.Errorf("grants %q: Merger = %q, want the user", g, got)
		}
	}
	b := readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["s"].FM["stacked_on"] = "q"
	b.Stories["q"] = Story{FM: map[string]string{"status": "review"}, Costs: "money"}
	if got := b.Merger("s"); got != "the user (held: q costs money)" {
		t.Errorf("stacked on q, which costs money: Merger = %q, want the costs: hold", got)
	}
}

// If merge_protected = on stops lifting a recorded protected-path hold, or starts lifting an
// unreadable-files, dropped-lines or required-review hold, the line names the wrong merger and this goes red.
func TestMergerMergeProtected(t *testing.T) {
	for what, want := range map[string]string{
		"hooks/y.sh":                            "the swarm (merge = agent)",
		"unreadable: gh failed":                 "the user (held by swarm.sh merge: unreadable: gh failed)",
		"dropped base lines: 1, x":              "the user (held by swarm.sh merge: dropped base lines: 1, x)",
		"the repo requires an approving review": "the user (held by swarm.sh merge: the repo requires an approving review)",
	} {
		b := readyBoard("agent", "[]", "")
		b.MergeProtected = "on"
		b.Stories["s"].FM["protected"] = "https://github.com/o/r/pull/7 abc 2 " + what
		if got := b.Merger("s"); got != want {
			t.Errorf("merge_protected = on, hold %q: Merger = %q, want %q", what, got, want)
		}
	}
}

// If the costs: walk stops starting from every story whose prs: lists the PR, in any spelling, a PR
// another story lists while it costs money reads as the swarm's to merge, and this goes red.
func TestMergerPRStories(t *testing.T) {
	b := readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["m"] = Story{FM: map[string]string{"status": "review", "prs": "[https://github.com/x/y/pull/1,\t'https://github.com/O/R/pull/007']"}, Costs: "money"}
	if got := b.Merger("s"); got != "the user (held: m costs money)" {
		t.Errorf("Merger = %q, want m's costs: hold", got)
	}
}

// If Merger reads the HLD grant of the branch's story alone, a PR another story lists under no HLD
// reads as the swarm's; if it reads a protected: hold only on the branch's story, a hold swarm.sh
// merge recorded on an epic that lists the PR is missed. Either goes red here.
func TestMergerAcrossListingItems(t *testing.T) {
	b := readyBoard("", "[merge]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["o"] = Story{FM: map[string]string{"status": "review", "prs": "https://github.com/o/r/pull/7"}}
	if got := b.Merger("s"); got != "the user (merge = human, and no HLD grants merge for it)" {
		t.Errorf("another story under no HLD lists the PR: Merger = %q, want the user", got)
	}
	b = readyBoard("agent", "[]", "")
	b.EpicFM["e"]["protected"] = "https://github.com/O/R/pull/07 abc 2 .github/x.yml"
	if got := b.Merger("s"); got != "the user (held by swarm.sh merge: .github/x.yml)" {
		t.Errorf("a hold on epic e: Merger = %q, want the hold", got)
	}
}

// If green stops needing a CheckRun, or counts a pending run or a failed status as green, a head
// still in CI or red is listed as waiting only on a merge, and this goes red.
func TestOpenPRsGreen(t *testing.T) {
	for roll, want := range map[string]bool{
		`[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"StatusContext","state":"SUCCESS"}]`: true,
		`[{"__typename":"CheckRun","status":"IN_PROGRESS","conclusion":""}]`:                                                       false,
		`[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"FAILURE"}]`:                                                  false,
		`[{"__typename":"StatusContext","state":"SUCCESS"}]`:                                                                       false,
		`[]`: false,
	} {
		prs, err := OpenPRs([]byte(`[{"url":"u","headRefName":"story/s","headRefOid":"abc","statusCheckRollup":` + roll + `}]`))
		if err != nil || prs["s"].Green != want {
			t.Errorf("rollup %s: Green %v (err %v), want %v", roll, prs["s"].Green, err, want)
		}
	}
}

// If --ready lists a PR gh says conflicts with its base, a draft, or a stacked story still held for
// a new review or with a parent open, it says they wait only on a merge, and this goes red.
func TestReadyLinesConflictAndHeldBy(t *testing.T) {
	b := readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = "" // no open parent, so only the check under test leaves it out
	b.Stories["s"].PR.Conflicting = true
	if got := ReadyLines(b); len(got) != 0 {
		t.Errorf("a conflicting PR: ReadyLines = %q, want none", got)
	}
	b = readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["s"].FM["held_by"] = "p"
	if got := ReadyLines(b); len(got) != 0 {
		t.Errorf("held_by: p: ReadyLines = %q, want none", got)
	}
	b = readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["s"].PR.Draft = true
	if got := ReadyLines(b); len(got) != 0 {
		t.Errorf("a draft: ReadyLines = %q, want none", got)
	}
	b = readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	b.Stories["s"].FM["stacked_on"] = "p"
	if got := ReadyLines(b); len(got) != 0 {
		t.Errorf("stacked on p, open: ReadyLines = %q, want none", got)
	}
	b = readyBoard("agent", "[]", "")
	b.Stories["s"].FM["depends_on"] = ""
	if got := ReadyLines(b); len(got) != 1 {
		t.Errorf("the same board with none of these: ReadyLines = %q, want s listed", got)
	}
	prs, err := OpenPRs([]byte(`[{"url":"u","headRefName":"story/s","headRefOid":"abc","mergeable":"CONFLICTING","isDraft":true}]`))
	if err != nil || !prs["s"].Conflicting || !prs["s"].Draft {
		t.Errorf("OpenPRs: %v (err %v), want s conflicting and a draft", prs, err)
	}
}
