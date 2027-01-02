package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readOnly is the commands that change nothing, so a run of one logs no event: the readers, the waits
// conductors run all the time (wait, wait-pr, watch) and the test hooks. A new read-only command gets a file
// in bin/readonly/, whose one line says what it writes, and no name here. It also gets a file in
// testdata/store_reads/, with which TestMovedStoreReadsChangeNothing runs it beside a store and checks that the
// store is unchanged. Every other command is logged (fail
// closed: a new one is, until it is named), and so is tidy --yes (internal/cmdevent's Logged).
//
// Some write lines or files of their own. wait writes `nudge <name>` and `resume <name>`, one per nudge or
// API-error resume it sends, and wait --lead keeps what it showed on the desktop in .swarm/notified.tsv. A conductor's watch writes `pr-opened <slug>` when it says a story PR opened, and
// `wake-held <conductor>` when wake_action_floor held the line it found. wait-pr writes `first-green <slug>`,
// once per story PR, _fix-main its main-red line and _close-when-idle its close-when-idle line. The steps of
// the board PR that optimise --file runs log theirs. outcomes, and flow and dataset, which run it, append to
// .swarm/outcomes-prs.tsv, their cache of finished stories' PRs. status and next each append a row to
// .swarm/run-times.tsv (mainTimed). status and wait --lead take a login that works again out of .swarm/logins, and
// wait --lead keeps when it last checked one in .swarm/logins.checked. _step keeps next's step in .swarm/step-cache.
// doctor writes the test row of .swarm/notified.tsv when it sends a test notification. Its --asked-file form
// writes the yes row and logs its own doctor line, so a refused one logs none.
var readOnly = []string{
	"_base",
	"_base-merged",
	"_brief",
	"_build-started",
	"_ci-red-scan",
	"_clashes",
	"_close-when-idle",
	"_conductor",
	"_dropped-lines",
	"_fix-main",
	"_mtime",
	"_name",
	"_outcomes-join",
	"_pane",
	"_require-trusted",
	"_review-red-scan",
	"_role",
	"_session-log",
	"_step",
	"_step-up",
	"_target",
	"_tell-queue-check",
	"_trusted",
	"_unblock-scan",
	"base",
	"config",
	"cost",
	"dataset",
	"doctor",
	"dropped-lines",
	"features",
	"findings",
	"flow",
	"grants",
	"lessons",
	"next",
	"optimise",
	"outcomes",
	"policy",
	"retro",
	"review-yield",
	"stalls",
	"status",
	"swarms",
	"wait",
	"wait-pr",
	"watch",
	"where",
}

// readOnlyNames is readOnly and then the name of each file in bin/readonly/ under home, the plugin's folder,
// a regular file, or a symlink to one, whose name holds no dot. A folder
// that is missing or cannot be read adds none, so its commands are logged.
func readOnlyNames(st iface.Store, home string) []string {
	names := slices.Clone(readOnly)
	// Glob's one error is a malformed pattern, which * is not.
	paths, _ := st.Glob(filepath.Join(home, "bin", "readonly"), "*")
	for _, p := range paths {
		if name := filepath.Base(p); !strings.Contains(name, ".") && st.IsFile(p) {
			names = append(names, name)
		}
	}
	return names
}

// isReadOnly reports whether the command name changes nothing, so its run logs no event.
func isReadOnly(st iface.Store, home, name string) bool {
	return slices.Contains(readOnlyNames(st, home), name)
}
