package layers

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// triggersConcurrency is the block a workflow that runs on pull_request must have. It is keyed by the PR
// number, or by the run's own id on any other event, so a push to a PR cancels the run of its older head,
// and a merge_group or push run is never cancelled and never waits on another. macos.yml alone, whose name
// is triggersMacOS, has main's runs share one group: one waits for the few macOS runners, not one a merge.
const triggersConcurrency = `concurrency:
  group: ${{ github.workflow }}-${{ github.event.pull_request.number || github.run_id }}
  cancel-in-progress: ${{ github.event_name == 'pull_request' }}`

const (
	triggersMacOS     = "macos.yml"
	triggersRunID     = "github.run_id"
	triggersMainGroup = "(github.event_name == 'push' && 'main') || " + triggersRunID
)

var (
	triggersComment   = regexp.MustCompile(`(?m)(^|\s)#.*$`)
	triggersKey       = regexp.MustCompile(`^["']?([^\s"':]+)`)
	triggersReady     = regexp.MustCompile(`\bready_for_review\b`)
	triggersPR        = regexp.MustCompile(`\bpull_request\b`)
	triggersAlwaysJob = regexp.MustCompile(`(?m)^    if:.*always\(\)`) // a job's own if: is indented four spaces, a step's deeper
	triggersGoTest    = regexp.MustCompile(`go test .*\./\.\.\.`)
	triggersGoFunc    = regexp.MustCompile(`(?m)^func (Test\w*)`)
	triggersMovedFile = regexp.MustCompile(`^moved_.+_test\.go$`)
)

// triggersBlock is the top-level key of a workflow's text, its own line and the lines under it, without
// blank ones. It reads by line, as the module takes no YAML package.
func triggersBlock(text, key string) string {
	var block []string
	in := false
	for line := range strings.SplitSeq(text, "\n") {
		if m := triggersKey.FindStringSubmatch(line); m != nil {
			in = m[1] == key
		}
		if in && strings.TrimSpace(line) != "" {
			block = append(block, strings.TrimRight(line, " "))
		}
	}
	return strings.Join(block, "\n")
}

// triggersFaults gives a line for each rule that the text of the workflow file name breaks.
func triggersFaults(name, text string) []string {
	text = triggersComment.ReplaceAllString(text, "")
	want := triggersConcurrency
	if name == triggersMacOS {
		want = strings.Replace(want, triggersRunID, triggersMainGroup, 1)
	}
	var faults []string
	if triggersReady.MatchString(text) {
		faults = append(faults, "lists ready_for_review: marking a reviewed draft ready would run it again on a head CI already passed")
	}
	if triggersPR.MatchString(triggersBlock(text, "on")) {
		if triggersBlock(text, "concurrency") != want {
			faults = append(faults, "runs on pull_request without the concurrency block that cancels only a PR's older head, want:\n"+want)
		}
		if triggersAlwaysJob.MatchString(text) {
			faults = append(faults, "has a job with if: always(): on a cancelled run it waits for a runner, and the PR's new head waits for it")
		}
	}
	// go test ends a package at 10 minutes unless told otherwise, and cmd/swarm has passed that on macOS.
	for line := range strings.SplitSeq(text, "\n") {
		if triggersGoTest.MatchString(line) && !strings.Contains(line, " -timeout ") {
			faults = append(faults, "runs go test over ./... with no -timeout: "+strings.TrimSpace(line))
		}
	}
	return faults
}

// If a rule stops finding its break in a workflow, or fails a workflow that keeps it, this goes red. Each
// break is made on a copy of ci.yml, which keeps every rule.
func TestWorkflowTriggersFindEachBreak(t *testing.T) {
	root, _ := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	const ready, unlike, always, untimed = "lists ready_for_review", "without the concurrency block", "if: always()", "with no -timeout"
	for _, c := range []struct{ name, old, new, want string }{
		{"as it is", "", "", ""},
		{"ready_for_review in a flow list", "synchronize, reopened]", "synchronize, reopened, ready_for_review]", ready},
		{"ready_for_review in a block list", "types: [opened, synchronize, reopened]", "types:\n      - opened\n      - ready_for_review", ready},
		{"no concurrency block", "\nconcurrency:", "\nother:", unlike},
		{"every event's run cancelled", "${{ github.event_name == 'pull_request' }}", "true", unlike},
		{"runs keyed by the branch", "github.run_id }}", "github.ref }}", unlike},
		{"main's runs in one group, as only macos.yml's are", triggersRunID, triggersMainGroup, unlike},
		{"a job that always runs", "\n    runs-on:", "\n    if: ${{ always() }}\n    runs-on:", always},
		{"a step that always runs", "\n      - name:", "\n      - if: always()\n        name:", ""},
		{"a push workflow with a job that always runs", "\n  pull_request:\n", "\n  workflow_dispatch:\n    #\n    if: always()\n", ""},
		{"a go test with no -timeout", "\njobs:", "\nenv:\n  run: go test ./...\njobs:", untimed},
		{"a go test with a -timeout", "\njobs:", "\nenv:\n  run: go test -timeout 30m ./...\njobs:", ""},
	} {
		if !strings.Contains(string(data), c.old) {
			t.Errorf("%s: ci.yml has no %q to break", c.name, c.old)
		}
		got := triggersFaults("ci.yml", strings.Replace(string(data), c.old, c.new, 1))
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)) {
			t.Errorf("%s: got faults %q, want one with %q", c.name, got, c.want)
		}
	}
}

// If a workflow runs a reviewed draft's CI again, leaves the runs of a PR's older head going, or gives a
// go test no time limit, this goes red with the file.
func TestWorkflowTriggers(t *testing.T) {
	root, _ := moduleRoot(t)
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.y*ml"))
	if err != nil {
		t.Fatal(err)
	}
	onPR := false
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(file)
		onPR = onPR || name == "ci.yml" && triggersPR.MatchString(triggersBlock(string(data), "on"))
		for _, f := range triggersFaults(name, string(data)) {
			t.Errorf("%s %s", name, f)
		}
	}
	if !onPR {
		t.Errorf("of %d workflows, the reader finds no ci.yml that runs on pull_request", len(files))
	}
}

// triggersMisnamed gives each test under root's cmd/ and internal/ whose name starts with TestMoved in a
// file not named moved_*_test.go, or does not in one that is.
func triggersMisnamed(root string) ([]string, error) {
	var misnamed []string
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range triggersGoFunc.FindAllStringSubmatch(string(data), -1) {
				if triggersMovedFile.MatchString(d.Name()) != strings.HasPrefix(m[1], "TestMoved") {
					misnamed = append(misnamed, fmt.Sprintf("%s: %s", d.Name(), m[1]))
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return misnamed, nil
}

// macos.yml's merge queue run skips every test named TestMoved. If another test took that prefix, or one
// in a moved_*_test.go file lost it, this goes red with the test.
func TestWorkflowTriggersMovedTests(t *testing.T) {
	fixture := t.TempDir()
	for _, path := range []string{"cmd/moved_x_test.go", "internal/moved_test.go"} {
		path = filepath.Join(fixture, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("func TestMovedA(t *testing.T) {\nfunc TestB(t *testing.T) {\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, _ := moduleRoot(t)
	for _, c := range []struct {
		root string
		want []string
	}{
		{fixture, []string{"moved_x_test.go: TestB", "moved_test.go: TestMovedA"}},
		{root, nil},
	} {
		got, err := triggersMisnamed(c.root)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("the misnamed tests of %s: got %q, want %q", c.root, got, c.want)
		}
	}
}
