// Package leadstop is the Go copy of the decisions hooks/lead-stop.sh made in bash, the Stop hook that
// keeps the lead's turn going while the step `swarm.sh next` names has not started. Started is the
// hook's started(): whether that step is under way, or is a stop that waits on the user. BoardNewer
// is its board_newer, and Name its name(). The hook's functions and settings this package's comments
// name (started(), fresh_step, keep_step, LEAD_STOP_SECONDS and the rest) are those of v0.40.0's
// hooks/lead-stop.sh, the last before the hook ran the binary.
//
// cmd/swarm's _lead-stop entry runs it, for hooks/lead-stop.sh past its gate. The caller passes what the hook
// looks up outside the project (the board folder, herdr's agent list, whether herdr lists an agent,
// and agent_name's cut) as functions. Started calls each only in the step's branch that needs it, at
// most once. A lookup that fails is an error, which the caller reads as "allow the stop", apart from
// a step that has not started.
package leadstop
