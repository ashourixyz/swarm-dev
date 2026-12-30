package layers

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// swarmNamesFile lists every SWARM_ name the code names, with the files that name it.
const swarmNamesFile = "docs/port/swarm-names.tsv"

var (
	swarmNamesName  = regexp.MustCompile(`SWARM_[A-Z0-9_]+`)
	swarmNamesDirs  = []string{"bin", "hooks", "cmd", "internal"}
	swarmNamesKinds = []string{"setting", "handoff", "seam", "internal"}
)

// swarmNamesScan gives, for each SWARM_ name, the files under root's swarmNamesDirs that name it, in
// order. It reads every file whatever its type, but a test, a __pycache__ and a binary.
func swarmNamesScan(root string) (map[string][]string, error) {
	found := map[string][]string{}
	for _, dir := range swarmNamesDirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() || strings.HasSuffix(path, ".pyc") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			text, err := os.ReadFile(path)
			if err != nil || bytes.IndexByte(text, 0) >= 0 {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			for _, name := range swarmNamesName.FindAllString(string(text), -1) {
				if !slices.Contains(found[name], filepath.ToSlash(rel)) {
					found[name] = append(found[name], filepath.ToSlash(rel))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for _, files := range found {
		slices.Sort(files)
	}
	return found, nil
}

// swarmNamesFaults gives a line for each fault of the list text against found: a row that is not a name,
// a kind and files, a kind that is none of swarmNamesKinds, a second row for a name, a row no file
// names, a row whose files are not those that name it, and a name with no row.
func swarmNamesFaults(text string, found map[string][]string) []string {
	var faults []string
	listed := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || slices.Contains(f, "") {
			faults = append(faults, fmt.Sprintf("line %d: %q is not <name>\t<kind>\t<files>", i+1, line))
			continue
		}
		name, kind := f[0], f[1]
		if !slices.Contains(swarmNamesKinds, kind) {
			faults = append(faults, fmt.Sprintf("%s's kind %q is none of %q", name, kind, swarmNamesKinds))
		}
		if listed[name] {
			faults = append(faults, name+" has more than one row: delete all but one")
			continue
		}
		listed[name] = true
		files := strings.Fields(f[2])
		slices.Sort(files)
		files = slices.Compact(files)
		if len(found[name]) == 0 {
			faults = append(faults, fmt.Sprintf("no file under %q names %s: delete its row", swarmNamesDirs, name))
		} else if !slices.Equal(files, found[name]) {
			faults = append(faults, fmt.Sprintf("%s's files are %q, but %q name it: change its row's files", name, files, found[name]))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		if !listed[name] {
			faults = append(faults, fmt.Sprintf("no row for %s: add %s\t<kind>\t%s", name, name, strings.Join(found[name], " ")))
		}
	}
	return faults
}

// If the scan skips a folder or a kind of file, or reads a test, a cache or a binary, this goes red.
func TestSwarmNamesScan(t *testing.T) {
	root := t.TempDir()
	for path, text := range map[string]string{
		"bin/a.sh":              "SWARM_ONE=1 # SWARM_TWO_2",
		"hooks/hooks.json":      `"SWARM_ONE"`,
		"cmd/x/x.go":            "// SWARM_ONE, SWARM_ONE",
		"internal/x/list.txt":   "SWARM_",
		"internal/x/testdata/a": "SWARM_TWO_2",
		"internal/x/x_test.go":  "SWARM_TEST",
		"bin/__pycache__/a":     "SWARM_CACHE",
		"bin/a.pyc":             "SWARM_CACHE",
		"cmd/x/x":               "\x00SWARM_BINARY",
		"scripts/a.sh":          "SWARM_ELSEWHERE",
	} {
		path = filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := swarmNamesScan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"SWARM_ONE":   {"bin/a.sh", "cmd/x/x.go", "hooks/hooks.json"},
		"SWARM_TWO_2": {"bin/a.sh", "internal/x/testdata/a"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("the names of the fixture tree:\n got %q\nwant %q", got, want)
	}
}

// If a fault in the list passes, or a sound list fails, this goes red.
func TestSwarmNamesFaults(t *testing.T) {
	found := map[string][]string{"SWARM_A": {"bin/a", "cmd/b"}, "SWARM_B": {"bin/a"}}
	const a, b = "# head\nSWARM_A\tsetting\tcmd/b bin/a\n", "SWARM_B\tseam\tbin/a\n"
	for _, c := range []struct{ name, text, want string }{
		{"sound", a + b, ""},
		{"a name with no row", a, "no row for SWARM_B"},
		{"a row no file names", a + b + "SWARM_C\tseam\tbin/a\n", "names SWARM_C: delete its row"},
		{"other files", a + "SWARM_B\tseam\tbin/b\n", `SWARM_B's files are ["bin/b"]`},
		{"a repeated row", a + b + b, "SWARM_B has more than one row"},
		{"an unknown kind", a + "SWARM_B\tother\tbin/a\n", `SWARM_B's kind "other" is none of`},
		{"a fourth field", a + b + "SWARM_C\tseam\tbin/a\tx\n", "line 4: "},
	} {
		got := swarmNamesFaults(c.text, found)
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)) {
			t.Errorf("%s: got faults %q, want one with %q", c.name, got, c.want)
		}
	}
}

// If the code gains or loses a SWARM_ name, or names one in another file, without its row in
// docs/port/swarm-names.tsv, this goes red with the row to change.
func TestSwarmNamesListMatchesTheCode(t *testing.T) {
	root, _ := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(swarmNamesFile)))
	if err != nil {
		t.Fatal(err)
	}
	found, err := swarmNamesScan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found["SWARM_PROJECT"]) == 0 {
		t.Error("the scan finds no SWARM_PROJECT, which bin/swarm.sh reads")
	}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		t.Logf("%s: %s", name, strings.Join(found[name], " "))
	}
	for _, f := range swarmNamesFaults(string(text), found) {
		t.Errorf("%s: %s", swarmNamesFile, f)
	}
}
