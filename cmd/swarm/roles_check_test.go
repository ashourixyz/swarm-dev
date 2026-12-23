package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
	rolesCheckStartRole  = regexp.MustCompile(`start_agent [^ ]* [^ ]* [^ ]* "\$\{role\}"`)
	rolesCheckAgentKinds = regexp.MustCompile(`(?m)^AGENT_KINDS="([a-z ]*)"$`)
	rolesCheckBashNote   = regexp.MustCompile(`(?:^|\s)#.*$`)
	rolesCheckGoStart    = regexp.MustCompile(`start\.Request\{[^}]*\bRole: "([a-z-]+)"`)
	// rolesCheckGoStory is internal/story's start of a story's build, whose role is the one story_role
	// gives (b.role), as bash's start_agent "${role}" passed it.
	rolesCheckGoStory = regexp.MustCompile(`start\.Request\{[^}]*\bRole: b\.role\b`)
)

// TestRolesCheckEveryRoleStarted fails a role in internal/policy's table that nothing starts: no
// command file's agent line passes it, and no start call does. The start calls read here are bash's
// start_agent calls in bin/swarm.sh and bin/lib/*.sh, and the Go's start.Request literals in
// cmd/swarm that name a role (rolesCheckGo).
func TestRolesCheckEveryRoleStarted(t *testing.T) {
	started := map[string]bool{}
	for _, r := range append(append(rolesCheckCommands(t), rolesCheckBash(t)...), rolesCheckGo(t)...) {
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

// rolesCheckBash is every role bash's start_agent calls pass, their comments left out: a literal
// role, and for a call that passes "${role}", or with internal/story's start of a story's build
// (rolesCheckStoryStart), every role story_role gives a story (story.Roles, and the kinds in
// AGENT_KINDS).
func rolesCheckBash(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "bin", "lib", "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no bash files under %s/bin/lib: %v", rolesCheckRoot, err)
	}
	var src strings.Builder
	for _, f := range append(files, filepath.Join(rolesCheckRoot, "bin", "swarm.sh")) {
		for _, line := range strings.Split(rolesCheckRead(t, f), "\n") {
			src.WriteString(rolesCheckBashNote.ReplaceAllString(line, "") + "\n")
		}
	}
	bash := src.String()
	var roles []string
	for _, line := range strings.Split(bash, "\n") {
		roles = append(roles, rolesCheckGroups(rolesCheckStartLit, line)...)
	}
	if !rolesCheckStartRole.MatchString(bash) && !rolesCheckStoryStart(t) {
		return roles
	}
	// story_role runs the binary's _role: its fixed roles are internal/story's, and its kind arm gives
	// a story's own kind, of which an agent builds the kinds in AGENT_KINDS.
	roles = append(roles, story.Roles()...)
	for _, kinds := range rolesCheckGroups(rolesCheckAgentKinds, bash) {
		roles = append(roles, strings.Fields(kinds)...)
	}
	return roles
}

// rolesCheckStoryStart reports whether a Go file of internal/story, its tests left out, starts a story's
// build with the role story_role gives (rolesCheckGoStory).
func rolesCheckStoryStart(t *testing.T) bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(rolesCheckRoot, "internal", "story", "*.go"))
	if err != nil {
		t.Fatalf("glob %s/internal/story: %v", rolesCheckRoot, err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") && rolesCheckGoStory.MatchString(rolesCheckRead(t, f)) {
			return true
		}
	}
	return false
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
