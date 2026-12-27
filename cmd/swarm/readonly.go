package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readOnly is the commands that change nothing, so a run of one logs no event: the names on
// bin/swarm.sh's READ_ONLY_COMMANDS line, sorted. A new read-only command gets a file in bin/readonly/
// and no name here. Nothing runs this yet: bin/swarm.sh decides what is logged until its main moves to Go.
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
	"_epic-planned",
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
// as bin/swarm.sh's glob adds them: a regular file, or a symlink to one, whose name holds no dot. A folder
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
