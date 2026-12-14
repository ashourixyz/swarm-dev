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

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// linesDir holds one folder per case, expected.tsv, starts and kinds, which record.sh wrote from the
// bash: one row a case, <case> TAB <status> TAB <stdout> TAB <stderr> TAB <calls>, the last three
// Go-quoted without their quotes.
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
