package main

// docs_names_test.go checks the names in the commands, the skill, llms.txt, plugin.json and the port's
// frozen list against what the binary and the plugin have, and the lines commands/swarm.md quotes against
// the ones the binary prints. It reads files and starts nothing.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/intervene"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// docsNamesRepo is the repo's root, from this package's folder.
const docsNamesRepo = "../.."

func docsNamesRead(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(docsNamesRepo, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// docsNamesFiles is each file under the repo's path rel, or rel itself, that keep takes.
func docsNamesFiles(t *testing.T, rel string, keep func(rel string) bool) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(docsNamesRepo, rel), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		name, err := filepath.Rel(docsNamesRepo, path)
		if d.Type().IsRegular() && keep(name) {
			files = append(files, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// docsNamesBare is a /swarm that is no part of a path (.claude/swarm) or a longer name (/swarm-dev:swarm).
var docsNamesBare = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])/swarm(?:[^A-Za-z0-9_./:-]|$)`)

// Claude Code's slash menu completes /swarm to /swarm-dev:epic, as it ranks the shorter name first. If a
// command, a doc or a message the Go prints tells a reader to type a bare /swarm, they start an epic: this
// goes red, naming the line. Write /swarm-dev:swarm.
func TestDocsNamesNoBareSwarm(t *testing.T) {
	all := func(string) bool { return true }
	code := func(rel string) bool { return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") }
	files := []string{"README.md", "docs/method.md", "bin/swarm.sh", "bin/binary.sh"}
	for _, dir := range []string{"commands", "skills", "docs/assets"} {
		files = append(files, docsNamesFiles(t, dir, all)...)
	}
	for _, dir := range []string{"cmd", "internal"} {
		found := docsNamesFiles(t, dir, code)
		if len(found) == 0 {
			t.Errorf("no Go file under %s/, so the scan read none of its messages", dir)
		}
		files = append(files, found...)
	}
	files = append(files, docsNamesReference(t)...)
	for _, rel := range files {
		for i, line := range strings.Split(docsNamesRead(t, rel), "\n") {
			if strings.Contains(line, "/swarm") && docsNamesBare.MatchString(line) { // the regexp alone takes 2 s over the Go
				t.Errorf("%s:%d: a bare /swarm runs /swarm-dev:epic; write /swarm-dev:swarm: %.200s", rel, i+1, line)
			}
		}
	}
}

// docsNamesReference is docs/reference*.md.
func docsNamesReference(t *testing.T) []string {
	t.Helper()
	files := docsNamesFiles(t, "docs", func(rel string) bool {
		return filepath.Dir(rel) == "docs" && strings.HasPrefix(filepath.Base(rel), "reference") && strings.HasSuffix(rel, ".md")
	})
	if len(files) == 0 {
		t.Fatal("no docs/reference*.md")
	}
	return files
}

// If a command whose agents write prose a person agrees stops naming the humanizer, or one whose agents
// get a brief stops naming the plugin's rules.md in it, those agents write and build without them. hld and
// epic carry two briefs, the co-author's and the reviewer's; plan-epic and plan-hld carry one.
func TestDocsNamesCommandsNameTheirRules(t *testing.T) {
	for _, c := range []struct {
		command   string
		humanizer bool
		rules     int
	}{{"hld", true, 2}, {"epic", true, 2}, {"plan-hld", true, 1}, {"plan-epic", false, 1}, {"swarm", true, 0}} {
		text := docsNamesRead(t, "commands/"+c.command+".md")
		if c.humanizer && !strings.Contains(text, "humanizer") {
			t.Errorf("commands/%s.md does not name the humanizer skill", c.command)
		}
		if got := docsNamesLines(text, "${CLAUDE_PLUGIN_ROOT}/rules.md"); got < c.rules {
			t.Errorf("commands/%s.md names ${CLAUDE_PLUGIN_ROOT}/rules.md on %d lines, want %d", c.command, got, c.rules)
		}
	}
}

// docsNamesLines is how many of text's lines hold s.
func docsNamesLines(text, s string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, s) {
			n++
		}
	}
	return n
}

// If llms.txt stops naming the first steps or links nowhere, an agent that reads it first has no way in.
// TestDocsTextNamesWhatExists checks that each link's target exists.
func TestDocsNamesLLMSFirstSteps(t *testing.T) {
	text := docsNamesRead(t, "llms.txt")
	for what, re := range map[string]*regexp.Regexp{
		"swarm.sh init":           regexp.MustCompile(`swarm\.sh init`),
		"/swarm-dev:swarm":        regexp.MustCompile(`(?:^|\W)/swarm-dev:swarm(?:\W|$)`),
		"a link to a repo's file": regexp.MustCompile(`\]\([^):]+\)`),
	} {
		if !re.MatchString(text) {
			t.Errorf("llms.txt does not name %s", what)
		}
	}
}

// If plugin.json's description names an HLD, a marketplace reader meets a word nothing there explains; if
// its version is no plain x.y.z, no release can be cut from it.
func TestDocsNamesPluginManifest(t *testing.T) {
	var manifest struct{ Description, Version string }
	if err := json.Unmarshal([]byte(docsNamesRead(t, ".claude-plugin/plugin.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Description == "" || strings.Contains(manifest.Description, "HLD") {
		t.Errorf("plugin.json's description is %q; want one with no HLD in it", manifest.Description)
	}
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(manifest.Version) {
		t.Errorf("plugin.json's version is %q, want x.y.z", manifest.Version)
	}
}

const docsNamesSkill = "skills/swarm-dev/SKILL.md"

// docsNamesSkillParts is the skill's front matter and body.
func docsNamesSkillParts(t *testing.T) (front, body string) {
	t.Helper()
	parts := strings.SplitN("\n"+docsNamesRead(t, docsNamesSkill), "\n---\n", 3)
	if len(parts) != 3 {
		t.Fatalf("%s has no front matter", docsNamesSkill)
	}
	return parts[1], parts[2]
}

// If the skill names a subcommand swarm.sh lacks, a placeholder for one, or a slash command that is
// neither the plugin's nor Claude Code's own, it tells the user to run what does not exist.
func TestDocsNamesSkillNamesRealCommands(t *testing.T) {
	text := docsNamesRead(t, docsNamesSkill)
	subs := regexp.MustCompile("swarm\\.sh ([^ `\n]*)").FindAllStringSubmatch(text, -1)
	slashes := regexp.MustCompile("`/(?:swarm-dev:)?([^`/ \n]*)[^`/\n]*`").FindAllStringSubmatch(text, -1)
	if len(subs) == 0 || len(slashes) == 0 {
		t.Fatalf("%s names %d subcommands and %d slash commands; want some of each", docsNamesSkill, len(subs), len(slashes))
	}
	for _, m := range subs {
		if !slices.Contains(commandsNames(entries), m[1]) {
			t.Errorf("%s: %q names no swarm.sh command", docsNamesSkill, m[0])
		}
	}
	for _, m := range slashes {
		if _, err := os.Stat(filepath.Join(docsNamesRepo, "commands", m[1]+".md")); err != nil && m[1] != "login" && m[1] != "clear" {
			t.Errorf("%s: %s is no plugin command and no built-in one", docsNamesSkill, m[0])
		}
	}
}

// If the skill's name or a trigger phrase goes, Claude Code stops loading it when a user asks how to use
// swarm-dev.
func TestDocsNamesSkillTriggers(t *testing.T) {
	front, _ := docsNamesSkillParts(t)
	var description string
	for _, line := range strings.Split(front, "\n") {
		if strings.HasPrefix(line, "description:") {
			description = line
		}
	}
	for _, phrase := range []string{"how to use swarm-dev", "set up a project", "why /swarm-dev:swarm stopped"} {
		if !strings.Contains(description, phrase) {
			t.Errorf("%s's description does not say %q", docsNamesSkill, phrase)
		}
	}
	if !slices.Contains(strings.Split(front, "\n"), "name: swarm-dev") {
		t.Errorf("%s's front matter does not name it swarm-dev", docsNamesSkill)
	}
}

// If the skill's body grows, names a board path a project may keep elsewhere, or repeats a line of the
// docs that then changes only there, it costs every session that loads it and goes stale. docs/method.md
// is read whole too, so it stays short.
func TestDocsNamesSkillStaysShort(t *testing.T) {
	_, body := docsNamesSkillParts(t)
	if n := strings.Count(strings.TrimRight(body, "\n"), "\n") + 1; n >= 60 {
		t.Errorf("%s's body has %d lines, want under 60", docsNamesSkill, n)
	}
	board := regexp.MustCompile(`(?:^|[^A-Za-z_])(?:docs|board)/`)
	for _, line := range strings.Split(strings.ReplaceAll(body, "${CLAUDE_PLUGIN_ROOT}/docs/", ""), "\n") {
		if board.MatchString(line) {
			t.Errorf("%s names a docs/ or board/ path: %s", docsNamesSkill, line)
		}
	}
	skill := strings.Split(docsNamesRead(t, docsNamesSkill), "\n")
	for _, rel := range append(docsNamesReference(t), "README.md", "docs/method.md") {
		for _, line := range strings.Split(docsNamesRead(t, rel), "\n") {
			if utf8.RuneCountInString(line) >= 40 && slices.Contains(skill, line) {
				t.Errorf("%s copies a line of %s: %s", docsNamesSkill, rel, line)
			}
		}
	}
	if n := strings.Count(docsNamesRead(t, "docs/method.md"), "\n"); n > 150 {
		t.Errorf("docs/method.md has %d lines, want at most 150", n)
	}
}

// If commands/swarm.md stops naming a kind with its cause, or its list of causes is not the one intervene
// takes, the lead logs a step-in with a cause it guessed, or has a right one refused.
func TestDocsNamesInterveneCauses(t *testing.T) {
	text := docsNamesRead(t, "commands/swarm.md")
	for _, kind := range intervene.Kinds {
		if n := docsNamesLines(text, "swarm.sh intervene "+kind+` <cause> "`); n != 1 {
			t.Errorf("commands/swarm.md names %s with a <cause> on %d lines, want 1", kind, n)
		}
	}
	_, list, _ := strings.Cut(text, "The cause says why, one of:")
	list, _, ok := strings.Cut(list, "when none fits")
	if !ok {
		t.Fatal("commands/swarm.md has no `The cause says why, one of: ... when none fits` list")
	}
	var listed []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(list, -1) {
		listed = append(listed, m[1])
		if !slices.Contains(intervene.Causes, m[1]) {
			t.Errorf("commands/swarm.md lists the cause `%s`, which intervene refuses", m[1])
		}
	}
	for _, cause := range intervene.Causes {
		if !slices.Contains(listed, cause) {
			t.Errorf("commands/swarm.md does not list the cause `%s`", cause)
		}
	}
}

// docsNamesPortRows is each row of docs/port/names.tsv of one kind: its name and its where.
func docsNamesPortRows(t *testing.T, kind string) [][2]string {
	t.Helper()
	var rows [][2]string
	for _, line := range strings.Split(strings.TrimSuffix(docsNamesRead(t, "docs/port/names.tsv"), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || !slices.Contains([]string{"command", "setting", "removed-setting", "hook"}, f[0]) {
			t.Errorf("docs/port/names.tsv: a row is not <kind> TAB <name> TAB <where>: %q", line)
		} else if f[0] == kind {
			rows = append(rows, [2]string{f[1], f[2]})
		}
	}
	if len(rows) == 0 {
		t.Fatalf("docs/port/names.tsv has no %s row", kind)
	}
	return rows
}

// If a command docs/port/names.tsv freezes is renamed or dropped, a user's script or a board that runs it
// breaks: this goes red, naming it.
func TestDocsNamesPortCommands(t *testing.T) {
	for _, row := range docsNamesPortRows(t, "command") {
		if !slices.Contains(commandsNames(entries), row[0]) {
			t.Errorf("docs/port/names.tsv: command %s is gone: the table has no entry for it", row[0])
		}
	}
}

// If a hook docs/port/names.tsv freezes is no longer run on its event, or its script is gone, the guard or
// an agent's state report stops with no error: this goes red, naming it. bin/gh-shim/gh runs on no event:
// swarm.sh puts it on PATH.
func TestDocsNamesPortHooks(t *testing.T) {
	var file struct {
		Hooks map[string][]struct{ Hooks []struct{ Command string } }
	}
	if err := json.Unmarshal([]byte(docsNamesRead(t, "hooks/hooks.json")), &file); err != nil {
		t.Fatal(err)
	}
	var run []string
	for event, groups := range file.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				run = append(run, event+" "+strings.NewReplacer(`"${CLAUDE_PLUGIN_ROOT}/`, "", `"`, "").Replace(h.Command))
			}
		}
	}
	for _, row := range docsNamesPortRows(t, "hook") {
		name, script := row[0], row[0]
		if row[1] == "hooks/hooks.json" {
			script = strings.Fields(name)[1]
			if !slices.Contains(run, name) {
				t.Errorf("docs/port/names.tsv: hook %q is gone: hooks/hooks.json no longer runs it on that event", name)
			}
		}
		info, err := os.Stat(filepath.Join(docsNamesRepo, script))
		if err != nil || !info.Mode().IsRegular() || script == name && info.Mode()&0o111 == 0 {
			t.Errorf("docs/port/names.tsv: hook %q is gone: %s is missing, or is run from PATH and is no executable", name, script)
		}
	}
}

// docsNamesStory writes a story of the board under root and gives root's frame.
func docsNamesStory(t *testing.T, root, slug, front string) []string {
	t.Helper()
	nextTestWrite(t, filepath.Join(root, "docs", "stories", slug+".md"), "---\nkind: code\n"+front+"\n---\n\n# "+slug+"\n")
	return []string{envProject + "=" + root, "SWARMDEV_BOARD=" + root + "/docs", "SWARMDEV_CFG_repos_dir=" + root + "/repos",
		"SWARMDEV_CFG_queue_minutes=30", "SWARMDEV_AGENT_KINDS=code docs chore", "SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog"}
}

// If next's idle line for a dependency a story does not need is reworded, or next reads the stories from
// another folder and prints none, the lead has no line commands/swarm.md tells it how to handle. b shares a
// file and its part's first word with a, and its needs: names another story: neither holds the line back.
func TestDocsNamesIdleLineAsPrinted(t *testing.T) {
	t.Setenv(nextEnvHerdr, "")
	t.Setenv(envReportEnd, "")
	root := t.TempDir()
	docsNamesStory(t, root, "a", "status: ready\ntouches: [x.sh:f run, y.sh]")
	environ := docsNamesStory(t, root, "b", "status: blocked\ndepends_on: [a]\nneeds: z (its run flag)\ntouches: [x.sh:f check]")
	quoted := regexp.MustCompile("`(idle: <story> waits on <dep>[^`]*)`").FindStringSubmatch(docsNamesRead(t, "commands/swarm.md"))
	if quoted == nil {
		t.Fatal("commands/swarm.md quotes no `idle: <story> waits on <dep> ...` line")
	}
	want := strings.NewReplacer("<story>", "b", "<dep>", "a").Replace(quoted[1])
	r := runFixture(t, environ, "", "_next-form", nextFormIdleWarned)
	if !slices.Contains(strings.Split(r.stdout, "\n"), want) {
		t.Errorf("_next-form %s printed %q (exit %d, stderr %q); want the line commands/swarm.md quotes: %q", nextFormIdleWarned, r.stdout, r.code, r.stderr, want)
	}
}

// If story's clash check reads the stories from another folder, it finds no clash and two stories that
// change one part build at once; if it counts the list files a merge keeps both sides of, stories that only
// add rows wait on each other. Two ready stories of two epics share both here: the row names the code part alone.
func TestDocsNamesStoryClashRows(t *testing.T) {
	const lists = "docs/port/names.tsv:row x, docs/port/locks.tsv:x row"
	root := t.TempDir()
	docsNamesStory(t, root, "a", "status: ready\nepic: e1\ntouches: ["+lists+", bin/x.sh:f]")
	environ := docsNamesStory(t, root, "b", "status: ready\nepic: e2\ntouches: ["+lists+", bin/x.sh:f check]")
	var stderr bytes.Buffer
	w := storyWire{c: &call{stderr: &stderr, frame: readFrame(environ), store: store.Files{}}, slug: "a"}
	rows, err := w.rows()
	want := []touchesrows.Row{{Slug: "b", Epic: "e2", Status: "ready", Entries: []string{"bin/x.sh:f check"}}}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Errorf("story's rows for a: %v, %v (stderr %q); want b's alone, on bin/x.sh:f check", rows, err, stderr.String())
	}
}
