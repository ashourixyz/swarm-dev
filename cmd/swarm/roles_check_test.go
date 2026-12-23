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
	rolesCheckAgentLine  = regexp.MustCompile(`swarm\.sh agent [^ \x60]* [^ \x60]* [^ \x60]* ([a-z-]+)(?:[ \x60]|$)`)
	rolesCheckRoleArg    = regexp.MustCompile(`swarm\.sh agent .*<role>`)
	rolesCheckRoleNamed  = regexp.MustCompile("role `([a-z-]+)`")
	rolesCheckMDComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	rolesCheckStartLit   = regexp.MustCompile(`start_agent [^ ]* [^ ]* [^ ]* ([a-z-]+)(?: |$)`)
	rolesCheckStoryStart = regexp.MustCompile(`start\.Request\{[^}]*\bRole: b\.role\b`)
	rolesCheckAgentKinds = regexp.MustCompile(`(?m)^AGENT_KINDS="([a-z ]*)"$`)
	rolesCheckBashNote   = regexp.MustCompile(`(?:^|\s)#.*$`)
	rolesCheckGoStart    = regexp.MustCompile(`start\.Request\{[^}]*\bRole: "([a-z-]+)"`)
)

// TestRolesCheckEveryRoleStarted fails a role in internal/policy's table that nothing starts: no
// command file's agent line passes it, and no start call does. The start calls read here are bash's
// start_agent calls in bin/swarm.sh and bin/lib/*.sh, the Go's start.Request literals that name a role
// (rolesCheckGo), and the story build's, which passes the role a story gets (rolesCheckStory).
func TestRolesCheckEveryRoleStarted(t *testing.T) {
	started := map[string]bool{}
	for _, r := range slices.Concat(rolesCheckCommands(t), rolesCheckBash(t), rolesCheckGo(t), rolesCheckStory(t)) {
		started[r] = true
	}
	for _, r := range policy.Roles() {
		if !started[r] {
			t.Errorf("role %s: no command file's agent line and no start_agent call starts it", r)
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

// rolesCheckBash is every role bash's start_agent calls pass as a literal, their comments left out.
func rolesCheckBash(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "bin", "lib", "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no bash files under %s/bin/lib: %v", rolesCheckRoot, err)
	}
	var roles []string
	for _, f := range append(files, filepath.Join(rolesCheckRoot, "bin", "swarm.sh")) {
		for _, line := range strings.Split(rolesCheckRead(t, f), "\n") {
			roles = append(roles, rolesCheckGroups(rolesCheckStartLit, rolesCheckBashNote.ReplaceAllString(line, ""))...)
		}
	}
	return roles
}

// rolesCheckStory is every role the story build starts, when its start.Request passes the role Role
// gave the story (Role: b.role, internal/story/startloop.go): Role's fixed roles (story.Roles), and a
// story's own kind, of which an agent builds the kinds in bash's AGENT_KINDS (bin/lib/build.sh). The
// step-up's rung and restart start a build's role again, so they add none. Bash's start_rung and
// restart_fresh stood for these roles until both moved to Go.
func rolesCheckStory(t *testing.T) []string {
	t.Helper()
	if !rolesCheckStoryStart.MatchString(rolesCheckRead(t, filepath.Join(rolesCheckRoot, "internal", "story", "startloop.go"))) {
		return nil
	}
	roles := story.Roles()
	for _, kinds := range rolesCheckGroups(rolesCheckAgentKinds, rolesCheckRead(t, filepath.Join(rolesCheckRoot, "bin", "lib", "build.sh"))) {
		roles = append(roles, strings.Fields(kinds)...)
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
// none from one that passes its role through; rolesCheckStory's pattern takes only the story build's
// request, which passes b.role.
func TestRolesCheckGoStart(t *testing.T) {
	src := "r := start.Request{Tab: tab, Role: \"review-fallback\", Name: n}\nq := start.Request{Role: a[7]}\n"
	if got := rolesCheckGroups(rolesCheckGoStart, src); len(got) != 1 || got[0] != "review-fallback" {
		t.Errorf("roles %q, want [review-fallback]", got)
	}
	if rolesCheckStoryStart.MatchString(src) || !rolesCheckStoryStart.MatchString("req := start.Request{Tab: tab, Role: b.role, Names: b.names}") {
		t.Errorf("the story build's pattern takes %q, or not a request that passes b.role", src)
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
