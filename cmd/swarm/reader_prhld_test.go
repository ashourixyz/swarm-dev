package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// readerPRHLDTestOther is a PR in the board's repo that no story lists.
const readerPRHLDTestOther = "https://github.com/o/r/pull/8"

// The plan scene's HLD on the board, agreed with ## Epics last, and its copy at the PR's head, which
// links epic p and has no planned: line, and epic p, a draft, at the head.
const (
	readerPRHLDTestPlan     = "---\nstatus: agreed\ngrants: [merge]\n---\n\n# Plan\n\n## Epics\n"
	readerPRHLDTestPlanHead = readerPRHLDTestPlan + "\n- [p](../epics/p.md)\n"
	readerPRHLDTestEpicP    = "---\nstatus: draft\nhld: plan\n---\n\n# p\n"
)

// readerPRHLDTestFailHost is gh as host answers it, but a call whose arguments, joined by spaces,
// contain fail exits 1 with stderr.
type readerPRHLDTestFailHost struct {
	host         iface.CodeHost
	fail, stderr string
}

func (h readerPRHLDTestFailHost) Run(ctx context.Context, args ...string) iface.GhResult {
	r := h.host.Run(ctx, args...)
	if strings.Contains(strings.Join(args, " "), h.fail) {
		return iface.GhResult{Exit: 1, Stderr: []byte(h.stderr)}
	}
	return r
}

// readerPRHLDTestWrite writes each file of files, by its path under root.
func readerPRHLDTestWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestReaderPRHLDHeld pins `_reader pr-hld <url> <sha> <base>`, merge_grant's pinned read, on each PR
// Find puts under no HLD with a reason. merge_grant reads any stdout as the HLD over the PR, so if
// readerPRHLDRun prints the reason, or exits other than 0, a scene goes red. Each scene also asks
// readerPRHLDFind for its Held: if the wiring drops it, or a scene stops reaching its reason, the
// Held goes red. A read that fails must still die with exit 1, its die line and no stdout.
func TestReaderPRHLDHeld(t *testing.T) {
	for _, tc := range []struct {
		name   string
		url    string
		inRepo bool
		host   grantsTestHost
		files  map[string]string // more files under the project
		held   string
	}{
		{"a URL that is no GitHub PR URL", "https://example.com/o/r/pull/7", true, grantsTestHost{name: "o/r"}, nil,
			"the URL is not a GitHub PR URL, https://github.com/<owner>/<repo>/pull/<number>"},
		{"a board repo gh cannot name", grantsTestURL, true, grantsTestHost{}, nil,
			"git or gh could not name the board's repo, so the PR's files could not be checked"},
		{"a board in no git repo, a PR no story lists", readerPRHLDTestOther, false, grantsTestHost{files: []string{"modified:bin/x.sh"}}, nil,
			"no story's prs: lists the PR, and the board is in no git repo, so nothing else can place the PR under an HLD"},
		{"a PR from another repo no story lists", "https://github.com/x/y/pull/7", true, grantsTestHost{name: "o/r", files: []string{"modified:bin/x.sh"}}, nil,
			"no story's prs: lists the PR, and it is in x/y, not in the board's repo o/r"},
		{"a protected path", grantsTestURL, false, grantsTestHost{files: []string{"modified:bin/x.sh", "modified:.github/x.yml"}}, nil,
			"the PR changes .github/x.yml, which only the user merges"},
		{"an own-repo path where plugin_repo cannot answer", grantsTestURL, false, grantsTestHost{files: []string{"modified:internal/merge/x.go"}},
			map[string]string{"home/.claude-plugin/plugin.json": "{}"},
			"the PR changes internal/merge/x.go, which only the user merges (plugin_repo could not answer whether o/r is this plugin's own repo, so its own paths are held in every repo)"},
		{"an hld/ PR that plans nothing", grantsTestURL, true, grantsTestHost{name: "o/r", files: []string{"modified:bin/x.sh", "modified:docs/hld/a.md"}}, nil,
			"the PR changes docs/hld/a.md, and is not a board PR that only plans one agreed HLD into epics"},
		{"a plan PR whose head does not only plan", readerPRHLDTestOther, true,
			grantsTestHost{name: "o/r", files: []string{"modified:docs/hld/plan.md", "added:docs/epics/p.md"}},
			map[string]string{"docs/hld/plan.md": readerPRHLDTestPlan, "head/docs/hld/plan.md": readerPRHLDTestPlanHead, "head/docs/epics/p.md": readerPRHLDTestEpicP},
			"docs/hld/plan.md at the PR's head has not exactly one planned: YYYY-MM-DD line"},
		{"a story under no HLD", readerPRHLDTestOther, true, grantsTestHost{name: "o/r", files: []string{"modified:docs/stories/s2.md"}}, nil,
			"docs/stories/s2.md is under no agreed HLD"},
		{"a file off the board in a PR no story lists", readerPRHLDTestOther, true, grantsTestHost{name: "o/r", files: []string{"modified:bin/x.sh"}}, nil,
			"no story's prs: lists the PR, and it changes bin/x.sh, which is no story or epic file"},
		{"items under two HLDs", grantsTestURL, true, grantsTestHost{name: "o/r", files: []string{"modified:bin/x.sh", "modified:docs/epics/e.md"}}, nil,
			"the PR is under two HLDs: docs/hld/a.md over docs/stories/s1.md, and docs/hld/n.md over docs/epics/e.md at the PR's head"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := grantsTestProject(t)
			readerPRHLDTestWrite(t, root, tc.files)
			code, out, errs, calls := grantsTestRun(root, tc.inRepo, tc.host, readerPRHLDRun, tc.url, grantsTestHead, "main")
			if code != 0 || out != "" || errs != "" {
				t.Errorf("_reader pr-hld: exit %d, stdout %q, stderr %q, calls %q; want exit 0 and no output", code, out, errs, calls)
			}
			var held merge.Held
			var err error
			find := func(c *call, host iface.CodeHost, repo iface.Repo) int {
				_, held, _, err = readerPRHLDFind(c, host, repo, tc.url, grantsTestHead, "main")
				return 0
			}
			grantsTestRun(root, tc.inRepo, tc.host, find)
			if held.String() != tc.held || err != nil {
				t.Errorf("readerPRHLDFind's Held = %q, %v; want %q", held, err, tc.held)
			}
		})
	}
	for _, tc := range []struct {
		name, fail, die string
	}{
		{"gh cannot read the PR", "pr view", "swarm: grants: gh cannot read " + grantsTestURL + "\n"},
		{"gh cannot read a board file at the head", "/contents/docs/stories/s1.md", "swarm: grants: gh cannot read docs/stories/s1.md at " +
			grantsTestURL + "'s head: HTTP 500: Server Error\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := grantsTestProject(t)
			host := grantsTestHost{name: "o/r", files: []string{"modified:docs/stories/s1.md"}}
			run := func(c *call, h iface.CodeHost, repo iface.Repo) int {
				return readerPRHLDRun(c, readerPRHLDTestFailHost{host: h, fail: tc.fail, stderr: "HTTP 500: Server Error\n"}, repo)
			}
			code, out, errs, _ := grantsTestRun(root, true, host, run, grantsTestURL, grantsTestHead, "main")
			if code != 1 || out != "" || errs != tc.die {
				t.Errorf("_reader pr-hld: exit %d, stdout %q, stderr %q; want exit 1, no stdout and %q", code, out, errs, tc.die)
			}
		})
	}
}
