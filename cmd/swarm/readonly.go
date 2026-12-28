package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readOnly is the commands that change nothing, so a run of one logs no event: the readers, the waits
// conductors run all the time (wait, wait-pr, watch) and the test hooks. A new read-only command gets a file
// in bin/readonly/, whose one line says what it writes, and no name here. Every other command is logged (fail
// closed: a new one is, until it is named), and so is tidy --yes (internal/cmdevent's Logged).
//
// Some write lines or files of their own. wait writes `nudge <name>` and `resume <name>`, one per nudge or
// API-error resume it sends. A conductor's watch writes `pr-opened <slug>` when it says a story PR opened, and
// `wake-held <conductor>` when wake_action_floor held the line it found. wait-pr writes `first-green <slug>`,
// once per story PR, _fix-main its main-red line and _close-when-idle its close-when-idle line. The steps of
// the board PR that optimise --file runs log theirs. outcomes, and flow and dataset, which run it, append to
// .swarm/outcomes-prs.tsv, their cache of finished stories' PRs. status and next each append a row to
// .swarm/run-times.tsv (mainTimed). _step keeps next's step in .swarm/step-cache.
var readOnly = []string{
	"_agent-where",
	"_base",
	"_base-merged",
	"_board-rel",
	"_brief",
	"_build-started",
	"_ci-red-scan",
	"_clashes",
	"_close-when-idle",
	"_conductor",
	"_declines",
	"_dropped-lines",
	"_finished",
	"_fix-main",
	"_goal-entry",
	"_herdr-events",
	"_login-expired",
	"_longest-child",
	"_mtime",
	"_name",
	"_name-slug",
	"_outcomes-join",
	"_pane",
	"_pane-clear",
	"_require-trusted",
	"_resend-box",
	"_restart-took",
	"_review-red-scan",
	"_role",
	"_session-id",
	"_session-log",
	"_session-mark",
	"_session-mtime",
	"_session-state",
	"_session-took",
	"_sign-blocked",
	"_step",
	"_step-up",
	"_stuck-kinds",
	"_stuck-rows",
	"_target",
	"_tell-queue-check",
	"_test-running",
	"_tidy-panes",
	"_trusted",
	"_unblock-scan",
	"_union-file",
	"_usage-limit",
	"_waiting-agents",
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
