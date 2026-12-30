// Command boardonly is CI's board-only gate, in Go: whether the job that runs it may skip its later
// steps. It prints `board-only: <true|false> (<why>)`, then appends `board_only=<true|false>` to
// GITHUB_OUTPUT. The rules are internal/boardonly's. ci.yml and go.yml run it, built from the PR's base. It reads
// GITHUB_EVENT_NAME, BASE_SHA (the event's base SHA), GITHUB_REPOSITORY and GITHUB_OUTPUT, and gh reads
// GH_TOKEN.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardonly"
	"github.com/redscaresu/swarm-dev/internal/clock"
)

// mainNoOutput takes the output of a run with no GITHUB_OUTPUT, which is one by hand.
const mainNoOutput = "/dev/null"

// mainReadLimit bounds each read of GitHub. Only the test sets it.
var mainReadLimit = boardonly.ReadLimit

func main() { os.Exit(mainRun(os.Stdout, os.Stderr)) }

// mainRun judges the run its environment names and reports the verdict. The output is its last act, so
// a crash, or an output it cannot write, exits non-zero with no verdict and fails the job.
func mainRun(stdout, stderr io.Writer) int {
	skip, why := boardonly.Gate(mainDeps(stdout, stderr), boardonly.In{Event: os.Getenv("GITHUB_EVENT_NAME"),
		BaseSHA: os.Getenv("BASE_SHA"), Repo: os.Getenv("GITHUB_REPOSITORY")})
	_, err := fmt.Fprintf(stdout, "board-only: %t (%s)\n", skip, why)
	if err == nil {
		output := os.Getenv("GITHUB_OUTPUT")
		if output == "" {
			output = mainNoOutput
		}
		err = store.Files{}.AppendLines(output, []string{fmt.Sprintf("board_only=%t", skip)})
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "board-only: cannot write the verdict: %v\n", err)
		return 1
	}
	return 0
}

// mainDeps is what the gate works through in CI. Group ends what a hung gh started with it.
func mainDeps(stdout, stderr io.Writer) boardonly.Deps {
	return boardonly.Deps{Repo: git.Repo{}, Host: gh.Host{Group: true}, Sleep: clock.Sleep,
		ReadLimit: mainReadLimit, Stdout: stdout, Stderr: stderr}
}
