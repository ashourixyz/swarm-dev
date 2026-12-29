package boardstate

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The fixtures: testdata/story/cases.json, the project they read and held.tsv, what the stub prs_held
// gives for each word (its why, "" for a PR that does not wait; a word it does not list ends its lines).
const (
	storyTestdata   = "testdata/story"
	storyCasesFile  = storyTestdata + "/cases.json"
	storyHeldFile   = storyTestdata + "/held.tsv"
	storyFixtureDir = storyTestdata + "/project"
	// storyFixtureSwarm is the fixture's .swarm folder, named so that .gitignore's .swarm/ keeps it.
	storyFixtureSwarm = "swarm"
)

// The bash functions the cases name.
const (
	storyFnEscalated  = "is_escalated"
	storyFnResetAt    = "reset_at"
	storyFnImpossible = "impossible_block"
	storyFnLastEvent  = "last_event"
	storyFnPRs        = "story_prs"
	storyFnCostsTag   = "costs_tag"
)

// storyCase is one case of cases.json: the bash function, the slug it reads, what bash gives as $( )
// hands it back ("true" or "false" for a test's exit status), and why the case is there.
type storyCase struct {
	Fn   string `json:"fn"`
	Arg  string `json:"arg"`
	Want string `json:"want"`
	Why  string `json:"why"`
}

// storyCases reads cases.json.
func storyCases(t *testing.T) []storyCase {
	t.Helper()
	data, err := os.ReadFile(storyCasesFile)
	if err != nil {
		t.Fatal(err)
	}
	var cases []storyCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("%s: %v", storyCasesFile, err)
	}
	return cases
}

// storyFixture copies the fixture project to a temp folder, its swarm/ as .swarm/, and returns the
// folder: PROJECT_DIR, with BOARD its board/.
func storyFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir(storyFixtureDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(storyFixtureDir, p)
		if err != nil {
			return err
		}
		if first, rest, ok := strings.Cut(filepath.ToSlash(rel), "/"); ok && first == storyFixtureSwarm {
			rel = filepath.Join(".swarm", rest)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// storyHeld is the stub prs_held over held.tsv, as the bash run that gave cases.json its wants read it.
func storyHeld(t *testing.T) PRsHeld {
	t.Helper()
	data, err := os.ReadFile(storyHeldFile)
	if err != nil {
		t.Fatal(err)
	}
	why := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		word, w, _ := strings.Cut(line, "\t")
		why[word] = w
	}
	return func(urls []string) ([]string, error) {
		var lines []string
		for _, u := range urls {
			w, ok := why[u]
			if !ok {
				break
			}
			lines = append(lines, w)
		}
		return lines, nil
	}
}

// storyReader is the front-matter reader over the fixture project at dir.
func storyReader(dir string) frontmatter.Reader {
	return frontmatter.Reader{Store: store.Files{}, Board: dir + "/board", ProjectDir: dir}
}

// storyArg is what c's function takes: the story file, or the slug for the events.tsv reads.
func storyArg(dir string, c storyCase) string {
	if c.Fn == storyFnResetAt || c.Fn == storyFnLastEvent {
		return c.Arg
	}
	return dir + "/board/stories/" + c.Arg + ".md"
}

// storyGo is c's answer from the Go, in the form cases.json records bash's.
func storyGo(t *testing.T, dir string, c storyCase, held PRsHeld) (string, error) {
	t.Helper()
	r, arg, events := storyReader(dir), storyArg(dir, c), dir+"/.swarm/events.tsv"
	switch c.Fn {
	case storyFnEscalated:
		ok, err := IsEscalated(r, arg)
		return strconv.FormatBool(ok), err
	case storyFnResetAt:
		return ResetAt(store.Files{}, events, arg)
	case storyFnImpossible:
		ok, err := ImpossibleBlock(store.Files{}, dir, arg)
		return strconv.FormatBool(ok), err
	case storyFnLastEvent:
		return LastEvent(store.Files{}, events, arg)
	case storyFnPRs:
		prs, err := StoryPRs(r, arg)
		return strings.Join(prs, " "), err
	case storyFnCostsTag:
		return CostsTag(r, arg, held)
	}
	t.Fatalf("%s names no function this test knows: %q", storyCasesFile, c.Fn)
	return "", nil
}

// TestStoryReads: each Go read gives what bash gave for each case in cases.json, with no error. If a
// read's rule changes on the Go side (LastEvent takes the first row, IsEscalated ignores kind), a case
// goes red. Every function has a case.
func TestStoryReads(t *testing.T) {
	dir, held := storyFixture(t), storyHeld(t)
	var seen []string
	for _, c := range storyCases(t) {
		got, err := storyGo(t, dir, c, held)
		if err != nil {
			t.Errorf("%s %s (%s): %v", c.Fn, c.Arg, c.Why, err)
		}
		if got != c.Want {
			t.Errorf("%s %s (%s): got %q, want %q", c.Fn, c.Arg, c.Why, got, c.Want)
		}
		seen = append(seen, c.Fn)
	}
	for _, fn := range []string{storyFnEscalated, storyFnResetAt, storyFnImpossible, storyFnLastEvent, storyFnPRs, storyFnCostsTag} {
		if !slices.Contains(seen, fn) {
			t.Errorf("%s has no case for %s", storyCasesFile, fn)
		}
	}
}

// TestStoryReadErrors: a log that is not there reads as none, with no error, and one that cannot be
// read (a folder) reads as none too, as in bash, but returns its error. If someone drops the error,
// the wiring could not tell a broken log from an empty one.
func TestStoryReadErrors(t *testing.T) {
	dir := t.TempDir()
	missing, folder := dir+"/missing.tsv", dir+"/folder.tsv"
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := ResetAt(store.Files{}, missing, "x"); got != "" || err != nil {
		t.Errorf("ResetAt on no log: %q, %v; want \"\", nil", got, err)
	}
	if got, err := LastEvent(store.Files{}, missing, "x"); got != "" || err != nil {
		t.Errorf("LastEvent on no log: %q, %v; want \"\", nil", got, err)
	}
	if got, err := ResetAt(store.Files{}, folder, "x"); got != "" || err == nil {
		t.Errorf("ResetAt on a folder: %q, %v; want \"\" and an error", got, err)
	}
	if got, err := LastEvent(store.Files{}, folder, "x"); got != "" || err == nil {
		t.Errorf("LastEvent on a folder: %q, %v; want \"\" and an error", got, err)
	}
	if err := os.MkdirAll(dir+"/.swarm/escalated/x", 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := ImpossibleBlock(store.Files{}, dir, dir+"/board/stories/x.md"); got || err == nil {
		t.Errorf("ImpossibleBlock on a folder: %v, %v; want false and an error", got, err)
	}
}

// TestStoryCostsTagHeldError: when prs_held fails after a line for the first PR only, the second PR,
// with no line, counts as one that waits, and the error comes back beside the tag. If someone reads
// a failed prs_held as no PR waiting, a PR that costs money shows no tag.
func TestStoryCostsTagHeldError(t *testing.T) {
	dir := storyFixture(t)
	failed := errors.New("prs_held failed")
	var asked []string
	held := func(urls []string) ([]string, error) {
		asked = urls
		return []string{""}, failed
	}
	got, err := CostsTag(storyReader(dir), dir+"/board/stories/costs-mixed.md", held)
	if got != CostsMoneyTag || !errors.Is(err, failed) {
		t.Errorf("CostsTag with a failed prs_held: %q, %v; want %q and its error", got, err, CostsMoneyTag)
	}
	if want := []string{"https://github.com/o/r/pull/11", "https://github.com/o/r/pull/12"}; !slices.Equal(asked, want) {
		t.Errorf("CostsTag asked prs_held for %q, want %q", asked, want)
	}
}
