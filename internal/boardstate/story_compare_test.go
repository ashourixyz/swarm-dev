package boardstate

// This file runs bash's is_escalated, reset_at, impossible_block, last_event and costs_tag over the
// fixture project and every case in testdata/story/cases.json, in one bash process, and compares each
// answer with the recorded want and with the Go's. So the bash copies that next's loops still call
// cannot drift from story.go until their last caller is ported. A case whose bash function is gone, or
// that the runner does not define (story_prs), is skipped, and the Go test still checks it against the
// recorded want. It reaches inside the bash, so docs/port/tests.tsv lists it, and bash-retired deletes it.

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// storyLibDir is bin/lib from this package's folder. board.sh and agents.sh are sourced whole;
// storyLifecycleFns are cut from lifecycle.sh, which needs a config to source.
const (
	storyLibDir    = "../../bin/lib"
	storyLifecycle = storyLibDir + "/lifecycle.sh"
)

// storySourced are the files the runner sources from bin/lib, in its order.
var storySourced = []string{"board.sh", "agents.sh"}

// storyLifecycleFns are the lifecycle.sh functions the runner defines: escalated_file, which
// impossible_block reads. story_prs is left out, so its cases are skipped: its split is the binary's
// _pr-words, which the runner does not have.
var storyLifecycleFns = []string{"escalated_file"}

// storyCompareTimeout bounds the one bash run over every case.
const storyCompareTimeout = time.Minute

// storyMissing is the file the runner leaves, beside a case's output, when its function is not defined.
const storyMissing = ".missing"

// storyRunner sources board.sh and agents.sh from $2 with PROJECT_DIR $1 and BOARD its board/, under
// swarm.sh's set -euo pipefail, then defines the lifecycle.sh functions from $3. prs_held is a stub
// over $4 (held.tsv): each word's why, a line each, until a word it does not list. For each case after
// that, a mode (b, a test; s, its output), a function and its argument, it writes <$5>/<i>.missing
// when the function is not defined, else the output, or the exit status of a test, to <$5>/<i>.o and
// stderr to <$5>/<i>.e. Each call runs in a subshell left of ||, as a caller's test does. The
// runner's own globals start STORY_, so no local of a function it calls (costs_tags' held) hides one.
const storyRunner = `set -euo pipefail
PROJECT_DIR="$1"; BOARD="${PROJECT_DIR}/board"
die() { printf '%s\n' "$*" >&2; exit 1; }
# shellcheck source=/dev/null
source "$2/board.sh"
# shellcheck source=/dev/null
source "$2/agents.sh"
eval "$3"
STORY_HELD="$4"; STORY_OUT="$5"; shift 5
prs_held() {
  local u k w found
  shift
  for u in "$@"; do
    found=""
    while IFS=$'\t' read -r k w; do [[ "${k}" != "${u}" ]] || { found=1; break; }; done < "${STORY_HELD}"
    [[ -n "${found}" ]] || return 0
    printf '%s\n' "${w}"
  done
}
STORY_I=0
while [[ $# -gt 0 ]]; do
  STORY_MODE="$1"; STORY_FN="$2"; STORY_ARG="$3"; shift 3
  if ! declare -F "${STORY_FN}" > /dev/null; then
    : > "${STORY_OUT}/${STORY_I}.missing"
  elif [[ "${STORY_MODE}" == b ]]; then
    STORY_RC=0; ( "${STORY_FN}" "${STORY_ARG}" ) 2> "${STORY_OUT}/${STORY_I}.e" || STORY_RC=$?
    printf '%s' "${STORY_RC}" > "${STORY_OUT}/${STORY_I}.o"
  else
    ( "${STORY_FN}" "${STORY_ARG}" ) > "${STORY_OUT}/${STORY_I}.o" 2> "${STORY_OUT}/${STORY_I}.e" || printf 'exit %s\n' "$?" >> "${STORY_OUT}/${STORY_I}.e"
  fi
  STORY_I=$((STORY_I + 1))
done`

// storyCutBash is name's text in src: its one line when "<name>() {" starts a line that ends with
// "}", else from that line to the next line that is "}". It is "" when src has no such line: the
// function is gone, and the runner finds it not defined.
func storyCutBash(src, name string) string {
	var out []string
	for _, line := range strings.Split(src, "\n") {
		if out == nil {
			if !strings.HasPrefix(line, name+"() {") {
				continue
			}
			if strings.HasSuffix(line, "}") {
				return line + "\n"
			}
		}
		out = append(out, line)
		if line == "}" {
			return strings.Join(out, "\n") + "\n"
		}
	}
	return ""
}

// storyBashAnswer is a case's answer from the runner's files, in cases.json's form: a test's exit
// status as true or false, else the output with its trailing newlines cut, as $( ) does. missing says
// the function was not defined; stderr is what the call wrote there.
func storyBashAnswer(t *testing.T, out string, i int, c storyCase) (got, stderr string, missing bool) {
	t.Helper()
	base := filepath.Join(out, strconv.Itoa(i))
	if _, err := os.Stat(base + storyMissing); err == nil {
		return "", "", true
	}
	o, err := os.ReadFile(base + ".o")
	if err != nil {
		t.Fatalf("case %d (%s %s): %v", i, c.Fn, c.Arg, err)
	}
	e, err := os.ReadFile(base + ".e")
	if err != nil {
		t.Fatalf("case %d (%s %s): %v", i, c.Fn, c.Arg, err)
	}
	got = strings.TrimRight(string(o), "\n")
	if storyIsTest(c.Fn) {
		got = strconv.FormatBool(got == "0")
	}
	return got, string(e), false
}

// storyIsTest says fn answers with its exit status.
func storyIsTest(fn string) bool { return fn == storyFnEscalated || fn == storyFnImpossible }

// TestStoryBashCompare runs each case through bash and the Go. It goes red when bash no longer gives
// the recorded want, when the Go gives other than bash, or when a call writes to stderr (a helper the
// runner lacks would read as false). So a rule changed on one side only, such as last_event taking the
// first row, fails here. A case whose function the runner does not define is skipped, and the log says so.
// It reads each bash file with os.ReadFile, the sourced ones too, so go test's cache keys on all
// three.
func TestStoryBashCompare(t *testing.T) {
	lib, err := filepath.Abs(storyLibDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, sourced := range storySourced {
		if _, err := os.ReadFile(filepath.Join(lib, sourced)); err != nil {
			t.Fatal(err)
		}
	}
	src, err := os.ReadFile(storyLifecycle)
	if err != nil {
		t.Fatal(err)
	}
	var defs strings.Builder
	for _, fn := range storyLifecycleFns {
		defs.WriteString(storyCutBash(string(src), fn))
	}
	held, err := filepath.Abs(storyHeldFile)
	if err != nil {
		t.Fatal(err)
	}
	dir, out, cases := storyFixture(t), t.TempDir(), storyCases(t)
	args := []string{"-c", storyRunner, "_", dir, lib, defs.String(), held, out}
	for _, c := range cases {
		mode := "s"
		if storyIsTest(c.Fn) {
			mode = "b"
		}
		args = append(args, mode, c.Fn, storyArg(dir, c))
	}
	ctx, cancel := context.WithTimeout(context.Background(), storyCompareTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	goHeld := storyHeld(t)
	for i, c := range cases {
		t.Run(c.Fn+"/"+c.Arg, func(t *testing.T) {
			bash, bashErr, missing := storyBashAnswer(t, out, i, c)
			if missing {
				t.Skipf("the runner does not define bash's %s: the Go test checks this case against the recorded want alone", c.Fn)
			}
			if bashErr != "" {
				t.Errorf("%s %s (%s): bash wrote to stderr: %s", c.Fn, c.Arg, c.Why, bashErr)
			}
			goOut, goErr := storyGo(t, dir, c, goHeld)
			if bash != c.Want || goOut != bash || goErr != nil {
				t.Errorf("%s %s (%s): bash gave %q; recorded %q; the Go gave %q (error %v)", c.Fn, c.Arg, c.Why, bash, c.Want, goOut, goErr)
			}
		})
	}
}
