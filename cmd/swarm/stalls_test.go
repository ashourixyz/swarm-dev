package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stallsHost is a gh that answers pr list with one open story PR, its check green, and counts its calls.
type stallsHost struct{ calls []string }

func (h *stallsHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	return iface.GhResult{Stdout: []byte(`[{"url":"https://github.com/o/r/pull/7","headRefName":"story/s","headRefOid":"abc",` +
		`"statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]}]`)}
}

// stallsRepo is a git whose origin is github.com/o/r and whose one story branch is branched's.
type stallsRepo struct{}

func (stallsRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Args[0] == "remote" {
		return iface.GitResult{Stdout: "https://github.com/o/r.git\n"}, nil
	}
	return iface.GitResult{Stdout: "refs/heads/story/branched\n"}, nil
}

func (stallsRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (stallsRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }

// stallsRunner is a herdr that must not be read. The methods it does not write out panic through the
// nil AgentRunner it embeds, which fails the test as a read would.
type stallsRunner struct {
	iface.AgentRunner
	t *testing.T
}

func (r stallsRunner) Version(time.Duration) (string, error) { return "", nil }
func (r stallsRunner) Agents(time.Duration) ([]byte, error) {
	r.t.Error("herdr was read with nothing on the board that needs it")
	return nil, nil
}

// stallsHerdr is a herdr whose agent list is list; with no list it must not be read, as stallsRunner.
type stallsHerdr struct {
	stallsRunner
	list string
}

func (r stallsHerdr) Agents(bound time.Duration) ([]byte, error) {
	if r.list == "" {
		return r.stallsRunner.Agents(bound)
	}
	return []byte(r.list), nil
}

// stallsProject is a project with story s ready, its build started and its findings file a pass on
// abc, both written long ago, and .swarm/gh-rate holding rate.
func stallsProject(t *testing.T, rate string) frame {
	p := filepath.Join(t.TempDir(), "proj") // its worktree folder, proj-wt, stays in the temp dir
	files := map[string]string{
		"docs/stories/s.md":   "---\nstatus: ready\nkind: code\n---\n\n# s\n",
		".swarm/reviews/s.md": "head: abc\n\n## Findings\n\nnone\n",
		".swarm/gh-rate":      rate,
		".swarm/events.tsv":   "",
	}
	for name, text := range files {
		path := filepath.Join(p, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(filepath.Dir(p), filepath.Base(p)+"-wt", "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	return frame{project: p, board: filepath.Join(p, "docs"), settings: []setting{{key: "queue_minutes", value: "30"}}}
}

// If stalls stops reading the open PRs for a story with a passed review, stops while one saved budget has
// room, or reads them while both are spent, so its reads leave the API budget's back-off, this goes red.
func TestStallsReadsPRsWithinTheBudget(t *testing.T) {
	for name, tc := range map[string]struct {
		rate      string
		calls     int
		out, warn string
	}{
		"budget left": {"4000 5000 9999999999\n", 1,
			"unmerged: s https://github.com/o/r/pull/7, for 2h00m, exit: swarm.sh review s --head abc https://github.com/o/r/pull/7\n", ""},
		"REST's budget spent": {"10 5000 9999999999\ngraphql 4000 5000 9999999999\n", 1,
			"unmerged: s https://github.com/o/r/pull/7, for 2h00m, exit: swarm.sh review s --head abc https://github.com/o/r/pull/7\n", ""},
		"both budgets spent": {"10 5000 9999999999\ngraphql 0 5000 9999999999\n", 0, "", "10 of 5000 REST calls and 0 of 5000 GraphQL points left"},
	} {
		host := &stallsHost{}
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, frame: stallsProject(t, tc.rate), store: store.Files{}}
		if code := stallsCmd(c, host, stallsRepo{}, stallsRunner{t: t}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", name, code, errs.String())
		}
		if len(host.calls) != tc.calls || out.String() != tc.out || !strings.Contains(errs.String(), tc.warn) {
			t.Errorf("%s: gh calls %q, stdout %q, stderr %q", name, host.calls, out.String(), errs.String())
		}
	}
}

// If stalls starts taking an argument, so a typo reads as an option it never has, this goes red.
func TestStallsArguments(t *testing.T) {
	got := runFixture(t, handoff(), "", "stalls", "--all")
	if got.code != exitUsage || got.stdout != "" || len(got.writes) != 0 {
		t.Errorf("stalls --all: code %d, stdout %q, writes %v; want %d and nothing", got.code, got.stdout, got.writes, exitUsage)
	}
}

// slowRepo is a git whose reads in a folder named slow run past their bound.
type slowRepo struct{}

func (slowRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	return iface.GitResult{TimedOut: filepath.Base(call.Dir) == "slow"}, nil
}

func (slowRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (slowRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }

// If a git read that runs past its bound in one checkout stops stalls reading the others, as next's
// shared 5-second wait does, a ready story in a healthy repo loses its line and this goes red.
func TestStallsSlowCheckoutHidesOnlyItsOwn(t *testing.T) {
	f := stallsProject(t, "")
	f.settings = append(f.settings, setting{key: reposDirKey, value: filepath.Join(f.project, "repos")})
	past := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{"slow", "fast"} {
		path := filepath.Join(f.board, "stories", name+".md")
		if err := os.WriteFile(path, []byte("---\nstatus: ready\nkind: code\nrepo: "+name+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
	if code := stallsCmd(c, &stallsHost{}, slowRepo{}, stallsRunner{t: t}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs.String())
	}
	if !strings.Contains(out.String(), "idle: fast is ready with no build") || strings.Contains(out.String(), "idle: slow ") ||
		!strings.Contains(errs.String(), "story branches of "+filepath.Join(f.project, "repos", "slow")) {
		t.Errorf("stdout %q, stderr %q: want fast's line, no slow line, and a warning naming slow", out.String(), errs.String())
	}
}

// If stalls stops reading the conductors' inboxes, or reads a read in progress (<name>.reading.md)
// as unread, or ages a note by the file's mtime, which each later note moves, this goes red.
func TestStallsUnreadNote(t *testing.T) {
	f := stallsProject(t, "")
	past := time.Now().Add(-2 * time.Hour)
	stamp := past.UTC().Format("2006-01-02T15:04:05Z")
	files := map[string]string{
		"docs/epics/e.md":   "---\nstatus: active\n---\n",
		"docs/epics/f.md":   "---\nstatus: active\n---\n",
		".swarm/events.tsv": stamp + "\tconduct\te\tlead\tok\n" + stamp + "\tconduct\tf\tlead\tok\n",
		// A later note moved the mtime to now; its first header is two hours old.
		".swarm/inbox/conduct-e.md": "From the lead (" + stamp + "):\n\nstart r\n\nFrom the lead (" +
			time.Now().UTC().Format("2006-01-02T15:04:05Z") + "):\n\nstart r, please\n\n",
		".swarm/inbox/conduct-f.reading.md": "From the lead (" + stamp + "):\n\nread already\n\n",
	}
	for name, text := range files {
		path := filepath.Join(f.project, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
	if code := stallsCmd(c, &stallsHost{}, stallsRepo{}, stallsRunner{t: t}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errs.String())
	}
	want := "unread-note: conduct-e (note 2h00m old, not read), exit: swarm.sh close conduct-e, then swarm.sh conduct e\n"
	if !strings.Contains(out.String(), want) || strings.Contains(out.String(), "conduct-f") {
		t.Errorf("stdout %q, stderr %q: want %q and no conduct-f line", out.String(), errs.String(), want)
	}
}

// If stalls stops reading the lead's holds from events.tsv, a held ready story gets its idle line, and
// if it misses the release, a released one gets none: either way this goes red.
func TestStallsLeadHold(t *testing.T) {
	f := stallsProject(t, "")
	path := filepath.Join(f.board, "stories", "r.md")
	nextTestWrite(t, path, "---\nstatus: ready\nkind: code\n---\n")
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	held := "2026-12-14T09:00:00Z\thold\tr\tlead\tlead (the user's call)\n"
	for _, tc := range []struct {
		name, events string
		want         bool
	}{{"held", held, false}, {"released", held + "2026-12-14T10:00:00Z\thold\tr\tlead\treleased\n", true}} {
		nextTestWrite(t, filepath.Join(f.project, ".swarm", "events.tsv"), tc.events)
		var out, errs bytes.Buffer
		c := &call{stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
		if code := stallsCmd(c, &stallsHost{}, stallsRepo{}, stallsRunner{t: t}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", tc.name, code, errs.String())
		}
		if got := strings.Contains(out.String(), "idle: r is ready with no build"); got != tc.want {
			t.Errorf("%s: stdout %q; want r's idle line: %v", tc.name, out.String(), tc.want)
		}
	}
}

// stallsPast writes text to name under f's project, last changed two hours ago.
func stallsPast(t *testing.T, f frame, name, text string) {
	t.Helper()
	path, past := filepath.Join(f.project, name), time.Now().Add(-2*time.Hour)
	nextTestWrite(t, path, text)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
}

// stallsEvent is an ok events.tsv line of command on target, ago before now.
func stallsEvent(command, target string, ago time.Duration) string {
	return time.Now().Add(-ago).UTC().Format("2006-01-02T15:04:05Z") + "\t" + command + "\t" + target + "\t-\tok\n"
}

// stallsTree is every file and folder under dir, each file with its text.
func stallsTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			tree[path] = "a folder"
			return err
		}
		text, err := os.ReadFile(path)
		tree[path] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// Each row is one board, read from its real files through the whole command. Story s, whose build started
// and whose PR passed review, is on each. If stalls matched a conductor by its full name alone, one whose
// name herdr cut at 32 characters would never read idle; if it stopped reading the merges or the builds
// from events.tsv, the builds from the worktree folders, or a conductor's report file, a blocked or a
// ready story would lose its line, or name an ended conductor, or a started one gain a line; if --ready
// read herdr, or dropped a field it judges a head by, or read gh twice, its row goes red; and so does an
// idle review agent's when its session's open turn, its stall_minutes, its stop note, or its review file
// and that file's age is not read. A row that finds a file changed, or a lock left, says stalls wrote.
func TestStallsBoardsWriteNothing(t *testing.T) {
	const (
		epic     = "a-long-epic-slug-past-the-name-cut"
		cut      = "conduct-a-long-epic-slug-past-th" // herdr's 32 characters of conduct-<epic>
		ready    = "---\nstatus: ready\nkind: code\n---\n"
		unmerged = "unmerged: s https://github.com/o/r/pull/7, for 2h00m, exit: swarm.sh review s --head abc https://github.com/o/r/pull/7\n"
		list     = "pr list -R o/r --state open --limit 1000 --json url,headRefName,headRefOid,isCrossRepository"
	)
	for _, tc := range []struct {
		name  string
		args  []string
		board func(t *testing.T, f *frame) string // sets the row's board up and gives herdr's list, "" for no read
		want  string
		gh    string
	}{
		{name: "a conductor herdr cut the name of", board: func(t *testing.T, f *frame) string {
			stallsPast(t, *f, "docs/epics/"+epic+".md", "---\nstatus: active\n---\n")
			stallsPast(t, *f, "docs/stories/waiting.md", "---\nstatus: ready\nkind: code\nepic: "+epic+"\n---\n")
			stallsPast(t, *f, ".swarm/events.tsv", stallsEvent("conduct", epic, 2*time.Hour))
			stallsPast(t, *f, ".swarm/state/"+cut, "w1:p1\n")
			return `{"result":{"agents":[{"name":"` + cut + `","pane_id":"w1:p1","agent_status":"idle"}]}}`
		}, want: unmerged + "idle: conductor " + cut + " is idle with waiting startable, for 2h00m, exit: swarm.sh tell " + cut + " note <file>\n", gh: list},
		{name: "a conductor that has reported", board: func(t *testing.T, f *frame) string {
			stallsPast(t, *f, "docs/epics/e.md", "---\nstatus: active\n---\n")
			stallsPast(t, *f, "docs/stories/left.md", "---\nstatus: ready\nkind: code\nepic: e\n---\n")
			stallsPast(t, *f, ".swarm/events.tsv", stallsEvent("conduct", "e", 2*time.Hour))
			stallsPast(t, *f, ".swarm/conduct-e.report.md", "# report\n")
			return ""
		}, want: unmerged + "idle: left is ready with no build, for 2h00m, exit: swarm.sh story --strict left\n", gh: list},
		{name: "a blocked story whose dependency merged, and a ready one with no build", board: func(t *testing.T, f *frame) string {
			stallsPast(t, *f, "docs/stories/blocked.md", "---\nstatus: blocked\nkind: code\ndepends_on: [gone]\n---\n")
			stallsPast(t, *f, "docs/stories/waits.md", "---\nstatus: blocked\nkind: code\ndepends_on: [s]\n---\n")
			stallsPast(t, *f, "docs/stories/ready.md", ready)
			stallsPast(t, *f, "docs/stories/started.md", ready)
			stallsPast(t, *f, "docs/stories/branched.md", ready)
			stallsPast(t, *f, "docs/stories/built.md", ready)
			if err := os.MkdirAll(f.project+"-wt/built", 0o755); err != nil {
				t.Fatal(err)
			}
			stallsPast(t, *f, ".swarm/events.tsv", stallsEvent("merge", "gone", 40*time.Minute)+stallsEvent("story", "started", time.Hour))
			return ""
		}, want: "idle: blocked is blocked but every story it depends on has merged, for 40m, exit: swarm.sh unblock\n" + unmerged +
			"idle: ready is ready with no build, for 2h00m, exit: swarm.sh story --strict ready\n", gh: list},
		{name: "--ready", args: []string{readyFlag}, board: func(t *testing.T, f *frame) string {
			f.settings = append(f.settings, setting{key: mergeKey, value: "agent"})
			return ""
		}, want: "ready: s https://github.com/o/r/pull/7 head abc, merges: the swarm (merge = agent)\n",
			gh: list + ",statusCheckRollup,mergeable,isDraft"},
		{name: "a review agent idle past stall_minutes", board: func(t *testing.T, f *frame) string {
			return leadQueueTestIdleBoard(t, f.project, 40*time.Minute)
		}, want: unmerged + leadQueueTestIdleLine("30") + "\n", gh: list},
		{name: "a review agent herdr reads idle with its turn still open", board: func(t *testing.T, f *frame) string {
			agents := leadQueueTestIdleBoard(t, f.project, 40*time.Minute)
			log := filepath.Join(f.project, "projects", "p", "sid-r.jsonl")
			text, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			nextTestWrite(t, log, string(text)+`{"type":"assistant","timestamp":"`+time.Now().Add(-35*time.Minute).UTC().Format(time.RFC3339)+
				`","message":{"model":"claude-opus","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}`+"\n")
			return agents
		}, want: unmerged, gh: list},
		{name: "an idle review agent whose review file an earlier round left", board: func(t *testing.T, f *frame) string {
			stallsPast(t, *f, ".swarm/reviews/s1.md", "head: old\n\n## Findings\n\nnone\n")
			return leadQueueTestIdleBoard(t, f.project, 40*time.Minute)
		}, want: unmerged + leadQueueTestIdleLine("30") + "\n", gh: list},
		{name: "an idle review agent that wrote its review file", board: func(t *testing.T, f *frame) string {
			leadQueueTestIdleBoard(t, f.project, 40*time.Minute)
			nextTestWrite(t, filepath.Join(f.project, ".swarm", "reviews", "s1.md"), "head: abc\n\n## Findings\n\nnone\n")
			return ""
		}, want: unmerged, gh: list},
		{name: "an idle review agent that wrote its stop note", board: func(t *testing.T, f *frame) string {
			leadQueueTestIdleBoard(t, f.project, 40*time.Minute)
			nextTestWrite(t, filepath.Join(f.project, ".swarm", "reviews", "s1.stop.md"), "stopped\n")
			return ""
		}, want: unmerged, gh: list},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := stallsProject(t, "")
			agents := tc.board(t, &f)
			before, host := stallsTree(t, filepath.Dir(f.project)), &stallsHost{}
			var out, errs bytes.Buffer
			c := &call{args: tc.args, stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
			if code := stallsCmd(c, host, stallsRepo{}, stallsHerdr{stallsRunner{t: t}, agents}); code != 0 || errs.Len() != 0 {
				t.Errorf("exit %d, stderr %q; want 0 and nothing", code, errs.String())
			}
			if out.String() != tc.want {
				t.Errorf("stdout:\n%swant:\n%s", out.String(), tc.want)
			}
			if got := strings.Join(host.calls, "\n"); got != tc.gh {
				t.Errorf("gh calls %q, want the one %q", got, tc.gh)
			}
			if after := stallsTree(t, filepath.Dir(f.project)); !maps.Equal(before, after) {
				t.Errorf("stalls changed the project or its worktrees:\n got %q\nwant %q", after, before)
			}
		})
	}
}

// Each row changes what the board says of story s, whose PR passed review, and so who --ready says merges
// it. If stalls stopped reading a setting, a story's costs:, an in-review story's findings, the base
// merges in events.tsv, the epics or the HLDs, or took a draft HLD's grant, its row goes red.
func TestStallsReadyReadsWhoMerges(t *testing.T) {
	const (
		held  = "protected: https://github.com/o/r/pull/7 abc 1 internal/guard/x.go\n"
		swarm = "the swarm (merge = agent)"
	)
	for _, tc := range []struct {
		name, front string // front is s's front matter past its kind
		set         string // a "<setting> <value>" more
		file, text  string
		want        string
	}{
		{name: "costs money", front: "status: ready\ncosts: money\n", want: "the user (held: s costs money)"},
		{name: "costs money with merge_costs", front: "status: ready\ncosts: money\n", set: mergeCostsKey + " on", want: swarm},
		{name: "a protected path", front: "status: ready\n" + held, want: "the user (held by swarm.sh merge: internal/guard/x.go)"},
		{name: "a protected path with merge_protected", front: "status: ready\n" + held, set: mergeProtKey + " on", want: swarm},
		{name: "in review", front: "status: review\n", want: swarm},
		{name: "a pass carried over a base merge", front: "status: ready\n", file: ".swarm/reviews/s.md", text: "head: old\n\n## Findings\n\nnone\n", want: swarm},
		{name: "an HLD that grants merge", front: "status: ready\nepic: e\n", set: mergeKey + " human",
			want: "the swarm (HLD h grants merge to its stories; swarm.sh grants https://github.com/o/r/pull/7 checks its files)"},
		{name: "a draft HLD that grants merge", front: "status: ready\nepic: e\n", set: mergeKey + " human",
			file: "docs/hld/h.md", text: "---\nstatus: draft\ngrants: [merge]\n---\n", want: "the user (merge = human, and no HLD grants merge for it)"},
	} {
		f := stallsProject(t, "")
		set := mergeKey + " agent"
		if strings.HasPrefix(tc.set, mergeKey+" ") {
			set = tc.set
		} else if tc.set != "" {
			set += "\n" + tc.set
		}
		for _, l := range strings.Split(set, "\n") {
			key, value, _ := strings.Cut(l, " ")
			f.settings = append(f.settings, setting{key: key, value: value})
		}
		stallsPast(t, f, "docs/stories/s.md", "---\nkind: code\n"+tc.front+"---\n")
		stallsPast(t, f, "docs/epics/e.md", "---\nstatus: active\nhld: h\n---\n")
		stallsPast(t, f, "docs/hld/h.md", "---\nstatus: agreed\ngrants: [merge]\n---\n")
		stallsPast(t, f, ".swarm/events.tsv", "2026-12-01T00:00:00Z\tmerge\ts\t-\tbase-merged abc from old\n")
		if tc.file != "" {
			stallsPast(t, f, tc.file, tc.text)
		}
		var out, errs bytes.Buffer
		c := &call{args: []string{readyFlag}, stdout: &out, stderr: &errs, frame: f, store: store.Files{}}
		code := stallsCmd(c, &stallsHost{}, stallsRepo{}, stallsRunner{t: t})
		if want := "ready: s https://github.com/o/r/pull/7 head abc, merges: " + tc.want + "\n"; code != 0 || out.String() != want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %q", tc.name, code, out.String(), errs.String(), want)
		}
	}
}
