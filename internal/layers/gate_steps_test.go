package layers

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// gateStepsJobs is the jobs that run the board-only gate, `<file> <job>`, in order.
var gateStepsJobs = []string{
	"ci.yml plugin-validate", "ci.yml shellcheck", "ci.yml test-shard",
	"go.yml go-checks-main", "go.yml go-checks-shard",
}

// gateStepsProgram is in the run: text of a gate step, and of no other step.
const gateStepsProgram = "boardonly"

// gateStepsNo is the condition of each step the gate may skip.
const gateStepsNo = "steps.gate.outputs.board_only != 'true'"

var (
	gateStepsGrant = regexp.MustCompile(`(?m)^permissions:(.*\n(?:  .*\n)*)`)
	gateStepsSetup = regexp.MustCompile(`^actions/setup-go@[0-9a-f]{40}( |$)`)
	// gateStepsReads matches a job's grant of checks or statuses, and any grant on permissions' own line, such
	// as read-all.
	gateStepsReads = regexp.MustCompile(`^((checks|statuses):|permissions: )`)
)

// If a job lost its gate step, or a step after the gate ran on a yes, or skipped on a no, a board-only PR
// would run all of CI, or a code PR would skip a check: this goes red. It goes red too when the gate
// cannot build the base's program (no full history, no Go before it), when one job's gate differs from
// the others', and when a job with no gate may read checks or statuses.
func TestGateSteps(t *testing.T) {
	root, _ := moduleRoot(t)
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var gated []string
	first := ""
	for _, file := range files {
		name := filepath.Base(file)
		for jobName, job := range jobsRead(t, name) {
			at := name + " " + jobName
			gates := gateStepsFind(job)
			if len(gates) == 0 {
				if slices.ContainsFunc(job.head, gateStepsReads.MatchString) {
					t.Errorf("%s runs no gate and is granted checks or statuses", at)
				}
				continue
			}
			gated = append(gated, at)
			for _, fault := range gateStepsFaults(job, gates) {
				t.Errorf("%s: %s", at, fault)
			}
			gate := strings.Join(job.steps[gates[0]], "\n")
			if first == "" {
				first = gate
			}
			if gate != first {
				t.Errorf("%s: its gate step is not the others':\n%s\nwant\n%s", at, gate, first)
			}
		}
	}
	slices.Sort(gated)
	if !slices.Equal(gated, gateStepsJobs) {
		t.Errorf("the jobs that run the gate are %q; want %q", gated, gateStepsJobs)
	}
}

// gateStepsFind is where a job's gate steps are in its steps.
func gateStepsFind(job jobsJob) []int {
	var at []int
	for i, step := range job.steps {
		if strings.Contains(jobsField(step, "run"), gateStepsProgram) {
			at = append(at, i)
		}
	}
	return at
}

// gateStepsFaults is what is wrong with a job whose gate steps are at gates, one line each.
func gateStepsFaults(job jobsJob, gates []int) []string {
	if len(gates) != 1 {
		return []string{"runs more than one gate step"}
	}
	var faults []string
	for _, grant := range []string{"contents: read", "checks: read", "statuses: read"} {
		if !slices.Contains(job.head, grant) {
			faults = append(faults, "is not granted "+grant)
		}
	}
	before, gate, after := job.steps[:gates[0]], job.steps[gates[0]], job.steps[gates[0]+1:]
	if id := jobsField(gate, "id"); id != "gate" {
		faults = append(faults, "its gate step's id is '"+id+"', not gate")
	}
	if jobsField(gate, "if") != "" {
		faults = append(faults, "its gate step has an if:")
	}
	fetched, setups := false, 0
	for _, step := range before {
		uses, with := jobsField(step, "uses"), gateStepsWith(step)
		runs := jobsField(step, "if") == ""
		if strings.HasPrefix(uses, "actions/checkout@") && runs && slices.Contains(with, "fetch-depth: 0") {
			fetched = true
		}
		if !strings.HasPrefix(uses, "actions/setup-go@") {
			continue
		}
		setups++
		if !gateStepsSetup.MatchString(uses) || !runs || !slices.Contains(with, "go-version-file: go.mod") || !slices.Contains(with, "cache: false") {
			faults = append(faults, "its setup-go is not pinned by SHA, run always, on go.mod, with cache: false")
		}
	}
	if !fetched {
		faults = append(faults, "no checkout before the gate has fetch-depth: 0")
	}
	if setups != 1 {
		faults = append(faults, "not one setup-go before the gate")
	}
	if len(after) == 0 {
		faults = append(faults, "has no step after the gate")
	}
	for _, step := range after {
		if strings.HasPrefix(jobsField(step, "uses"), "actions/setup-go@") {
			faults = append(faults, "sets Go up after the gate")
		}
		if cond := jobsField(step, "if"); !gateStepsSaysNo(cond) {
			faults = append(faults, "its step '"+jobsField(step, "name")+"' runs on '"+cond+"'; want "+gateStepsNo+" as an && part and no ||")
		}
	}
	return faults
}

// gateStepsWith is the lines of a step's with:, without their comments.
func gateStepsWith(step []string) []string {
	var lines []string
	for line := range strings.SplitSeq(jobsField(step, "with"), "\n") {
		line, _, _ = strings.Cut(line, " #")
		lines = append(lines, strings.TrimSpace(line))
	}
	return lines
}

// gateStepsSaysNo says whether an if: holds only when the gate said no: gateStepsNo is one of its &&
// parts, and it has no ||.
func gateStepsSaysNo(cond string) bool {
	if inner, ok := strings.CutPrefix(cond, "${{"); ok {
		cond = strings.TrimSuffix(inner, "}}")
	}
	for part := range strings.SplitSeq(cond, "&&") {
		if strings.TrimSpace(part) == gateStepsNo {
			return !strings.Contains(cond, "||")
		}
	}
	return false
}

// If a workflow gave every job more than contents: read, a job that names no permissions would hold it:
// this goes red. scorecard.yml grants read-all, for the audit of the whole repo it runs.
func TestGateStepsWorkflowGrants(t *testing.T) {
	root, _ := moduleRoot(t)
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		want := "contents: read"
		if filepath.Base(file) == "scorecard.yml" {
			want = "read-all"
		}
		grants := gateStepsGrant.FindAllStringSubmatch(string(text), -1)
		if len(grants) != 1 || strings.TrimSpace(grants[0][1]) != want {
			t.Errorf("%s: its top-level permissions are %q; want %q alone", filepath.Base(file), grants, want)
		}
	}
}

// If a step of macos.yml named the gate, which no job there runs, its condition would read an output that
// is never set: this goes red.
func TestGateStepsNoneOnMacOS(t *testing.T) {
	for name, job := range jobsRead(t, "macos.yml") {
		for _, step := range job.steps {
			if strings.Contains(strings.Join(step, "\n"), "steps.gate") {
				t.Errorf("macos.yml %s: its step %q names steps.gate", name, jobsField(step, "name"))
			}
		}
	}
}

// gateStepsGo is a go that logs its call beside itself and builds the fixture's gate: it copies gate.sh
// from the package's folder, under the folder -C names, to the -o path. It fails when there is none, or
// when sh cannot parse it.
const gateStepsGo = `#!/bin/sh
echo "$*" >> "$(dirname "$0")/log"
[ "$1" = build ] || exit 1
shift
dir=.
while [ $# -gt 0 ]; do
  case "$1" in
    -C) dir="$2"; shift 2 ;;
    -o) out="$2"; shift 2 ;;
    *) pkg="$1"; shift ;;
  esac
done
sh -n "${dir}/${pkg}/gate.sh" && cp "${dir}/${pkg}/gate.sh" "${out}"
`

// The fixture's gates: one that judges the diff, one that says true to any PR, and one that does not build.
const (
	gateStepsGood = `#!/bin/sh
only=true
for path in $(git diff --name-only "${BASE_SHA}...HEAD"); do
  case "${path}" in board/*) ;; *) only=false ;; esac
done
echo "fixture gate: ${only}"
echo "board_only=${only}" >> "${GITHUB_OUTPUT}"
`
	gateStepsLoose = "#!/bin/sh\necho 'loose gate: true'\necho board_only=true >> \"${GITHUB_OUTPUT}\"\n"
	gateStepsBad   = "#!/bin/sh\nif\n"
)

// The gate step's text, taken from ci.yml, over a fixture repo. If the step never ran a gate, no board PR
// would skip: the first case goes red. If it took the gate from the PR's own checkout, first or only when
// the base has none that builds, a PR could pass a gate it wrote itself: the next three go red.
func TestGateStepRuns(t *testing.T) {
	const board, gate = "board/a.md", "cmd/boardonly/gate.sh"
	for _, c := range []struct {
		name, event string
		base, pr    map[string]string // the files each commit writes
		noBase      bool              // the event's base is a commit the checkout lacks
		output, log string
		noGo        bool
	}{
		{name: "a board-only PR", base: map[string]string{gate: gateStepsGood}, pr: map[string]string{board: "b"},
			output: "true", log: "fixture gate: true"},
		{name: "a PR that loosens its own gate", base: map[string]string{gate: gateStepsGood}, pr: map[string]string{gate: gateStepsLoose},
			output: "false", log: "fixture gate: false"},
		{name: "a base with no gate", pr: map[string]string{gate: gateStepsLoose},
			output: "false", log: "board-only: false (the base has no gate that builds)"},
		{name: "a base whose gate does not build", base: map[string]string{gate: gateStepsBad}, pr: map[string]string{gate: gateStepsLoose},
			output: "false", log: "board-only: false (the base has no gate that builds)"},
		{name: "a base the checkout lacks", base: map[string]string{gate: gateStepsGood}, pr: map[string]string{board: "b"}, noBase: true,
			output: "false", log: "board-only: false (cannot check the base out)", noGo: true},
		{name: "a push", event: "push", base: map[string]string{gate: gateStepsGood}, pr: map[string]string{board: "b"},
			output: "false", log: "board-only: false (a push run tests everything)", noGo: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			bin, temp, repo := gateStepsRepo(t)
			gateStepsCommit(t, repo, map[string]string{board: "a"})
			base := gateStepsCommit(t, repo, c.base)
			gateStepsCommit(t, repo, c.pr)
			if c.noBase {
				base = strings.Repeat("d", len(base))
			}
			event := c.event
			if event == "" {
				event = "pull_request"
			}
			job := jobsRead(t, "ci.yml")["test-shard"]
			gates := gateStepsFind(job)
			if len(gates) != 1 {
				t.Fatalf("ci.yml test-shard has %d gate steps; want 1", len(gates))
			}
			output := filepath.Join(temp, "output")
			cmd := exec.Command("bash", "-e", "-c", jobsField(job.steps[gates[0]], "run"))
			cmd.Dir = repo
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GITHUB_EVENT_NAME="+event,
				"BASE_SHA="+base, "GITHUB_OUTPUT="+output, "RUNNER_TEMP="+temp)
			log, err := cmd.CombinedOutput()
			got := gateStepsText(t, output)
			if err != nil || got != "board_only="+c.output+"\n" || !strings.Contains(string(log), c.log+"\n") {
				t.Errorf("%v, output %q; want board_only=%s and the line %q in\n%s", err, got, c.output, c.log, log)
			}
			if calls := gateStepsText(t, filepath.Join(bin, "log")); (calls == "") != c.noGo {
				t.Errorf("go was called with %q; want no call: %t", calls, c.noGo)
			}
		})
	}
}

// gateStepsRepo is an empty repo, a folder that holds the stub go, and the runner's temp folder. git
// reads no config but the repo's.
func gateStepsRepo(t *testing.T) (bin, temp, repo string) {
	t.Helper()
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t",
		"GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	bin, temp, repo = t.TempDir(), t.TempDir(), t.TempDir()
	gateStepsWrite(t, filepath.Join(bin, "go"), gateStepsGo)
	gateStepsGit(t, repo, "init", "-q")
	return bin, temp, repo
}

// gateStepsCommit commits files, or nothing, to repo, and is the commit.
func gateStepsCommit(t *testing.T, repo string, files map[string]string) string {
	t.Helper()
	for path, text := range files {
		if err := os.MkdirAll(filepath.Join(repo, filepath.Dir(path)), 0o755); err != nil {
			t.Fatal(err)
		}
		gateStepsWrite(t, filepath.Join(repo, path), text)
	}
	gateStepsGit(t, repo, "add", "-A")
	gateStepsGit(t, repo, "commit", "-q", "--allow-empty", "-m", "c")
	return gateStepsGit(t, repo, "rev-parse", "HEAD")
}

func gateStepsGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gateStepsWrite writes a program. It holds ForkLock, so no child another start forks has the file open
// for writing: Linux then refuses to run it.
func gateStepsWrite(t *testing.T, path, text string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(text), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// gateStepsText is a file's text, "" when there is none.
func gateStepsText(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(text)
}
