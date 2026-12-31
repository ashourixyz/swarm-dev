package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The frame testdata/review_gates/record.sh recorded bash under: CAP_ROUND 2, codex_minutes 7, the PR,
// its head, and the swarm.sh the brief names, printf %q's quoting of PROJECT_DIR and SWARM_HOME there.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/brief/testdata/review_gates/record.sh
const (
	reviewGatesURL   = "https://github.com/o/r/pull/7"
	reviewGatesHead  = "abc123"
	reviewGatesSwarm = `SWARM_PROJECT=/work/my\ project /plugins/swarm-dev/0.48.5/bin/swarm.sh`
	reviewGatesKinds = "duplicate-code,efficiency"
)

// reviewGatesWant is testdata/review_gates/<name>.txt, what bash printed.
func reviewGatesWant(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "review_gates", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// reviewGatesSame fails t when got is not want, bash's text.
func reviewGatesSame(t *testing.T, want, got string) {
	t.Helper()
	if got != want {
		t.Errorf("not bash's text:\ngot  %q\nwant %q", got, want)
	}
}

// reviewGatesNudge is the nudge file record.sh gave slug.
func reviewGatesNudge(slug string) string {
	return "/work/my project/.swarm/reviews/" + slug + ".nudge.md"
}

// reviewGatesBoard is ReviewGates over a board holding record.sh's two stories, high (risk: high) and
// plain (risk: low), with codex and builder_codex as given.
func reviewGatesBoard(t *testing.T, codex, builderCodex string) ReviewGates {
	t.Helper()
	board := t.TempDir()
	stories := filepath.Join(board, "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, risk := range map[string]string{"high": "high", "plain": "low"} {
		if err := os.WriteFile(filepath.Join(stories, slug+".md"), []byte("---\nkind: code\nrisk: "+risk+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return ReviewGates{Store: store.Files{}, Board: board, Project: "/work/my project", Codex: codex, BuilderCodex: builderCodex,
		ReviewVerify: "ci", CapRound: 2, CodexMinutes: 7}
}

func TestReviewGatesRoundLine(t *testing.T) {
	cases := []struct {
		file                              string
		codex, builderCodex, verify, kind string
		round                             int
	}{
		{"round-on-ci-1", "on", "on", "ci", "", 1},
		{"round-on-ci-2", "on", "on", "ci", "", 2},
		{"round-on-full-1", "on", "on", "full", "", 1},
		{"round-on-full-2", "on", "on", "full", "", 2},
		{"round-codex-off-1", "off", "on", "ci", "", 1},
		{"round-builder-off-1", "on", "off", "ci", "", 1},
		{"round-demote-1", "on", "on", "ci", reviewGatesKinds, 1},
		{"round-demote-2", "on", "on", "ci", reviewGatesKinds, 2},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			g := ReviewGates{Codex: c.codex, BuilderCodex: c.builderCodex, ReviewVerify: c.verify, DemoteKinds: c.kind, CapRound: 2}
			reviewGatesSame(t, reviewGatesWant(t, c.file), g.RoundLine(c.round))
		})
	}
}

// Every round, the first and each one review-agent --next prints, starts with the early red-run pass. If a
// round's line stops saying so, or the brief stops giving the command it names, a red run that has gone
// red stays open until the story passes: this goes red.
func TestReviewGatesRoundStartsWithRedRuns(t *testing.T) {
	for _, codex := range []string{"on", "off"} {
		for round := 1; round <= 3; round++ {
			got := ReviewGates{Codex: codex, BuilderCodex: "on", ReviewVerify: "ci", CapRound: 2}.RoundLine(round)
			if !strings.HasPrefix(got, "Start this round, before its gates, with the early red-run pass your brief gives (`_red-runs --early`)") {
				t.Errorf("codex %s, round %d: the round does not start with the early red-run pass: %q", codex, round, got)
			}
		}
	}
	if got := RedRunsEarly("plain", reviewGatesURL, reviewGatesSwarm); !strings.HasPrefix(got,
		"At the start of each round, before anything else in it, run `"+reviewGatesSwarm+" _red-runs --early plain "+reviewGatesURL+"`.\n") {
		t.Errorf("the brief's early red-run pass does not start with its command: %q", got)
	}
}

func TestReviewGatesFollowMoved(t *testing.T) {
	reviewGatesSame(t, reviewGatesWant(t, "follow-moved"), FollowMoved("plain", reviewGatesURL, reviewGatesSwarm))
}

func TestReviewGatesCodexLoopGate(t *testing.T) {
	g := reviewGatesBoard(t, "on", "on")
	for _, slug := range []string{"plain", "high"} {
		t.Run(slug, func(t *testing.T) {
			got, err := g.CodexLoopGate(slug, reviewGatesURL, reviewGatesNudge(slug), reviewGatesSwarm)
			if err != nil {
				t.Fatal(err)
			}
			reviewGatesSame(t, reviewGatesWant(t, "loop-"+slug), got)
		})
	}
}

func TestReviewGatesGate(t *testing.T) {
	cases := []struct{ file, codex, builderCodex string }{
		{"gate-on", "on", "on"},
		{"gate-codex-off", "off", "on"},
		{"gate-builder-off", "on", "off"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			g := reviewGatesBoard(t, c.codex, c.builderCodex)
			got, err := g.Gate("plain", reviewGatesURL, reviewGatesHead, reviewGatesNudge("plain"), reviewGatesSwarm)
			if err != nil {
				t.Fatal(err)
			}
			reviewGatesSame(t, reviewGatesWant(t, c.file), got)
		})
	}
}
