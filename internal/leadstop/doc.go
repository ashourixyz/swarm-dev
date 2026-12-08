// Package leadstop is the Go copy of the decisions hooks/lead-stop.sh makes, the Stop hook that
// keeps the lead's turn going while the step `swarm.sh next` names has not started. Started is the
// hook's started(): whether that step is under way, or is a stop that waits on the user. BoardNewer
// is its board_newer, and Name its name().
//
// Nothing runs it yet: the lead-stop entry in cmd/swarm wires it. The caller passes what the hook
// looks up outside the project (the board folder, herdr's agent list, whether herdr lists an agent,
// and agent_name's cut) as functions. Started calls each only in the step's branch that needs it, at
// most once. A lookup that fails is an error, which the caller reads as "allow the stop", apart from
// a step that has not started.
package leadstop
