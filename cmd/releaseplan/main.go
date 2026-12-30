// Command releaseplan prints what release.yml must do for a push to main, as scripts/publish-release.sh
// plan does. No workflow runs it yet. Run it from the root of a checkout that holds SHA and BEFORE: it
// takes no argument, and reads REPO (owner/name), SHA (the pushed commit), BEFORE (the push's previous
// tip) and REF (the branch a release moves, default prerelease); gh reads GH_TOKEN.
//
// It prints one line. On a plan it first adds steps= to the file GITHUB_OUTPUT names, and tag= unless the
// steps are none. On a refusal, or a file it cannot write, the line says why and the exit is 1. The
// rules are internal/release/publish.go's.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/release"
)

const (
	// root is the checkout: the folder the program runs in.
	root = "."
	// build is the release contract's script under root.
	build = "scripts/build.sh"
	// listBound bounds build --list, which prints its lines and builds nothing.
	listBound = 10 * time.Second
	// unwritten is the refusal for a GITHUB_OUTPUT that cannot be written.
	unwritten = "publish-release: cannot write the plan to GITHUB_OUTPUT"
)

func main() { os.Exit(plan()) }

// plan makes the plan, hands it to GITHUB_OUTPUT, prints its line and gives the exit code.
func plan() int {
	files := store.Files{}
	d := release.Deps{Repo: git.Repo{}, Host: gh.Host{}, Store: files, ProjectDir: root}
	out, err := d.PublishPlan(release.PublishIn{
		Repo: os.Getenv("REPO"), SHA: os.Getenv("SHA"), Before: os.Getenv("BEFORE"), Ref: os.Getenv("REF"),
		Build: build,
		List: func() (string, bool) {
			list, err := files.ReleaseContract(root, listBound)
			return string(list), err == nil
		},
	})
	if err != nil {
		fmt.Println(err)
		return 1
	}
	if path := os.Getenv("GITHUB_OUTPUT"); path != "" {
		if err := files.AppendLines(path, out.Outputs()); err != nil {
			fmt.Println(unwritten)
			return 1
		}
	}
	fmt.Println(out.Line)
	return 0
}
