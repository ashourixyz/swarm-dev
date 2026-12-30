package layers

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/logfinding"
)

// instructionsCase is one rule on the text the repo's files give an agent to follow. files are globs
// under the root, a folder for every file in it; take is the part of a file the rule reads, "" where
// the file has none; and bad is what is wrong with that part.
type instructionsCase struct {
	name  string
	files []string
	take  func(string) string
	bad   func(string) []string
}

// instructionsLog is the command that logs a finding, as the docs write it.
const instructionsLog = "log-finding"

// instructionsDeclined is a --declined and the word after it, if that is on its line.
var instructionsDeclined = regexp.MustCompile("--declined(?: +([^ `\n]+))?")

var instructionsCases = []instructionsCase{
	{"AGENTS.md says how to prove a mutation before and after the PR opens", []string{"AGENTS.md"},
		func(text string) string { return instructionsPart(text, "- Prove a mutation", "") },
		func(part string) (bad []string) {
			part = strings.Join(strings.Fields(part), " ")
			for _, want := range []string{
				"Before the PR opens, copy the file aside",
				"After the PR opens, prove it on a copy of the worktree without `.git`, never in place",
				"Make the copy in a new directory outside the worktree",
				"Push what is ready, and put further points in the PR body",
			} {
				if !strings.Contains(part, want) {
					bad = append(bad, "the mutation paragraph lacks: "+want)
				}
			}
			return bad
		}},
	{"codex exec review runs only through codex-review", []string{"bin", "commands", "hooks"},
		func(text string) string { return text },
		func(part string) []string { return instructionsLines(part, "codex exec review", "") }},
	{"each log-finding line names --reviewer", []string{"docs/method.md", "docs/reference*.md"},
		func(text string) string { return strings.Join(instructionsLines(text, instructionsLog, ""), "\n") },
		func(part string) []string { return instructionsLines(part, instructionsLog, "--reviewer") }},
	{"each --declined of the outer loop has its reason", []string{"docs/reference*.md"},
		func(text string) string { return instructionsPart(text, "## The outer loop\n", "## ") },
		func(part string) (bad []string) {
			for _, m := range instructionsDeclined.FindAllStringSubmatch(part, -1) {
				if m[1] != "<reason>" && !slices.Contains(logfinding.Reasons, m[1]) {
					bad = append(bad, "no reason after "+m[0])
				}
			}
			return bad
		}},
}

// instructionsPart is text from the line that starts with from to the next line that starts with to,
// or to the next blank line when to is "". It is "" when no line starts with from.
func instructionsPart(text, from, to string) string {
	_, part, ok := strings.Cut("\n"+text, "\n"+from)
	if !ok {
		return ""
	}
	if to == "" {
		to = "\n"
	}
	part, _, _ = strings.Cut(part, "\n"+to)
	return from + part
}

// instructionsLines is each line of text that holds has and, when lacks is not "", does not hold lacks.
func instructionsLines(text, has, lacks string) (out []string) {
	for line := range strings.Lines(text) {
		if strings.Contains(line, has) && (lacks == "" || !strings.Contains(line, lacks)) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// instructionsRead is the text of each file pattern gives under root, by path. A pattern that gives no
// file fails the test, so a file or folder that moved is not read as one with nothing wrong.
func instructionsRead(t *testing.T, root, pattern string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for _, p := range paths {
		err := filepath.WalkDir(p, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(file)
			texts[strings.TrimPrefix(file, root+"/")] = string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(texts) == 0 {
		t.Errorf("%s gives no file", pattern)
	}
	return texts
}

// If a file tells an agent to log a finding with no reviewer or decline one with no reason, to run codex
// past codex-review, or to prove a mutation in the worktree once the PR is open, this goes red. So does a
// file, a folder or a section that is gone, since its rule would then read nothing.
func TestInstructions(t *testing.T) {
	root, _ := moduleRoot(t)
	for _, c := range instructionsCases {
		t.Run(c.name, func(t *testing.T) {
			found := false
			for _, pattern := range c.files {
				for file, text := range instructionsRead(t, root, pattern) {
					part := c.take(text)
					found = found || part != ""
					for _, fault := range c.bad(part) {
						t.Errorf("%s: %s", file, fault)
					}
				}
			}
			if !found {
				t.Errorf("no file of %q holds the text this rule reads", c.files)
			}
		})
	}
}
