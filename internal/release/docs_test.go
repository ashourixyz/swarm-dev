package release

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// docsJSON holds the docs gate's cases, each want recorded under bash 3.2 from bin/lib/merge.sh: none
// is docs_none over each body, and cases is release_docs on tag.json's fixture, the refusal merge_fail
// was given or "" for a pass. boardPaths is board_paths' lines for the fixture's board at docs/.
const docsJSON = "testdata/docs.json"

type docsNoneCase struct {
	Body string `json:"body"`
	Want bool   `json:"want"`
}

type docsCase struct {
	Name        string `json:"name"`
	Repo        string `json:"repo"`
	PluginRepo  string `json:"plugin_repo"`
	PluginFails bool   `json:"plugin_fails,omitempty"`
	Body        string `json:"body"`
	Base        string `json:"base"`
	Version     string `json:"version"`
	// Tag is the tag's fixture commit, a SHA no object has, or "" for none given; Commit is the
	// fixture commit RELEASE_BASE is.
	Tag    string `json:"tag"`
	Commit string `json:"commit"`
	// Board is the board in the repo, at docs/: release_docs is given boardPaths.
	Board bool    `json:"board,omitempty"`
	Want  *string `json:"want"`
}

type docsData struct {
	BoardPaths []string       `json:"board_paths"`
	None       []docsNoneCase `json:"none"`
	Cases      []docsCase     `json:"cases"`
}

// docsRead reads docsJSON, failing the test when a list is empty or a case has no recorded want.
func docsRead(t *testing.T) docsData {
	t.Helper()
	b, err := os.ReadFile(docsJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d docsData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", docsJSON, err)
	}
	if len(d.BoardPaths) == 0 || len(d.None) == 0 || len(d.Cases) == 0 {
		t.Fatalf("%s has %d board paths, %d bodies and %d cases; want some of each", docsJSON, len(d.BoardPaths), len(d.None), len(d.Cases))
	}
	for _, c := range d.Cases {
		if c.Want == nil {
			t.Fatalf("%s: case %q has no recorded want", docsJSON, c.Name)
		}
	}
	return d
}

// docsReads is the Reads the docs gate takes: PluginRepo answers repo, or fails. The gate calls no
// other read.
type docsReads struct {
	nonfixRulesReads
}

func (r docsReads) FMText(string, string) string { panic("the docs gate reads no front matter") }

func (r docsReads) Touches(string) ([]TouchesFile, error) { panic("the docs gate reads no touches") }

// TestDocsNone runs docsNone over every recorded body, each answer as bash's docs_none gave it: each
// bullet and dash form, a reason of one byte, of two and of one two-byte character, trailing blanks,
// a placeholder, a CR at a line's end, a fence opened and closed, a > quote, and the near misses. It
// goes red when a fenced line counts, the CR stays, or the reason is counted in runes.
func TestDocsNone(t *testing.T) {
	for _, c := range docsRead(t).None {
		if got := docsNone(c.Body); got != c.Want {
			t.Errorf("docsNone(%q) = %v, want %v", c.Body, got, c.Want)
		}
	}
}

// TestDocs runs Docs over every recorded case on tag.json's fixture, each refusal as bash's
// release_docs gave it: code with a doc and without, no code, commands/x.md and commands/sub/x.md
// alone (both pass), commands/ beside hooks/ and a quoted non-ASCII commands/ name (both refuse), the
// Go tree in the own repo, an upper-case owner, a foreign repo and PluginRepo failing, the board's
// paths excluded or not, a diff git fails, a Docs: none line, and no tag given (Tag read, its whys
// with the docs hint). It goes red when the Go tree counts in a foreign repo, a failed PluginRepo
// reads as foreign, the board's paths count as docs, or the commands rule stops at a slash. Origin is
// read only when no tag is given and no Docs: none line passes, and every git call runs in the
// project within gitBound. The cut subtest checks the docs diff cut at gitBound refuses, as bash's
// failed diff does.
func TestDocs(t *testing.T) {
	tagSetup(t)
	data := docsRead(t)
	fx := tagFixtureFor(t, tagRead(t).Commits)
	sha := func(name string) string {
		if s, ok := fx.proj.shas[name]; ok || name == "" {
			return s
		}
		return name
	}
	for _, c := range data.Cases {
		var calls []iface.GitCall
		d := Deps{Repo: tagCallRepo{calls: &calls}, ProjectDir: fx.proj.dir,
			Reads: docsReads{nonfixRulesReads{pluginRepo: c.PluginRepo, pluginFails: c.PluginFails}}}
		in := DocsInput{Repo: c.Repo, Body: c.Body, Base: c.Base, Commit: sha(c.Commit), Version: c.Version, Tag: sha(c.Tag)}
		if c.Board {
			in.BoardPaths = data.BoardPaths
		}
		got := ""
		if err := d.Docs(in); err != nil {
			got = err.Error()
		}
		if got != *c.Want {
			t.Errorf("case %s: got %q, want %q", c.Name, got, *c.Want)
		}
		read := slices.ContainsFunc(calls, func(g iface.GitCall) bool { return slices.Contains(g.Args, "ls-remote") })
		if wantRead := c.Tag == "" && !docsNone(c.Body); read != wantRead {
			t.Errorf("case %s: origin read %v, want %v", c.Name, read, wantRead)
		}
		tagCheckCalls(t, c.Name, fx.proj.dir, calls)
	}
	t.Run("cut", func(t *testing.T) {
		var calls []iface.GitCall
		cut := func(a []string) bool { return slices.Contains(a, "README.md") }
		d := Deps{Repo: tagCallRepo{cut: cut, calls: &calls}, ProjectDir: fx.proj.dir, Reads: docsReads{nonfixRulesReads{pluginRepo: "o/r"}}}
		err := d.Docs(DocsInput{Repo: "x/y", Base: "main", Commit: fx.proj.shas["bindoc"], Version: "1.0.0", Tag: fx.proj.shas["init"]})
		if want := "--release: git cannot diff v1.0.0 with origin/main"; err == nil || err.Error() != want {
			t.Errorf("docs diff cut: got %v, want %q", err, want)
		}
	})
}
