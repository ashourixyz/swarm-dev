// Package noagent is the no-agent: and no-review: lines' rules, moved to Go from bin/lib/lifecycle.sh's
// no_agent_lines and the functions it calls. events.go holds its three folds over events.tsv:
// no_agent_events (Events), no_review_events (ReviewEvents) and review_restart_try (RestartTry).
// Each reads the log once through the store, and a missing log is a log with no rows.
// cmd/swarm/no_agent.go runs it, as the binary's _no-agent-lines, _no-agent-granted and
// _review-restart-try, and its Exit for _unsent-lines; cmd/swarm/prompt_lines.go runs Exit and the
// resend readers, for the prompt: lines and as _resend-busy.
package noagent
