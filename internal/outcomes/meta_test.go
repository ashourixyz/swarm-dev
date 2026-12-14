package outcomes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// metaRecordFile holds what bash's outcomes_report loop gave for each case of metaCases, recorded once
// by running swarm.sh over the fixtures -outcomes-fixtures builds; the PR that added it shows the run.
// Its meta lines and warning lines are still bash's. Its gh calls' --json and --jq and its cache lines'
// merged field are Go's since metaFilter gained the merged columns, which bash never asked for.
const metaRecordFile = "testdata/meta.json"

// metaRootMark stands for a case's root folder in the recorded gh folders and warning lines.
const metaRootMark = "@ROOT@"

// metaGitBound bounds one git call that builds a recording fixture.
const metaGitBound = 30 * time.Second

// metaFixtureDir, when set, makes TestMetaFixtures build every case under that folder, with the git
// history bash's story_text reads, and write cases.json there for the recording run.
var metaFixtureDir = flag.String("outcomes-fixtures", "", "build the meta fixtures in this folder and write cases.json")

// The project's folder under a case's root, and a second repo beside it under repos_dir.
const (
	metaTestProject = "proj"
	metaTestRepo    = "r2"
)

// metaAnswer is what the gh stub prints for one story's gh pr list, and its exit code.
type metaAnswer struct {
	out  string
	exit int
}

// metaCase is one project: its builds, its board, the stories a merge deleted, its state files and
// cache, and gh's answers. A story in gone was committed, then deleted, so story_text reads its last
// version from git.
type metaCase struct {
	name      string
	builds    []string // agents.tsv rows, "<day> <role> <name>"
	board     map[string]string
	gone      map[string]string
	state     map[string]string
	cache     *string
	cacheDir  bool // outcomes-prs.tsv is a folder
	gh        map[string]metaAnswer
	cacheOff  bool // SWARM_GH_CACHE set empty
	fresh     bool // run as flow --no-cache
	brokenGit bool // the project's .git is a file naming no repo, so every history read fails
}

// metaRecord is what the bash loop gave for a case.
type metaRecord struct {
	Rows   string     `json:"rows"`
	Meta   string     `json:"meta"`
	Cache  *string    `json:"cache"`
	Stderr string     `json:"stderr"`
	GH     []metaCall `json:"gh"`
}

// metaCall is one gh pr list: the folder it ran in and its arguments.
type metaCall struct {
	Dir  string   `json:"dir"`
	Args []string `json:"args"`
}

// metaPR is one line of gh's answer: url, state, mergedAt, createdAt, base merges, checks, commits,
// closedAt and the checks still pending.
func metaPR(n, state, pending string) string {
	merged, closed := "2026-10-02T10:00:00Z", "2026-10-02T10:00:00Z"
	if state == metaOpen {
		merged, closed = "", ""
	}
	return strings.Join([]string{"https://github.com/o/r/pull/" + n, state, merged, "2026-10-01T10:00:00Z", "0",
		"2026-10-01T10:01:00Z/2026-10-01T10:05:00Z/SUCCESS;2026-10-01T10:01:00Z//", "2026-10-01T09:00:00Z", closed, pending}, "\t")
}

func metaStr(s string) *string { return &s }

// metaTestStory is a story file with these front-matter lines.
func metaTestStory(lines ...string) string {
	return "---\n" + strings.Join(lines, "\n") + "\n---\n\n# A story\n"
}

var metaDone = metaAnswer{out: metaPR("1", "MERGED", "0") + "\n"}

var metaCases = []metaCase{
	{
		name: "board",
		builds: []string{
			"2026-10-01 code on-board", "2026-10-01 code lead-esc", "2026-10-01 code state-kind", "2026-10-01 code no-kind",
			"2026-10-01 code gone-done", "2026-10-02 code gone-done", "2026-10-02 escalate gone-done",
			"2026-10-01 code gone-open", "2026-10-01 code gone-pending", "2026-10-03 code gone-cached",
			"2026-10-03 code gone-stale", "2026-10-03 code gone-stale", "2026-10-01 code never", "2026-10-01 code no-repo",
			"2026-10-01 code gh-fails", "2026-10-01 code repo-other", "2026-10-01 code lead-plain", "2026-10-01 code lead-text",
			"2026-10-01 code gh-empty", "2026-10-01 code multi", "2026-10-01 code crlf", "2026-10-01 code Bad-slug",
			"2026-10-01 code zero-byte", "2026-10-01 code nl-only", "2026-10-01 code gone-zero", "2026-10-01 code gone-nl",
		},
		board: map[string]string{
			"on-board":   metaTestStory("kind: docs", "risk: high", "epic: e1"),
			"lead-esc":   metaTestStory("kind: lead", "escalated_from: code (default)", "epic: e1"),
			"state-kind": metaTestStory("risk: low"),
			"no-kind":    metaTestStory("epic: e2"),
			"zero-byte":  "",
			"nl-only":    "\n\n",
		},
		state: map[string]string{"state-kind": "kind: docs\n"},
		gone: map[string]string{
			"gone-done":    metaTestStory("kind: code", "risk: low", "epic: e2"),
			"gone-open":    metaTestStory("kind: code"),
			"gone-pending": metaTestStory("kind: code"),
			"gone-cached":  metaTestStory("kind: code"),
			"gone-stale":   metaTestStory("kind: code"),
			"no-repo":      metaTestStory("kind: code", "repo: nowhere"),
			"gh-fails":     metaTestStory("kind: code"),
			"repo-other":   metaTestStory("kind: code", "repo: "+metaTestRepo),
			"lead-plain":   metaTestStory("kind: lead"),
			"lead-text":    metaTestStory("kind: lead", "escalated_from:   docs (default)"),
			"gh-empty":     metaTestStory("kind: code"),
			"multi":        metaTestStory("epic: e3"),
			"crlf":         "---\r\nkind: docs\r\nrisk: low\r\n---\r\n",
			"gone-zero":    "",
			"gone-nl":      "\n\n",
		},
		cache: metaStr("other\t2026-09-01/1\tkept\ngone-cached\t2026-10-03/1\tfrom-cache\ngone-stale\t2026-10-03/1\tstale\n"),
		gh: map[string]metaAnswer{
			"on-board": metaDone, "lead-esc": metaDone, "state-kind": metaDone, "no-kind": metaDone, "gone-done": metaDone,
			"gone-open":    {out: metaPR("2", "CLOSED", "0") + "\n" + metaPR("3", metaOpen, "0") + "\n"},
			"gone-pending": {out: metaPR("4", "MERGED", "2") + "\n"},
			"gone-cached":  metaDone, "gone-stale": metaDone, "never": metaDone, "no-repo": metaDone,
			"gh-fails":   {out: "partial\n", exit: 1},
			"repo-other": metaDone, "lead-plain": metaDone, "lead-text": metaDone,
			"gh-empty": {out: "\n"},
			"multi":    {out: metaPR("5", "MERGED", "0") + "\n" + metaPR("6", "CLOSED", "0") + "\textra\n"},
			"crlf":     metaDone, "zero-byte": metaDone, "nl-only": metaDone, "gone-zero": metaDone, "gone-nl": metaDone,
		},
	},
	{
		name:     "cache-dir",
		builds:   []string{"2026-10-01 code gone-done"},
		gone:     map[string]string{"gone-done": metaTestStory("kind: code")},
		cacheDir: true,
		gh:       map[string]metaAnswer{"gone-done": metaDone},
	},
	{
		name:     "cache-off",
		builds:   []string{"2026-10-01 code gone-cached"},
		gone:     map[string]string{"gone-cached": metaTestStory("kind: code")},
		cache:    metaStr("gone-cached\t2026-10-01/1\tfrom-cache\n"),
		gh:       map[string]metaAnswer{"gone-cached": metaDone},
		cacheOff: true,
	},
	{
		name:   "fresh",
		builds: []string{"2026-10-01 code gone-cached"},
		gone:   map[string]string{"gone-cached": metaTestStory("kind: code")},
		cache:  metaStr("gone-cached\t2026-10-01/1\tfrom-cache\n"),
		gh:     map[string]metaAnswer{"gone-cached": metaDone},
		fresh:  true,
	},
	{
		name:      "broken-git",
		builds:    []string{"2026-10-01 code on-board", "2026-10-01 code gone-done"},
		board:     map[string]string{"on-board": metaTestStory("kind: docs")},
		gh:        map[string]metaAnswer{"on-board": metaDone, "gone-done": metaDone},
		brokenGit: true,
	},
}

// metaWriteFile makes path hold data, making its folders.
func metaWriteFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// metaLayout is where metaBuild lays a case out, and whether it makes the git history.
type metaLayout struct {
	root string
	git  bool
}

// metaBuild lays c out under root and gives the project's path. With git it makes the project a git
// repo holding each gone story's last version in its history, as a merge leaves it; without, the
// project's .git is an empty folder, which is all base.RepoDir looks for.
func metaBuild(t *testing.T, c metaCase, l metaLayout) string {
	root, git := l.root, l.git
	t.Helper()
	p := filepath.Join(root, metaTestProject)
	stories := filepath.Join(p, "docs", "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, metaTestRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	switch {
	case c.brokenGit:
		metaWriteFile(t, filepath.Join(p, ".git"), "gitdir: "+filepath.Join(root, "no-such-repo")+"\n")
		// swarm.sh finds a project with no git by its config.
		metaWriteFile(t, filepath.Join(p, ".claude", "swarm", "config"), "")
	case git:
		metaGit(t, p, "init", "-q", "-b", "main")
		for slug, text := range c.gone {
			metaWriteFile(t, filepath.Join(stories, slug+".md"), text)
		}
		metaGit(t, p, "add", "-A")
		metaGit(t, p, "commit", "-q", "--allow-empty", "-m", "stories")
		for slug := range c.gone {
			metaGit(t, p, "rm", "-q", "docs/stories/"+slug+".md")
		}
		metaGit(t, p, "commit", "-q", "--allow-empty", "-m", "merged")
		// git rm takes the folder with its last story; a board keeps it.
		if err := os.MkdirAll(stories, 0o755); err != nil {
			t.Fatal(err)
		}
	default:
		if err := os.MkdirAll(filepath.Join(p, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for slug, text := range c.board {
		metaWriteFile(t, filepath.Join(stories, slug+".md"), text)
	}
	for slug, text := range c.state {
		metaWriteFile(t, filepath.Join(p, ".swarm", "board-state", "stories", slug), text)
	}
	var agents strings.Builder
	for _, b := range c.builds {
		f := strings.Fields(b)
		agents.WriteString(f[0] + "\t" + f[1] + "\t" + f[2] + "\tclaude\topus\thigh\t-\n")
	}
	metaWriteFile(t, filepath.Join(p, ".swarm", "agents.tsv"), agents.String())
	cache := p + metaCacheName
	if c.cacheDir {
		if err := os.MkdirAll(cache, 0o755); err != nil {
			t.Fatal(err)
		}
	} else if c.cache != nil {
		metaWriteFile(t, cache, *c.cache)
	}
	return p
}

// metaGit runs git -C dir with the user and dates pinned and signing off.
func metaGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), metaGitBound)
	defer cancel()
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=@1767225600 +0000", "GIT_COMMITTER_DATE=@1767225600 +0000")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// metaInput is one case as cases.json gives it to the recording run.
type metaInput struct {
	Name     string            `json:"name"`
	Root     string            `json:"root"`
	Project  string            `json:"project"`
	GH       map[string]string `json:"gh"`
	GHExit   map[string]int    `json:"gh_exit"`
	CacheOff bool              `json:"cache_off"`
	Fresh    bool              `json:"fresh"`
}

// TestMetaFixtures builds every case under -outcomes-fixtures and writes cases.json there. It is
// skipped without the flag; it is how testdata/meta.json was recorded.
func TestMetaFixtures(t *testing.T) {
	if *metaFixtureDir == "" {
		t.Skip("set -outcomes-fixtures <dir> to build the fixtures for a recording run")
	}
	var inputs []metaInput
	for _, c := range metaCases {
		root := filepath.Join(*metaFixtureDir, c.name)
		in := metaInput{Name: c.name, Root: root, Project: metaBuild(t, c, metaLayout{root: root, git: true}), GH: map[string]string{},
			GHExit: map[string]int{}, CacheOff: c.cacheOff, Fresh: c.fresh}
		for slug, a := range c.gh {
			in.GH[slug], in.GHExit[slug] = a.out, a.exit
		}
		inputs = append(inputs, in)
	}
	out, err := json.MarshalIndent(inputs, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*metaFixtureDir, "cases.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// metaHost is the fake gh: it logs each call's folder and arguments, checks the call is bounded by
// metaGHSeconds, and answers from the case, or with how the test says gh ended.
type metaHost struct {
	t     *testing.T
	dir   string
	calls *[]metaCall
	c     metaCase
	end   *iface.GhResult // when set, every call ends so
}

func (h metaHost) Run(ctx context.Context, args ...string) iface.GhResult {
	dl, ok := ctx.Deadline()
	if !ok || time.Until(dl) > metaGHSeconds*time.Second {
		h.t.Errorf("gh %v ran with no %d s bound", args, metaGHSeconds)
	}
	*h.calls = append(*h.calls, metaCall{Dir: h.dir, Args: args})
	if h.end != nil {
		return *h.end
	}
	slug := ""
	for i, a := range args {
		if a == "--head" && i+1 < len(args) {
			slug = strings.TrimPrefix(args[i+1], "story/")
		}
	}
	a, found := h.c.gh[slug]
	if !found {
		return iface.GhResult{Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(a.out), Exit: a.exit}
}

// metaStore is the real store over the case's folder, with a write that can be made to fail.
type metaStore struct {
	iface.Store
	failWrite bool
}

var errMetaFault = errors.New("injected fault")

func (s metaStore) WriteAtomic(path string, data []byte) error {
	if s.failWrite {
		return errMetaFault
	}
	return s.Store.WriteAtomic(path, data)
}

// metaRun is one Meta run: what it gave, as a metaRecord, and its error.
type metaRun struct {
	rec metaRecord
	err error
}

// metaSetup is one replay's rows, the wrap the store gets, and how every gh call ends (nil: as the
// case answers).
type metaSetup struct {
	rows string
	wrap func(iface.Store) iface.Store
	end  *iface.GhResult
}

// metaReplay runs Meta over c laid out afresh with s's rows, store wrap and gh ends. Its record holds the meta, the cache file after the run (nil when there is none,
// "<folder>" for a folder), stderr and gh's calls, with the root marked.
func metaReplay(t *testing.T, c metaCase, s metaSetup) metaRun {
	rows, st, end := s.rows, s.wrap, s.end
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := metaBuild(t, c, metaLayout{root: root})
	var calls []metaCall
	var stderr bytes.Buffer
	in := MetaIn{
		Store: st(store.Files{}), Board: p + "/docs", ProjectDir: p, ReposDir: root,
		Text: func(slug string) ([]byte, bool, bool) {
			if text, ok := c.board[slug]; ok {
				return []byte(text), true, false
			}
			if c.brokenGit {
				return nil, false, true
			}
			text, ok := c.gone[slug]
			return []byte(text), ok, false
		},
		Host:   func(dir string) iface.CodeHost { return metaHost{t: t, dir: dir, calls: &calls, c: c, end: end} },
		Cache:  !c.cacheOff,
		Fresh:  c.fresh,
		Stderr: &stderr,
	}
	meta, err := Meta(rows, in)
	mark := func(s string) string { return strings.ReplaceAll(s, root, metaRootMark) }
	rec := metaRecord{Rows: rows, Meta: meta, Stderr: mark(stderr.String())}
	for _, call := range calls {
		rec.GH = append(rec.GH, metaCall{Dir: mark(call.Dir), Args: call.Args})
	}
	cache := p + metaCacheName
	if info, err := os.Stat(cache); err == nil && info.IsDir() {
		rec.Cache = metaStr("<folder>")
	} else if b, err := os.ReadFile(cache); err == nil {
		rec.Cache = metaStr(string(b))
	}
	return metaRun{rec: rec, err: err}
}

func metaLoad(t *testing.T) map[string]metaRecord {
	t.Helper()
	b, err := os.ReadFile(metaRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var recs map[string]metaRecord
	if err := json.Unmarshal(b, &recs); err != nil {
		t.Fatal(err)
	}
	if len(recs) != len(metaCases) {
		t.Fatalf("%s holds %d cases, want one for each of the %d in metaCases", metaRecordFile, len(recs), len(metaCases))
	}
	return recs
}

func metaKeep(s iface.Store) iface.Store { return metaStore{Store: s} }

// If Meta reads a story's kind, finished, asked or cache otherwise than bash's loop did over the same
// board, cache and gh answers, a case here goes red: its meta lines, the cache file it leaves, its
// warning lines or its gh calls (their folder and the jq filter's bytes) differ from the recording.
func TestMetaAsBash(t *testing.T) {
	recs := metaLoad(t)
	for _, c := range metaCases {
		t.Run(c.name, func(t *testing.T) {
			want, ok := recs[c.name]
			if !ok {
				t.Fatalf("%s has no case %s", metaRecordFile, c.name)
			}
			got := metaReplay(t, c, metaSetup{rows: want.Rows, wrap: metaKeep})
			if got.err != nil {
				t.Fatalf("Meta failed: %v", got.err)
			}
			metaCompare(t, got.rec, want)
		})
	}
}

func metaCompare(t *testing.T, got, want metaRecord) {
	t.Helper()
	metaCompareLines(t, got.Meta, want.Meta)
	if !metaSame(got.Cache, want.Cache) {
		t.Errorf("cache after the run:\n got %s\nwant %s", metaShow(got.Cache), metaShow(want.Cache))
	}
	if got.Stderr != want.Stderr {
		t.Errorf("stderr:\n got %q\nwant %q", got.Stderr, want.Stderr)
	}
	g, w := metaCallsText(got.GH), metaCallsText(want.GH)
	if g != w {
		t.Errorf("gh calls:\n got %s\nwant %s", g, w)
	}
}

// metaCompareLines names each meta line that differs, by its place.
func metaCompareLines(t *testing.T, got, want string) {
	t.Helper()
	g, w := strings.SplitAfter(got, "\n"), strings.SplitAfter(want, "\n")
	for i := 0; i < max(len(g), len(w)); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			t.Errorf("meta line %d:\n got %q\nwant %q", i+1, gl, wl)
		}
	}
}

func metaSame(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func metaShow(s *string) string {
	if s == nil {
		return "no file"
	}
	b, _ := json.Marshal(*s)
	return string(b)
}

// metaCallsText is the calls, one JSON line each, in the order gh ran them.
func metaCallsText(calls []metaCall) string {
	var lines []string
	for _, c := range calls {
		b, _ := json.Marshal(c)
		lines = append(lines, string(b))
	}
	return strings.Join(lines, "\n")
}

// If a cache write that fails stops the run, or says nothing, this goes red: the meta is still
// bash's, the cache is left as it was, and stderr names the file and the story.
func TestMetaWriteFails(t *testing.T) {
	recs := metaLoad(t)
	c := metaCases[0]
	got := metaReplay(t, c, metaSetup{rows: recs[c.name].Rows, wrap: func(s iface.Store) iface.Store { return metaStore{Store: s, failWrite: true} }})
	if got.err != nil {
		t.Fatalf("Meta failed on a cache write that failed: %v", got.err)
	}
	metaCompareLines(t, got.rec.Meta, recs[c.name].Meta)
	if !metaSame(got.rec.Cache, c.cache) {
		t.Errorf("cache after a failed write: got %s, want it as seeded", metaShow(got.rec.Cache))
	}
	line := "swarm: outcomes: cannot write " + metaRootMark + "/" + metaTestProject + metaCacheName + "; gone-done's PRs are read from gh again next run\n"
	if !strings.Contains(got.rec.Stderr, line) {
		t.Errorf("stderr %q has no line %q", got.rec.Stderr, line)
	}
}

// If a gh that is cut short, cannot start or is killed is read as an answer, this goes red: every
// story then has no PRs and asked empty, and nothing is cached.
func TestMetaGHEnds(t *testing.T) {
	recs := metaLoad(t)
	c := metaCases[0]
	for name, end := range map[string]iface.GhResult{
		"cut short": {Stdout: []byte(metaDone.out), Exit: -1, CutShort: true},
		"no start":  {Exit: -1, NoStart: errMetaFault},
		"killed":    {Stdout: []byte(metaDone.out), Exit: -1, Signal: 9},
	} {
		t.Run(name, func(t *testing.T) {
			got := metaReplay(t, c, metaSetup{rows: recs[c.name].Rows, wrap: metaKeep, end: &end})
			for _, l := range strings.Split(strings.TrimSuffix(got.rec.Meta, "\n"), "\n") {
				f := strings.Split(l, "\t")
				if f[0] == "gone-cached" {
					continue // read from the cache, with no gh call
				}
				if f[3] != "" || f[5] != "" {
					t.Errorf("gh %s: %q has PRs %q and asked %q, want both empty", name, f[0], f[3], f[5])
				}
			}
			if !metaSame(got.rec.Cache, c.cache) {
				t.Errorf("gh %s: cache %s, want it as seeded", name, metaShow(got.rec.Cache))
			}
		})
	}
}

// If a board story whose kind cannot be read is passed over, this goes red: bash's set -e stopped
// the loop there, so Meta fails.
func TestMetaKindReadFails(t *testing.T) {
	recs := metaLoad(t)
	c := metaCases[0]
	got := metaReplay(t, c, metaSetup{rows: recs[c.name].Rows, wrap: func(s iface.Store) iface.Store {
		return metaFailRead{Store: s, suffix: "/docs/stories/on-board.md"}
	}})
	if !errors.Is(got.err, errMetaFault) {
		t.Errorf("Meta's error is %v, want the read's", got.err)
	}
}

// metaFailRead fails the read of the one path ending suffix.
type metaFailRead struct {
	iface.Store
	suffix string
}

func (s metaFailRead) ReadFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, s.suffix) {
		return nil, errMetaFault
	}
	return s.Store.ReadFile(path)
}

// metaKeepCase has one story of each kind the cache keeps or reads again. Each slug's want in
// metaKeepWant is how many gh pr list --head calls a second Meta over the same rows makes for it.
var metaKeepCase = metaCase{
	name: "keeps",
	builds: []string{
		"2026-10-01 code gone-none", "2026-10-01 code no-text", "2026-10-01 code blocked-none", "2026-10-01 code blocked-state",
		"2026-10-01 code gone-done", "2026-10-01 code ready-none", "2026-10-01 code gone-open", "2026-10-01 code gone-pending",
		"2026-10-01 code gh-fails",
	},
	board: map[string]string{
		"blocked-none":  metaTestStory("kind: code", "status: blocked"),
		"blocked-state": metaTestStory("kind: code", "status: ready"),
		"ready-none":    metaTestStory("kind: code", "status: ready"),
	},
	// swarm.sh writes a story's status to its state file, which fm reads before the front matter.
	state: map[string]string{"blocked-state": "status: blocked\n"},
	gone: map[string]string{
		"gone-none":    metaTestStory("kind: code"),
		"gone-done":    metaTestStory("kind: code"),
		"gone-open":    metaTestStory("kind: code"),
		"gone-pending": metaTestStory("kind: code"),
		"gh-fails":     metaTestStory("kind: code"),
	},
	gh: map[string]metaAnswer{
		"gone-none": {}, "no-text": {}, "blocked-none": {}, "blocked-state": {}, "ready-none": {},
		"gone-done":    {out: metaPR("1", "MERGED", "0") + "\n" + metaPR("2", "CLOSED", "0") + "\n"},
		"gone-open":    {out: metaPR("3", "CLOSED", "0") + "\n" + metaPR("4", metaOpen, "0") + "\n"},
		"gone-pending": {out: metaPR("5", "MERGED", "1") + "\n"},
		"gh-fails":     {out: "partial\n", exit: 1},
	},
}

var metaKeepWant = map[string]int{
	"gone-none": 0, "no-text": 0, "blocked-none": 0, "blocked-state": 0, "gone-done": 0,
	"ready-none": 1, "gone-open": 1, "gone-pending": 1, "gh-fails": 1,
}

// metaKeepRows is the outcomes rows of c's builds, `<day> <slug>`, plus extra.
func metaKeepRows(c metaCase, extra ...string) string {
	var rows strings.Builder
	for _, b := range append(slices.Clone(c.builds), extra...) {
		f := strings.Fields(b)
		rows.WriteString(f[0] + "\t" + f[2] + "\n")
	}
	return rows.String()
}

// metaKeepRun is one Meta over the project at p, laid out from c under root: its meta and its
// pr list --head calls by slug.
func metaKeepRun(t *testing.T, c metaCase, p, root, rows string, fresh bool) (string, map[string]int) {
	t.Helper()
	return metaKeepRunIn(t, c, metaKeepAt{p: p, root: root, rows: rows}, func(in *MetaIn) { in.Fresh = fresh })
}

// metaKeepAt is where a keep test's Meta runs: the project, the root it is laid out under, and the rows.
type metaKeepAt struct {
	p, root, rows string
}

// metaKeepRunIn is metaKeepRun with the cache on, Fresh off and set making any other change to Meta's
// input.
func metaKeepRunIn(t *testing.T, c metaCase, at metaKeepAt, set func(*MetaIn)) (string, map[string]int) {
	t.Helper()
	var calls []metaCall
	var stderr bytes.Buffer
	in := MetaIn{
		Store: store.Files{}, Board: at.p + "/docs", ProjectDir: at.p, ReposDir: at.root,
		Text: func(slug string) ([]byte, bool, bool) {
			if text, ok := c.board[slug]; ok {
				return []byte(text), true, false
			}
			text, ok := c.gone[slug]
			return []byte(text), ok, false
		},
		Host:   func(dir string) iface.CodeHost { return metaHost{t: t, dir: dir, calls: &calls, c: c} },
		Cache:  true,
		Stderr: &stderr,
	}
	set(&in)
	meta, err := Meta(at.rows, in)
	if err != nil || stderr.Len() > 0 {
		t.Fatalf("Meta: %v, stderr %q", err, stderr.String())
	}
	n := map[string]int{}
	for _, call := range calls {
		for i, a := range call.Args {
			if a == "--head" && i+1 < len(call.Args) {
				n[strings.TrimPrefix(call.Args[i+1], "story/")]++
			}
		}
	}
	return meta, n
}

// metaKeepSetup lays metaKeepCase out and runs Meta over it once from an empty cache, so the second
// run each test makes reads what the first kept. It gives the project, the root and the first meta.
func metaKeepSetup(t *testing.T) (p, root, meta string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p = metaBuild(t, metaKeepCase, metaLayout{root: root})
	meta, _ = metaKeepRun(t, metaKeepCase, p, root, metaKeepRows(metaKeepCase), false)
	return p, root, meta
}

// If a story whose PRs can no longer change is read from gh again, or one whose PRs can is read from
// the cache, this goes red: a second Meta over the same rows asks gh only for the ready story, the
// story with an OPEN PR, the one with a check pending and the one whose gh failed. It also goes red
// if a kept line answers otherwise than gh did, asked included: a kept story with no text has asked
// empty, as its gh answer gave it, and one whose gh failed has it empty too.
func TestMetaKeeps(t *testing.T) {
	p, root, first := metaKeepSetup(t)
	second, calls := metaKeepRun(t, metaKeepCase, p, root, metaKeepRows(metaKeepCase), false)
	for slug, want := range metaKeepWant {
		if calls[slug] != want {
			t.Errorf("second run: %d pr list --head calls for %s, want %d", calls[slug], slug, want)
		}
	}
	metaCompareLines(t, second, first)
	for _, l := range strings.Split(strings.TrimSuffix(second, "\n"), "\n") {
		f := strings.Split(l, "\t")
		want := metaAsked
		if f[0] == "no-text" || f[0] == "gh-fails" { // no text; a gh that failed
			want = ""
		}
		if f[5] != want {
			t.Errorf("second run: %s has asked %q, want %q", f[0], f[5], want)
		}
	}
}

// If a kept line is read after the story's newest build changed, this goes red: a new builder row for
// a kept story makes its key new, so the second run asks gh for it again.
func TestMetaKeepsNewBuild(t *testing.T) {
	p, root, _ := metaKeepSetup(t)
	_, calls := metaKeepRun(t, metaKeepCase, p, root, metaKeepRows(metaKeepCase, "2026-10-02 code gone-done"), false)
	if calls["gone-done"] != 1 {
		t.Errorf("after a new build: %d pr list --head calls for gone-done, want 1", calls["gone-done"])
	}
}

// If flow --no-cache (Fresh) reads a kept line, or does not write what gh answers over it, this goes
// red: the call is made for every story, and a line made stale by hand is rewritten with gh's answer.
func TestMetaKeepsFresh(t *testing.T) {
	p, root, first := metaKeepSetup(t)
	cache := p + metaCacheName
	b, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	kept := string(b)
	stale := strings.Replace(kept, "gone-done\t2026-10-01/1\thttps://", "gone-done\t2026-10-01/1\tstale https://", 1)
	if stale == kept {
		t.Fatalf("the cache %q has no gone-done line to make stale", kept)
	}
	metaWriteFile(t, cache, stale)
	second, calls := metaKeepRun(t, metaKeepCase, p, root, metaKeepRows(metaKeepCase), true)
	for slug := range metaKeepWant {
		if calls[slug] != 1 {
			t.Errorf("with Fresh: %d pr list --head calls for %s, want 1", calls[slug], slug)
		}
	}
	metaCompareLines(t, second, first)
	if b, err = os.ReadFile(cache); err != nil || !strings.Contains(string(b), "gone-done\t2026-10-01/1\thttps://") || strings.Contains(string(b), "stale") {
		t.Errorf("with Fresh: cache %q (%v), want gone-done's line rewritten from gh", b, err)
	}
}

// metaMergedPR is one line of gh's answer with the merged columns after the pending count: the merge
// commit's oid and the commits' headlines.
func metaMergedPR(n, state, oid, heads string) string {
	return metaPR(n, state, "0") + "\t" + oid + "\t" + heads
}

// metaMergedHeads is a headline list holding backslashes: two before a t and an n, as gh's @tsv gives
// one backslash of a headline, and one before a t. A cache that does not escape them gives back one
// backslash for two, or a tab.
const metaMergedHeads = `fix C:\\temp\\new` + "\x01" + `second \to`

// metaMergedCase has one story with two MERGED PRs around a CLOSED one, one whose only PR is CLOSED,
// and one whose headlines hold backslashes. All are off the board and settled, so the cache keeps them.
var metaMergedCase = metaCase{
	name:   "merged",
	builds: []string{"2026-10-01 code two-merged", "2026-10-01 code none-merged", "2026-10-01 code backslash"},
	gone: map[string]string{
		"two-merged":  metaTestStory("kind: code"),
		"none-merged": metaTestStory("kind: code"),
		"backslash":   metaTestStory("kind: code"),
	},
	gh: map[string]metaAnswer{
		"two-merged": {out: metaMergedPR("1", "MERGED", "aaa", "first\x01second") + "\n" +
			metaMergedPR("2", "CLOSED", "", "closed") + "\n" + metaMergedPR("3", "MERGED", "ccc", "third") + "\n"},
		"none-merged": {out: metaMergedPR("4", "CLOSED", "", "closed") + "\n"},
		"backslash":   {out: metaMergedPR("5", "MERGED", "eee", metaMergedHeads) + "\n"},
	},
}

// metaMergedWant is the merged lines each story of metaMergedCase hands to Merged.
var metaMergedWant = map[string]string{
	"two-merged": "https://github.com/o/r/pull/1\t2026-10-02T10:00:00Z\taaa\tfirst\x01second\n" +
		"https://github.com/o/r/pull/3\t2026-10-02T10:00:00Z\tccc\tthird",
	"none-merged": "",
	"backslash":   "https://github.com/o/r/pull/5\t2026-10-02T10:00:00Z\teee\t" + metaMergedHeads,
}

// metaMergedRun is one Meta over metaMergedCase at at, with Merged set when tell is true: its meta,
// its pr list --head calls by slug, and the lines each story handed to Merged, one entry per call.
func metaMergedRun(t *testing.T, at metaKeepAt, tell bool) (string, map[string]int, map[string][]string) {
	t.Helper()
	got := map[string][]string{}
	meta, calls := metaKeepRunIn(t, metaMergedCase, at, func(in *MetaIn) {
		if tell {
			in.Merged = func(slug, lines string) { got[slug] = append(got[slug], lines) }
		}
	})
	return meta, calls, got
}

// metaMergedCheck fails unless each story of metaMergedCase handed Merged its want lines once.
func metaMergedCheck(t *testing.T, run string, got map[string][]string) {
	t.Helper()
	for slug, want := range metaMergedWant {
		if len(got[slug]) != 1 || got[slug][0] != want {
			t.Errorf("%s: Merged got %q for %s, want once %q", run, got[slug], slug, want)
		}
	}
	if len(got) != len(metaMergedWant) {
		t.Errorf("%s: Merged got %d stories, want %d", run, len(got), len(metaMergedWant))
	}
}

// metaMergedSetup lays metaMergedCase out under a new root and gives where Meta runs over it.
func metaMergedSetup(t *testing.T) metaKeepAt {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return metaKeepAt{p: metaBuild(t, metaMergedCase, metaLayout{root: root}), root: root, rows: metaKeepRows(metaMergedCase)}
}

// metaMergedLines is the cache's lines at p by slug.
func metaMergedLines(t *testing.T, p string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(p + metaCacheName)
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, l := range metaRecords(b) {
		lines[strings.SplitN(l, "\t", 2)[0]] = l
	}
	return lines
}

// If outcomes' PR list stops handing on what dataset needs, or the new columns change outcomes' own
// meta lines, this goes red: Merged gets, for each story, its MERGED PRs' URL, mergedAt, oid and
// headlines in gh's order, the CLOSED one left out, and "" for a story with no merged PR. The meta
// lines are the ones the same answers give without the new columns.
func TestMetaMerged(t *testing.T) {
	at := metaMergedSetup(t)
	meta, _, got := metaMergedRun(t, at, true)
	metaMergedCheck(t, "from gh", got)

	plain := metaMergedCase
	plain.gh = map[string]metaAnswer{}
	for slug, a := range metaMergedCase.gh {
		var lines []string
		for _, l := range strings.Split(strings.TrimSuffix(a.out, "\n"), "\n") {
			lines = append(lines, metaCut(l, metaPendingField))
		}
		plain.gh[slug] = metaAnswer{out: strings.Join(lines, "\n") + "\n"}
	}
	before := metaMergedSetup(t)
	want, _ := metaKeepRun(t, plain, before.p, before.root, before.rows, false)
	metaCompareLines(t, meta, want)
}

// If the cache drops a story's merged lines, or does not escape them, this goes red: a second Meta
// with Merged set asks gh for no story and hands on the same lines, a backslash before a t or an n
// included. Each kept line is one record of four fields, the fourth empty for a story with no merged PR.
func TestMetaMergedCached(t *testing.T) {
	at := metaMergedSetup(t)
	first, _, _ := metaMergedRun(t, at, true)
	second, calls, got := metaMergedRun(t, at, true)
	for slug, n := range calls {
		t.Errorf("second run: %d pr list --head calls for %s, want none", n, slug)
	}
	metaMergedCheck(t, "from the cache", got)
	metaCompareLines(t, second, first)
	lines := metaMergedLines(t, at.p)
	for slug := range metaMergedWant {
		if n := strings.Count(lines[slug], "\t"); n != metaCacheMergedField-1 {
			t.Errorf("cache line %q has %d tabs, want %d", lines[slug], n, metaCacheMergedField-1)
		}
	}
	if l := lines["none-merged"]; !strings.HasSuffix(l, "\t") {
		t.Errorf("cache line %q, want its merged field empty", l)
	}
}

// If a cache line written before the merged field is read again when nothing needs its merged lines,
// or handed on as none when something does, this goes red. With Merged nil, a three-field line is
// taken and gh is not asked. With Merged set, gh is asked once for each story and its line is
// rewritten with four fields.
func TestMetaMergedOldLine(t *testing.T) {
	at := metaMergedSetup(t)
	first, _, _ := metaMergedRun(t, at, false)
	var old strings.Builder
	for _, l := range metaMergedLines(t, at.p) {
		old.WriteString(metaCut(l, metaCachePRsField) + "\n")
	}
	metaWriteFile(t, at.p+metaCacheName, old.String())

	meta, calls, _ := metaMergedRun(t, at, false)
	for slug, n := range calls {
		t.Errorf("Merged nil: %d pr list --head calls for %s, want none", n, slug)
	}
	metaCompareLines(t, meta, first)

	meta, calls, got := metaMergedRun(t, at, true)
	for slug := range metaMergedWant {
		if calls[slug] != 1 {
			t.Errorf("Merged set: %d pr list --head calls for %s, want 1", calls[slug], slug)
		}
	}
	metaMergedCheck(t, "over a three-field line", got)
	metaCompareLines(t, meta, first)
	for slug, l := range metaMergedLines(t, at.p) {
		if n := strings.Count(l, "\t"); n != metaCacheMergedField-1 {
			t.Errorf("after the read: %s's cache line %q has %d tabs, want %d", slug, l, n, metaCacheMergedField-1)
		}
	}
}
