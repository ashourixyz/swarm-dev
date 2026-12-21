package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reviewBriefPR and reviewBriefHead are the PR and head the entry's tests review.
const (
	reviewBriefPR   = "https://github.com/o/proj/pull/7"
	reviewBriefHead = "0123456789abcdef0123456789abcdef01234567"
)

// reviewBriefProject is a project at root/proj with story s1 of epic e under docs/, stacked on p (its
// stacked event, then its ok story row), and the frame binary_run hands _review-brief for it, with
// the config lines given as SWARMDEV_CFG_ names. It returns the project and that frame.
func reviewBriefProject(t *testing.T, cfg ...string) (string, []string) {
	t.Helper()
	proj := filepath.Join(t.TempDir(), "proj")
	files := map[string]string{
		"docs/stories/s1.md": "---\nstatus: review\nkind: code\nepic: e\ntouches: [a.sh]\n---\n\n# s1\n\n**Done when:**\n- it holds\n",
		"docs/epics/e.md":    "---\nstatus: active\n---\n\n# e\n",
		".swarm/events.tsv":  "2026-12-01T00:00:00Z\tstacked\ts1\tw:9\tok (on p)\n2026-12-01T00:05:00Z\tstory\ts1\tw:9\tok\n",
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(proj, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proj, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"SWARMDEV_HOME=" + filepath.Dir(proj) + "/plugin", "SWARMDEV_PROJECT=" + proj, "SWARMDEV_BOARD=" + proj + "/docs",
		"SWARMDEV_BOARD_REL=docs/", "SWARMDEV_BOARD_IN_REPO=0", "SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog-proj",
		"SWARMDEV_EVENTS_LOG=" + proj + "/.swarm/events.tsv", "SWARMDEV_FINDINGS_LOG=" + proj + "/.swarm/findings.tsv",
		"SWARMDEV_CAP_ROUND=2", "SWARMDEV_MERGE_CI_SECONDS=1800", "SWARMDEV_MERGE_BASE_ROUNDS=3",
		"SWARMDEV_PROJECT_BRIEF=" + proj + "/.claude/swarm/brief.md"}
	for _, c := range cfg {
		env = append(env, "SWARMDEV_CFG_"+c)
	}
	return proj, env
}

// _review-brief prints the review agent's brief from the frame's fields and settings, read once: the
// round given (2, so the round cap), the stack note for p, epic e's conductor in the stop note, the bot
// gate for codex_minutes under codex = off, merge's CI wait in whole minutes and the ladder's lines, with
// ProjectRules' warning on stderr. It exits 0 and writes nothing. With no round it reviews round 1. If
// the entry drops a field, a setting, the parents or the conductor, this goes red.
func TestReviewBriefEntry(t *testing.T) {
	proj, env := reviewBriefProject(t, "codex=off", "codex_minutes=7", "escalate_ladder=sonnet,opus")
	findings := proj + "/.swarm/reviews/s1.md"
	got := runFixture(t, env, "", "_review-brief", "s1", reviewBriefPR, "main", findings, reviewBriefHead, "2")
	start := "Review " + reviewBriefPR + ", the PR of story s1, at its head " + reviewBriefHead + ", in this worktree."
	for _, want := range []string{
		"This is review round 2 of the story: its gates are the green step, the dropped-lines check and the review bot's comments",
		"Round cap (from round 2):",
		"This story is stacked on p: their branches (origin/story/p) are in its diff against origin/main,",
		" tell conduct-e note " + proj + "/.swarm/reviews/s1.stop.md`",
		"for at most 7 minutes",
		"waits up to 30 minutes for that new head's CI, 3 rounds at most",
		"When it also prints `stepped up: s1`",
		"The story touches: [a.sh]",
		"Its **Done when:**\n- it holds\n",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("the brief lacks %q", want)
		}
	}
	missing := "swarm: " + filepath.Dir(proj) + "/plugin/rules.md is missing, so this brief carries none of swarm-dev's rules\n"
	if got.code != 0 || !strings.HasPrefix(got.stdout, start) || got.stderr != missing || len(got.writes) != 0 {
		t.Errorf("_review-brief: code %d, first line %q, stderr %q, writes %v; want 0, %q, %q, none",
			got.code, strings.SplitN(got.stdout, "\n", 2)[0], got.stderr, got.writes, start, missing)
	}
	got = runFixture(t, env, "", "_review-brief", "s1", reviewBriefPR, "main", findings, reviewBriefHead)
	if got.code != 0 || !strings.Contains(got.stdout, "This is review round 1 of the story") || strings.Contains(got.stdout, "Round cap") {
		t.Errorf("no round: code %d; want 0 and round 1's line with no round cap:\n%s", got.code, got.stdout)
	}
}

// An argument short, too many or empty, a round or codex_minutes that is no whole number (the latter
// only while codex is off for builders, as only the bot gate quotes it) and a frame field missing each
// exit exitUsage with one line and no brief; a frame with no backlog conductor's name exits as
// _story-conductor does, with its line. If the entry prints a brief past any of them, this goes red.
func TestReviewBriefEntryRefuses(t *testing.T) {
	proj, env := reviewBriefProject(t, "codex=off", "codex_minutes=x")
	codexOn := append(reviewBriefWithout(env, "SWARMDEV_CFG_codex="), "SWARMDEV_CFG_codex=on")
	f := proj + "/.swarm/reviews/s1.md"
	args := []string{"s1", reviewBriefPR, "main", f, reviewBriefHead}
	usage := "swarm: _review-brief takes <slug> <PR URL> <base> <findings file> <head> [round], and was given "
	for _, c := range []struct {
		name string
		env  []string
		args []string
		code int
		want string
	}{
		{"four arguments", env, args[:4], exitUsage, usage + `"s1 ` + reviewBriefPR + ` main ` + f + `"` + "\n"},
		{"seven arguments", env, append(append([]string{}, args...), "1", "x"), exitUsage, usage},
		{"an empty slug", env, append([]string{""}, args[1:]...), exitUsage, usage},
		{"a round that is no number", env, append(append([]string{}, args...), "two"), exitUsage,
			"swarm: _review-brief: the round is \"two\", not a whole number\n"},
		{"codex_minutes no number under codex = off", env, args, exitUsage,
			"swarm: _review-brief: codex_minutes is not a whole number: \"x\"\n"},
		{"no CAP_ROUND field", reviewBriefWithout(env, "SWARMDEV_CAP_ROUND="), args, exitUsage, "swarm: _review-brief: SWARMDEV_CAP_ROUND is unset"},
		{"no backlog conductor", reviewBriefWithout(codexOn, "SWARMDEV_BACKLOG_CONDUCTOR="), args, 1,
			"swarm: _story-conductor: "},
	} {
		got := runFixture(t, c.env, "", append([]string{"_review-brief"}, c.args...)...)
		if got.code != c.code || got.stdout != "" || !strings.HasPrefix(got.stderr, c.want) || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, one line starting %q", c.name, got.code, got.stdout, got.stderr, c.code, c.want)
		}
	}
	// Under codex on the bot gate is not printed, so a codex_minutes that is no number is never read.
	got := runFixture(t, codexOn, "", append([]string{"_review-brief"}, args...)...)
	if got.code != 0 || !strings.Contains(got.stdout, "Then check the PR body, the round's last gate.") {
		t.Errorf("codex on, codex_minutes x: code %d, stderr %q; want 0 and the codex loop gate", got.code, got.stderr)
	}
}

// reviewBriefWithout is env without the names starting with prefix.
func reviewBriefWithout(env []string, prefix string) []string {
	var out []string
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return out
}
