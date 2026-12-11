package stalls

import (
	"slices"
	"testing"
)

const reviewURL = "https://github.com/o/r/pull/7"

// reviewBoard is a board at now with stall_minutes 30 and story s, ready, whose review agent's brief
// is there and which has been idle since its last own work 31 minutes ago, with no review file. Its worktree
// is there, as its build started, so it gets no ready line.
func reviewBoard() Board {
	st := story("status=ready", "kind=code")
	st.Worktree = true
	st.Briefed = true
	st.ReviewAgent = &ReviewAgent{Idle: true, LastWork: now - 31*60, PR: reviewURL}
	b := board(map[string]Story{"s": st})
	b.StallMinutes = 30
	return b
}

const reviewIdle = "review-idle: s (review-s idle 30 min, no review file), exit: swarm.sh close review-s, then swarm.sh review-agent s " + reviewURL

// If any guard of ReviewIdleLines goes, the case it guards gets a line, and this goes red; if the
// line names the minutes elapsed, it changes between two reads and wait --lead wakes the lead each
// poll, which the second read catches.
func TestReviewIdleLine(t *testing.T) {
	b := reviewBoard()
	if got := Lines(b); !slices.Equal(got, []string{reviewIdle}) {
		t.Fatalf("an idle review agent with no review file:\n got %q\nwant %q", got, []string{reviewIdle})
	}
	b.Now += 45 * 60
	if got := Lines(b); !slices.Equal(got, []string{reviewIdle}) {
		t.Fatalf("the same agent 45 minutes later reads the same line:\n got %q\nwant %q", got, []string{reviewIdle})
	}
	for _, c := range []struct {
		name string
		edit func(b *Board)
	}{
		{"its review file is written", func(b *Board) { s := b.Stories["s"]; s.Findings = true; b.Stories["s"] = s }},
		{"its stop note is written", func(b *Board) { s := b.Stories["s"]; s.Stopped = true; b.Stories["s"] = s }},
		{"herdr shows it working", func(b *Board) { b.Stories["s"].ReviewAgent.Idle = false }},
		{"it waits on a background task", func(b *Board) { b.Stories["s"].ReviewAgent.Background = true }},
		{"its last own work is under stall_minutes old", func(b *Board) { b.Stories["s"].ReviewAgent.LastWork = now - 29*60 }},
		{"its session shows no own work", func(b *Board) { b.Stories["s"].ReviewAgent.LastWork = 0 }},
		{"no review agent of it is listed", func(b *Board) { s := b.Stories["s"]; s.ReviewAgent = nil; b.Stories["s"] = s }},
		{"it has no review brief", func(b *Board) { s := b.Stories["s"]; s.Briefed = false; b.Stories["s"] = s }},
		{"it is done", func(b *Board) { b.Stories["s"].FM["status"] = "done" }},
		{"it is a lead story", func(b *Board) { b.Stories["s"].FM["kind"] = "lead" }},
	} {
		b := reviewBoard()
		c.edit(&b)
		if got := ReviewIdleLines(b); len(got) != 0 {
			t.Errorf("%s: want no line, got %q", c.name, got)
		}
	}
}

// If ReviewCandidates counts a findings file by its being there alone, one an earlier round left hides
// a review agent that started after it and stopped on a question; if it drops the file's time, one
// from this round no longer keeps the line away.
func TestReviewIdleStaleFindings(t *testing.T) {
	for _, c := range []struct {
		name string
		at   float64 // the findings file's mtime; the brief's is 90 minutes ago
		want []string
	}{
		{"a findings file older than the brief", now - 120*60, []string{reviewIdle}},
		{"a findings file written as the brief was", now - 90*60, nil},
		{"a findings file written after the brief", now - 60*60, nil},
	} {
		b := reviewBoard()
		s := b.Stories["s"]
		s.Findings, s.FindingsAt, s.BriefAt = true, c.at, now-90*60
		b.Stories["s"] = s
		if got := ReviewIdleLines(b); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// If ReviewCandidates takes only ready stories, a re-review of a story in review (a new push after a
// pass, whose findings review-agent moved aside) that stops on a question gets no line.
func TestReviewIdleInReview(t *testing.T) {
	b := reviewBoard()
	b.Stories["s"].FM["status"] = "review"
	if got := ReviewIdleLines(b); !slices.Equal(got, []string{reviewIdle}) {
		t.Fatalf("a re-review of a story in review:\n got %q\nwant %q", got, []string{reviewIdle})
	}
}

// If the exit drops the brief's PR, or the placeholder, the lead has no PR to start the review on.
func TestReviewIdleNoBriefPR(t *testing.T) {
	b := reviewBoard()
	b.Stories["s"].ReviewAgent.PR = ""
	want := []string{"review-idle: s (review-s idle 30 min, no review file), exit: swarm.sh close review-s, then swarm.sh review-agent s <PR URL>"}
	if got := ReviewIdleLines(b); !slices.Equal(got, want) {
		t.Fatalf("with no PR in its brief:\n got %q\nwant %q", got, want)
	}
}

// If IsReviewAgent reads a name alone, story review-x's builder passes as story x's review agent.
func TestIsReviewAgent(t *testing.T) {
	tsv := "2026-12-09\treview\treview-x\tclaude\topus\thigh\tsid1\n2026-12-09\tcode\treview-x\tclaude\topus\thigh\tsid2\n"
	if IsReviewAgent(tsv, "review-x") {
		t.Error("a name whose last line is a builder's reads as a review agent")
	}
	if !IsReviewAgent(tsv+"2026-12-10\treview\treview-x\tclaude\topus\thigh\tsid3\n", "review-x") {
		t.Error("a name whose last line is a review agent's does not read as one")
	}
}

// If BriefPR takes any URL on the line, a brief for another story names the wrong PR.
func TestBriefPR(t *testing.T) {
	for _, c := range []struct{ brief, slug, want string }{
		{"Review " + reviewURL + ", the PR of story s, at its head abc, in this worktree.\nmore", "s", reviewURL},
		{"Review " + reviewURL + ", the PR of story s2, at its head abc.", "s", ""},
		{"Review " + reviewURL + ", the PR of story s", "s", reviewURL},
		{"Look at " + reviewURL + ", the PR of story s, at its head abc.", "s", ""},
		{"", "s", ""},
	} {
		if got := BriefPR(c.brief, c.slug); got != c.want {
			t.Errorf("BriefPR(%q, %q) = %q, want %q", c.brief, c.slug, got, c.want)
		}
	}
}
