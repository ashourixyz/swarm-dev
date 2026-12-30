package layers

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// jobsShard is the GO_TEST_SHARD a step that tests ./cmd/swarm sets (shardVar in cmd/swarm/shard_test.go).
const jobsShard = "${{ matrix.shard }}/${{ strategy.job-total }}"

// jobsRequiredIf is the if: of a required check: it runs whatever its needs did, but not on a cancelled
// PR run, where it would wait for a runner while the new head's run waits for it.
const jobsRequiredIf = "if: ${{ !cancelled() || github.event_name != 'pull_request' }}"

// jobsResult matches an env line that holds another job's result: its variable, then the job.
var jobsResult = regexp.MustCompile(`(?m)^([A-Z_]+): \$\{\{ needs\.([A-Za-z0-9_-]+)\.result \}\}$`)

// jobsJob is one job of a workflow: its head, the lines before its steps without their indent and
// comments, and its steps, each the step's lines without the list's indent.
type jobsJob struct {
	head  []string
	steps [][]string
}

// jobsRead is the jobs of the workflow file name under .github/workflows/, by job name.
func jobsRead(t *testing.T, name string) map[string]jobsJob {
	t.Helper()
	root, _ := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, ".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	jobs := jobsParse(string(text))
	if len(jobs) == 0 {
		t.Fatalf("%s: the reader finds no job", name)
	}
	return jobs
}

// jobsParse reads a workflow's jobs from its text, as the module takes no YAML package. It reads the
// layout this repo's workflows have: a job at two spaces, its steps at six. Comment lines and blank ones
// are dropped.
func jobsParse(text string) map[string]jobsJob {
	jobs := map[string]jobsJob{}
	in, name := false, ""
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			in = trimmed == "jobs:"
			continue
		}
		if !in {
			continue
		}
		if indent == 2 {
			name = strings.TrimSuffix(trimmed, ":")
			jobs[name] = jobsJob{}
			continue
		}
		job := jobs[name]
		switch {
		case indent == 6 && strings.HasPrefix(trimmed, "- "):
			job.steps = append(job.steps, []string{line[8:]})
		case indent >= 8 && len(job.steps) > 0:
			last := len(job.steps) - 1
			job.steps[last] = append(job.steps[last], line[8:])
		default:
			head, _, _ := strings.Cut(trimmed, " #")
			job.head = append(job.head, strings.TrimSpace(head))
		}
		jobs[name] = job
	}
	return jobs
}

// jobsField is the value of a step's key, without the quotes around it: the text on its line, or the
// lines of its block without their indent. It is empty when the step has no such key.
func jobsField(step []string, key string) string {
	for i, line := range step {
		value, ok := strings.CutPrefix(line, key+":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value != "" && value != "|" {
			if len(value) > 1 && value[0] == '\'' && value[len(value)-1] == '\'' {
				return strings.ReplaceAll(value[1:len(value)-1], "''", "'")
			}
			return value
		}
		var block []string
		for _, under := range step[i+1:] {
			text, ok := strings.CutPrefix(under, "  ")
			if !ok {
				break
			}
			block = append(block, text)
		}
		return strings.Join(block, "\n")
	}
	return ""
}

// jobsHead is the value of a job's head line key, and whether it has one.
func jobsHead(job jobsJob, key string) (string, bool) {
	for _, line := range job.head {
		if value, ok := strings.CutPrefix(line, key+":"); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

// jobsList is the items of a [flow, list], or the one item written without brackets.
func jobsList(value string) []string {
	var items []string
	for item := range strings.SplitSeq(strings.Trim(value, "[]"), ",") {
		items = append(items, strings.TrimSpace(item))
	}
	return items
}

// If a shard were left out of a workflow's matrix, or in it twice, its tests would run nowhere, or twice:
// this goes red.
func TestWorkflowShardLists(t *testing.T) {
	root, _ := moduleRoot(t)
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var sharded []string
	for _, file := range files {
		for name, job := range jobsRead(t, filepath.Base(file)) {
			list, ok := jobsHead(job, "shard")
			if !ok {
				continue
			}
			sharded = append(sharded, name)
			for i, shard := range jobsList(list) {
				if shard != fmt.Sprint(i+1) {
					t.Errorf("%s: %s's shard list is %s; want 1 to N, each once", filepath.Base(file), name, list)
					break
				}
			}
		}
	}
	for _, name := range []string{"go-checks-shard", "macos-shard"} {
		if !slices.Contains(sharded, name) {
			t.Errorf("the reader finds no shard list in %s", name)
		}
	}
}

// If a step that tests ./cmd/swarm did not name its shard, each job would run every test; without
// -count=1 go test's cache could pass it on another shard's result. Either turns this red.
func TestWorkflowShardSteps(t *testing.T) {
	for _, c := range []struct {
		file, job string
		steps     int
	}{
		{"go.yml", "go-checks-shard", 1},
		{"macos.yml", "macos-shard", 2},
	} {
		found := 0
		for name, job := range jobsRead(t, c.file) {
			for _, step := range job.steps {
				run := strings.Fields(jobsField(step, "run"))
				if !slices.Contains(run, "./cmd/swarm") {
					continue
				}
				at := fmt.Sprintf("%s: %s's step %q", c.file, name, jobsField(step, "name"))
				if name != c.job {
					t.Errorf("%s tests ./cmd/swarm; want only %s to", at, c.job)
					continue
				}
				found++
				if got := jobsField(strings.Split(jobsField(step, "env"), "\n"), "GO_TEST_SHARD"); got != jobsShard {
					t.Errorf("%s sets GO_TEST_SHARD to %q; want %q", at, got, jobsShard)
				}
				if !slices.Contains(run, "-count=1") {
					t.Errorf("%s runs %q; want -count=1 in it", at, run)
				}
			}
		}
		if found != c.steps {
			t.Errorf("%s: %d steps of %s test ./cmd/swarm; want %d", c.file, found, c.job, c.steps)
		}
	}
}

// If a workflow's required check stopped needing one of the other jobs, passed on one that failed, was
// cancelled or was skipped, or changed when it runs, this goes red.
func TestWorkflowRequiredChecks(t *testing.T) {
	for _, c := range []struct{ file, job string }{
		{"go.yml", "go-checks"},
		{"macos.yml", "macos-tests"},
	} {
		t.Run(c.job, func(t *testing.T) {
			for _, fault := range jobsRequiredFaults(jobsRead(t, c.file), c.job) {
				t.Errorf("%s: %s %s", c.file, c.job, fault)
			}
		})
	}
}

// jobsRequiredFaults is why the job named name is no sound required check for the other jobs of its
// workflow, one line each.
func jobsRequiredFaults(jobs map[string]jobsJob, name string) []string {
	job, ok := jobs[name]
	if !ok || len(jobs) < 2 || len(job.steps) != 1 {
		return []string{"is not a job of one step beside other jobs"}
	}
	var faults []string
	if !slices.Contains(job.head, jobsRequiredIf) {
		faults = append(faults, "lacks the line "+jobsRequiredIf)
	}
	if strings.Contains(strings.Join(slices.Concat(job.head, job.steps[0]), "\n"), "always()") {
		faults = append(faults, "uses always()")
	}
	needs, _ := jobsHead(job, "needs")
	needed := jobsList(needs)
	vars := map[string]string{} // job to the variable that holds its result
	for _, m := range jobsResult.FindAllStringSubmatch(jobsField(job.steps[0], "env"), -1) {
		vars[m[2]] = m[1]
	}
	// passes runs the job's command with every job a success but one, whose result is given.
	passes := func(but, result string) bool {
		cmd := exec.Command("bash", "-e", "-c", jobsField(job.steps[0], "run"))
		cmd.Env = os.Environ()
		for other, v := range vars {
			got := "success"
			if other == but {
				got = result
			}
			cmd.Env = append(cmd.Env, v+"="+got)
		}
		return cmd.Run() == nil
	}
	if !passes("", "") {
		faults = append(faults, "fails when every job is a success")
	}
	for other := range jobs {
		if other == name {
			continue
		}
		if !slices.Contains(needed, other) {
			faults = append(faults, "does not need "+other)
		}
		if vars[other] == "" {
			faults = append(faults, "reads no result of "+other)
			continue
		}
		for _, result := range []string{"failure", "cancelled", "skipped"} {
			if passes(other, result) {
				faults = append(faults, "passes with "+other+" "+result)
			}
		}
	}
	slices.Sort(faults)
	return faults
}

// jobsGo is a go that runs the real one, but for go test: that it logs to $JOBS_LOG, an argument a line, and
// fails, as it does when a test fails.
const jobsGo = `#!/bin/sh
[ "$1" = test ] || exec "$JOBS_GO" "$@"
shift
printf '%s\n' "$@" >> "$JOBS_LOG"
exit 1
`

// If a package's tests ran in neither ci.yml's test nor go.yml's go-checks-shard, in both, or in a step that
// passes when they fail, or if test could be skipped, a red test would leave the required checks green: this
// goes red.
func TestEveryPackageIsTested(t *testing.T) {
	test := jobsRead(t, "ci.yml")["test"]
	for _, key := range []string{"if", "needs"} {
		if value, ok := jobsHead(test, key); ok {
			t.Errorf("ci.yml: test has %s: %s; want none, as GitHub counts a skipped job as passed", key, value)
		}
	}
	got := slices.Concat(jobsTested(t, "ci.yml test", test), jobsTested(t, "go.yml go-checks-shard", jobsRead(t, "go.yml")["go-checks-shard"]))
	slices.Sort(got)
	if want := jobsPackages(t, "./..."); !slices.Equal(got, want) {
		t.Errorf("the two jobs test %d packages:\n%s\nwant each of these %d once:\n%s",
			len(got), strings.Join(got, "\n"), len(want), strings.Join(want, "\n"))
	}
}

// jobsTested is every package the go test steps of a job run. It runs each step's command over jobsGo.
func jobsTested(t *testing.T, at string, job jobsJob) []string {
	t.Helper()
	root, _ := moduleRoot(t)
	program, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	gateStepsWrite(t, filepath.Join(bin, "go"), jobsGo)
	for _, step := range job.steps {
		run := jobsField(step, "run")
		if !strings.Contains(run, "go test") {
			continue
		}
		cmd := exec.Command("bash", "-e", "-c", run)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "JOBS_GO="+program, "JOBS_LOG="+log)
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("%s: %q passes when go test fails:\n%s", at, run, out)
		}
	}
	var packages []string
	for arg := range strings.Lines(gateStepsText(t, log)) {
		arg = strings.TrimSpace(arg)
		if strings.HasPrefix(arg, "-run") || strings.HasPrefix(arg, "-skip") {
			t.Errorf("%s: go test is given %s, which leaves tests out", at, arg)
		}
		if strings.Contains(arg, "/") { // a package; a flag or its value has no slash
			packages = append(packages, arg)
		}
	}
	if len(packages) == 0 {
		t.Fatalf("%s: runs go test over no package", at)
	}
	return jobsPackages(t, packages...)
}

// jobsPackages is what go list prints for patterns, sorted.
func jobsPackages(t *testing.T, patterns ...string) []string {
	t.Helper()
	root, _ := moduleRoot(t)
	cmd := exec.Command("go", append([]string{"list"}, patterns...)...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %q: %v", patterns, err)
	}
	return slices.Sorted(strings.FieldsSeq(string(out)))
}
