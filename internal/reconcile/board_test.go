package reconcile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// boardTestData holds the cases of record.sh and the rows the bash gave for them.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/reconcile/testdata/board/record.sh
const boardTestData = "testdata/board/"

// boardRig is one case's board and the fakes over it, which answer and log as record.sh's stubs do.
type boardRig struct {
	t        *testing.T
	root     string
	v        map[string]string
	limited  string // the read GitHub's rate limit refuses
	batch    string
	d        BoardDeps
	out, err strings.Builder
}

// newBoardRig is a rig with record.sh's defaults and the given <key>=<value> fields over them.
func newBoardRig(t *testing.T, fields ...string) *boardRig {
	t.Helper()
	r := &boardRig{t: t, root: t.TempDir(), v: map[string]string{"items": "s review 1", "prs": "1 MERGED",
		"upstream": "1", "behind": "0", "in_repo": "1", "pull": "ok", "restack": "0", "green": "0"}}
	for _, f := range fields {
		k, v, _ := strings.Cut(f, "=")
		r.v[k] = v
	}
	r.write("stories/README.md", "status: review\nprs: "+boardTestURL("1")+"\n")
	if err := os.MkdirAll(r.root+"/project/board/epics", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, item := range boardTestList(r.v["items"]) {
		w := strings.Fields(item)
		if !strings.HasPrefix(w[0], "epics/") {
			w[0] = "stories/" + w[0]
		}
		text := "status: " + w[1] + "\n"
		if len(w) > 2 {
			urls := make([]string, 0, len(w))
			for _, pr := range w[2:] {
				urls = append(urls, boardTestURL(pr))
			}
			text += "prs: " + strings.Join(urls, " ") + "\n"
		}
		r.write(w[0]+".md", text)
	}
	r.d = BoardDeps{
		FM:          frontmatter.Reader{Store: store.Files{}, Board: r.root + "/project/board", ProjectDir: r.root + "/project"},
		BoardInRepo: r.v["in_repo"] == "1",
		Batch: func() error {
			r.called("pr_batch")
			r.batch = "batchbatch"
			return r.limit("batch")
		},
		ClearBatch: func() { r.batch = "" },
		PRState:    r.prState, BranchMerged: r.branchMerged, KeptBuild: r.keptBuild, Combined: r.combined,
		BuilderState: func(slug string) string {
			r.called("builder_state " + slug)
			if st := r.look("builder", slug); st != "" {
				return st
			}
			return "none"
		},
		ClearBuild: func(slug, why, prs string) error { return r.act("clear_build", slug+"|"+why+"|"+prs) },
		MergedBuild: func(slug string) (bool, error) {
			return r.has("pane", slug), r.act("merged_build", slug)
		},
		Set: func(item string, pairs []frontmatter.Pair) error {
			what := buildSlug(item)
			for _, p := range pairs {
				what += "|" + p.Key + "|" + p.Value
			}
			return r.act("state_set", what)
		},
		Drop: func(item string) error { return r.act("state_drop", buildSlug(item)) },
		DeleteItem: func(item string) (string, error) {
			if err := r.act("delete_item", buildSlug(item)); err != nil {
				return "", err
			}
			return "deleted: " + item, nil
		},
		Event: func(slug, outcome string) { r.called("event reconcile " + slug + " " + outcome) },
		Restack: func(slug string, urls []string) int {
			r.called("restack " + slug + " " + strings.Join(urls, " "))
			return r.number("restack")
		},
		HasUpstream:    func() bool { r.called("has_upstream"); return r.v["upstream"] == "1" },
		BehindUpstream: func() bool { r.called("behind_upstream"); return r.v["behind"] == "1" },
		Pull:           r.pull,
		Tracked: func(item string) bool {
			r.called("tracked " + buildSlug(item))
			return !r.has("untracked", buildSlug(item))
		},
		GreenMains: func() int { r.called("green_mains"); return r.number("green") },
		DropGone:   func() error { return r.act("drop_gone", r.batch) },
		Out:        &r.out, Err: &r.err,
	}
	return r
}

// boardTestURL is the URL of a PR a case names by number; any other word is a URL as it is.
func boardTestURL(pr string) string {
	if _, err := strconv.Atoi(pr); err != nil {
		return pr
	}
	return "https://github.com/o/r/pull/" + pr
}

// boardTestList is a case's ;-separated list.
func boardTestList(v string) []string {
	return strings.FieldsFunc(v, func(c rune) bool { return c == ';' })
}

func (r *boardRig) write(item, text string) {
	r.t.Helper()
	p := filepath.Join(r.root, "project/board", item)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *boardRig) called(what string) { _, _ = fmt.Fprintln(&r.out, "> "+what) }

// look is the rest of the entry of the case's list key that starts with word, a PR by its URL.
func (r *boardRig) look(key, word string) string {
	for _, e := range boardTestList(r.v[key]) {
		if first, rest, _ := strings.Cut(e, " "); first == word || boardTestURL(first) == word {
			return rest
		}
	}
	return ""
}

func (r *boardRig) has(key, slug string) bool { return slices.Contains(boardTestList(r.v[key]), slug) }

func (r *boardRig) number(key string) int {
	n, err := strconv.Atoi(r.v[key])
	if err != nil {
		r.t.Fatal(err)
	}
	return n
}

// act logs the step's call, and is its die when the case has it die.
func (r *boardRig) act(step, what string) error {
	r.called(step + " " + what)
	if r.v["die"] == step {
		return errors.New(step + " died")
	}
	return nil
}

// limit is the rate-limit error of the read when the case has GitHub refuse it, wrapped as a caller may.
func (r *boardRig) limit(read string) error {
	if r.limited == read {
		return fmt.Errorf("%s: %w", read, &RateLimitError{Resets: "2026-12-13T14:05:00Z"})
	}
	return nil
}

func (r *boardRig) prState(url string) (string, error) {
	r.called("pr_state " + url)
	if err := r.limit("pr"); err != nil {
		return "", err
	}
	if st := r.look("prs", url); st != "" {
		return st, nil
	}
	return "", errors.New("unread")
}

func (r *boardRig) branchMerged(item string) (string, error) {
	slug := buildSlug(item)
	r.called("branch_merged " + slug)
	if err := r.limit("branch"); err != nil {
		return "", err
	}
	switch pr := r.look("branch", slug); pr {
	case "unread":
		return "", ErrBuildUnread
	case "":
		return "", nil
	default:
		return boardTestURL(pr), nil
	}
}

func (r *boardRig) keptBuild(item string) (string, error) {
	slug := buildSlug(item)
	r.called("kept_build " + slug)
	if err := r.limit("kept"); err != nil {
		return "", err
	}
	switch r.look("build", slug) {
	case "dirty":
		return "/wt/" + slug + " has uncommitted changes", nil
	case "unread":
		return "", ErrBuildUnread
	}
	return "", nil
}

func (r *boardRig) combined(url string) (Result, error) {
	r.called("combined " + url)
	if err := r.limit("combined"); err != nil {
		return Result{}, err
	}
	switch into := r.look("into", url); into {
	case "unread":
		return Result{Outcome: Unread}, nil
	case "":
		return Result{Outcome: None}, nil
	default:
		n, err := strconv.Atoi(into)
		if err != nil {
			r.t.Fatal(err)
		}
		return Result{Outcome: Into, Into: n}, nil
	}
}

func (r *boardRig) pull() error {
	r.called("pull")
	if r.v["pull"] != "ok" {
		return errors.New("cannot fetch; pull it by hand")
	}
	for _, slug := range boardTestList(r.v["gone"]) {
		if err := os.Remove(r.root + "/project/board/stories/" + slug + ".md"); err != nil {
			r.t.Fatal(err)
		}
	}
	for _, slug := range boardTestList(r.v["done"]) {
		r.write("stories/"+slug+".md", "status: done\n")
	}
	return nil
}

// run runs Board and gives it as record.sh wrote a row: the exit, stdout and stderr, with Board's error
// as the die its caller makes of it.
func (r *boardRig) run() string {
	status := "0"
	if err := Board(r.d); err != nil {
		status = "1"
		r.err.WriteString("swarm: " + err.Error() + "\n")
	}
	return status + "\t" + r.quote(r.out.String()) + "\t" + r.quote(r.err.String())
}

// quote is text Go-quoted without its quotes, the case's root written ROOT.
func (r *boardRig) quote(text string) string {
	q := strconv.Quote(strings.ReplaceAll(text, r.root, "ROOT"))
	return q[1 : len(q)-1]
}

// TestBoardRecorded runs Board over each case record.sh ran reconcile_board over, and wants the bash's
// exit, its lines, its calls in their order, and its stderr. The two branch-merged rows were edited since:
// bash read the state of the PR branch_merged gave too.
func TestBoardRecorded(t *testing.T) {
	cases, want := boardTestLines(t, "cases.tsv"), boardTestLines(t, "expected.tsv")
	if len(cases) == 0 || len(cases) != len(want) {
		t.Fatalf("cases.tsv has %d cases and expected.tsv %d rows", len(cases), len(want))
	}
	for i, line := range cases {
		f := strings.Split(line, "\t")
		t.Run(f[0], func(t *testing.T) {
			r := newBoardRig(t, f[1:]...)
			if got := f[0] + "\t" + r.run(); got != want[i] {
				t.Errorf("got  %s\nbash %s", got, want[i])
			}
		})
	}
}

func boardTestLines(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(boardTestData + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// TestBoardRateLimited holds a read GitHub's rate limit refused, the batch's, a PR's, a branch's, a kept
// build's and a closed PR's comments', to ending Board with the rate limit's line: nothing is said of the
// PR, and no later item is read, no merged one restacked and nothing pulled.
func TestBoardRateLimited(t *testing.T) {
	cases := []struct{ read, items, last string }{
		{"batch", "a review 1;b review 2", "pr_batch"},
		{"pr", "a review 1;b review 2", "pr_state https://github.com/o/r/pull/1"},
		{"branch", "a review;b review 2", "branch_merged a"},
		{"kept", "a ready 1;b review 2", "kept_build a"},
		{"combined", "a review 3;b review 2", "combined https://github.com/o/r/pull/3"},
	}
	for _, c := range cases {
		t.Run(c.read, func(t *testing.T) {
			r := newBoardRig(t, "items="+c.items, "behind=1", "prs=1 MERGED;3 CLOSED")
			r.limited = c.read
			err := Board(r.d)
			var limit *RateLimitError
			if !errors.As(err, &limit) || !strings.Contains(err.Error(), "the budget resets at 2026-12-13T14:05:00Z") {
				t.Errorf("Board = %v; want the rate-limit error and its reset time", err)
			}
			if out := r.out.String(); !strings.HasSuffix(out, "> "+c.last+"\n") || strings.Contains(out, "cannot read") || r.err.Len() > 0 {
				t.Errorf("Board went on after the refused read: stdout %q, stderr %q; want %q last", out, r.err.String(), "> "+c.last)
			}
		})
	}
}

// TestBoardUnreadableState holds an item whose board state cannot be read to ending Board, as bash's die in
// the status read does: the committed status could be stale.
func TestBoardUnreadableState(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	r := newBoardRig(t)
	state := r.root + "/project/.swarm/board-state/stories/s"
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("status: ready\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if err := Board(r.d); err == nil || !strings.Contains(err.Error(), "board state: cannot read "+state) {
		t.Errorf("Board = %v; want the unreadable state's die", err)
	}
	if got, want := r.out.String(), "> pr_batch\n"; got != want {
		t.Errorf("Board went on after the unreadable state: %q; want %q", got, want)
	}
}
