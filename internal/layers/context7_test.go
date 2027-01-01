package layers

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// context7Indexed is the top-level folders Context7 indexes: folders is empty, so any other
// top-level folder must be in excludeFolders.
var context7Indexed = []string{"docs", "commands", "skills", "templates"}

// context7Fields is every field of context7.json that https://context7.com/docs/library-owners.md lists.
var context7Fields = []string{"$schema", "projectTitle", "description", "branch", "folders", "excludeFolders",
	"excludeFiles", "includeExtensions", "rules", "previousVersions", "disallow", "redirect", "url", "public_key"}

// context7Faults is why the config and the tracked top-level folders disagree, one line each.
func context7Faults(config map[string]json.RawMessage, excluded, tracked []string, exists func(string) bool) []string {
	var faults []string
	for field := range config {
		if !slices.Contains(context7Fields, field) {
			faults = append(faults, "context7.json has the field "+field+", which Context7 does not list")
		}
	}
	for _, folder := range excluded {
		if !exists(folder) {
			faults = append(faults, "excludeFolders names "+folder+", which does not exist")
		}
	}
	for _, folder := range tracked {
		if !slices.Contains(excluded, folder) && !slices.Contains(context7Indexed, folder) {
			faults = append(faults, "the top-level folder "+folder+" is neither in excludeFolders nor indexed")
		}
	}
	return faults
}

func TestContext7FoldersAreChosen(t *testing.T) {
	root, _ := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "context7.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]json.RawMessage
	var folders, excluded []string
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(config["folders"], &folders); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(config["excludeFolders"], &excluded); err != nil {
		t.Fatal(err)
	}
	if len(folders) != 0 {
		t.Errorf("folders must stay empty: it takes folder paths only, got %v", folders)
	}

	out, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	var tracked []string
	for _, file := range strings.Split(string(out), "\x00") {
		if top, _, ok := strings.Cut(file, "/"); ok && !slices.Contains(tracked, top) {
			tracked = append(tracked, top)
		}
	}
	exists := func(folder string) bool {
		info, err := os.Stat(filepath.Join(root, folder))
		return err == nil && info.IsDir()
	}
	for _, fault := range context7Faults(config, excluded, tracked, exists) {
		t.Error(fault)
	}
	for _, folder := range context7Indexed {
		if !exists(folder) {
			t.Errorf("the indexed folder %s does not exist", folder)
		}
	}
}

func TestContext7FaultsSeeEachBreak(t *testing.T) {
	always := func(string) bool { return true }
	never := func(string) bool { return false }
	base := map[string]json.RawMessage{"branch": nil}
	cases := []struct {
		name     string
		config   map[string]json.RawMessage
		excluded []string
		tracked  []string
		exists   func(string) bool
		want     string
	}{
		{"clean", base, []string{"cmd"}, []string{"cmd", "docs"}, always, ""},
		{"new folder", base, []string{"cmd"}, []string{"cmd", "newdir"}, always, "newdir"},
		{"missing exclude", base, []string{"gone"}, nil, never, "gone"},
		{"unknown field", map[string]json.RawMessage{"branchVersions": nil}, nil, nil, always, "branchVersions"},
	}
	for _, c := range cases {
		faults := c.want == ""
		got := strings.Join(context7Faults(c.config, c.excluded, c.tracked, c.exists), "\n")
		if faults && got != "" || !faults && !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q, got %q", c.name, c.want, got)
		}
	}
}
