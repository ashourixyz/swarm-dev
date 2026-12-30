package noagent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// linesDir holds one folder per case, expected.tsv, starts and kinds, which record.sh wrote from the
// bash: one row a case, <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls>, the last three
// Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/noagent/testdata/lines/record.sh
const linesDir = "testdata/lines"

// linesPerReview is record.sh's STARTS_PER_REVIEW.
const linesPerReview = 3

// linesCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var linesCases = []string{
	"lines-bad-list-unused", "lines-builder-listed", "lines-busy", "lines-fail-list", "lines-fail-parse",
	"lines-fail-ps", "lines-fail-text", "lines-human-grant", "lines-human-handed", "lines-left-out",
	"lines-markers", "lines-never-started", "lines-ready-closed", "lines-record", "lines-record-off",
	"lines-review-agent", "lines-review-listed", "lines-review-pass", "lines-unclear", "lines-unreadable",
	"lines-upgrade-all", "lines-upgrade-backlog", "lines-upgrade-epic", "lines-upgrade-gone",
	"lines-upgrade-no-pid",
}

// linesRow is one recorded case.
type linesRow struct {
	name                  string
	status                int
	stdout, stderr, calls string
}

func linesLoad(t *testing.T) []linesRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(linesDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []linesRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			t.Fatalf("expected.tsv row %q has %d fields, want 5", l, len(f))
		}
		for i := 2; i < len(f); i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rc, err := strconv.Atoi(f[1])
		if err != nil {
			t.Fatalf("expected.tsv row %q status: %v", l, err)
		}
		rows = append(rows, linesRow{name: f[0], status: rc, stdout: f[2], stderr: f[3], calls: f[4]})
	}
	return rows
}

// linesWords is a file of record.sh's: the words of a list the bash ran with.
func linesWords(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(linesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// linesFake answers the reads from the case's stub file, as record.sh's stubs do, and logs each call
// in the stubs' words.
type linesFake struct {
	root  string
	stub  []string
	calls []string
}

func linesNewFake(t *testing.T, name string) *linesFake {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(linesDir, name))); err != nil {
		t.Fatal(err)
	}
	// git ignores every .swarm folder, so a case keeps its own as swarm/, as record.sh reads it too.
	if err := os.Rename(filepath.Join(root, "swarm"), filepath.Join(root, ".swarm")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "stub"))
	if err != nil {
		t.Fatal(err)
	}
	f := &linesFake{root: root, stub: strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")}
	for _, l := range f.stub {
		if p, ok := strings.CutPrefix(l, "unreadable "); ok {
			if os.Geteuid() == 0 {
				t.Skip("root reads a file chmod 000 leaves unreadable")
			}
			full := filepath.Join(root, p)
			if err := os.Chmod(full, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(full, 0o644) })
		}
	}
	return f
}

func (f *linesFake) log(words ...string) { f.calls = append(f.calls, strings.Join(words, " ")) }

// rest is the text after `<key> ` on stub's first <key> line, as record.sh's stub_rest gives it.
func (f *linesFake) rest(key string) string {
	for _, l := range f.stub {
		if k, v, _ := strings.Cut(l, " "); k == key {
			return v
		}
	}
	return ""
}

// value is the text after `<key> <arg> ` on stub's first such line, as record.sh's stub_value gives it.
func (f *linesFake) value(key, arg string) string {
	for _, l := range f.stub {
		s := strings.SplitN(l, " ", 3)
		if len(s) >= 2 && s[0] == key && s[1] == arg {
			if len(s) == 3 {
				return s[2]
			}
			return ""
		}
	}
	return ""
}

func (f *linesFake) has(key string) bool { return f.rest(key) != "" || slices.Contains(f.stub, key) }

// all is the rest of each `<key> ` line, in order.
func (f *linesFake) all(key string) []string {
	var out []string
	for _, l := range f.stub {
		if k, v, _ := strings.Cut(l, " "); k == key {
			out = append(out, v)
		}
	}
	return out
}

// linesPSHas is record.sh's ps_has: a line of the process list holds word.
func linesPSHas(ps []byte, word string) bool {
	return slices.Contains(strings.Fields(string(ps)), word)
}

// repoDir is record.sh's repo_dir: repos/<repo>, - for none, unless the stub fails it.
func (f *linesFake) repoDir(repo string) (string, bool) {
	f.log("repo_dir", repo)
	r := linesOr(repo, linesNone)
	if f.value("repo-fail", r) != "" {
		return "", false
	}
	return "repos/" + r, true
}

// deps is Lines' Deps over the case's copy: the folds over its events.tsv, and the stub for the rest.
func (f *linesFake) deps(t *testing.T, starts, kinds []string) Deps {
	t.Helper()
	st := store.Files{}
	log := filepath.Join(f.root, ".swarm", "events.tsv")
	agents, err := os.ReadFile(filepath.Join(f.root, "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	return Deps{
		Store: st, Board: f.root + "/board", StateDir: f.root + "/.swarm/board-state", ProjectDir: f.root,
		UpgradePID: f.root + "/.swarm/upgrade.pid", Merge: linesOr(f.rest("merge"), "human"), AgentKinds: kinds,
		StartsPerReview: linesPerReview, AgentsOK: !f.has("agents-fail"), Agents: agents,
		OwnPanes: func() []string { f.log("own_panes"); return f.all("pane") },
		Upgrade: func() (string, bool) {
			f.log("upgrade")
			return f.rest("upgrade") + " pid 1, log x", f.has("upgrade")
		},
		Granted: func(slugs []string) []string {
			f.log(append([]string{"granted"}, slugs...)...)
			var out []string
			for _, s := range slugs {
				if f.value("grant", s) != "" {
					out = append(out, s)
				}
			}
			return out
		},
		Events: func(stories []Story) ([]Agent, error) {
			w := []string{"events"}
			for _, s := range stories {
				w = append(w, s.Slug, s.Name, s.ReviewName, s.Epic)
			}
			f.log(w...)
			return Events(st, log, starts, stories)
		},
		ReviewEvents: func(rs []Reviewer) ([]Review, error) {
			w := []string{"review_events"}
			for _, r := range rs {
				w = append(w, r.Slug, r.ReviewName)
			}
			f.log(w...)
			return ReviewEvents(st, log, rs)
		},
		RestartTry: func(slug string) (Try, error) {
			f.log("restart_try", slug)
			return RestartTry(st, log, slug, linesPerReview)
		},
		Theirs: func(slug, status string, prs []string) bool {
			f.log("theirs", slug, status, strings.Join(prs, " "))
			return f.value("theirs", slug) != ""
		},
		RepoDir: f.repoDir,
		BuildExists: func(src, slug string) bool {
			f.log("build_exists", src, slug)
			return f.value("built", slug) != ""
		},
		Processes: func() ([]byte, error) {
			f.log("ps -A -ww -o pid=,command=")
			if f.has("ps-fail") {
				return nil, errors.New("ps failed")
			}
			return []byte(strings.Join(f.all("ps"), "\n")), nil
		},
		StepUpClosed: func(slug string) bool { f.log("closed", slug); return f.value("closed", slug) != "" },
		StepUpRunning: func(slug string, ps []byte) bool {
			f.log("running", slug)
			return linesPSHas(ps, "stepup-"+slug)
		},
		Busy: func(slug, name string, urls []string, ps []byte) bool {
			f.log(append([]string{"busy", slug, name}, urls...)...)
			return linesPSHas(ps, "busy-"+slug)
		},
		Exit:   func(slug string) string { f.log("exit", slug); return "stub exit for " + slug },
		Record: func(slug string) { f.log("record no-agent", slug) },
		ReviewPass: func(slug, head string) bool {
			f.log("pass", slug, head)
			return f.value("pass", slug) == head
		},
		BriefURL: func(slug string) string { f.log("brief", slug); return f.value("brief", slug) },
		ReviewPR: func(slug string, wrote bool, prs []string) string {
			f.log("reviewpr", slug, eventsFlag(wrote), strings.Join(prs, " "))
			return f.value("reviewpr", slug)
		},
		Restart: func(slug, url string, n int) bool {
			f.log("restart", slug, url, strconv.Itoa(n))
			return f.value("restarted", slug) != ""
		},
		Origin: func(repo string) (string, bool) {
			dir, _ := f.repoDir(repo)
			f.log("git -C", dir, "remote get-url origin")
			v := f.value("origin", dir)
			return v, v != ""
		},
	}
}

// linesWorkingPR is the PR every working-agent case's story names.
const linesWorkingPR = "https://github.com/o/r/pull/7"

// linesWorkingCase is one story in review whose review agent may be at work: its events.tsv rows (each
// with its fields joined by tabs), the head its review record (.swarm/reviews/<slug>.head) names,
// herdr's agent list, the panes this project opened, and the lines Lines must print.
type linesWorkingCase struct {
	name, slug, head, agents string
	events, panes            []string
	want                     string
}

// linesWorkingFake is a linesFake over a project made from c: the story in review on repo app with
// linesWorkingPR, its build on record, merge = agent, so the review stories count, and no_review_pr
// finding linesWorkingPR for an ok start, which names no URL.
func linesWorkingFake(t *testing.T, c linesWorkingCase) *linesFake {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"board/stories/" + c.slug + ".md": "---\nstatus: review\nrepo: app\nprs: [" + linesWorkingPR + "]\n---\n\n# " + c.slug + "\n",
		".swarm/events.tsv":               strings.Join(c.events, "\n") + "\n",
		"agents.json":                     c.agents,
	}
	if c.head != "" {
		files[".swarm/reviews/"+c.slug+".head"] = c.head + "\n"
	}
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stub := []string{"merge agent", "built " + c.slug + " 1", "reviewpr " + c.slug + " " + linesWorkingPR}
	for _, p := range c.panes {
		stub = append(stub, "pane "+p)
	}
	return &linesFake{root: root, stub: stub}
}

// linesWorkingRow is an events.tsv row at second s of 2026-12-01T10:00.
func linesWorkingRow(s int, cmd, slug, outcome string) string {
	return strings.Join([]string{"2026-12-01T10:00:" + strconv.Itoa(10+s) + "Z", cmd, slug, "-", outcome}, "\t")
}

// linesWorkingList is herdr's agent list with one agent, name in pane, at work.
func linesWorkingList(name, pane string) string {
	return `{"result": {"agents": [{"name": "` + name + `", "pane_id": "` + pane + `", "agent_status": "working"}]}}`
}

// linesWorkingLine is the no-review: line for slug on linesWorkingPR.
func linesWorkingLine(slug string) string {
	return "no-review: " + slug + " " + linesWorkingPR + ", exit: swarm.sh review-agent " + slug + " " + linesWorkingPR +
		linesFallback + "\n"
}

// TestLinesWorkingReviewAgent tries the ways a no-review: line could be false while a review agent
// works on the story. Each case where herdr lists the agent in one of this project's panes wants no
// line; its control, the same events with the pane gone, wants the line, so the case shows the rule
// reaches the live check and stops there. If the live check is dropped, or matched on the uncut name,
// a listed case goes red; if a pane of another project counted as this project's, the other-project
// case goes red.
func TestLinesWorkingReviewAgent(t *testing.T) {
	const s, long = "w1", "status-agents-speed-and-the-long-tail"
	// The review agent's start was ok and its record names head old1. The PR has moved on since, and
	// no findings file passes old1.
	older := []string{
		linesWorkingRow(1, "story", s, "ok"), linesWorkingRow(2, "close", s, "ok"),
		linesWorkingRow(3, "review-agent", s, "ok"),
	}
	// The conductor closed the review agent and started it again on the same head.
	restarted := append(slices.Clone(older), linesWorkingRow(4, "close", "review-"+s, "ok"),
		linesWorkingRow(5, "review-agent", s, "ok"))
	longRows := []string{
		linesWorkingRow(1, "story", long, "ok"), linesWorkingRow(2, "close", long, "ok"),
		linesWorkingRow(3, "review-agent", long, "ok"),
	}
	// herdr lists review-<slug> cut at 32 characters, as agent_name named its pane.
	cut := "review-status-agents-speed-and-t"
	none := `{"result": {"agents": []}}`
	cases := []linesWorkingCase{
		{name: "older-head-listed", slug: s, head: "old1", events: older, agents: linesWorkingList("review-"+s, "p1"),
			panes: []string{"p1"}, want: ""},
		{name: "older-head-gone", slug: s, head: "old1", events: older, agents: none, panes: []string{"p1"},
			want: linesWorkingLine(s)},
		{name: "restarted-same-head-listed", slug: s, head: "h1", events: restarted,
			agents: linesWorkingList("review-"+s, "p2"), panes: []string{"p1", "p2"}, want: ""},
		// herdr's list was read after the close and before the new pane opened. Lines prints the line
		// from that list; wait --lead's second read of the list (line_holds in bin/lib/lifecycle.sh)
		// finds the new pane and holds the line back.
		{name: "restarted-same-head-list-before-start", slug: s, head: "h1", events: restarted, agents: none,
			panes: []string{"p1"}, want: linesWorkingLine(s)},
		{name: "cut-name-listed", slug: long, head: "h1", events: longRows, agents: linesWorkingList(cut, "p1"),
			panes: []string{"p1"}, want: ""},
		{name: "cut-name-gone", slug: long, head: "h1", events: longRows, agents: none, panes: []string{"p1"},
			want: linesWorkingLine(long)},
		// review-w1 works in p9, a pane another project's lead opened, on that project's PR. This
		// project's own review agent went, so the line is true here.
		{name: "other-project-listed", slug: s, head: "old1", events: older, agents: linesWorkingList("review-"+s, "p9"),
			panes: []string{"p1"}, want: linesWorkingLine(s)},
	}
	starts, kinds := linesWords(t, "starts"), linesWords(t, "kinds")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := linesWorkingFake(t, c)
			res, err := Lines(f.deps(t, starts, kinds), false)
			if err != nil {
				t.Fatal(err)
			}
			if got := eventsLines(res.Lines); got != c.want {
				t.Errorf("lines:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestLinesMatchBash checks Lines against the bash's recorded run, case by case: its status, its
// stdout and stderr, and every read it makes, in order. If a rule of no_agent_lines, no_review_line or
// stories_fm is ported wrong (record ignored, a handed-over story keeping its no-agent: line, a
// no-review: line beside a story's no-agent: line, a read in another order), its case goes red.
func TestLinesMatchBash(t *testing.T) {
	starts, kinds := linesWords(t, "starts"), linesWords(t, "kinds")
	seen := map[string]bool{}
	for _, r := range linesLoad(t) {
		seen[r.name] = true
		t.Run(r.name, func(t *testing.T) {
			f := linesNewFake(t, r.name)
			res, err := Lines(f.deps(t, starts, kinds), f.has("record"))
			status := 0
			switch {
			case errors.Is(err, ErrUnchecked):
				status = 2
			case err != nil:
				t.Fatal(err)
			}
			if status != r.status {
				t.Errorf("status: got %d, want %d (%v)", status, r.status, err)
			}
			if got := eventsLines(res.Lines); got != r.stdout {
				t.Errorf("stdout:\n got %q\nwant %q", got, r.stdout)
			}
			if got := strings.ReplaceAll(eventsLines(res.Stderr), f.root+"/", ""); got != r.stderr {
				t.Errorf("stderr:\n got %q\nwant %q", got, r.stderr)
			}
			if got := strings.Join(f.calls, "\n"); got != r.calls {
				t.Errorf("calls:\n got %q\nwant %q", got, r.calls)
			}
		})
	}
	for _, c := range linesCases {
		if !seen[c] {
			t.Errorf("expected.tsv has no row for case %s", c)
		}
	}
}

// The green case's fixture: story g1's PR, its head before and after a push, the poll's time, and when
// the PR opened and each head was first seen, in Unix seconds.
const (
	linesGreenURL  = "https://github.com/o/r/pull/1"
	linesGreenOld  = "aaaaaaa1111111111111111111111111111111111"
	linesGreenNew  = "bbbbbbb2222222222222222222222222222222222"
	linesGreenNow  = int64(100000)
	linesGreenOpen = linesGreenNow - 3*60*60
	linesGreenWait = 30
	linesGreenLine = "no-review: g1 " + linesGreenURL + " green with no review on bbbbbbb, exit: swarm.sh review-agent g1 " +
		linesGreenURL + ", or tell its conductor to start it"
)

// linesGreenCase is one green case: the agents herdr lists besides the builder and its idle conductor,
// events.tsv's rows after the builder's ok start, the findings file (none for ""), the head that passed
// review ("" for none), and how many minutes ago a poll first saw the new head.
type linesGreenCase struct {
	name, agents, events, findings, pass string
	status, round                        string   // the story's status (ready for ""), and the round file (none for "")
	stub                                 []string // more stub lines, such as an upgrade\'s scope
	seenAgo, listAgo                     int64    // minutes ago a poll first saw the new head, and the heads pass wrote LEAD_PRS
	want                                 string
}

// linesGreenTell is events.tsv's row for a findings tell to g1's builder, ago minutes before the poll.
func linesGreenTell(ago int64) string {
	return time.Unix(linesGreenNow-ago*60, 0).UTC().Format("2006-01-02T15:04:05Z") + "\ttell:findings\tg1\tw:r\tok\n"
}

// linesGreenFake writes c's project: story g1 ready in epic e1, its builder started and listed idle
// beside its idle conductor conduct-e1, and the heads pass's LEAD_PRS with g1's PR MERGEABLE and
// green on the new head.
func linesGreenFake(t *testing.T, c linesGreenCase) *linesFake {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"board/stories/g1.md": "---\nstatus: " + linesOr(c.status, linesReady) + "\nkind: code\nepic: e1\nrepo: app\nprs: [" + linesGreenURL + "]\n---\n",
		".swarm/events.tsv":   "2026-12-13T10:00:00Z\tstory\tg1\t-\tok\n" + c.events,
		".swarm/lead/prs": "= app o/r\n+ o/r g1 " + linesGreenURL + " " + linesGreenNew + " MERGEABLE green " +
			strconv.FormatInt(linesGreenOpen, 10) + "\n",
		".swarm/lead/pr-heads": "g1 " + linesGreenNew + " " + strconv.FormatInt(linesGreenNow-c.seenAgo*60, 10) + " -\n",
		"agents.json": `{"result":{"agents":[{"name":"g1","pane_id":"p1","agent_status":"idle"},` +
			`{"name":"conduct-e1","pane_id":"p1","agent_status":"idle"}` + c.agents + `]}}`,
	}
	if c.round != "" {
		files[".swarm/reviews/g1.round.md"] = c.round
	}
	if c.findings != "" {
		files[".swarm/reviews/g1.md"] = c.findings
		files[".swarm/reviews/g1.head"] = linesGreenOld + "\n"
	}
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Unix(linesGreenNow-c.listAgo*60, 0)
	if err := os.Chtimes(filepath.Join(root, ".swarm/lead/prs"), at, at); err != nil {
		t.Fatal(err)
	}
	stub := append([]string{"pane p1"}, c.stub...)
	if slices.ContainsFunc(c.stub, func(l string) bool { return strings.HasPrefix(l, "upgrade ") }) {
		if err := os.WriteFile(filepath.Join(root, ".swarm/upgrade.pid"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if c.pass != "" {
		stub = append(stub, "pass g1 "+c.pass)
	}
	return &linesFake{root: root, stub: stub}
}

// TestLinesGreenPRWithNoReview checks the green case. A green story PR whose head has waited
// queue_minutes with no review gets a no-review: line naming the PR, its head and the exit, though no
// review agent ever started and its conductor sits idle; if someone drops the case, or ties it to a
// review start on record again (the review case's rule, which stayed quiet in issue 2072), the first
// case goes red. A listed review agent, a head not yet queue_minutes old, a review on the head and a
// PR list the heads pass wrote over 15 minutes ago (a wait --lead that stopped polling) each give none. A head pushed after a passed review, whose review agent then closed, gets the
// line for the new head: if the old head's pass held it, or its review start's close dropped it, that
// case goes red. So does a review that stopped before its findings, whose file names the head: if that
// counted as a review, the head would wait unseen. A findings round in the round file is a review
// on its head. A failed review start gives the review case a line with no head, and the green line
// takes its place, so next can name the PR. A story handed to the user under merge = human, in review
// after its pass, gets the line for a newer head: if the filters that leave it out of the review case
// left it out here too, that case goes red. Such a story gets none while an upgrade covers it, as
// the other filters' stories get none. A try cut off mid-start keeps the review case's line, whose
// exit checks for a pane first, and no green line beside it. A findings tell to the builder since a
// poll first saw the head is a round on that head, which the stuck: line watches: it gives none, and
// one told before that head gives the line. A key=value tail on that tell's row changes nothing.
func TestLinesGreenPRWithNoReview(t *testing.T) {
	starts, kinds := linesWords(t, "starts"), linesWords(t, "kinds")
	passed := "2026-12-13T10:10:00Z\treview-agent\tg1\t-\tok\n2026-12-13T10:20:00Z\tclose\treview-g1\t-\tok\n"
	for _, c := range []linesGreenCase{
		{name: "never-reviewed", seenAgo: 40, want: linesGreenLine},
		{name: "review-agent-listed", seenAgo: 40, agents: `,{"name":"review-g1","pane_id":"p1","agent_status":"working"}`},
		{name: "head-too-new", seenAgo: linesGreenWait - 1},
		{name: "list-stale", seenAgo: 40, listAgo: 16},
		{name: "head-has-findings", seenAgo: 40, events: passed,
			findings: "head: " + linesGreenNew + "\n## Findings\n- a finding\n"},
		{name: "review-stopped", seenAgo: 40, events: passed,
			findings: "head: " + linesGreenNew + "\nstopped: the builder's worktree is not at the PR's head\n", want: linesGreenLine},
		{name: "round-findings", seenAgo: 40, events: passed,
			round: "head: " + linesGreenNew + "\n## Findings (round 1)\n- a finding\n"},
		{name: "review-start-failed", seenAgo: 40,
			events: "2026-12-13T10:10:00Z\treview-agent\tg1\t-\treview-agent: review-g1 did not start for " + linesGreenURL + "\n",
			want:   linesGreenLine},
		{name: "handed-to-the-user", seenAgo: 40, status: linesReview, events: passed, pass: linesGreenOld,
			findings: "head: " + linesGreenOld + "\n## Findings\nnone\n", want: linesGreenLine},
		{name: "upgrading-handed", seenAgo: 40, status: linesReview, events: passed, pass: linesGreenOld,
			findings: "head: " + linesGreenOld + "\n## Findings\nnone\n", stub: []string{"upgrade -"}},
		{name: "start-cut-off", seenAgo: 40, stub: []string{"brief g1 " + linesGreenURL},
			events: "2026-12-13T10:10:00Z\treview-agent\tg1\t-\treview-agent: review-g1 did not start for " + linesGreenURL + " (try 1 of 3)\n" +
				"2026-12-13T10:11:00Z\treview-agent:try\tg1\t-\t(try 2 of 3) started\n",
			want: "no-review: g1 " + linesGreenURL + " (try 2 of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds " +
				"review-g1 (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent g1 " + linesGreenURL + ", or the fallback reviewer"},
		{name: "findings-told-on-head", seenAgo: 40, events: linesGreenTell(30)},
		{name: "findings-told-on-head-tailed", seenAgo: 40, events: strings.TrimSuffix(linesGreenTell(30), "\n") + " ~~ k=v\n"},
		{name: "findings-told-before-head", seenAgo: 40, events: linesGreenTell(50), want: linesGreenLine},
		{name: "head-moved-after-pass", seenAgo: 40, events: passed, pass: linesGreenOld,
			findings: "head: " + linesGreenOld + "\n## Findings\nnone\n", want: linesGreenLine},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := linesGreenFake(t, c)
			d := f.deps(t, starts, kinds)
			d.Now, d.QueueMinutes, d.EventsLog = linesGreenNow, linesGreenWait, filepath.Join(f.root, ".swarm", "events.tsv")
			res, err := Lines(d, false)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(res.Lines, "\n"); got != c.want {
				t.Errorf("lines:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}

// TestGreenLine checks that GreenLine reads the story and short head from a green case's line and
// refuses the review case's: if next took a review case's line for a green one, or lost the head it
// matches queued: lines by, this goes red.
func TestGreenLine(t *testing.T) {
	if slug, head, ok := GreenLine(linesGreenLine); !ok || slug != "g1" || head != "bbbbbbb" {
		t.Errorf("GreenLine(green line) = %q, %q, %v; want g1, bbbbbbb, true", slug, head, ok)
	}
	other := "no-review: r1 https://github.com/o/r/pull/2, exit: swarm.sh review-agent r1 https://github.com/o/r/pull/2, or the fallback reviewer"
	if _, _, ok := GreenLine(other); ok {
		t.Errorf("GreenLine(%q) is true; want false for the review case's line", other)
	}
}

// linesTailRows are the rows added to the v0.29.1 events.tsv sample: zzlqa's and zzlqb's builders
// started and their review agents did not, and zzlqb then got a findings tell. zzlqc's review agent did
// start, logged a dropped-lines finding, told its builder and went.
const linesTailRows = "2026-10-29T02:00:01Z\tstory\tzzlqa\twa:pa\tok\n" +
	"2026-10-29T02:00:02Z\treview-agent\tzzlqa\twa:pa\treview-agent: review-zzlqa did not start\n" +
	"2026-10-29T02:00:03Z\tstory\tzzlqb\twa:pa\tok\n" +
	"2026-10-29T02:00:04Z\treview-agent\tzzlqb\twa:pa\treview-agent: review-zzlqb did not start\n" +
	"2026-10-29T02:00:05Z\ttell:findings\tzzlqb\twa:pa\tok\n" +
	"2026-10-29T02:00:06Z\tstory\tzzlqc\twa:pa\tok\n" +
	"2026-10-29T02:00:07Z\treview-agent\tzzlqc\twa:pa\tok\n" +
	"2026-10-29T02:00:08Z\tlog-finding\tdropped-lines https://github.com/o/r/pull/42\twa:pa\tok\n" +
	"2026-10-29T02:00:09Z\ttell:findings\tzzlqc\twa:pa\tok\n"

// linesTailWant is Lines' answer over them: a no-agent: line for zzcl and zzep, which the sample
// started and closed, a no-review: line for zzlqa, and none for zzlqb and zzlqc, whose findings tells
// mean a round is under way.
const linesTailWant = "no-agent: zzcl, exit: stub exit for zzcl\n" +
	"no-agent: zzep, exit: stub exit for zzep\n" +
	"no-review: zzlqa https://github.com/o/r/pull/40, exit: swarm.sh review-agent zzlqa https://github.com/o/r/pull/40" + linesFallback

// If Events or ReviewEvents reads the outcome with its key=value tail, so zzlqb's ok tell no longer
// counts, this goes red: the lines must be the same plain and tailed. So does a findings tell that counts
// after a failed review start alone, which would give zzlqc a line.
func TestLinesTails(t *testing.T) {
	data, err := os.ReadFile("../../tests/fixtures/events/v0.29.1-sample.tsv")
	if err != nil {
		t.Fatal(err)
	}
	starts, kinds := linesWords(t, "starts"), linesWords(t, "kinds")
	const pr = "https://github.com/o/r/pull/"
	for _, tail := range []string{"", " ~~ k=v"} {
		root := t.TempDir()
		files := map[string]string{
			".swarm/events.tsv":      strings.ReplaceAll(string(data)+linesTailRows, "\n", tail+"\n"),
			"board/stories/zzcl.md":  "---\nstatus: ready\nkind: code\n---\n",
			"board/stories/zzep.md":  "---\nstatus: ready\nkind: code\n---\n",
			"board/stories/zzlqa.md": "---\nstatus: ready\nkind: code\nprs: [" + pr + "40]\n---\n",
			"board/stories/zzlqb.md": "---\nstatus: ready\nkind: code\nprs: [" + pr + "41]\n---\n",
			"board/stories/zzlqc.md": "---\nstatus: ready\nkind: code\nprs: [" + pr + "42]\n---\n",
			// The head zzlqc's review started on, with no findings file: no pass of it.
			".swarm/reviews/zzlqc.head": strings.Repeat("c", 40) + "\n",
			"agents.json": `{"result":{"agents":[{"name":"zzlqa","agent_status":"working","pane_id":"w1:p1"},` +
				`{"name":"zzlqb","agent_status":"working","pane_id":"w1:p2"},` +
				`{"name":"zzlqc","agent_status":"idle","pane_id":"w1:p3"}]}}`,
		}
		for p, body := range files {
			full := filepath.Join(root, p)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		f := &linesFake{root: root, stub: []string{"pane w1:p1", "pane w1:p2", "pane w1:p3", "built zzcl 1", "built zzep 1",
			"reviewpr zzlqa " + pr + "40", "reviewpr zzlqb " + pr + "41", "reviewpr zzlqc " + pr + "42"}}
		res, err := Lines(f.deps(t, starts, kinds), false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(res.Lines, "\n"); got != linesTailWant {
			t.Errorf("tail %q: lines:\n got %q\nwant %q", tail, got, linesTailWant)
		}
	}
}
