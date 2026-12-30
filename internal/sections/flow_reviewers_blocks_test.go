package sections

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

// flowReviewersBlocksRun runs the section from since to the end of time, with --epic when epic is not
// empty. findings are findings.tsv's rows, their cells split on spaces and "." an empty one. builds are
// outcomes' rows, split the same way: date, slug, epic, PR, state, mergedAt and tells_findings.
func flowReviewersBlocksRun(t *testing.T, since, epic string, builds, findings []string) string {
	t.Helper()
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex lead skeptic split-critic escaped")
	tabs := func(lines []string, end string) string {
		var b strings.Builder
		for _, l := range lines {
			cells := strings.Split(l, " ")
			for i, c := range cells {
				if c == "." {
					cells[i] = ""
				}
			}
			b.WriteString(strings.Join(cells, "\t") + end)
		}
		return b.String()
	}
	args := make([]string, len(FlowKeys))
	args[0], args[1], args[2], args[4], args[5] = since, "9999-12-30", epic, "/p/.swarm/events.tsv", "/p/.swarm/findings.tsv"
	env := map[string]string{envRows: "date\tslug\tepic\tpr\tpr_state\tmerged_at\ttells_findings\tstarted\trework\n" + tabs(builds, "\t\t0\n")}
	store := flowReviewersStore{eventsStore{fsys: fstest.MapFS{"p/.swarm/findings.tsv": &fstest.MapFile{Data: []byte(tabs(findings, "\n"))}}}}
	var out, errOut bytes.Buffer
	code := flowReviewers(Input{Name: flowReviewersName, Args: args, Getenv: func(k string) string { return env[k] },
		Store: store, Host: &flowReviewersHost{}, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stderr %q; want exit 0 and no stderr", code, errOut.String())
	}
	return out.String()
}

// flowReviewersBlocksText is lines as the section prints them, a tab for each space, between the counts
// table's header and the merged-without-codex block with no PR in it.
func flowReviewersBlocksText(lines ...string) string {
	all := append(append([]string{"reviewer kind raised fixed declined stale decline_rate rework deferred"}, lines...),
		"", "merged_without_codex pr merged rounds", "none", "")
	return strings.ReplaceAll(strings.Join(all, "\n"), " ", "\t")
}

// The counts, the rounds per PR, the split block and --epic's PRs, as the section's whole text. If an
// escaped row counted, vacuous's rows and all all grow. If a PR's builds stopped adding up, #3 has 2 rounds,
// not 3. If --epic or --since picked other PRs for one block than for the next, the last three cases change.
// If a finding whose kind is the word all joined a total, that total counts it twice. If the section
// dropped internal/reviewers' split block, the split case loses it.
func TestFlowReviewersBlocks(t *testing.T) {
	const rounds = "\nprs rounds rounds_per_pr max_rounds\n"
	// a sent three rounds of findings, b none. The first two rows are from before rows had an outcome or a
	// reviewer.
	ab := []string{"2026-10-01 a . o/r#1 OPEN . 3", "2026-10-01 b . o/r#2 OPEN . 0"}
	mixed := []string{
		"2026-09-30 nit o/r#1 t", "2026-10-01 scope o/r#1 t declined",
		"2026-10-02 vacuous o/r#1 t fixed codex", "2026-10-02 vacuous o/r#2 t declined codex",
		"2026-10-03 vacuous https://github.com/o/r/pull/2 t declined codex", "2026-10-03 nit o/r#2 t declined codex",
		"2026-10-03 nit o/r#2 t fixed lead", "2026-10-03 missing-check o/r#1 t fixed lead",
		"2026-10-03 plan-gap o/r#1 t declined skeptic nit", "2026-10-03 vacuous o/r#1 t escaped escaped",
	}
	named := []string{"codex all 4 1 3 0 75% 0 0", "codex vacuous 3 1 2 0 67% 0 0", "codex nit 1 0 1 0 100% 0 0",
		"lead all 2 2 0 0 0% 0 0", "lead missing-check 1 1 0 0 0% 0 0", "lead nit 1 1 0 0 0% 0 0",
		"skeptic all 1 0 1 0 100% 0 0", "skeptic plan-gap 1 0 1 0 100% 0 0"}
	counts := func(more ...string) []string { return append(named[:len(named):len(named)], more...) }
	// c was built twice on one PR; d twice, each build on a PR of its own.
	cd := []string{"2026-10-01 c ec u/pull/3 OPEN . 1", "2026-10-02 c ec u/pull/3 OPEN . 2",
		"2026-10-01 d ed u/pull/4 CLOSED . 1", "2026-10-02 d ed u/pull/5 OPEN . 4"}
	cdFound := []string{"2026-10-02 vacuous u/pull/3 t declined codex", "2026-10-02 nit u/pull/4 t fixed codex", "2026-10-02 nit u/pull/5 t declined lead"}
	ed := []string{"codex all 1 1 0 0 0% 0 0", "codex nit 1 1 0 0 0% 0 0", "lead all 1 0 1 0 100% 0 0", "lead nit 1 0 1 0 100% 0 0",
		"all nit 2 1 1 0 50% 0 0", "all all 2 1 1 0 50% 0 0"}
	// Only a declined row whose reason is deferred counts as deferred: one on ee's PR, two on ef's.
	ef := []string{"2026-10-01 e ee o/r#6 OPEN . 0", "2026-10-01 f ef o/r#7 OPEN . 0"}
	deferred := []string{"2026-10-02 dup o/r#6 t fixed codex", "2026-10-02 dup o/r#6 t declined codex nit", "2026-10-02 dup o/r#6 t declined codex deferred",
		"2026-10-02 dup o/r#7 t declined codex deferred", "2026-10-02 dup o/r#7 t declined codex deferred"}
	for _, c := range []struct {
		name, since, epic string
		builds, findings  []string
		want              []string
	}{
		{"rows of 4 to 7 fields per reviewer and kind, an escaped one nowhere", "0000-00-00", "", ab, mixed,
			counts("unknown all 2 1 1 0 50% 0 0", "unknown scope 1 0 1 0 100% 0 0", "unknown nit 1 1 0 0 0% 0 0",
				"all vacuous 3 1 2 0 67% 0 0", "all nit 3 2 1 0 33% 0 0", "all plan-gap 1 0 1 0 100% 0 0", "all scope 1 0 1 0 100% 0 0",
				"all missing-check 1 1 0 0 0% 0 0", "all all 9 4 5 0 56% 0 0", rounds+"2 3 1.5 3")},
		{"--since drops the row of the day before", "2026-10-01", "", ab, mixed,
			counts("unknown all 1 0 1 0 100% 0 0", "unknown scope 1 0 1 0 100% 0 0",
				"all vacuous 3 1 2 0 67% 0 0", "all nit 2 1 1 0 50% 0 0", "all plan-gap 1 0 1 0 100% 0 0", "all scope 1 0 1 0 100% 0 0",
				"all missing-check 1 1 0 0 0% 0 0", "all all 8 3 5 0 63% 0 0", rounds+"2 3 1.5 3")},
		{"a kind named all is a kind of its own, and no build gives zero rounds", "0000-00-00", "", nil,
			[]string{"2026-10-02 all o/r#1 t fixed codex", "2026-10-02 nit o/r#1 t declined codex"},
			[]string{"codex all 2 1 1 0 50% 0 0", "codex nit 1 0 1 0 100% 0 0", "codex all 1 1 0 0 0% 0 0",
				"all nit 1 0 1 0 100% 0 0", "all all 1 1 0 0 0% 0 0", "all all 2 1 1 0 50% 0 0", rounds + "0 0 0 0"}},
		{"the split block", "0000-00-00", "", nil, []string{"2026-10-03 split-order o/r#9 t fixed split-critic", "2026-10-04 split-gap o/r#9 t escaped escaped"},
			[]string{"split-critic all 1 1 0 0 0% 0 0", "split-critic split-order 1 1 0 0 0% 0 0", "all split-order 1 1 0 0 0% 0 0", "all all 1 1 0 0 0% 0 0",
				"\nsplit critic_fixed critic_declined escaped_split_gaps\no/r#9 1 0 1", rounds + "0 0 0 0"}},
		{"deferred over both epics", "0000-00-00", "", ef, deferred, []string{"codex all 5 1 4 0 80% 0 3", "codex dup 5 1 4 0 80% 0 3",
			"all dup 5 1 4 0 80% 0 3", "all all 5 1 4 0 80% 0 3", rounds + "2 0 0 0"}},
		{"deferred in one epic", "0000-00-00", "ee", ef, deferred, []string{"codex all 3 1 2 0 67% 0 1", "codex dup 3 1 2 0 67% 0 1",
			"all dup 3 1 2 0 67% 0 1", "all all 3 1 2 0 67% 0 1", rounds + "1 0 0 0", "\npr\no/r#6"}},
		{"builds on one PR add up, and builds on their own keep their own", "0000-00-00", "", cd, cdFound,
			[]string{"codex all 2 1 1 0 50% 0 0", "codex vacuous 1 0 1 0 100% 0 0", "codex nit 1 1 0 0 0% 0 0", "lead all 1 0 1 0 100% 0 0", "lead nit 1 0 1 0 100% 0 0",
				"all nit 2 1 1 0 50% 0 0", "all vacuous 1 0 1 0 100% 0 0", "all all 3 1 2 0 67% 0 0", rounds + "3 8 2.7 4"}},
		{"--epic counts its PR alone", "0000-00-00", "ec", cd, cdFound, []string{"codex all 1 0 1 0 100% 0 0", "codex vacuous 1 0 1 0 100% 0 0",
			"all vacuous 1 0 1 0 100% 0 0", "all all 1 0 1 0 100% 0 0", rounds + "1 3 3 3", "\npr\nu/pull/3"}},
		{"--epic's PRs are those of either block: #4 has a finding in the window, and its build is before it", "2026-10-02", "ed", cd, cdFound,
			append(ed[:len(ed):len(ed)], rounds+"1 4 4 4", "\npr\nu/pull/4\nu/pull/5")},
		{"--epic with nothing counted lists no PR", "2026-10-03", "ed", cd, cdFound, []string{"all all 0 0 0 0 - 0 0", rounds + "0 0 0 0", "\npr"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, want := flowReviewersBlocksRun(t, c.since, c.epic, c.builds, c.findings), flowReviewersBlocksText(c.want...); got != want {
				t.Errorf("printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The yield of each round, and the round each story's review stopped in. Round 0 is a board PR's, and no
// story's. b stopped in round 2, its last row's. a sent three rounds, so it stopped in round 4, which logged
// no row until its fix there. If the stop round read only the window's rows, the third case forgets that fix.
// If gh's MERGED needed a mergedAt, a would be unmerged. If a row with no round printed the blocks, the
// last case would have them.
func TestFlowReviewersBlocksByRound(t *testing.T) {
	const byRound, stops = "round\treviewer\t", "story\tpr\t"
	builds := func(a, b string) []string {
		return []string{"2026-10-01 a . o/r#1 " + a + " 3", "2026-10-01 b . o/r#2 " + b + " 1"}
	}
	merged := "MERGED 2026-10-04T00:00:00Z"
	nit := "2026-10-03 k o/r#2 t declined codex nit 2"
	findings := []string{"2026-10-02 k o/r#2 t fixed codex . 1", "2026-10-02 k o/r#2 t fixed codex . 1", "2026-10-02 k o/r#2 t fixed codex . 1",
		"2026-10-02 k o/r#2 t declined codex nit 1", "2026-10-02 k o/r#2 t declined codex nit 1", nit, nit, nit, nit,
		"2026-10-03 k o/r#2 t declined codex deferred 2", "2026-10-02 plan-gap o/r#9 t fixed skeptic . 0",
		"2026-10-01 old o/r#1 t fixed lead", "2026-10-03 k o/r#1 t fixed lead . 3"}
	more := append(findings[:len(findings):len(findings)], "2026-10-03 k o/r#1 t fixed lead . 4", "2026-10-04 k o/r#1 t declined lead nit 4")
	tab := func(lines ...string) string { return strings.ReplaceAll(strings.Join(lines, "\n"), " ", "\t") }
	head, stopHead := "round reviewer fixed declined nit out-of-scope wrong deferred share_fixed", "story pr stopped_round why"
	for _, c := range []struct {
		name, since      string
		builds, findings []string
		rounds, stops    string
	}{
		{"by round, and a pass after the last round that logged a row", "0000-00-00", builds(merged, merged), findings,
			tab(head, "0 skeptic 1 0 0 0 0 0 100%", "0 all 1 0 0 0 0 0 100%", "1 codex 3 2 2 0 0 0 60%", "1 all 3 2 2 0 0 0 60%",
				"2 codex 0 5 4 0 0 1 0%", "2 all 0 5 4 0 0 1 0%", "3 lead 1 0 0 0 0 0 100%", "3 all 1 0 0 0 0 0 100%",
				"unknown lead 1 0 0 0 0 0 100%", "unknown all 1 0 0 0 0 0 100%"),
			tab(stopHead, "a o/r#1 4 pass", "b o/r#2 2 pass")},
		{"an open PR is unmerged, and MERGED with no mergedAt is merged, after a fix in its stop round", "2026-10-03", builds("MERGED .", "OPEN ."), more,
			tab(head, "2 codex 0 5 4 0 0 1 0%", "2 all 0 5 4 0 0 1 0%", "3 lead 1 0 0 0 0 0 100%", "3 all 1 0 0 0 0 0 100%",
				"4 lead 1 1 1 0 0 0 50%", "4 all 1 1 1 0 0 0 50%"),
			tab(stopHead, "a o/r#1 4 merged-after-fixes", "b o/r#2 2 unmerged")},
		{"the window picks the PRs, and the stop round reads every row", "2026-10-04", builds(merged, merged), more,
			tab(head, "4 lead 0 1 1 0 0 0 0%", "4 all 0 1 1 0 0 0 0%"), tab(stopHead, "a o/r#1 4 merged-after-fixes")},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := flowReviewersBlocksRun(t, c.since, "", c.builds, c.findings)
			if got := flowReviewersStaleBlock(t, out, byRound); got != c.rounds {
				t.Errorf("the by-round table:\n%s\nwant:\n%s", got, c.rounds)
			}
			if got := flowReviewersStaleBlock(t, out, stops); got != c.stops {
				t.Errorf("the stop rounds:\n%s\nwant:\n%s", got, c.stops)
			}
		})
	}
	out := flowReviewersBlocksRun(t, "0000-00-00", "", builds(merged, merged), []string{"2026-10-01 old o/r#1 t fixed lead"})
	if strings.Contains(out, "\n"+byRound) || strings.Contains(out, "\n"+stops) {
		t.Errorf("with no row that has a round, a block of rounds:\n%s", out)
	}
}
