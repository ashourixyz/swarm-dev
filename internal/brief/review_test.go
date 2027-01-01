package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// The PR and head the review brief's tests review, and the stack note's line for parent p on main.
const (
	reviewTestPR    = "https://github.com/o/svc/pull/7"
	reviewTestHead  = "0123456789abcdef0123456789abcdef01234567"
	reviewTestStack = "This story is stacked on p: their branches (origin/story/p) are in its diff against origin/main, but their code is not this story's. Leave it out of everything you write: it is neither a finding nor out of scope."
)

// reviewTestIn is the brief's input for story s1 of a project under a temp root, its front matter the
// lines given, with rules.md "R" in the plugin's root and the project brief "B", round 1 under the
// settings given (key=value) and the parents given.
func reviewTestIn(t *testing.T, parents string, fm []string, settings ...string) ReviewBriefIn {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"proj/docs/stories/s1.md":     "---\n" + strings.Join(append([]string{"status: review", "touches: [a.sh, b.sh]"}, fm...), "\n") + "\n---\n\n# s1\n\n**Done when:**\n- one\n- two\n",
		"home/rules.md":               "R\n",
		"proj/.claude/swarm/brief.md": "B\n",
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set := map[string]string{}
	for _, s := range settings {
		k, v, _ := strings.Cut(s, "=")
		set[k] = v
	}
	frame := Input{Store: store.Files{}, Home: root + "/home", Project: root + "/proj", Board: root + "/proj/docs",
		CapRound: 2, FindingsLog: root + "/proj/.swarm/findings.tsv", Setting: func(k string) string { return set[k] }}
	gates := ReviewSettings(frame)
	gates.CodexMinutes = 10
	return ReviewBriefIn{Frame: frame, Gates: gates, Slug: "s1", PR: reviewTestPR, Base: "main",
		Findings: root + "/proj/.swarm/reviews/s1.md", Head: reviewTestHead, Round: 1, Merge: "human",
		CIMinutes: 30, BaseRounds: 3, Parents: parents, Conductor: "conduct-e", ProjectBrief: root + "/proj/.claude/swarm/brief.md"}
}

// reviewTestOrder reports each of parts that text does not hold after the one before it.
func reviewTestOrder(t *testing.T, name, text string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(text[at:], p)
		if i < 0 {
			t.Errorf("%s: %q is missing, or comes before the part ahead of it", name, p)
			return
		}
		at += i + len(p)
	}
}

// The brief is its parts in the heredoc's order, each joined as the bash brief's heredoc joined it: the
// head with the stack note after the input check, the early red-run pass, the green step, the gate, then
// the round line, the
// end-of-review check, the triage, the pass step, the finding rule, and the project's rules last after
// a blank line. If a part is dropped, moved or joined with another blank line, this goes red.
func TestReviewBriefOrder(t *testing.T) {
	in := reviewTestIn(t, "p", nil)
	text, warn := ReviewBrief(in)
	reviewTestOrder(t, "stacked", text,
		"Review "+reviewTestPR+", the PR of story s1, at its head "+reviewTestHead+", in this worktree.",
		"The story touches: [a.sh, b.sh]\n\nIts **Done when:**\n- one\n- two\n\nJudge each finding",
		"is not supplied by any story s1 depends on`, as below.\n\n"+reviewTestStack+"\nTo wait for the builder",
		"stop with what it printed, as above.\n\nAt the start of each round, before anything else in it, run `",
		" _red-runs --early s1 "+reviewTestPR+"`.\n",
		"go on whatever it prints or exits.\n\nBefore you review, wait for the PR's checks to go green.",
		"Then check the PR body, the round's last gate.",
		"Then read the PR's review-bot threads",
		"\nStart this round, before its gates, with the early red-run pass your brief gives (`_red-runs --early`)",
		"\nThis is review round 1 of the story: its gates are the green step, the dropped-lines check and the PR body's codex loop",
		"run no local test suite and no mutation run.\n\nWhen the review is done,",
		"`head moved: <what changed>`, then stop.\n\nOtherwise, fix or decline each finding.",
		"A round with nothing to fix is a pass",
		"Log each finding that was fixed",
		"\n\nR\n\nB\n")
	if !strings.HasPrefix(text, "Review ") || !strings.HasSuffix(text, "\n\nR\n\nB\n") || warn != "" {
		t.Errorf("stacked: starts %q, ends %q, warn %q; want the head first, the project rules last, no warning",
			text[:min(len(text), 20)], text[max(0, len(text)-20):], warn)
	}
	text, _ = ReviewBrief(reviewTestIn(t, "", nil))
	if !strings.Contains(text, "as below.\n\nTo wait for the builder") || strings.Contains(text, "This story is stacked") {
		t.Error("no parents: want the input check, one blank line and the wait, and no stack note")
	}
}

// Under codex = off or builder_codex = off the bot gate takes the codex loop's place, and the round line
// says why; the threads gate follows either. If the gate choice or its settings drift, this goes red.
func TestReviewBriefGates(t *testing.T) {
	for _, c := range []struct{ name, setting, why string }{
		{"codex = off", "codex=off", "you run no codex: codex is off."},
		{"builder_codex = off", "builder_codex=off", "you run no codex: codex is off for builders."},
	} {
		text, _ := ReviewBrief(reviewTestIn(t, "", nil, c.setting))
		reviewTestOrder(t, c.name, text,
			"Then triage the review bot, the round's last gate.",
			"_bot-review "+reviewTestPR+" "+reviewTestHead+"`",
			"Then read the PR's review-bot threads",
			"its gates are the green step, the dropped-lines check and the review bot's comments, and "+c.why)
		if strings.Contains(text, "Then check the PR body, the round's last gate.") {
			t.Errorf("%s: the brief gives the codex loop's gate too", c.name)
		}
	}
}

// The green step's findings call names the story's repo:, else the project folder's name; the
// builder's herdr name is the slug's agent name; round 2 is under the round cap; a story that cannot be
// read leaves its parts empty and says so. If a read or a default drifts, this goes red.
func TestReviewBriefReads(t *testing.T) {
	text, _ := ReviewBrief(reviewTestIn(t, "", nil))
	if !strings.Contains(text, " findings proj 7`") || !strings.Contains(text, "herdr agent read s1 --source recent-unwrapped") {
		t.Error("no repo: want the findings call to name proj and the builder's pane s1")
	}
	in := reviewTestIn(t, "", []string{"repo: other", "risk: high"}, "demote_kinds=a,b")
	in.Round = 2
	text, _ = ReviewBrief(in)
	for _, want := range []string{" findings other 7`", "Round cap (from round 2)", "This story is risk: high, so a `codex skipped: <why>`"} {
		if !strings.Contains(text, want) {
			t.Errorf("repo: other, risk: high, round 2: the brief lacks %q", want)
		}
	}
	if err := os.Remove(in.Frame.Board + "/stories/s1.md"); err != nil {
		t.Fatal(err)
	}
	text, warn := ReviewBrief(in)
	want := "swarm: cannot read " + in.Frame.Board + "/stories/s1.md: "
	if !strings.Contains(text, "The story touches: \n\nIts **Done when:**\n\n\nJudge") || !strings.HasPrefix(warn, want) {
		t.Errorf("no story: warn %q; want empty touches and Done when, and a warning starting %q", warn, want)
	}
}

// _rule round-line <round> prints RoundLine for the round under the frame's settings and CAP_ROUND, and
// says on stderr that a round which is no whole number is none, printing nothing. If the row reads
// another setting or round, this goes red.
func TestReviewRoundLineRule(t *testing.T) {
	r, ok := Lookup(reviewRoundLineName)
	if !ok || !r.Frame || r.Arity != 1 {
		t.Fatalf("round-line: held %v, frame %v, arity %d; want a frame rule of one argument", ok, r.Frame, r.Arity)
	}
	set := map[string]string{"builder_codex": "off", "review_verify": "full"}
	in := Input{Setting: func(k string) string { return set[k] }}
	out, warn := r.WithFrame(Input{CapRound: 3}).Text(in, []string{"2"})
	want := ReviewGates{BuilderCodex: "off", ReviewVerify: "full", CapRound: 3}.RoundLine(2)
	if out != want || warn != "" || strings.Contains(out, "Round cap") || !strings.Contains(out, "codex is off for builders") {
		t.Errorf("round-line 2 at cap 3: got %q, warn %q; want %q", out, warn, want)
	}
	if out, warn = r.WithFrame(Input{CapRound: 3}).Text(in, []string{"x"}); out != "" || !strings.Contains(warn, `the round is "x"`) {
		t.Errorf("round-line x: got %q, warn %q; want nothing and a warning", out, warn)
	}
}

// The brief tells the agent what to do when Claude Code denies its merge: run nothing in its place, and add a
// needs-user: line to its stop note, which no other stop gets. If the line were dropped, or its words were not
// the ones WaitItems reads, the PR would wait on the user unseen: this goes red.
func TestReviewBriefRefusedMerge(t *testing.T) {
	in := reviewTestIn(t, "", []string{"prs: " + reviewTestPR})
	text, _ := ReviewBrief(in)
	reviewTestOrder(t, "a refused merge", text,
		"A round with nothing to fix is a pass",
		"When Claude Code itself denies your merge,", "run nothing in its place.",
		"with one more line under the first,", "`needs-user: merge refused by Claude Code: <the reason it gave>`\n",
		"A stop the swarm can act on never gets it:",
		"With findings to fix, write it to ")
	if n := strings.Count(text, "needs-user:"); n != 1 {
		t.Fatalf("the brief names needs-user: %d times, want once", n)
	}
	_, line, _ := strings.Cut(text, "`needs-user:")
	line, _, _ = strings.Cut(line, "`")
	note := strings.TrimSuffix(in.Findings, ".md") + ".stop.md"
	if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("review-s1 stopped on x: denied\nneeds-user:"+strings.Replace(line, "<the reason it gave>", "its words", 1)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := next.WaitDeps{
		Graph:          graph.Graph{Reader: frontmatter.Reader{Store: in.Frame.Store, Board: in.Frame.Board, ProjectDir: in.Frame.Project}},
		MergeRows:      func(files []string, _ string, _ bool) ([]string, error) { return make([]string, len(files)), nil },
		StageWorktrees: func() ([]string, error) { return nil, nil },
	}
	items, err := d.WaitItems("", false)
	if err != nil || len(items) != 1 || items[0].Kind != next.WaitRefused || items[0].Why != "its words" {
		t.Errorf("from a note with the brief's line WaitItems gives %+v (%v), want one refused merge with its words", items, err)
	}
}
