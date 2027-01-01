package boardpr

// The warning for a link to a file the board PR deletes, over checks_test.go's fixture with real git.

import (
	"bytes"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const linksTestKind = "board-pr: fix-docs is a story-scope edit PR: no codex-review\n"

// linksTestWarn is the warning for a link at, a <file>:<line>, to the file gone.
func linksTestWarn(at, gone string) string {
	return "warning: " + at + " links to " + gone + ", exit: change that link in a PR that merges first\n"
}

// linksTestRepo counts the git ls-files calls that list the files to read for links.
type linksTestRepo struct {
	iface.Repo
	lists int
}

func (r *linksTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if slices.Contains(call.Args, linksDocs) {
		r.lists++
	}
	return r.Repo.Run(call)
}

// If open missed a link to a file its PR deletes or moves, named the wrong file or line, warned of a
// link in a code fence or to a file that stays, refused the PR, or listed the docs with nothing
// deleted, a row goes red.
func TestLinksOpen(t *testing.T) {
	startGitEnv(t)
	const gone = "board/hld/plan.md"
	remove := boardPRCasesPut(map[string]string{gone: ""})
	for _, tc := range []struct {
		name  string
		base  map[string]string
		setup func(t *testing.T, f checksFx)
		want  string
		lists int
	}{
		{"a file AGENTS.md links to", map[string]string{"AGENTS.md": "# Agents\n\nSee [the plan](board/hld/plan.md).\n"}, remove,
			linksTestWarn("AGENTS.md:3", gone), 1},
		{"a file nothing links to", map[string]string{"AGENTS.md": "See [the board](board/stories/README.md), not board/hld/plan.md.\n"}, remove, "", 1},
		{"a link with a heading, from another folder and from llms.txt", map[string]string{
			"docs/a.md": "[x](../board/hld/plan.md#goal)\n", "llms.txt": "- [plan](board/hld/plan.md)\n", "docs/b.txt": "[x](../board/hld/plan.md)\n"}, remove,
			linksTestWarn("docs/a.md:1", gone) + linksTestWarn("llms.txt:1", gone), 1},
		{"a link inside a code fence", map[string]string{"AGENTS.md": "```\n[x](board/hld/plan.md)\n```\n"}, remove, "", 1},
		{"a moved file", map[string]string{"AGENTS.md": "[x](board/hld/plan.md) [y](board/hld/new.md)\n"}, func(t *testing.T, f checksFx) {
			if err := os.Rename(f.wt+"/"+gone, f.wt+"/board/hld/new.md"); err != nil {
				t.Fatal(err)
			}
		}, linksTestWarn("AGENTS.md:1", gone), 1},
		{"no deleted file", map[string]string{"AGENTS.md": "[x](board/hld/plan.md)\n"}, boardPRCasesPut(map[string]string{gone: "# Changed\n"}), "", 0},
		{"a symlink to the file that links", map[string]string{"AGENTS.md": "[x](/board/hld/plan.md)\n"}, func(t *testing.T, f checksFx) {
			remove(t, f)
			startSymlink(t, "../AGENTS.md", f.wt+"/board/CLAUDE.md")
		}, linksTestWarn("AGENTS.md:1", gone), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := maps.Clone(tc.base)
			base[gone] = "---\nstatus: draft\n---\n\n# Plan\n\nLong enough that a move of it reads as a rename.\n"
			f := checksBuild(t, checksCase{base: base, setup: tc.setup})
			var errs bytes.Buffer
			d := openDeps(f, openHost(), &errs)
			repo := &linksTestRepo{Repo: d.Repo}
			d.Repo = repo
			url, err := d.Open(checksTestName, "T", f.root+"/body.md")
			if err != nil || url != publishTestURL {
				t.Fatalf("Open = %q, %v; want %q", url, err, publishTestURL)
			}
			if want := tc.want + linksTestKind; errs.String() != want {
				t.Errorf("stderr %q; want %q", errs.String(), want)
			}
			if repo.lists != tc.lists {
				t.Errorf("listed the docs %d times; want %d", repo.lists, tc.lists)
			}
		})
	}
}

// If a form of link Markdown allows were missed, or a fence read as ending early or never, a row goes red.
func TestLinksIn(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"two on one line", "[a](x.md), [b](../y.md)", "1:docs/x.md 1:y.md"},
		{"a title, a query and an escape", "[a](x.md \"X\")\n[b](y.md?plain=1#L2)\n[c](a%20b.md)", "1:docs/x.md 2:docs/y.md 3:docs/a b.md"},
		{"angle brackets and round ones", "[a](<a b.md>) [b](x(1).md)", "1:docs/a b.md 1:docs/x(1).md"},
		{"from the repo's root", "[a](/board/x.md)", "1:board/x.md"},
		{"a reference", "[a][x]\n\n[x]: x.md#h", "3:docs/x.md"},
		{"an image in a link", "[![i](i.png)](x.md)", "1:docs/i.png 1:docs/x.md"},
		{"a longer fence that holds a shorter one", "````md\n```\n[a](x.md)\n```\n````\n[b](y.md)", "6:docs/y.md"},
		{"a ~~~ fence, indented", "- a\n  ~~~sh\n  ```\n  [a](x.md)\n  ~~~\n[b](y.md)", "6:docs/y.md"},
		{"``` in a line of text", "```a``` is no fence\n[b](y.md)", "2:docs/y.md"},
	} {
		var got []string
		for _, l := range linksIn("docs/a.md", tc.text) {
			got = append(got, string(rune('0'+l.line))+":"+l.target)
		}
		if g := strings.Join(got, " "); g != tc.want {
			t.Errorf("%s: %q; want %q", tc.name, g, tc.want)
		}
	}
}

// If a list git does not give, or a file that cannot be read, passed as "no links", the lead would take
// silence for an answer: a row goes red.
func TestLinksUnknown(t *testing.T) {
	const changes = linksGone + "\tboard/hld/plan.md"
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		end  iface.GitResult
		want string
	}{
		{"git fails", iface.GitResult{Code: 128, Stderr: "fatal: no\n"},
			"fatal: no\nwarning: cannot list the .md files in " + dir + ", so whether one links to a file this PR deletes is unknown\n"},
		{"a file that is gone", iface.GitResult{Stdout: "gone.md\x00"},
			"warning: cannot read gone.md, so whether it links to a file this PR deletes is unknown\n"},
		{"no .md file", iface.GitResult{}, ""},
	} {
		var errs bytes.Buffer
		d := checksDeps(checksFx{}, &errs)
		d.Repo = &startRepo{ends: map[string]iface.GitResult{"ls-files": tc.end}}
		d.linksWarn(dir, changes)
		if errs.String() != tc.want {
			t.Errorf("%s: stderr %q; want %q", tc.name, errs.String(), tc.want)
		}
	}
}
