package main

// docs_text_test.go is the doc check: the docs name only what swarm.sh and the repo have, every link's
// #anchor is a heading, and no line is so long that parallel PRs clash on it. It reads files and starts
// nothing. The tree is walked, not asked of git, so it runs the same on a copy with no .git.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/config"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// docsTextRepo is the repo's root, from this package's folder.
	docsTextRepo = "../.."
	// docsTextLineCap is under the shortest line a replay of the docs' conflicts found hot (155 words).
	docsTextLineCap = 150
	// docsTextQuoted is the one finding the docs keep: status's own line, `hooks on <v>, swarm.sh on <w>`,
	// which the doc quotes and which names no command.
	docsTextQuoted = "docs/reference-lead.md\tswarm.sh on"
)

// The forms the docs name things in. Each one's first group ends the text it reads; what may stand
// before and after it is docsTextFind's.
var (
	docsTextCommand   = regexp.MustCompile(`swarm\.sh[ \t]+([a-z][\pL\pN_-]*)`)
	docsTextConfigKey = regexp.MustCompile(`swarm\.sh[ \t]+config[ \t]+([a-z][\pL\pN_-]*)`)
	docsTextPath      = regexp.MustCompile(`(?:\./)?((?:bin|cmd|commands|docs|hooks|internal|scripts|skills|templates|tests|\.claude-plugin|\.github)/[\pL\pN_./*-]*)`)
	docsTextGoMod     = regexp.MustCompile(`(?:\./)?((?:[\pL\pN_.*-]+/)*go\.mod)`)

	// A word that is itself a path (shellcheck bin/swarm.sh hooks/*.sh) is no command.
	docsTextIsPath = regexp.MustCompile(`^[\pL\pN_.*-]*/`)
	// A sentence's closing .,:; may follow go.mod, but go.mod.bak and go.modx are other names.
	docsTextGoModEnd = regexp.MustCompile(`^[.,:;]*(?:[^\pL\pN_.-]|$)`)

	docsTextSpan        = regexp.MustCompile("`([^`]+)`")
	docsTextLink        = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	docsTextHeading     = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	docsTextHeadingLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	docsTextSlugDrop    = regexp.MustCompile(`[^\pL\pN_ -]`)
	docsTextTableHead   = regexp.MustCompile(`^\|\s*Key\s*\|`)
	docsTextTableKey    = regexp.MustCompile("^\\|\\s*`?([a-z][\\pL\\pN_-]*)`?\\s*\\|")

	docsTextChecked = regexp.MustCompile(`^(?:README\.md|(?:docs|commands)/[^/]+\.md|(?:skills|templates)/.+)$`)
	docsTextCapped  = regexp.MustCompile(`^(?:(?:README|AGENTS)\.md|(?:docs|commands)/[^/]+\.md|(?:skills/swarm-dev|templates)/.+)$`)
)

// docsTextTheirs are the paths of a user's own project that the docs name: the runner wait counts as a test
// run (internal/testrun), and the test files fail-lines reads (internal/faillines).
var docsTextTheirs = []string{"scripts/test.sh", "tests/*_test.sh"}

// docsTextLinksOnly are read for their links alone: AGENTS.md is the lead's, and llms.txt a map.
var docsTextLinksOnly = []string{"AGENTS.md", "llms.txt"}

// docsTextCheck is one run of the check: the docs under root, against repo's tree and these names.
type docsTextCheck struct {
	root, repo     string
	commands, keys []string
	anchors        map[string]map[string]int
	found          []string
}

// docsTextStale is a `file<TAB>text` line for each stale name in the docs under root, sorted, each once.
func docsTextStale(t *testing.T, root string, keys []string) []string {
	t.Helper()
	c := &docsTextCheck{root: root, repo: docsTextRepo, commands: commandsNames(entries), keys: keys, anchors: map[string]map[string]int{}}
	var stale []string
	for _, rel := range docsTextFiles(t, root) {
		linksOnly := slices.Contains(docsTextLinksOnly, rel)
		if !linksOnly && !docsTextChecked.MatchString(rel) {
			continue
		}
		c.found = nil
		text, md := docsTextRead(t, filepath.Join(root, rel)), strings.HasSuffix(rel, ".md")
		switch {
		case linksOnly:
		case md:
			c.markdown(rel, text)
		default:
			c.code(text)
		}
		if md || linksOnly {
			c.links(t, rel, text, linksOnly)
		}
		for _, f := range c.found {
			stale = append(stale, rel+"\t"+f)
		}
	}
	slices.Sort(stale)
	return slices.Compact(stale)
}

// docsTextFiles is each file the checks may read, by its path under root.
func docsTextFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	for _, top := range []string{"README.md", "AGENTS.md", "llms.txt", "docs", "commands", "skills", "templates"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() || d.Name() == ".DS_Store" {
				return err
			}
			rel, err := filepath.Rel(root, path)
			files = append(files, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func docsTextRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func docsTextFence(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "```") }

// docsTextFind gives where re's first group starts and ends at each match in s that no word character
// or character of notAfter comes before, and whose following text passes ok (nil passes any).
func docsTextFind(re *regexp.Regexp, s, notAfter string, ok func(rest string) bool) [][2]int {
	var out [][2]int
	for pos := 0; ; {
		m := re.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			return out
		}
		start, from, to := pos+m[0], pos+m[2], pos+m[3]
		prev, _ := utf8.DecodeLastRuneInString(s[:start])
		word := start > 0 && (prev == '_' || unicode.IsLetter(prev) || unicode.IsNumber(prev) || strings.ContainsRune(notAfter, prev))
		if word || ok != nil && !ok(s[to:]) {
			pos = start + 1
			continue
		}
		out = append(out, [2]int{from, to})
		pos = to
	}
}

// code checks the commands, config keys and repo paths in one code span or line.
func (c *docsTextCheck) code(code string) {
	for _, m := range docsTextFind(docsTextCommand, code, ".-", func(rest string) bool { return !docsTextIsPath.MatchString(rest) }) {
		if name := code[m[0]:m[1]]; !slices.Contains(c.commands, name) {
			c.found = append(c.found, "swarm.sh "+name)
		}
	}
	for _, m := range docsTextFind(docsTextConfigKey, code, ".-", nil) {
		if key := code[m[0]:m[1]]; key != "project" && !slices.Contains(c.keys, key) {
			c.found = append(c.found, "config key "+key)
		}
	}
	for _, m := range docsTextFind(docsTextPath, code, ".~/$-", nil) {
		path := strings.TrimRight(code[m[0]:m[1]], ".,:;")
		if rest := code[m[1]:]; strings.HasPrefix(rest, "<") || strings.HasPrefix(rest, "{") {
			path = path[:strings.LastIndex(path, "/")+1] // a placeholder follows: its directory must exist
		}
		c.path(path)
	}
	for _, m := range docsTextFind(docsTextGoMod, code, ".~/$-", docsTextGoModEnd.MatchString) {
		c.path(code[m[0]:m[1]])
	}
}

// path reports a repo path that is not there. Four may be missing: an own-repo protected directory or
// one above it, which the docs name before a port writes it; the board-only gate, which init writes from
// templates/ci/; a docs/ path templates/docs gives a board; and one of docsTextTheirs.
func (c *docsTextCheck) path(path string) {
	above := strings.TrimRight(path, "/") + "/"
	switch {
	case docsTextGlob(c.repo, path), slices.Contains(docsTextTheirs, path),
		slices.ContainsFunc(merge.OwnList(), func(dir string) bool { return strings.HasPrefix(dir, above) }),
		path == ".github/swarm-board-only.sh" && docsTextGlob(c.repo, "templates/ci/board-only.sh"),
		strings.HasPrefix(path, "docs/") && docsTextGlob(c.repo, "templates/"+path):
		return
	}
	c.found = append(c.found, "path "+path)
}

// docsTextGlob reports whether pattern names something under root: a directory, when it ends in a slash.
func docsTextGlob(root, pattern string) bool {
	paths, _ := filepath.Glob(filepath.Join(root, pattern))
	return slices.ContainsFunc(paths, func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && (info.IsDir() || !strings.HasSuffix(pattern, "/"))
	})
}

// markdown checks a file's paragraphs, fenced lines and settings tables.
func (c *docsTextCheck) markdown(rel, text string) {
	fence, table := false, false
	var para []string
	for _, line := range strings.Split(text, "\n") {
		mark := docsTextFence(line)
		switch {
		case mark || !fence && strings.TrimSpace(line) == "":
			c.prose(rel, para)
			para, table, fence = nil, false, fence != mark
			continue
		case fence:
			c.code(line)
			continue
		}
		para = append(para, line)
		if docsTextTableHead.MatchString(line) {
			table = true
		} else if !strings.HasPrefix(line, "|") {
			table = false
		} else if m := docsTextTableKey.FindStringSubmatch(line); table && m != nil && !slices.Contains(c.keys, m[1]) {
			c.found = append(c.found, "config key "+m[1])
		}
	}
	c.prose(rel, para)
}

// prose checks a paragraph's code spans and link targets. Its lines are joined first, since the docs are
// hard-wrapped: a span or link can open on one line and close on the next.
func (c *docsTextCheck) prose(rel string, para []string) {
	text := strings.Join(para, " ")
	for _, m := range docsTextSpan.FindAllStringSubmatch(text, -1) {
		c.code(m[1])
	}
	for _, m := range docsTextLink.FindAllStringSubmatch(text, -1) {
		if target, _, _ := strings.Cut(m[1], "#"); target != "" && docsTextLocal(m[1]) && !docsTextExists(c.target(rel, target)) {
			c.found = append(c.found, "link "+m[1])
		}
	}
}

// docsTextLocal reports whether a link's target is a file of the tree, not a URL or a placeholder.
func docsTextLocal(link string) bool {
	target, _, _ := strings.Cut(link, "#")
	return !strings.Contains(link, "://") && !strings.HasPrefix(link, "mailto:") && !strings.Contains(target, "<")
}

func docsTextExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// target is the file a link in rel names: rel itself for a bare #anchor.
func (c *docsTextCheck) target(rel, target string) string {
	if target == "" {
		return filepath.Join(c.root, rel)
	}
	return filepath.Join(c.root, filepath.Dir(rel), target)
}

// links checks that each #anchor outside a fence is a heading of its markdown target. A missing target
// is reported for a links-only file; in any other, prose reports it.
func (c *docsTextCheck) links(t *testing.T, rel, text string, linksOnly bool) {
	fence := false
	for _, line := range strings.Split(text, "\n") {
		if docsTextFence(line) {
			fence = !fence
		}
		if fence {
			continue
		}
		for _, m := range docsTextLink.FindAllStringSubmatch(line, -1) {
			if !docsTextLocal(m[1]) {
				continue
			}
			target, slug, _ := strings.Cut(m[1], "#")
			path := c.target(rel, target)
			if !docsTextExists(path) {
				if linksOnly {
					c.found = append(c.found, "link "+m[1])
				}
				continue
			}
			if slug == "" || !strings.HasSuffix(path, ".md") {
				continue
			}
			if c.anchors[path] == nil {
				c.anchors[path] = docsTextSlugs(docsTextRead(t, path))
			}
			if _, ok := c.anchors[path][slug]; !ok {
				c.found = append(c.found, "anchor "+m[1])
			}
		}
	}
}

// docsTextSlugs is the #anchors GitHub gives a file's headings: lowercase, punctuation but - and _
// dropped, each space a -, and -1, -2 on a repeat. A # line inside a code fence is no heading.
func docsTextSlugs(text string) map[string]int {
	seen, fence := map[string]int{}, false
	for _, line := range strings.Split(text, "\n") {
		if docsTextFence(line) {
			fence = !fence
		}
		h := docsTextHeading.FindStringSubmatch(line)
		if fence || h == nil {
			continue
		}
		title := docsTextHeadingLink.ReplaceAllString(h[1], "$1") // a link in a heading: its text
		base := strings.ReplaceAll(docsTextSlugDrop.ReplaceAllString(strings.ToLower(title), ""), " ", "-")
		slug := base
		for _, taken := seen[slug]; taken; _, taken = seen[slug] {
			seen[base]++
			slug = base + "-" + strconv.Itoa(seen[base])
		}
		seen[slug] = 0
	}
	return seen
}

// docsTextLong is a `file:line<TAB><n> words` line for each line past the cap outside a code fence, sorted.
func docsTextLong(t *testing.T, root string) []string {
	t.Helper()
	var long []string
	for _, rel := range docsTextFiles(t, root) {
		if !docsTextCapped.MatchString(rel) {
			continue
		}
		fence := false
		for i, line := range strings.Split(docsTextRead(t, filepath.Join(root, rel)), "\n") {
			if docsTextFence(line) {
				fence = !fence
			} else if n := len(strings.Fields(line)); !fence && n > docsTextLineCap {
				long = append(long, rel+":"+strconv.Itoa(i+1)+"\t"+strconv.Itoa(n)+" words")
			}
		}
	}
	slices.Sort(long)
	return long
}

// docsTextSame fails with what is missing from got and what is in it by mistake.
func docsTextSame(t *testing.T, got, want []string) {
	t.Helper()
	slices.Sort(want)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("not found: %s", w)
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("found: %s", g)
		}
	}
}

// If a doc names a command, setting or path that is gone, or links to a file or heading that is, a reader
// follows it nowhere: this goes red, naming the doc and the text. Fix the doc.
func TestDocsTextNamesWhatExists(t *testing.T) {
	docsTextSame(t, docsTextStale(t, docsTextRepo, config.Keys()), []string{docsTextQuoted})
}

// If a docs line outside a code fence runs past the cap, two PRs that extend it conflict, as git conflicts
// by line: this goes red. Put each sentence, list item or block on its own line.
func TestDocsTextLineCap(t *testing.T) {
	docsTextSame(t, docsTextLong(t, docsTextRepo), nil)
}

// If the check stops seeing one kind of stale name, or takes a real one for stale, the test over the repo
// passes on docs that are wrong or fails on ones that are right. Each file holds one kind, with the forms
// beside it that must pass.
func TestDocsTextFindsEachFault(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		// A line ending in swarm.sh does not make the next line's first word a command.
		"templates/Board.base": "note: swarm.sh\nreads this\n",
		"templates/.DS_Store":  "\x00\x80\xff `swarm.sh nosuch`",
		"README.md": "Run `swarm.sh nosuch`, `swarm.sh status2`, `swarm.sh config merge2` or `swarm.sh status`, then `swarm.sh cost` (removed, prints a pointer).\n" +
			"See [the method](docs/method.md) and [gone](docs/nosuch.md), `bin/lib/nosuch.sh`, `./bin/gone.sh` and `./bin/swarm.sh`.\n" +
			"`docs/epics/<slug>.md` lives on the board, as does `docs/stories/`; `docs/nosuch/<slug>.md` does not.\n" +
			"init writes `.github/swarm-board-only.sh`, not `.github/nosuch.sh`; `docs/method.md/` is no folder.\n" +
			"See [building](docs/anchors.md#buildin), [the second](docs/anchors.md#building-1) and [a base](templates/Board.base#L1).\n",
		"docs/anchors.md": "# Anchors\n\n## Building\n\n## Building\n\n## The `swarm.sh merge` command, § 2\n\n```bash\n# comment\n```\n\n" +
			"[Up](#anchors), [the third](#the-swarmsh-merge-command--2), [a comment](#comment) and [gone](#nosuch).\n",
		// Read for their links alone, so AGENTS.md's unknown command passes.
		"AGENTS.md": "Run `swarm.sh nosuch`, see [the lead](docs/anchors.md#the-lead), [building](docs/anchors.md#building)\nand [gone](docs/nosuch.md#building).\n",
		"llms.txt":  "- [anchors](docs/anchors.md)\n- [building](docs/anchors.md#buildingz)\n",
		// A setting table ends at a blank line: the next table's names are no keys.
		"docs/method.md": "| Key | Default | What it does |\n|---|---|---|\n| `merge` | `human` | ok |\n| `nosuch_key` | `0` | stale |\n| plain_key | 0 | stale |\n\n" +
			"| Command | What it does |\n|---|---|\n| `status` | no key |\n",
		// A span wrapped over two lines is code, and the prose between two such spans is not.
		"docs/wrap.md": "Run `swarm.sh\nnosuch <slug>` or `swarm.sh drop\n<slug>` then swarm.sh realnope and `swarm.sh next`.\n\n" +
			"```bash\nshellcheck bin/swarm.sh hooks/*.sh\nbin/swarm.sh nosuch1\n\"${SWARM_HOME}/bin/swarm.sh\" status\n```\n",
		// An own-repo protected package need not exist yet, nor the folder above it; a file under one must.
		"docs/go.md": "Stale: `cmd/nope/main.go`, `internal/nope/x.go`, `internal/gaurd/`, `internal/guard/nope.go`, `tools/go.mod` and `tools/*/go.mod`.\n" +
			"Real: `cmd/swarm/main.go`, `go.mod`, `go.sum`, `internal/guard/` and `internal/`.\n" +
			"A user's own: `bash scripts/test.sh` and `tests/*_test.sh`, not `scripts/tests.sh` or `tests/nosuch_test.sh`.\n\n" +
			"```bash\n# Edit nope/go.mod. Then read go.mod, and other/go.mod.bak or other/go.modx is another name.\n```\n",
		// Not one of the scanned places.
		"docs/sub/deep.md": "Run `swarm.sh nosuch`.\n",
	} {
		nextTestWrite(t, filepath.Join(root, rel), text)
	}
	docsTextSame(t, docsTextStale(t, root, config.Keys()), []string{
		"README.md\tswarm.sh nosuch", "README.md\tswarm.sh status2", "README.md\tconfig key merge2", "README.md\tpath bin/lib/nosuch.sh",
		"README.md\tpath bin/gone.sh", "README.md\tpath docs/nosuch/", "README.md\tlink docs/nosuch.md", "README.md\tanchor docs/anchors.md#buildin",
		"README.md\tpath .github/nosuch.sh", "README.md\tpath docs/method.md/",
		"docs/anchors.md\tanchor #comment", "docs/anchors.md\tanchor #nosuch",
		"docs/go.md\tpath cmd/nope/main.go", "docs/go.md\tpath internal/nope/x.go", "docs/go.md\tpath internal/gaurd/", "docs/go.md\tpath internal/guard/nope.go",
		"docs/go.md\tpath tools/go.mod", "docs/go.md\tpath tools/*/go.mod", "docs/go.md\tpath nope/go.mod",
		"docs/go.md\tpath scripts/tests.sh", "docs/go.md\tpath tests/nosuch_test.sh",
		"docs/method.md\tconfig key nosuch_key", "docs/method.md\tconfig key plain_key",
		"docs/wrap.md\tswarm.sh nosuch", "docs/wrap.md\tswarm.sh nosuch1",
		"AGENTS.md\tanchor docs/anchors.md#the-lead", "AGENTS.md\tlink docs/nosuch.md#building", "llms.txt\tanchor docs/anchors.md#buildingz",
	})
}

// If the known settings are not the ones handed in, a setting a PR adds fails its own docs.
func TestDocsTextKnowsAnAddedSetting(t *testing.T) {
	root := t.TempDir()
	nextTestWrite(t, filepath.Join(root, "README.md"), "Run `swarm.sh config added_key` and `swarm.sh config nosuchkey`.\n")
	docsTextSame(t, docsTextStale(t, root, append(config.Keys(), "added_key")), []string{"README.md\tconfig key nosuchkey"})
}

// If the cap moves, a scanned place is left out, or a fence is read wrongly, long lines pass or commands'
// output fails: a line one word past the cap is named before a fence and after its indented close, and a
// line at the cap, a fenced one and a file outside the scanned places are not.
func TestDocsTextFindsLongLines(t *testing.T) {
	root := t.TempDir()
	words := func(n int) string { return strings.Repeat("w ", n) + "\n" }
	var want []string
	for _, rel := range []string{"README.md", "AGENTS.md", "docs/a.md", "commands/c.md", "skills/swarm-dev/refs/s.md", "templates/docs/t.md"} {
		nextTestWrite(t, filepath.Join(root, rel), "# Head\n\n  "+words(151)+words(150)+"\n```\n"+words(300)+"\n  ```\n"+words(151))
		want = append(want, rel+":3\t151 words", rel+":10\t151 words")
	}
	for _, rel := range []string{"docs/sub/deep.md", "skills/other/o.md", "tests/t.md", "llms.txt"} {
		nextTestWrite(t, filepath.Join(root, rel), words(151))
	}
	docsTextSame(t, docsTextLong(t, root), want)
}
