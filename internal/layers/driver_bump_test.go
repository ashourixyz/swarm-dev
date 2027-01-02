package layers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// driverBumpLibcOf is the version a go.mod's text requires modernc.org/libc at, or "".
func driverBumpLibcOf(goMod string) string {
	for line := range strings.Lines(goMod) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require"))
		if len(fields) == 2 && fields[0] == "modernc.org/libc" {
			return fields[1]
		}
	}
	return ""
}

// driverBumpMatches says whether our go.mod pins libc where sqlite's own go.mod does.
func driverBumpMatches(ours, sqlites string) bool {
	want := driverBumpLibcOf(sqlites)
	return want != "" && driverBumpLibcOf(ours) == want
}

// TestDriverBumpLibcMatchesSqlite holds the two in one PR: Dependabot's one modernc.org/* group moves them together.
func TestDriverBumpLibcMatchesSqlite(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	ours, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "modernc.org/sqlite")
	cmd.Dir = root
	dir, err := cmd.Output() // no-timeout: reads the module cache, starts nothing else
	if err != nil {
		t.Fatal(err)
	}
	sqlites, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !driverBumpMatches(string(ours), string(sqlites)) {
		t.Error("go.mod's modernc.org/libc is not the version sqlite's go.mod names")
	}
}

// TestDriverBumpLibcMismatch shows the check red on a copy whose libc moved alone.
func TestDriverBumpLibcMismatch(t *testing.T) {
	sqlites := "module modernc.org/sqlite\n\nrequire (\n\tmodernc.org/libc v1.80.1\n)\n"
	ours := "require (\n\tmodernc.org/libc v1.80.1 // indirect\n)\n"
	if !driverBumpMatches(ours, sqlites) {
		t.Error("equal versions did not match")
	}
	if driverBumpMatches(strings.Replace(ours, "v1.80.1", "v1.81.0", 1), sqlites) {
		t.Error("a libc bumped alone matched")
	}
	if driverBumpMatches(ours, "module modernc.org/sqlite\n") {
		t.Error("a go.mod with no libc matched")
	}
}
