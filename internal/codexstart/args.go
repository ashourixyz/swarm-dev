package codexstart

// flag is the option before each setting a pane codex starts with: codex's config override.
const flag = "-c"

// Args is the settings a pane codex starts with, beside its sandbox, each after a -c, in the order
// bash's start_agent gave them: effort is its reasoning effort and web its web_search value
// (WebSearch's answer), each put in quotes as given.
//   - features.hooks=false: codex opens a review dialog for an untrusted hook (herdr's,
//     ~/.codex/hooks.json) when the brief starts the session, and the brief is lost behind it. Off
//     trusts nothing; none runs here.
//   - model_reasoning_effort, the agent's effort.
//   - check_for_update_on_startup=false: codex's startup prompt to upgrade takes the pane, and the
//     brief then lands in a bare shell.
//   - approval_policy="never": a command the sandbox refuses (a git fetch, with the shell's network
//     off) fails back to codex, which carries on, where a prompt would block its pane
//     (https://github.com/ashourixyz/swarm-dev/issues/1388).
//   - web_search, last.
func Args(web, effort string) []string {
	return []string{
		flag, "features.hooks=false",
		flag, `model_reasoning_effort="` + effort + `"`,
		flag, "check_for_update_on_startup=false",
		flag, `approval_policy="never"`,
		flag, `web_search="` + web + `"`,
	}
}
