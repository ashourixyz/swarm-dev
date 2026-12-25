package guard

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// formsFilePath is tests/guard_lose_forms.txt, tests/guard_lose_forms_test.sh's list of the commands that
// lose work, from the repository root.
var formsFilePath = filepath.Join("..", "..", "tests", "guard_lose_forms.txt")

// formsFileLine is one line of the list: its number in the file, the form its refusal names, the session it
// runs in and its command.
type formsFileLine struct {
	n                      int
	form, session, command string
}

// formsFileRead reads the list's lines, past its blank lines and comments. A line without four
// tab-separated fields fails t, as the shell test fails it.
func formsFileRead(t *testing.T, path string) []formsFileLine {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []formsFileLine
	for i, text := range strings.Split(string(data), "\n") {
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		f := strings.Split(text, "\t")
		if len(f) != 4 {
			t.Errorf("line %d of %s has %d tab-separated fields, not four: %q", i+1, path, len(f), text)
			continue
		}
		lines = append(lines, formsFileLine{n: i + 1, form: f[0], session: f[1], command: f[3]})
	}
	return lines
}

// formsFileGitWords is each git subcommand text names: each word that follows a word git.
func formsFileGitWords(text string) []string {
	words := strings.Fields(text)
	var subs []string
	for i := 0; i+1 < len(words); i++ {
		if words[i] == "git" {
			subs = append(subs, words[i+1])
		}
	}
	return subs
}

// formsFileCheck is each way lines and forms are out of step, one message a way, each naming its form: a
// form forms marks as losing work with no line for a git subcommand it names, or no line at all where it
// names none; and a line whose form forms lacks or does not mark as losing work, or whose session is
// neither lead nor agent.
func formsFileCheck(forms map[string]verdictForm, lines []formsFileLine) []string {
	var out []string
	for _, form := range slices.Sorted(maps.Keys(forms)) {
		if !forms[form].losesWork {
			continue
		}
		subs := formsFileGitWords(form)
		if len(subs) == 0 && !slices.ContainsFunc(lines, func(l formsFileLine) bool { return l.form == form }) {
			out = append(out, fmt.Sprintf("the lose-work form %q has no line", form))
		}
		for _, sub := range subs {
			if !slices.ContainsFunc(lines, func(l formsFileLine) bool {
				return l.form == form && slices.Contains(formsFileGitWords(l.command), sub)
			}) {
				out = append(out, fmt.Sprintf("the lose-work form %q has no line whose command runs git %s", form, sub))
			}
		}
	}
	for _, l := range lines {
		f, ok := forms[l.form]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("line %d names the form %q, which the table of Unsafe forms lacks", l.n, l.form))
		case !f.losesWork:
			out = append(out, fmt.Sprintf("line %d names the form %q, which the table does not mark as losing work", l.n, l.form))
		}
		if l.session != "lead" && l.session != "agent" {
			out = append(out, fmt.Sprintf("line %d (form %q) has the session %q, not lead or agent", l.n, l.form, l.session))
		}
	}
	return out
}

// If verdictForms gains a lose-work form, or a git subcommand in one, that tests/guard_lose_forms.txt has no
// line for, the shell test that feeds each line to the hook never tries it: each such form fails here by
// name. So does a line of the list whose form the table lacks or does not mark as losing work, or whose
// session is neither lead nor agent.
func TestFormsFileInStepWithTable(t *testing.T) {
	for _, msg := range formsFileCheck(verdictForms, formsFileRead(t, formsFilePath)) {
		t.Errorf("%s: %s", formsFilePath, msg)
	}
}
