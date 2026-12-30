// This file is in the external package, as it builds the section's context with internal/flow, which
// imports sections.
package sections_test

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/flow"
	"github.com/redscaresu/swarm-dev/internal/sections"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

const flowModelFitTestURL = "https://github.com/o/r/pull/"

// flowModelFitTestNow is 2026-11-01T00:00:00Z as SWARM_DASH_NOW takes it: no merge below still waits for
// its rework.
const flowModelFitTestNow = "1793491200"

// The tables' headers, the line after them, and the measures of the cells most cases share: a count
// alone, and the five s stories'.
const (
	flowModelFitTestCells = "stories\tcost_per_merged_usd\tfirst_attempt_merge_rate\tmean_attempts\tfindings_per_pr\trework\tescaped\tstart_to_merge_min\n"
	flowModelFitTestHead  = "model\teffort\tkind\trisk\tsize\tarea\t" + flowModelFitTestCells
	flowModelFitTestRisk  = "\nby_risk\teffort\tkind\trisk\t" + flowModelFitTestCells
	flowModelFitTestSubs  = "\nsubagents\teffort\tsubagent_cost_usd\tbuild_cost_usd\tsubagent_share\n"
	flowModelFitTestFoot  = "\nA cell or by_risk row with fewer than 5 stories prints its count alone: too few to judge.\n"
	flowModelFitTestFew   = "\t-\t-\t-\t-\t-\t-\t-\n"
	flowModelFitTestFive  = "\t5\t2.25\t75%\t1.2\t0.8\t2\t2\t420\n"
	flowModelFitTestT     = "sonnet\tmedium\tdocs\t-\tnone\troot\t2" + flowModelFitTestFew
	flowModelFitTestTRisk = "sonnet\tmedium\tdocs\t-\t2" + flowModelFitTestFew
)

// flowModelFitTestSub is the subagents table: s1's build alone ran any, $0.50 of its $2.50.
const flowModelFitTestSub = flowModelFitTestSubs + "opus\thigh\t0.50\t2.50\t20%\n"

// flowModelFitTestCols are the columns the section reads, and flowModelFitTestBuild is one build's row in
// them, written as words with - for an empty cell and a PR as its number.
var flowModelFitTestCols = strings.Fields("date slug kind risk model effort cost_usd subagent_cost_usd attempts findings_fixed pr pr_state started merged_at story_merged rework")

func flowModelFitTestBuild(words string) map[string]string {
	row := map[string]string{}
	for i, w := range strings.Fields(words) {
		if w != "-" {
			row[flowModelFitTestCols[i]] = w
		}
	}
	if row["pr"] != "" {
		row["pr"] = flowModelFitTestURL + row["pr"]
	}
	return row
}

// flowModelFitTestBuilds is outcomes' rows. s3 was built on opus, then escalated to fable; s4's PR is
// open; PRs 1 and 3 were reworked. t1 and t2 are docs stories on sonnet.
func flowModelFitTestBuilds() []map[string]string {
	var rows []map[string]string
	for _, b := range []string{
		"2026-10-02 s1 code - opus high 2.00 0.50 1 2 1 MERGED 2026-10-02T10:00:00Z 2026-10-02T12:00:00Z true 1",
		"2026-10-02 s2 code - opus high 1.00 0.00 1 0 2 MERGED 2026-10-02T10:00:00Z 2026-10-02T11:00:00Z true 0",
		"2026-10-02 s3 code - opus high 1.00 0.00 1 0 3 MERGED 2026-10-02T10:00:00Z 2026-10-03T10:00:00Z true -",
		"2026-10-03 s3 code - fable xhigh 3.00 0.00 2 1 3 MERGED 2026-10-03T08:00:00Z 2026-10-03T10:00:00Z true 1",
		"2026-10-02 s4 code - opus high 1.00 0.00 1 1 4 OPEN 2026-10-02T10:00:00Z - false -",
		"2026-10-10 s5 code - opus high 0.50 0.00 1 0 5 MERGED 2026-10-10T09:00:00Z 2026-10-10T10:00:00Z true 0",
		"2026-10-02 t1 docs - sonnet medium 0.20 0.00 1 0 6 MERGED 2026-10-02T10:00:00Z 2026-10-02T12:00:00Z true 0",
		"2026-10-02 t2 docs - sonnet medium 0.20 0.00 1 0 - - 2026-10-02T10:00:00Z - false -",
	} {
		rows = append(rows, flowModelFitTestBuild(b))
	}
	return rows
}

// flowModelFitTestStories is each story's text, as the board has it. The s stories' touches hold a note
// in parentheses and functions after a file, which are no files of their own; Makefile and LICENSE are
// files at the root, as the project has both.
func flowModelFitTestStories() map[string]string {
	stories := map[string]string{
		"t1": "touches: [docs/b.md, Makefile, LICENSE]\n",
		"t2": "touches: [docs/a.md:f, g, h, Makefile, LICENSE]\n",
	}
	for _, s := range []string{"s1", "s2", "s3", "s4", "s5"} {
		stories[s] = "estimate_lines: 150\ntouches: [bin/lib/x.py (new, renamed), bin/y.sh:f, g, h, i, docs/z.md]\n"
	}
	return stories
}

// flowModelFitTestRun is what the section prints over rows, with the context flow builds from them and
// from text, in the project folder p.
func flowModelFitTestRun(t *testing.T, p string, rows []map[string]string, text func(string) string) string {
	t.Helper()
	t.Setenv("SWARM_FINDING_REVIEWERS", "codex escaped")
	t.Setenv("SWARM_DASH_NOW", flowModelFitTestNow)
	tsv := strings.Join(flowModelFitTestCols, "\t")
	for _, r := range rows {
		cells := make([]string, len(flowModelFitTestCols))
		for i, c := range flowModelFitTestCols {
			cells[i] = r[c]
		}
		tsv += "\n" + strings.Join(cells, "\t")
	}
	args, fields := flow.Context(flow.Given{Rows: tsv, Since: "2026-10-01", Until: "9999-12-30", Project: p, Findings: p + "/.swarm/findings.tsv",
		Text: text, RepoDir: func(string) (string, error) { return p, nil }})
	env := map[string]string{}
	for _, f := range fields {
		env[f.Key] = f.Value
	}
	section, ok := sections.Lookup(sections.FlowRunner, "model_fit")
	if !ok {
		t.Fatal("flow has no section model_fit")
	}
	var out, errOut bytes.Buffer
	code := section.Run(sections.Input{Name: "model_fit", Args: args, Getenv: func(k string) string { return env[k] },
		Store: store.Files{}, Stdout: &out, Stderr: &errOut})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 0 and no stderr", code, out.String(), errOut.String())
	}
	return out.String()
}

// flowModelFitTestProject is a project folder with a Makefile, a LICENSE and findings.tsv, whose escaped
// findings are on PRs 3 and 5.
func flowModelFitTestProject(t *testing.T) string {
	t.Helper()
	p := t.TempDir()
	findings := "2026-10-02\tmissing-case\t" + flowModelFitTestURL + "1\tx\tfixed\tcodex\n" +
		"2026-10-06\tmissed\t" + flowModelFitTestURL + "3\tx\tescaped\tescaped\n2026-10-18\tmissed\t" + flowModelFitTestURL + "5\tx\tescaped\tescaped\n"
	if err := os.Mkdir(filepath.Join(p, ".swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"Makefile": "", "LICENSE": "", ".swarm/findings.tsv": findings} {
		if err := os.WriteFile(filepath.Join(p, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// The s stories are one cell of five: $9.00 over 4 merged stories, 3 of the 4 whose outcome is known
// merged on their first build, 6 builds over 5 stories, 4 findings over 5 PRs and 1,680 minutes over 4.
// If a story still open counts against the rate, one closed unmerged does not, the cell takes s3's
// fable build for its model, a row is judged under five stories or split by the wrong field, a build with
// no cost is free, a merge with no time adds a wait, a rate is printed for merges gh could not read, or
// a note or a function in touches counts as a file, this goes red.
func TestFlowModelFit(t *testing.T) {
	const cell = "opus\thigh\tcode\t-\t<=300\tbin/"
	const risk = "opus\thigh\tcode\t-"
	const high = "opus\thigh\tcode\thigh"
	// Each s story at risk: high, with s1 and s2 planned at 50 lines: two cells of one by_risk row.
	split := func(rows []map[string]string, stories map[string]string) []map[string]string {
		for _, r := range rows {
			if r["slug"][0] == 's' {
				r["risk"] = "high"
			}
		}
		for _, s := range []string{"s1", "s2"} {
			stories[s] = strings.Replace(stories[s], "150", "50", 1)
		}
		return rows
	}
	splitCells := func(third string) string {
		return high + "\t<=100\tbin/\t2" + flowModelFitTestFew + high + "\t<=300\tbin/\t" + third + flowModelFitTestFew
	}
	without := func(rows []map[string]string, slug string) []map[string]string {
		return slices.DeleteFunc(rows, func(r map[string]string) bool { return r["slug"] == slug })
	}
	for _, c := range []struct {
		name  string
		edit  func(rows []map[string]string, stories map[string]string) []map[string]string
		cells string
		risks string
		subs  string
	}{
		{"five stories and two", func(rows []map[string]string, _ map[string]string) []map[string]string { return rows },
			cell + flowModelFitTestFive + flowModelFitTestT, risk + flowModelFitTestFive + flowModelFitTestTRisk, flowModelFitTestSub},
		{"s4 closed unmerged", func(rows []map[string]string, _ map[string]string) []map[string]string {
			rows[4]["pr_state"] = "CLOSED"
			return rows
		}, cell + strings.Replace(flowModelFitTestFive, "75%", "60%", 1) + flowModelFitTestT,
			risk + strings.Replace(flowModelFitTestFive, "75%", "60%", 1) + flowModelFitTestTRisk, flowModelFitTestSub},
		{"gh down", func(rows []map[string]string, _ map[string]string) []map[string]string {
			for _, r := range rows {
				for _, k := range []string{"pr", "pr_state", "merged_at", "story_merged", "rework", "findings_fixed"} {
					delete(r, k)
				}
			}
			return rows
		}, cell + "\t5\t-\t-\t1.2\t-\t0\t0\t-\n" + flowModelFitTestT, risk + "\t5\t-\t-\t1.2\t-\t0\t0\t-\n" + flowModelFitTestTRisk, flowModelFitTestSub},
		{"s5 merged on a PR no build names, and s4 with no cost", func(rows []map[string]string, _ map[string]string) []map[string]string {
			for _, k := range []string{"pr", "pr_state", "merged_at", "rework"} {
				delete(rows[5], k)
			}
			delete(rows[4], "cost_usd")
			delete(rows[4], "subagent_cost_usd")
			return rows
		}, cell + "\t5\t2.00 (1 not in the logs)\t75%\t1.2\t1.0\t2\t1\t540\n" + flowModelFitTestT,
			risk + "\t5\t2.00 (1 not in the logs)\t75%\t1.2\t1.0\t2\t1\t540\n" + flowModelFitTestTRisk, flowModelFitTestSub},
		{"five over two sizes", split, splitCells("3") + flowModelFitTestT, high + flowModelFitTestFive + flowModelFitTestTRisk, flowModelFitTestSub},
		{"four over two sizes", func(rows []map[string]string, stories map[string]string) []map[string]string {
			return without(split(rows, stories), "s5")
		}, splitCells("2") + flowModelFitTestT, high + "\t4" + flowModelFitTestFew + flowModelFitTestTRisk, flowModelFitTestSub},
		{"neighbours that differ in one field", func(rows []map[string]string, stories map[string]string) []map[string]string {
			rows = split(rows, stories)
			for _, b := range []string{"x1 code high opus xhigh 21", "x2 code high opus xhigh 22", "x3 code high opus xhigh 23", "x4 code high opus xhigh 24",
				"x5 code high opus xhigh 25", "m1 code medium opus high 31", "k1 docs high opus high 32", "n1 code high sonnet high 33"} {
				w := strings.Fields(b)
				rows = append(rows, flowModelFitTestBuild("2026-10-02 "+strings.Join(w[:5], " ")+" 1.00 0.00 1 0 "+w[5]+
					" MERGED 2026-10-02T10:00:00Z 2026-10-02T11:00:00Z true 0"))
			}
			return rows
		}, splitCells("3") + "opus\thigh\tcode\tmedium\tnone\tnone\t1" + flowModelFitTestFew + "opus\thigh\tdocs\thigh\tnone\tnone\t1" + flowModelFitTestFew +
			"opus\txhigh\tcode\thigh\tnone\tnone\t5\t1.00\t100%\t1.0\t0.0\t0\t0\t60\nsonnet\thigh\tcode\thigh\tnone\tnone\t1" + flowModelFitTestFew + flowModelFitTestT,
			high + flowModelFitTestFive + "opus\thigh\tcode\tmedium\t1" + flowModelFitTestFew + "opus\thigh\tdocs\thigh\t1" + flowModelFitTestFew +
				"opus\txhigh\tcode\thigh\t5\t1.00\t100%\t1.0\t0.0\t0\t0\t60\nsonnet\thigh\tcode\thigh\t1" + flowModelFitTestFew + flowModelFitTestTRisk, flowModelFitTestSub},
	} {
		t.Run(c.name, func(t *testing.T) {
			stories := maps.Clone(flowModelFitTestStories())
			rows := c.edit(flowModelFitTestBuilds(), stories)
			got := flowModelFitTestRun(t, flowModelFitTestProject(t), rows, func(slug string) string { return stories[slug] })
			want := flowModelFitTestHead + c.cells + flowModelFitTestRisk + c.risks + c.subs + flowModelFitTestFoot
			if got != want {
				t.Errorf("the section printed:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// flowModelFitTestGit runs git in p as user t, with no config of the user's.
func flowModelFitTestGit(t *testing.T, p string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", p, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// gone was planned at 400 lines in skills/ and templates/, one file each, so its area is the first named,
// then a commit deleted it. If its text is no longer read from git, its cell is none and none.
func TestFlowModelFitDeletedStory(t *testing.T) {
	p := t.TempDir()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": filepath.Dir(p)} {
		t.Setenv(k, v)
	}
	stories := filepath.Join(p, "docs", "stories")
	if err := os.MkdirAll(stories, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stories, "gone.md"),
		[]byte("---\nkind: code\nestimate_lines: 400\ntouches: [skills/x/SKILL.md, templates/a.md]\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	flowModelFitTestGit(t, p, "init", "-q")
	flowModelFitTestGit(t, p, "add", "-A")
	flowModelFitTestGit(t, p, "commit", "-qm", "add")
	flowModelFitTestGit(t, p, "rm", "-q", "docs/stories/gone.md")
	flowModelFitTestGit(t, p, "commit", "-qm", "merged")
	if err := os.MkdirAll(stories, 0o755); err != nil { // the board is still there, without the story
		t.Fatal(err)
	}
	rows := []map[string]string{flowModelFitTestBuild("2026-10-02 gone code - opus high - - 1 0 - - - - false -")}
	got := flowModelFitTestRun(t, p, rows, func(slug string) string {
		text, _ := storytext.Text(store.Files{}, git.Repo{}, filepath.Join(p, "docs"), slug)
		return string(text)
	})
	want := flowModelFitTestHead + "opus\thigh\tcode\t-\t>300\tskills/\t1" + flowModelFitTestFew + flowModelFitTestRisk + "opus\thigh\tcode\t-\t1" + flowModelFitTestFew +
		flowModelFitTestSubs + flowModelFitTestFoot
	if got != want {
		t.Errorf("the section printed:\n%s\nwant:\n%s", got, want)
	}
}
