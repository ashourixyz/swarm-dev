package merge

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// The PR the cases merge, and the pane they merge from.
const (
	callerTestURL = "https://github.com/o/r/pull/7"
	callerTestMe  = "w1:p2"
)

// callerTestList is herdr's agent list with a nameless agent in w1:p1 before name in pane.
func callerTestList(name, pane string) string {
	return `{"result":{"agents":[{"name":null,"pane_id":"w1:p1"},{"name":"` + name + `","pane_id":"` + pane + `"}]}}`
}

// callerTestStore is the real store, which logs "state" in log at the first call CallerWhy makes to it.
type callerTestStore struct {
	store.Files
	log     *[]string
	touched bool
}

func (s *callerTestStore) mark() {
	if !s.touched {
		s.touched = true
		*s.log = append(*s.log, "state")
	}
}

func (s *callerTestStore) Stat(path string) (fs.FileInfo, error) { s.mark(); return s.Files.Stat(path) }

func (s *callerTestStore) ReadDir(path string) ([]fs.DirEntry, error) {
	s.mark()
	return s.Files.ReadDir(path)
}

func (s *callerTestStore) IsFile(path string) bool { s.mark(); return s.Files.IsFile(path) }

func (s *callerTestStore) ReadFile(path string) ([]byte, error) {
	s.mark()
	return s.Files.ReadFile(path)
}

// callerTestWrite makes path hold body at mode.
func callerTestWrite(t *testing.T, path, body string, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// callerTestState makes dir, the state dir, as kind says, as rec.sh's state() makes it: "missing"
// makes none, "noread" (0300) and "nosearch" (0600) make an empty dir bash's -r or -x fails, "record",
// "tmp" and "seen" hold an unreadable tab record, .tmp file or watch-seen, "skipped" an unreadable dot
// file and dir and a dangling symlink, and "" a builder's tab record. A kind that needs a mode root
// reads through skips the case under root.
func callerTestState(t *testing.T, dir, kind string) {
	t.Helper()
	if kind != "missing" && kind != "" && os.Geteuid() == 0 {
		t.Skip("root reads through every mode")
	}
	if kind == "missing" {
		return
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755); _ = os.Chmod(dir+"/sub", 0o755) })
	record := callerTestMe + " story-x\n"
	switch kind {
	case "noread", "nosearch":
		mode := map[string]fs.FileMode{"noread": 0o300, "nosearch": 0o600}[kind]
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
	case "record":
		callerTestWrite(t, dir+"/port-x", record, 0)
	case "tmp":
		callerTestWrite(t, dir+"/port-x", record, 0o644)
		callerTestWrite(t, dir+"/port-x.tmp", "", 0)
	case "seen":
		callerTestWrite(t, dir+"/brief-codex-x.md", "", 0o644)
		callerTestWrite(t, dir+"/watch-seen", "", 0)
	case "skipped":
		callerTestWrite(t, dir+"/.hidden", "", 0)
		if err := os.Mkdir(dir+"/sub", 0); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(dir+"/gone", dir+"/dangling"); err != nil {
			t.Fatal(err)
		}
	default:
		callerTestWrite(t, dir+"/port-x", record, 0o644)
	}
}

// callerCase is one run of CallerWhy from pane callerTestMe, which by default is this project's and a
// builder's, under merge = agent with no flag. want and reads are what rec.sh printed for the case of
// the same name from bin/lib/merge.sh's merge_caller (the PR has the script and its run), with
// {state} for the state dir. reads has "state" where the Go reads the state dir, which bash's tests
// do between the pane id and the agent list.
type callerCase struct {
	name        string
	state       string   // the state dir callerTestState makes
	outside     bool     // no HERDR_ENV
	noPane      bool     // no HERDR_PANE_ID
	merge       string   // the merge setting; "" is agent
	flag        string   // merge's flag
	asked       bool     // merge was given --asked-file
	list        string   // herdr's agent list; "" is a builder's in the pane
	listFails   bool     // herdr's list fails
	own         []string // own_panes; nil is w1:p1 and the pane
	review      string   // review_pane's slug
	stories     []string // the PR's stories
	storiesFail bool     // the PR's stories cannot be read
	want        string
	reads       string
}

// callerOwnLine is the refusal of a pane this project started that may not merge.
const callerOwnLine = "pane w1:p2 is one this project started, and only a conductor with merge = agent, or review-<slug> for story <slug>'s PR, merges from one"

// If a check goes, moves or reads too early, the case that crosses it goes red: the own-pane check
// skipped refuses the lead's pane; the digits left on before the -done check pass conduct-x-done2;
// --board allowed passes it for a review pane; the PR's stories read before the review-pane check
// reads them for every own pane.
func TestCallerWhy(t *testing.T) {
	conductor := callerTestList("conduct-x", callerTestMe)
	unknown := ", so whose pane this is is unknown"
	cases := []callerCase{
		{name: "outside-herdr", outside: true, want: "", reads: ""},
		{name: "outside-herdr-no-pane", outside: true, noPane: true, want: "", reads: ""},
		{name: "no-pane-id", noPane: true, want: "inside herdr with no HERDR_PANE_ID, the pane running this is unknown", reads: ""},
		{name: "state-dir-unreadable", state: "noread", want: "cannot read {state}" + unknown, reads: "state"},
		{name: "state-dir-unsearchable", state: "nosearch", want: "cannot read {state}" + unknown, reads: "state"},
		{name: "record-unreadable", state: "record", want: "cannot read {state}/port-x" + unknown, reads: "state"},
		{name: "tmp-file-unreadable", state: "tmp", want: "cannot read {state}/port-x.tmp" + unknown, reads: "state"},
		{name: "watch-seen-unreadable", state: "seen", want: "cannot read {state}/watch-seen" + unknown, reads: "state"},
		{name: "dot-dir-and-dangling-skipped", state: "skipped", own: []string{"w1:p1"}, want: "", reads: "state agents own"},
		{name: "list-fails", listFails: true, want: "herdr cannot list its agents" + unknown, reads: "state agents"},
		{name: "state-dir-missing", state: "missing", own: []string{"w1:p1"}, want: "", reads: "state agents own"},
		{name: "not-started", own: []string{"w1:p1", "w1:p3"}, want: "", reads: "state agents own"},
		{name: "own-panes-read-fails", own: []string{}, want: "", reads: "state agents own"},
		{name: "conductor-agent", list: conductor, want: "", reads: "state agents own"},
		{name: "conductor-human", list: conductor, merge: "human", want: callerOwnLine, reads: "state agents own review"},
		{name: "conductor-no-agents-line", state: "missing", list: conductor, want: "", reads: "state agents own"},
		{name: "conductor-board", list: conductor, flag: "--board", want: "", reads: "state agents own"},
		{name: "conductor-release", list: conductor, flag: "--release", want: "", reads: "state agents own"},
		{name: "conductor-digits", list: callerTestList("conduct-x2", callerTestMe), want: "", reads: "state agents own"},
		{name: "conductor-retired-twice", list: callerTestList("conduct-x-done2", callerTestMe), want: callerOwnLine, reads: "state agents own review"},
		{name: "conductor-retired", list: callerTestList("conduct-x-done", callerTestMe), want: callerOwnLine, reads: "state agents own review"},
		{name: "conductor-in-another-pane", list: callerTestList("conduct-x", "w1:p3"), want: callerOwnLine, reads: "state agents own review"},
		{name: "list-does-not-parse", list: `{"result":{"agents":[{"name":"conduct-x","pane_id":"w1:p2"}`, want: callerOwnLine, reads: "state agents own review"},
		{name: "null-name-before-conductor", list: `{"result":{"agents":[{"name":null,"pane_id":"w1:p2"},{"name":"conduct-x","pane_id":"w1:p2"}]}}`,
			want: callerOwnLine, reads: "state agents own review"},
		{name: "null-name-after-conductor", list: `{"result":{"agents":[{"name":"conduct-x","pane_id":"w1:p2"},{"name":null,"pane_id":"w1:p2"}]}}`,
			want: "", reads: "state agents own"},
		{name: "no-name-before-conductor", list: `{"result":{"agents":[{"pane_id":"w1:p2"},{"name":"conduct-x","pane_id":"w1:p2"}]}}`,
			want: "", reads: "state agents own"},
		{name: "not-a-dict-before-conductor", list: `{"result":{"agents":[7,{"name":"conduct-x","pane_id":"w1:p2"}]}}`,
			want: callerOwnLine, reads: "state agents own review"},
		{name: "agents-a-dict", list: `{"result":{"agents":{"a":{"name":"conduct-x","pane_id":"w1:p2"}}}}`, want: callerOwnLine, reads: "state agents own review"},
		{name: "result-in-another-case", list: `{"Result":{"agents":[{"name":"conduct-x","pane_id":"w1:p2"}]}}`, want: callerOwnLine, reads: "state agents own review"},
		{name: "nan-beside-conductor", list: `{"result":{"agents":[{"name":"conduct-x","pane_id":"w1:p2"}]},"n":NaN}`, want: "", reads: "state agents own"},
		{name: "review-on-its-pr", review: "x", stories: []string{"y", "x"}, want: "", reads: "state agents own review stories"},
		{name: "review-off-its-pr", review: "x", stories: []string{"y"},
			want: "review-x merges only a PR on story x's prs: line, and " + callerTestURL + " is not on it", reads: "state agents own review stories"},
		{name: "review-pr-on-no-story", review: "x",
			want: "review-x merges only a PR on story x's prs: line, and " + callerTestURL + " is not on it", reads: "state agents own review stories"},
		{name: "review-board", review: "x", stories: []string{"x"}, flag: "--board",
			want: "review-x merges only story x's PR, never with --board", reads: "state agents own review"},
		{name: "review-release", review: "x", stories: []string{"x"}, flag: "--release",
			want: "review-x merges only story x's PR, never with --release", reads: "state agents own review"},
		{name: "review-stories-fail", review: "x", storiesFail: true,
			want: "a story on the board cannot be read, so whether " + callerTestURL + " is story x's is unknown", reads: "state agents own review stories"},
		{name: "review-human", review: "x", stories: []string{"x"}, merge: "human", want: "", reads: "state agents own review stories"},
		{name: "another-own-pane", want: callerOwnLine, reads: "state agents own review"},
		{name: "another-own-pane-human", merge: "human", want: callerOwnLine, reads: "state agents own review"},
		{name: "lead-from-lead", flag: LeadFlag, own: []string{"w1:p1"}, want: "", reads: "state agents own"},
		{name: "lead-from-conductor", flag: LeadFlag, list: conductor,
			want: "pane w1:p2 is one this project started, and --lead merges only from the lead's own pane", reads: "state agents own review"},
		{name: "lead-from-review", flag: LeadFlag, review: "x", stories: []string{"x"},
			want: "review-x merges only story x's PR, never with --lead", reads: "state agents own review"},
		{name: "lead-from-builder", flag: LeadFlag,
			want: "pane w1:p2 is one this project started, and --lead merges only from the lead's own pane", reads: "state agents own review"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { callerTestRun(t, c) })
	}
}

// If the conductor's check or the review pane's goes on without Asked, an agent merges on words it wrote
// itself: its asked row goes red. The rows with no --asked-file merge, as TestCallerWhy's do. merge_caller
// had no --asked-file, so these want what the Go says.
func TestCallerWhyAsked(t *testing.T) {
	conductor := callerTestList("conduct-x", callerTestMe)
	for _, c := range []callerCase{
		{name: "outside-herdr", asked: true, outside: true, want: "", reads: ""},
		{name: "not-started", asked: true, own: []string{"w1:p1"}, want: "", reads: "state agents own"},
		{name: "conductor", asked: true, list: conductor,
			want: "pane w1:p2 is a conductor's, and --asked-file merges only from the lead's own pane", reads: "state agents own"},
		{name: "conductor-human", asked: true, list: conductor, merge: "human", want: callerOwnLine, reads: "state agents own review"},
		{name: "conductor-not-asked", list: conductor, want: "", reads: "state agents own"},
		{name: "review-on-its-pr", asked: true, review: "x", stories: []string{"x"},
			want: "review-x merges only story x's PR, never with --asked-file", reads: "state agents own review"},
		{name: "review-on-its-pr-human", asked: true, review: "x", stories: []string{"x"}, merge: "human",
			want: "review-x merges only story x's PR, never with --asked-file", reads: "state agents own review"},
		{name: "review-not-asked", review: "x", stories: []string{"x"}, want: "", reads: "state agents own review stories"},
		{name: "builder", asked: true, want: callerOwnLine, reads: "state agents own review"},
	} {
		t.Run(c.name, func(t *testing.T) { callerTestRun(t, c) })
	}
}

// callerTestRun runs c and checks its answer and the reads it made.
func callerTestRun(t *testing.T, c callerCase) {
	dir := t.TempDir() + "/state"
	callerTestState(t, dir, c.state)
	in, list := callerTestIn(c, dir)
	var log []string
	reads := CallerReads{
		Store: &callerTestStore{log: &log},
		Agents: func() ([]byte, error) {
			log = append(log, "agents")
			if c.listFails {
				return nil, errors.New("herdr: exit 1")
			}
			return []byte(list), nil
		},
		OwnPanes: func() []string {
			log = append(log, "own")
			if c.own == nil {
				return []string{"w1:p1", callerTestMe}
			}
			return c.own
		},
		ReviewPane: func(agents []byte) string {
			log = append(log, "review")
			if string(agents) != list {
				t.Errorf("ReviewPane got %q, want herdr's list %q", agents, list)
			}
			return c.review
		},
		PRStories: func(url string) ([]string, error) {
			log = append(log, "stories")
			if url != callerTestURL {
				t.Errorf("PRStories got %q, want %q", url, callerTestURL)
			}
			if c.storiesFail {
				return nil, errors.New("exit 1")
			}
			return c.stories, nil
		},
	}
	want := strings.ReplaceAll(c.want, "{state}", dir)
	if got := CallerWhy(in, reads); got != want {
		t.Errorf("CallerWhy = %q, want %q", got, want)
	}
	if got := strings.Join(log, " "); got != c.reads {
		t.Errorf("reads = %q, want %q", got, c.reads)
	}
}

// callerTestIn is c's CallerIn with dir for the state dir, and herdr's agent list.
func callerTestIn(c callerCase, dir string) (CallerIn, string) {
	in := CallerIn{URL: callerTestURL, Flag: c.flag, Asked: c.asked, HerdrEnv: "1", PaneID: callerTestMe, Merge: c.merge, StateDir: dir}
	if c.outside {
		in.HerdrEnv = ""
	}
	if c.noPane {
		in.PaneID = ""
	}
	if in.Merge == "" {
		in.Merge = callerMergeAgent
	}
	list := c.list
	if list == "" {
		list = callerTestList("story-x", callerTestMe)
	}
	return in, list
}
