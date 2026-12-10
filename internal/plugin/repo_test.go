package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// repoDir holds Repo's cases, under testdata/: one plugin.json text a file, and answersFile.
const repoDir = "repo"

// answersFile, in repoDir, is what bash's plugin_repo printed and exited on each case file, recorded
// before the port deleted its Python. Its header says how.
const answersFile = "answers"

// answerFields is how many tab-separated fields a line of answersFile has.
const answerFields = 3

// repoCase is one file in repoDir and the rule it stands for.
type repoCase struct {
	file string // its name in repoDir
	why  string
}

// repoCases is every case file in repoDir. TestRepoCasesAreTheFiles fails on a file with no row, a
// row with no file, and either with no line in answersFile.
var repoCases = []repoCase{
	// Answers: owner/name in lower case.
	{"https.json", "an https URL as the repository string"},
	{"owner-case.json", "the owner and name are lower-cased"},
	{"dot-git.json", "a .git ending is left off"},
	{"trailing-slashes.json", "slashes after the .git are left off"},
	{"object-url.json", "an object's url, git+https"},
	{"ssh.json", "an ssh:// URL"},
	{"scp.json", "a git@github.com: URL"},
	{"name-only-dot-git.json", "a name that is only .git keeps it, as +? takes one character at least"},
	{"git-git.json", "only the last .git is left off"},
	{"word-chars.json", "underscores, dots, hyphens and digits are word characters"},
	{"host-suffix.json", "github.com may follow any text, as re.search has no anchor"},
	{"final-lf.json", "one LF at the end, as Python's $ matches before it"},
	{"slash-final-lf.json", "slashes and then one LF at the end"},
	{"later-github.json", "a later github.com answers when the first cannot"},
	{"repeated-key.json", "the last of two repository keys wins, as json.load"},
	{"unicode-letters.json", "letters and numbers past ASCII are word characters, lower-cased"},
	{"unicode-escapes.json", `\u escapes in the URL`},
	{"dotted-capital-i.json", "U+0130 lower-cases to i and a combining dot above, as str.lower does"},
	{"kelvin-sign.json", "the Kelvin sign lower-cases to an ASCII k in both"},
	{"nan-elsewhere.json", "NaN and -Infinity elsewhere are JSON as json.load reads it"},
	{"escaped-key.json", `a key spelled with a \u escape is still repository`},
	{"whitespace-around.json", "space, tab, CR and LF around the object"},
	{"minified.json", "minified, the url in an object"},
	{"url-object-repeated.json", "the last of two url keys wins"},
	{"lone-surrogate-elsewhere.json", "a lone surrogate elsewhere is JSON as json.load reads it"},

	// Cannot answer: the text is not JSON as json.load reads it.
	{"empty.json", "an empty file"},
	{"cut-off.json", "a file cut off before the object closes"},
	{"trailing-comma.json", "a comma before the close"},
	{"bom.json", "a UTF-8 BOM before the object"},
	{"not-utf8.json", "a byte that is not UTF-8"},
	{"data-after.json", "a second value after the object"},
	{"single-quotes.json", "single quotes"},

	// Cannot answer: the top level is not an object.
	{"top-array.json", "a top-level array"},
	{"top-string.json", "a top-level string"},

	// Cannot answer: no repository, or one that is no URL string.
	{"no-repository.json", "no repository key"},
	{"empty-object.json", "an empty object"},
	{"repository-null.json", "repository null"},
	{"repository-number.json", "repository a number"},
	{"repository-list.json", "repository a list of a URL"},
	{"object-no-url.json", "an object with no url key"},
	{"object-url-number.json", "an object whose url is a number"},
	{"object-url-null.json", "an object whose url is null"},
	{"nested-repository.json", "a repository key only inside another object"},

	// Cannot answer: a URL that is not GitHub's owner/name.
	{"gitlab.json", "another host"},
	{"host-case.json", "GitHub.com, as the pattern's case counts"},
	{"owner-only.json", "an owner and no name"},
	{"deeper-path.json", "a path past the name"},
	{"query.json", "a query after the name"},
	{"trailing-space.json", "a space after the name"},
	{"two-final-lf.json", "two LFs at the end"},
	{"crlf-end.json", "a CR before the final LF"},
	{"lf-then-slash.json", "a slash after the LF"},
	{"empty-owner.json", "no owner between the slashes"},
	{"empty-name.json", "no name after the owner's slash"},
	{"percent.json", "a percent sign in the name"},
	{"host-no-separator.json", "github.com followed by neither : nor /"},
	{"lone-surrogate-in-url.json", "a lone surrogate after the name is no word character"},
	{"combining-mark.json", "a combining mark after the name is no word character"},
}

// answer is one line of answersFile: plugin_repo's exit code and stdout on a case.
type answer struct {
	code   int
	stdout string
}

// readAnswers is answersFile's lines by case file. A line it cannot read fails the test.
func readAnswers(t *testing.T) map[string]answer {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdata, repoDir, answersFile))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]answer{}
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != answerFields {
			t.Fatalf("%s: %q is not <file> <exit> <stdout>", answersFile, line)
		}
		var a answer
		if a.code, err = strconv.Atoi(f[1]); err != nil {
			t.Fatalf("%s: %q: %v", answersFile, line, err)
		}
		if err := json.Unmarshal([]byte(f[2]), &a.stdout); err != nil {
			t.Fatalf("%s: %q: %v", answersFile, line, err)
		}
		out[f[0]] = a
	}
	return out
}

// TestRepoAsPluginRepoAnswered: on each case, Repo gives what bash's plugin_repo gave, as the
// entry prints it: owner/name and a LF with exit 0, or nothing with exit 1. If someone changes a rule
// (the lower-casing, the .git, the $, the url object, the JSON reading), the case for it goes red.
func TestRepoAsPluginRepoAnswered(t *testing.T) {
	answers := readAnswers(t)
	for _, c := range repoCases {
		want, ok := answers[c.file]
		if !ok {
			t.Errorf("%s has no line for %s", answersFile, c.file)
			continue
		}
		repo, found := Repo(readCase(t, filepath.Join(repoDir, c.file)))
		got := answer{code: 1}
		if found {
			got = answer{code: 0, stdout: repo + "\n"}
		}
		if got != want {
			t.Errorf("%s (%s): Repo gives exit %d and %q; plugin_repo gave exit %d and %q",
				c.file, c.why, got.code, got.stdout, want.code, want.stdout)
		}
	}
}

// TestRepoCasesAreTheFiles: the table, repoDir's case files and answersFile's lines name the same
// files. If someone adds a case file with no row or no recorded answer, or a row whose file is gone,
// this goes red.
func TestRepoCasesAreTheFiles(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(testdata, repoDir))
	if err != nil {
		t.Fatal(err)
	}
	var files, rows, answered []string
	for _, e := range entries {
		if e.Name() != answersFile {
			files = append(files, e.Name())
		}
	}
	for _, c := range repoCases {
		rows = append(rows, c.file)
	}
	for f := range readAnswers(t) {
		answered = append(answered, f)
	}
	slices.Sort(rows)
	slices.Sort(answered)
	if !slices.Equal(files, rows) || !slices.Equal(files, answered) {
		t.Fatalf("%s/ holds %q, the cases name %q, and %s names %q", repoDir, files, rows, answersFile, answered)
	}
}
