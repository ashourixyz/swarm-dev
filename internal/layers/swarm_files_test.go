package layers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// swarmFilesStep is the name of the step that fails a commit that tracks a file under .swarm/.
const swarmFilesStep = "Refuse files under .swarm/"

// swarmFilesJobs is the job that holds the step in each workflow: this repo's, and the one init writes.
var swarmFilesJobs = map[string]string{".github/workflows/ci.yml": "gitleaks", "templates/ci/ci.yml": "check"}

// swarmFilesFaults is why job does not run the step on every pull request in the workflow text, a
// board-only one too, one line each.
func swarmFilesFaults(text, job string) []string {
	var faults []string
	on := triggersBlock(text, "on")
	if !triggersPR.MatchString(on) || strings.Contains(on, "paths") {
		faults = append(faults, "the workflow does not run on every pull_request")
	}
	j := jobsParse(text)[job]
	for _, key := range []string{"if", "needs", "continue-on-error"} {
		if value, ok := jobsHead(j, key); ok {
			faults = append(faults, "its job has "+key+": "+value)
		}
	}
	steps := swarmFilesFind(j)
	if len(steps) != 1 {
		return append(faults, "its job does not have the step once")
	}
	for _, key := range []string{"if", "continue-on-error"} {
		if value := jobsField(steps[0], key); value != "" {
			faults = append(faults, "the step has "+key+": "+value)
		}
	}
	return faults
}

func swarmFilesFind(job jobsJob) [][]string {
	var found [][]string
	for _, step := range job.steps {
		if jobsField(step, "name") == swarmFilesStep {
			found = append(found, step)
		}
	}
	return found
}

func swarmFilesRead(t *testing.T, file string) string {
	t.Helper()
	root, _ := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// If either workflow loses the step, or its job or the step is skipped on a board-only PR or may fail
// unseen, this goes red. So it does when a rule stops finding its break, each made on a copy.
func TestSwarmFilesStepRunsOnEveryPR(t *testing.T) {
	for file, job := range swarmFilesJobs {
		text := swarmFilesRead(t, file)
		for _, fault := range swarmFilesFaults(text, job) {
			t.Errorf("%s: %s: %s", file, job, fault)
		}
		head, step := "\n  "+job+":\n", "\n      - name: "+swarmFilesStep+"\n"
		for _, c := range []struct{ old, new, want string }{
			{step, "\n      - name: Another\n", "its job does not have the step once"},
			{head, "\n  " + job + ":\n    if: github.event_name == 'push'\n", "its job has if:"},
			{head, "\n  " + job + ":\n    needs: gate\n", "its job has needs:"},
			{head, "\n  " + job + ":\n    continue-on-error: true\n", "its job has continue-on-error:"},
			{step, step + "        if: " + gateStepsNo + "\n", "the step has if:"},
			{step, step + "        continue-on-error: true\n", "the step has continue-on-error:"},
			{"\n  pull_request:\n", "\n  pull_request:\n    paths-ignore: [board/**]\n", "does not run on every pull_request"},
			{"\n  pull_request:\n", "\n", "does not run on every pull_request"},
		} {
			got := swarmFilesFaults(strings.Replace(text, c.old, c.new, 1), job)
			if len(got) != 1 || !strings.Contains(got[0], c.want) {
				t.Errorf("%s with %q in place of %q: the faults are %q; want one with %q", file, c.new, c.old, got, c.want)
			}
		}
	}
}

// If the step's command passes a commit that tracks a file under .swarm/, does not name the file, or fails
// one that tracks none, this goes red.
func TestSwarmFilesStepRuns(t *testing.T) {
	for file, job := range swarmFilesJobs {
		t.Run(file, func(t *testing.T) {
			steps := swarmFilesFind(jobsParse(swarmFilesRead(t, file))[job])
			if len(steps) != 1 {
				t.Fatalf("%s has the step %d times; want once", job, len(steps))
			}
			_, _, repo := gateStepsRepo(t)
			run := func() (string, error) {
				cmd := exec.Command("bash", "-e", "-c", jobsField(steps[0], "run"))
				cmd.Dir = repo
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			gateStepsCommit(t, repo, map[string]string{"a.md": "a", ".claude/swarm/config": "", "sub/.swarm/x": ""})
			if out, err := run(); err != nil || out != "" {
				t.Errorf("with no file under .swarm/: %v, %q; want a pass that says nothing", err, out)
			}
			gateStepsCommit(t, repo, map[string]string{".swarm/briefs/a.md": "state"})
			if out, err := run(); err == nil || !strings.HasPrefix(out, "::error::") || !strings.Contains(out, "\n.swarm/briefs/a.md\n") {
				t.Errorf("with .swarm/briefs/a.md tracked: %v, %q; want a failure that names it", err, out)
			}
			gateStepsGit(t, repo, "rm", "-rq", "--cached", ".swarm/")
			gateStepsGit(t, repo, "commit", "-qm", "the fix")
			if out, err := run(); err != nil {
				t.Errorf("once the file is removed: %v, %q; want a pass", err, out)
			}
		})
	}
}
