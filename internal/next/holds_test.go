package next

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hold"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The folders and files under testdata/holds/. record.sh says how the project is built from them, and
// wrote expected.tsv: <merge> TAB <function> TAB <argument> TAB <output>, the last two Go-quoted.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/next/testdata/holds/record.sh
const (
	holdsTestDir        = "testdata/holds"
	holdsTestBoard      = "board"
	holdsTestSwarm      = "swarm"
	holdsTestWorktrees  = "worktrees"
	holdsTestGranted    = "granted"
	holdsTestCosts      = "costs"
	holdsTestExpected   = "expected.tsv"
	holdsTestProjectDir = "p"
	holdsTestCostsTag   = " (costs money)"
	holdsTestBacklog    = "conduct-backlog"
	// holdsTestBound is how long TestHolds waits for every row's answer: well past the few seconds
	// they take on a loaded machine.
	holdsTestBound = 60 * time.Second
	// holdsTestAgentKinds is bin/lib/build.sh's AGENT_KINDS, which record.sh's bash read.
	holdsTestAgentKinds = "code docs chore"
)

// The functions a row names.
const (
	holdsFnBlocking  = "blocking_leads"
	holdsFnByHand    = "by_hand_blocked"
	holdsFnLeadHeld  = "lead_held"
	holdsFnReopened  = "reopened_ready"
	holdsFnEpicHeld  = "epic_held"
	holdsFnRefused   = "merge_refused"
	holdsFnNoteGroup = "note_group"
	holdsFnOwner     = "fix_main_owner"
	holdsFnWorkLeft  = "agent_work_left"
	holdsFnWorkCount = "agent_work_left_count"
	holdsFnOwns      = "review_agent_owns"
)

// holdsTestRow is one recorded answer.
type holdsTestRow struct{ merge, fn, arg, want string }

// TestHolds runs each rule of holds.go on record.sh's project and checks each answer is the one the
// bash gave. If a rule drifts from its bash, its rows go red: a lead story in a later or draft epic
// named as blocking, an escalated or after: lead story named, a by-hand lead story left out; a
// reopened ready story counted as an agent's work, or a story blocked only behind it read as the
// agent's; a depends_on cycle read as an agent's work (or walked for ever); a story in review counted
// as a review agent's with several PRs, with no grant under merge = human, when it costs money, or
// after a refused merge, or left out after a later review cleared that refusal; a fix-main story
// counted for a conductor that did not start it, or before its build started.
// The rules run in a goroutine under holdsTestBound, so a walk that never ends fails in place of
// holding the run until go test's own timeout.
func TestHolds(t *testing.T) {
	rows := holdsTestRows(t)
	d := holdsTestProject(t)
	got := make([]string, len(rows))
	errs := make([]error, len(rows))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i, c := range rows {
			d.Merge = c.merge
			got[i], errs[i] = holdsTestAnswer(d, c)
		}
	}()
	select {
	case <-done:
	case <-time.After(holdsTestBound):
		t.Fatalf("the rules gave no answer within %s: a walk that never ends, such as lead_held round a depends_on cycle", holdsTestBound)
	}
	seen := map[string]bool{}
	for i, c := range rows {
		seen[c.fn] = true
		if errs[i] != nil {
			t.Errorf("%s %s %q: %v", c.merge, c.fn, c.arg, errs[i])
		}
		if got[i] != c.want {
			t.Errorf("%s %s %q: got %q, want %q", c.merge, c.fn, c.arg, got[i], c.want)
		}
	}
	for _, fn := range []string{holdsFnBlocking, holdsFnByHand, holdsFnLeadHeld, holdsFnReopened,
		holdsFnEpicHeld, holdsFnRefused, holdsFnNoteGroup, holdsFnOwner, holdsFnWorkLeft,
		holdsFnWorkCount, holdsFnOwns} {
		if !seen[fn] {
			t.Errorf("expected.tsv has no %s row", fn)
		}
	}
}

// holdsTestRows reads expected.tsv.
func holdsTestRows(t *testing.T) []holdsTestRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(holdsTestDir, holdsTestExpected))
	if err != nil {
		t.Fatal(err)
	}
	var rows []holdsTestRow
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv: %q has %d fields, want 4", l, len(f))
		}
		rows = append(rows, holdsTestRow{merge: f[0], fn: f[1], arg: readyTestUnquote(t, f[2]),
			want: readyTestUnquote(t, f[3])})
	}
	return rows
}

// holdsTestProject builds the project as record.sh does: a git checkout with no commit holding the
// board, .swarm/ and a <project>-wt/<slug> folder for each slug in worktrees. No rule here writes, so
// TestHolds builds it once. Its HoldsDeps' funcs answer as bash's helpers do on this board, and
// costs_tag, granted_merge and conduct_epic as record.sh's stand-ins do.
func holdsTestProject(t *testing.T) HoldsDeps {
	t.Helper()
	root := filepath.Join(t.TempDir(), holdsTestProjectDir)
	board := filepath.Join(root, holdsTestBoard)
	readyTestCopy(t, filepath.Join(holdsTestDir, holdsTestBoard), board)
	readyTestCopy(t, filepath.Join(holdsTestDir, holdsTestSwarm), filepath.Join(root, ".swarm"))
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "board-state"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := git.Repo{}.Run(iface.GitCall{Dir: root, Bound: readyTestBound, Args: []string{"init", "-q", root}})
	if err != nil || res.Code != 0 || res.TimedOut {
		t.Fatalf("git init: %v %+v", err, res)
	}
	for _, s := range holdsTestLines(t, holdsTestWorktrees) {
		if err := os.MkdirAll(root+"-wt/"+s, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: root}
	g := graph.Graph{Reader: r, Repo: git.Repo{}}
	ready := ReadyDeps{
		Graph:       g,
		RepoDir:     func(name string) (string, error) { return base.RepoDir(r.Store, root, root+"/repos", name) },
		WorktreeFor: func(src, slug string) string { return path.Dir(src) + "/" + path.Base(src) + "-wt/" + slug },
	}
	granted, costs := holdsTestLines(t, holdsTestGranted), holdsTestLines(t, holdsTestCosts)
	events, err := os.ReadFile(root + holdEventsLog)
	if err != nil {
		t.Fatal(err)
	}
	return HoldsDeps{
		Graph:         g,
		AgentKinds:    holdsTestAgentKinds,
		OneOffStarted: ready.OneOffStarted,
		IsEscalated:   func(f string) (bool, error) { return holdsTestEscalated(r, f), nil },
		LastEvent:     func(slug string) (string, error) { return holdsTestLastEvent(events, slug), nil },
		StoryPRs:      func(f string) ([]string, error) { return holdsTestPRs(r, f), nil },
		CostsTag: func(f string) (string, error) {
			if slices.Contains(costs, readySlug(f)) {
				return holdsTestCostsTag, nil
			}
			return "", nil
		},
		ConductEpic: func(name string) (string, error) {
			if name == holdsTestBacklog {
				return holdBacklog, nil
			}
			return strings.TrimPrefix(name, holdConductor), nil
		},
		NoAgentGranted: func(slug string) (bool, error) { return slices.Contains(granted, slug), nil },
	}
}

// holdsTestFM is `$(fm <file> <key>)`.
func holdsTestFM(r frontmatter.Reader, f, key string) string {
	out, _, _ := r.FM(f, key)
	return strings.TrimRight(string(out), "\n")
}

// holdsTestEscalated is is_escalated: a ready lead story with escalated_from:.
func holdsTestEscalated(r frontmatter.Reader, f string) bool {
	esc, _, _ := r.GetFM(f, "escalated_from")
	return holdsTestFM(r, f, readyKeyStatus) == readyReady && holdsTestFM(r, f, readyKeyKind) == "lead" &&
		strings.TrimRight(string(esc), "\n") != ""
}

// holdsTestLastEvent is last_event: the command and outcome, tab-joined, of the slug's last events.tsv
// line that is no pane-closed and no hold released or handed to the lead, read from events (its text).
func holdsTestLastEvent(events []byte, slug string) string {
	last := ""
	for _, row := range FrontEventRows(events) {
		out := eventsoutcome.Outcome(row)
		if holdCol(row, holdColTarget) != slug || holdCol(row, holdColCommand) == "pane-closed" ||
			(holdCol(row, holdColCommand) == "hold" && (out == "released" ||
				(strings.HasPrefix(out, "lead (") && strings.HasSuffix(out, ")")))) {
			continue
		}
		last = holdCol(row, holdColCommand) + "\t" + out
	}
	return last
}

// holdsTestPRs is story_prs as `wc -w` counts it: its prs: value less [ ] " and ', split at commas and
// blanks.
func holdsTestPRs(r frontmatter.Reader, f string) []string {
	v := strings.NewReplacer("[", "", "]", "", `"`, "", "'", "", ",", " ").Replace(holdsTestFM(r, f, "prs"))
	return holdWords(v)
}

// holdsTestAnswer is the Go's answer for one row, as record.sh prints it, and the rule's error. It takes
// no *testing.T, as TestHolds runs it in a goroutine of its own.
func holdsTestAnswer(d HoldsDeps, c holdsTestRow) (string, error) {
	board := d.Graph.Reader.Board
	file := board + "/stories/" + c.arg + ".md"
	var yes bool
	var lines []string
	var one string
	var err error
	switch c.fn {
	case holdsFnBlocking:
		lines, err = d.BlockingLeads()
		one = strings.Join(lines, "\n")
	case holdsFnByHand:
		yes, err = d.ByHandBlocked(file)
	case holdsFnLeadHeld:
		yes, err = d.LeadHeld(file)
	case holdsFnReopened:
		yes, err = d.ReopenedReady(file)
	case holdsFnEpicHeld:
		yes, err = d.EpicHeld(file)
	case holdsFnRefused:
		yes, err = d.MergeRefused(c.arg)
	case holdsFnNoteGroup:
		slug, epic, _ := strings.Cut(c.arg, " ")
		one, err = d.NoteGroup(slug, epic)
	case holdsFnOwner:
		one, err = d.FixMainOwner(c.arg)
	case holdsFnWorkLeft:
		yes, err = d.AgentWorkLeft(c.arg)
	case holdsFnWorkCount:
		var n int
		n, err = d.AgentWorkCount(c.arg)
		one = strconv.Itoa(n)
	case holdsFnOwns:
		var reviews []string
		if reviews, err = holdsTestReviews(d); err != nil {
			return "", err
		}
		lines, err = d.ReviewAgentOwns(reviews)
		for i, f := range lines {
			lines[i] = readySlug(f)
		}
		one = strings.Join(lines, "\n")
	default:
		return "", fmt.Errorf("expected.tsv: no function %q", c.fn)
	}
	switch c.fn {
	case holdsFnByHand, holdsFnLeadHeld, holdsFnReopened, holdsFnEpicHeld, holdsFnRefused, holdsFnWorkLeft:
		if yes {
			return readyTestTrue, err
		}
		return readyTestFalse, err
	}
	return one, err
}

// holdsTestReviews is every story in review, in board order, as record.sh hands review_agent_owns them.
func holdsTestReviews(d HoldsDeps) ([]string, error) {
	files, err := graph.BoardFiles(d.Graph.Reader.Store, d.Graph.Reader.Board, readyStories)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if holdsTestFM(d.Graph.Reader, f, readyKeyStatus) == readyReview {
			out = append(out, f)
		}
	}
	return out, nil
}

// holdsTestLines is the words of testdata/holds/<name>.
func holdsTestLines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(holdsTestDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// TestReviewStories checks ReviewStories on record.sh's board, with three stories more that each own a
// PR a review agent waits on: one in the backlog, one in a later epic and one a lead story. Under
// merge = human only the kept and granted stories' epics count; under merge = agent every epic whose
// review story is owned does. If ReviewStories counts an epic that is not active, a kind no agent
// builds, a fix-main story with no epic, a story the review rule leaves to the user (several PRs,
// costs money, a refused merge), or drops the backlog, or gives its stories out of board order, this
// goes red.
func TestReviewStories(t *testing.T) {
	d := holdsTestProject(t)
	board := d.Graph.Reader.Board
	for name, fm := range map[string]string{
		"bl-rev": "status: review\nkind: code\nkept: unreviewed\nprs: [https://github.com/o/r/pull/31]",
		"lt-rev": "status: review\nkind: code\nepic: e-later\nkept: unreviewed\nprs: [https://github.com/o/r/pull/32]",
		"ld-rev": "status: review\nkind: lead\nepic: w-ready\nkept: unreviewed\nprs: [https://github.com/o/r/pull/33]",
	} {
		if err := os.WriteFile(board+"/stories/"+name+".md", []byte("---\n"+fm+"\n---\n\n# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for merge, want := range map[string][]string{
		"human": {"bl-rev -", "ra-1 w-rev-again", "rg-1 w-rev-grant", "rk-1 w-rev-kept", "rx-merged w-rev-grant"},
		"agent": {"bl-rev -", "ra-1 w-rev-again", "rg-1 w-rev-grant", "rk-1 w-rev-kept", "rn-1 w-rev-none", "rx-merged w-rev-grant", "wr-rev w-reopen"},
	} {
		d.Merge = merge
		got, err := d.ReviewStories()
		if err != nil {
			t.Errorf("merge = %s: %v", merge, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("merge = %s: ReviewStories %q, want %q", merge, got, want)
		}
	}
}

// TestWorkLeftLeadHold checks AgentWorkLeft and AgentWorkCount leave out a story under the lead's hold
// (swarm.sh hold --lead) until hold --release, on record.sh's board with three epics more. w-lh's only
// story is a ready one; w-lh-chain has a ready story and a story blocked on it; w-lh-blocked has a
// blocked story whose depends_on is an agent's ready story in another epic. A count of 0 exits
// agent_work_left nonzero, so reported_lines prints no reported: line and the drive starts no
// conductor. If workLeft counts a held ready story, a held blocked one, or one blocked only on a held
// ready story, the held rows go red and the epic's conductor restarts for ever. If a conductor's own
// hold line lifts the lead's hold, or the release does not, the later rows go red.
func TestWorkLeftLeadHold(t *testing.T) {
	d := holdsTestProject(t)
	board := d.Graph.Reader.Board
	for name, fm := range map[string]string{
		"lh-1": "status: ready\nkind: code\nepic: w-lh",
		"lc-1": "status: ready\nkind: code\nepic: w-lh-chain",
		"lc-2": "status: blocked\nkind: code\nepic: w-lh-chain\ndepends_on: [lc-1]",
		"lb-0": "status: ready\nkind: code\nepic: w-lh-dep",
		"lb-1": "status: blocked\nkind: code\nepic: w-lh-blocked\ndepends_on: [lb-0]",
	} {
		if err := os.WriteFile(board+"/stories/"+name+".md", []byte("---\n"+fm+"\n---\n\n# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	log := d.Graph.Reader.ProjectDir + holdEventsLog
	base, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	line := func(slug, outcome string) string {
		return "2026-12-02T00:00:01Z\thold\t" + slug + "\t-\t" + outcome + "\n"
	}
	held := line("lh-1", hold.LeadOutcome("waits on the user")) + line("lc-1", hold.LeadOutcome("x")) +
		line("lb-1", hold.LeadOutcome("y"))
	for _, c := range []struct {
		name, events string
		want         map[string]int
	}{
		{"no hold", "", map[string]int{"w-lh": 1, "w-lh-chain": 2, "w-lh-blocked": 1}},
		{"lead holds", held, map[string]int{"w-lh": 0, "w-lh-chain": 0, "w-lh-blocked": 0}},
		{"a conductor's hold line after the lead's", held + line("lh-1", "ok (not startable)"),
			map[string]int{"w-lh": 0, "w-lh-chain": 0, "w-lh-blocked": 0}},
		{"released", held + line("lh-1", hold.Released) + line("lc-1", hold.Released) + line("lb-1", hold.Released),
			map[string]int{"w-lh": 1, "w-lh-chain": 2, "w-lh-blocked": 1}},
	} {
		if err := os.WriteFile(log, append(slices.Clone(base), c.events...), 0o644); err != nil {
			t.Fatal(err)
		}
		for epic, want := range c.want {
			n, err := d.AgentWorkCount(epic)
			left, lerr := d.AgentWorkLeft(epic)
			if err != nil || lerr != nil {
				t.Errorf("%s: %s: %v %v", c.name, epic, err, lerr)
			}
			if n != want || left != (want > 0) {
				t.Errorf("%s: %s: AgentWorkCount %d, AgentWorkLeft %v, want %d", c.name, epic, n, left, want)
			}
		}
	}
}

// TestWorkLeftLeadOnly checks AgentWorkCount leaves out stories only the lead's work holds up, on
// record.sh's board with five epics more. w-lo-alone has only a lead story, blocked in its file and
// ready in .swarm/board-state as the swarm keeps it live; w-lo-story has a code story blocked on a lead
// story; w-lo-epic has a code story blocked on the epic w-lo-dep, whose only open story is a lead story
// beside one done; w-lo-code has a code story blocked on another code story, which stays an agent's;
// w-lo-agent-epic has a code story blocked on the epic w-lo-busy, whose open story is a code one. If
// workLeft counts a lead story, a story under one, or a story under an epic with only lead work left,
// the first three go to 1 and wait --lead's reported: line tells the lead to restart a conductor that
// would only report again. If it drops a story an agent's work still holds up, the last two go to 0
// (or 1) and an epic ends with an agent's work left.
func TestWorkLeftLeadOnly(t *testing.T) {
	d := holdsTestProject(t)
	board := d.Graph.Reader.Board
	for name, fm := range map[string]string{
		"stories/lo-lead":  "status: blocked\nkind: lead\nepic: w-lo-alone\ndepends_on: [lo-gone]",
		"stories/los-lead": "status: ready\nkind: lead\nepic: w-lo-story",
		"stories/los-code": "status: blocked\nkind: code\nepic: w-lo-story\ndepends_on: [los-lead]",
		"epics/w-lo-dep":   "status: active",
		"stories/lod-lead": "status: ready\nkind: lead\nepic: w-lo-dep",
		"stories/lod-done": "status: done\nkind: code\nepic: w-lo-dep",
		"stories/loe-code": "status: blocked\nkind: code\nepic: w-lo-epic\ndepends_on: [w-lo-dep]",
		"stories/loc-1":    "status: ready\nkind: code\nepic: w-lo-code",
		"stories/loc-2":    "status: blocked\nkind: code\nepic: w-lo-code\ndepends_on: [loc-1]",
		"epics/w-lo-busy":  "status: active",
		"stories/lob-code": "status: ready\nkind: code\nepic: w-lo-busy",
		"stories/loa-code": "status: blocked\nkind: code\nepic: w-lo-agent-epic\ndepends_on: [w-lo-busy]",
	} {
		if err := os.WriteFile(board+"/"+name+".md", []byte("---\n"+fm+"\n---\n\n# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	state := d.Graph.Reader.ProjectDir + "/.swarm/board-state/stories"
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state+"/lo-lead", []byte("status: ready\nstatus@base: blocked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for epic, want := range map[string]int{
		"w-lo-alone": 0, "w-lo-story": 0, "w-lo-epic": 0, "w-lo-code": 2, "w-lo-agent-epic": 1, "w-lo-busy": 1,
	} {
		n, err := d.AgentWorkCount(epic)
		if err != nil {
			t.Errorf("%s: %v", epic, err)
		}
		if n != want {
			t.Errorf("%s: AgentWorkCount %d, want %d", epic, n, want)
		}
	}
}

// If a line for a hold an --asked-file run went past read as a refusal, no review agent would own a PR
// whose run then stopped with no other line: red.
func TestHoldsAskedLiftLines(t *testing.T) {
	d := holdsTestProject(t)
	dir := d.Graph.Reader.ProjectDir
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	for _, line := range []string{merge.AskedMoneyLine("asked-1"), merge.AskedProtectedLine("asked-1", "hooks/x.sh")} {
		for outcome, want := range map[string]bool{"held: asked-1 costs money; the user merges it": true, line: false} {
			if err := log.Append(time.Unix(0, 0), holdEvMerge, "asked-1", outcome, merge.AskedField("merge it")); err != nil {
				t.Fatal(err)
			}
			got, err := d.MergeRefused("asked-1")
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%q as the last merge line: MergeRefused = %v, want %v", outcome, got, want)
			}
		}
	}
}

// If the words the user typed for merge --asked-file reached the outcome, a PR the user asked for would
// read as a refused merge, and no review agent would own it: red. Each line goes through the events
// writer and is read back from the file, and the same words written as the outcome do read so.
func TestHoldsAskedWords(t *testing.T) {
	d := holdsTestProject(t)
	dir := d.Graph.Reader.ProjectDir
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	refused := func(fields ...string) bool {
		t.Helper()
		if err := log.Append(time.Unix(0, 0), holdEvMerge, "asked-1", fields[0], fields[1:]...); err != nil {
			t.Fatal(err)
		}
		got, err := d.MergeRefused("asked-1")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, words := range []string{"the user merges it", "it waits on the user's merge", "check it by hand", "an epic with no ticket"} {
		if refused(holdEvOK, merge.AskedField(words)) {
			t.Errorf("%q in the asked field: MergeRefused = true, want false", words)
		}
		if !refused(words) {
			t.Errorf("%q as the outcome: MergeRefused = false, want true", words)
		}
	}
}

// If merge's line for going past the no-grant hold read as a refused merge, no review agent would own a PR
// whose last merge line it is: red. It goes through the events writer and is read back from the file.
func TestHoldsAskedGrantLine(t *testing.T) {
	d := holdsTestProject(t)
	dir := d.Graph.Reader.ProjectDir
	log := events.New(store.Files{}, dir, dir, os.Stderr)
	line := merge.AskedGrantLine("asked-1")
	if err := log.Append(time.Unix(0, 0), holdEvMerge, "asked-1", line, merge.AskedField("merge it")); err != nil {
		t.Fatal(err)
	}
	if got, err := d.MergeRefused("asked-1"); got || err != nil {
		t.Errorf("%q as the last merge line: MergeRefused = %v, %v, want false", line, got, err)
	}
}
