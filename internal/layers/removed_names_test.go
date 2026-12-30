package layers

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// removedNames is one set of names that were removed and must stay gone.
type removedNames struct {
	what string
	gone []string
	in   []string       // the files and folders that may not hold them; <folder>/*.<ext> is the folder's files of that kind
	but  *regexp.Regexp // cut from "<file>:<line's text>" before gone is looked for; nil cuts nothing
}

var removedSets = []removedNames{
	{
		what: "a removed setting, mode or report",
		gone: []string{"pr_per", "CFG_finished", "review_bot", "keep_panes", "bump_rule", "epic_branch", "conduct_epic_mode", "decisions_report", "export_report", "features_report", "review_yield_report", "cost_report.py"},
		in:   []string{"bin", "cmd/*.go", "internal/*.go"},
		// The keys a config may still set, to warn on them: a board that sets one must keep loading.
		but: regexp.MustCompile(`^internal/config/keys\.go:var removedKeys = .*`),
	},
	{
		what: "something removed",
		gone: []string{"pr_per", "finished = mark", "keep_panes", "review_bot", "release story", "swarm.sh decisions", "swarm.sh export", "docs/review.md", "kind: verify", "verify story", "swarm.sh cost"},
		in:   []string{"docs", "commands", "templates", "skills"},
		but:  regexp.MustCompile(`^docs/port/names\.tsv:removed-setting\s.*`),
	},
	{
		what: "lessons, its rule PRs or its rules check",
		gone: []string{"LESSON_", "lessons_report", "rules_check_step", "rules_review_rule", "Rules checked", "lesson: <kind>", "lesson: prune"},
		in:   []string{"bin", "commands", "rules.md"},
	},
	{
		what: "verify, other than as git's --verify or gh attestation verify",
		gone: []string{"verify"},
		in:   []string{"bin/*.sh"},
		but:  regexp.MustCompile(`--verify|gh attestation verify`),
	},
	{
		what: "the filing of a checks: story, which retro's recurring list replaced",
		gone: []string{"checks: <kind>", "board/check-<kind>", ".swarm/checks-filed.tsv", "files a `checks:` story"},
		in:   []string{"commands/swarm.md", "AGENTS.md"},
	},
}

// names reports whether text holds one of the set's names.
func (r removedNames) names(text string) bool {
	return slices.ContainsFunc(r.gone, func(name string) bool { return strings.Contains(text, name) })
}

// removedFaults gives a line for each line of set's files under root that holds one of its names. It
// reads no Go test.
func removedFaults(root string, set removedNames) ([]string, error) {
	var faults []string
	for _, in := range set.in {
		name := "*"
		if strings.Contains(in, "*") {
			in, name = path.Split(in)
		}
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(in)), func(file string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || strings.HasSuffix(file, "_test.go") {
				return err
			}
			if ok, err := path.Match(name, d.Name()); !ok {
				return err
			}
			text, err := os.ReadFile(file)
			if err != nil || !set.names(string(text)) {
				return err
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			for i, line := range strings.Split(string(text), "\n") {
				at := rel + ":" + line
				if set.but != nil {
					at = set.but.ReplaceAllString(at, "")
				}
				if set.names(at) {
					faults = append(faults, fmt.Sprintf("%s:%d names %s: %s", rel, i+1, set.what, line))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return faults, nil
}

// If a set stops reading one of its files or folders, misses a name there, or refuses a line it allows,
// this goes red.
func TestRemovedNamesAreFound(t *testing.T) {
	root := t.TempDir()
	for file, text := range map[string]string{
		"bin/swarm.sh":            "# git rev-parse --verify; gh attestation verify\nverify it\nLESSON_X=1\nCFG_finished=1\n",
		"bin/settings/010-x":      "verify is a word here\n",
		"cmd/x/x.go":              "// epic_branch\n",
		"cmd/x/x_test.go":         "// epic_branch\n",
		"internal/config/keys.go": "var removedKeys = []string{\"pr_per\"}\nvar other = \"pr_per\"\n",
		"docs/a.md":               "see docs/review.md\n",
		"docs/port/names.tsv":     "removed-setting\tpr_per\nsetting\tpr_per\n",
		"commands/swarm.md":       "write D/review.md\na release story\nRules checked\nit files a `checks:` story\n",
		"templates/a.md":          "kind: verify\n",
		"skills/a/SKILL.md":       "swarm.sh cost\n",
		"rules.md":                "lesson: prune\n",
		"AGENTS.md":               "board/check-<kind>\n",
	} {
		file = filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := [][]string{
		{"bin/swarm.sh:4", "cmd/x/x.go:1", "internal/config/keys.go:2"},
		{"docs/a.md:1", "docs/port/names.tsv:2", "commands/swarm.md:2", "templates/a.md:1", "skills/a/SKILL.md:1"},
		{"bin/swarm.sh:3", "commands/swarm.md:3", "rules.md:1"},
		{"bin/swarm.sh:2"},
		{"commands/swarm.md:4", "AGENTS.md:1"},
	}
	for i, set := range removedSets {
		faults, err := removedFaults(root, set)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range faults {
			at, _, _ := strings.Cut(f, " ")
			got = append(got, at)
		}
		if !slices.Equal(got, want[i]) {
			t.Errorf("the lines that name %s:\n got %q\nwant %q", set.what, got, want[i])
		}
	}
}

// If a removed name comes back, this goes red with the file, the line and its text.
func TestRemovedNamesStayGone(t *testing.T) {
	root, _ := moduleRoot(t)
	for _, set := range removedSets {
		faults, err := removedFaults(root, set)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range faults {
			t.Error(f)
		}
	}
}

// If commands/swarm.md's collect step stops reading the conductor's report, relaying it, closing the
// conductor or leaving recurring kinds to retro, or AGENTS.md's log-finding item stops naming retro's
// recurring list, this goes red.
func TestRemovedNamesLeftTheirReplacement(t *testing.T) {
	root, _ := moduleRoot(t)
	for _, c := range []struct {
		file     string
		from, to string // the text the step or item starts with, and the text after it
		want     []string
	}{
		{"commands/swarm.md", "\n   - `collect <agent>`", "\n   - ", []string{
			".swarm/conduct-<epic>.report.md", "relay what merged, what is left and what waits on the user",
			"then `swarm.sh close <agent>`", "`swarm.sh retro`'s recurring list",
		}},
		{"AGENTS.md", "- `swarm.sh log-finding ", "\n", []string{"`swarm.sh retro`'s recurring list"}},
	} {
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(c.file)))
		if err != nil {
			t.Fatal(err)
		}
		_, step, _ := strings.Cut(string(text), c.from)
		step, _, _ = strings.Cut(step, c.to)
		step = strings.Join(strings.Fields(step), " ")
		for _, w := range c.want {
			if !strings.Contains(step, w) {
				t.Errorf("%s: the part from %q lacks %q:\n%s", c.file, c.from, w, step)
			}
		}
	}
}
