package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/policy"
	"github.com/redscaresu/swarm-dev/internal/story"
)

// The repo's root, from this package's folder.
const rolesCheckRoot = "../.."

// A command file's agent line passes its role as the fourth word after `swarm.sh agent`; a file whose
// agent line takes <role> names each role it starts as role `x`.
var (
	rolesCheckAgentLine = regexp.MustCompile(`swarm\.sh agent [^ \x60]* [^ \x60]* [^ \x60]* ([a-z-]+)(?:[ \x60]|$)`)
	rolesCheckRoleArg   = regexp.MustCompile(`swarm\.sh agent .*<role>`)
	rolesCheckRoleNamed = regexp.MustCompile("role `([a-z-]+)`")
	rolesCheckMDComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	rolesCheckGoStart   = regexp.MustCompile(`start\.Request\{[^}]*\bRole: "([a-z-]+)"`)
	// rolesCheckGoStory is internal/story's start of a story's build, whose role is the one story_role
	// gives (b.role).
	rolesCheckGoStory = regexp.MustCompile(`start\.Request\{[^}]*\bRole: b\.role\b`)
	// rolesCheckBuildKinds is the arm of Build's kind step that lets a story's kind build, and
	// rolesCheckConst a constant the arm names.
	rolesCheckBuildKinds = regexp.MustCompile(`(?m)^\tcase "", (RoleCode[^:]*):$`)
	rolesCheckConst      = regexp.MustCompile(`(?m)^\t(\w+) += "([a-z-]+)"`)
)

// TestRolesCheckEveryRoleStarted fails a role in internal/policy's table that nothing starts: no
// command file's agent line passes it (rolesCheckCommands), internal/story starts no build with it
// (rolesCheckStory), and no start.Request literal names it (rolesCheckGo).
func TestRolesCheckEveryRoleStarted(t *testing.T) {
	started := map[string]bool{}
	for _, r := range append(append(rolesCheckCommands(t), rolesCheckStory(t)...), rolesCheckGo(t)...) {
		started[r] = true
	}
	for _, r := range policy.Roles() {
		if !started[r] {
			t.Errorf("role %s: no command file's agent line and no Go start call starts it", r)
		}
	}
}

// TestRolesCheckEveryStartIsListed fails a role something starts that internal/policy's table does not
// hold: policy refuses it, so its start dies.
func TestRolesCheckEveryStartIsListed(t *testing.T) {
	for _, r := range slices.Concat(rolesCheckCommands(t), rolesCheckStory(t), rolesCheckGo(t)) {
		if !slices.Contains(policy.Roles(), r) {
			t.Errorf("role %s: something starts it, and swarm.sh policy does not list it", r)
		}
	}
}

// rolesCheckCommands is every role commands/*.md's agent lines start, their <!-- --> comments left out.
func rolesCheckCommands(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "commands", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no command files under %s/commands: %v", rolesCheckRoot, err)
	}
	var roles []string
	for _, f := range files {
		md := rolesCheckMDComment.ReplaceAllString(rolesCheckRead(t, f), "")
		for _, line := range strings.Split(md, "\n") {
			roles = append(roles, rolesCheckGroups(rolesCheckAgentLine, line)...)
		}
		if rolesCheckRoleArg.MatchString(md) {
			roles = append(roles, rolesCheckGroups(rolesCheckRoleNamed, md)...)
		}
	}
	return roles
}

// rolesCheckStory is every role internal/story starts a story's build with, its tests left out: the
// roles story_role gives a code story, and each kind Build does not refuse, which is its
// own role. It is none when no start passes that role (rolesCheckGoStory).
func rolesCheckStory(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "internal", "story", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files under %s/internal/story: %v", rolesCheckRoot, err)
	}
	var src strings.Builder
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			src.WriteString(rolesCheckRead(t, f))
		}
	}
	if !rolesCheckGoStory.MatchString(src.String()) {
		return nil
	}
	value := map[string]string{}
	for _, m := range rolesCheckConst.FindAllStringSubmatch(src.String(), -1) {
		value[m[1]] = m[2]
	}
	roles := []string{story.RoleEscalate, story.RoleCode, story.RoleRisky, story.RoleSonnet}
	for _, names := range rolesCheckGroups(rolesCheckBuildKinds, src.String()) {
		for _, name := range strings.Split(names, ", ") {
			roles = append(roles, value[name])
		}
	}
	return roles
}

// rolesCheckGo is every role a start.Request literal in the module's Go names (Role: "<role>"):
// cmd/swarm's and every package's under internal/, their tests left out, since a rules package such as
// internal/reviewagent builds its own start's request. The agent entries pass their role through; a
// ported caller that starts a fixed role names it as a literal.
func rolesCheckGo(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "cmd", "swarm", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files under %s/cmd/swarm: %v", rolesCheckRoot, err)
	}
	err = filepath.WalkDir(filepath.Join(rolesCheckRoot, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("walk %s/internal: %v", rolesCheckRoot, err)
	}
	var roles []string
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			roles = append(roles, rolesCheckGroups(rolesCheckGoStart, rolesCheckRead(t, f))...)
		}
	}
	return roles
}

// TestRolesCheckGoStart: rolesCheckGo reads a role from a start.Request literal that names one, and
// none from one that passes its role through.
func TestRolesCheckGoStart(t *testing.T) {
	src := "r := start.Request{Tab: tab, Role: \"review-fallback\", Name: n}\nq := start.Request{Role: a[7]}\n"
	if got := rolesCheckGroups(rolesCheckGoStart, src); len(got) != 1 || got[0] != "review-fallback" {
		t.Errorf("roles %q, want [review-fallback]", got)
	}
}

// rolesCheckGroups is the first group of every match of re in s.
func rolesCheckGroups(re *regexp.Regexp, s string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// rolesCheckRead is the file's text, failing the test when it cannot be read.
func rolesCheckRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
