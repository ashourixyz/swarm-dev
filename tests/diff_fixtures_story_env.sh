# shellcheck shell=bash
# diff_fixtures_story_env.sh — tests/speed_run.sh's fixtures for story_env, agent_env_names (bin/lib/agents.sh)
# and bin/swarm.sh's check that agent_env names nothing reserved: the binary's _story-env, _agent-env-names
# and _reserved-env (cmd/swarm/story_env.go, internal/agentenv's StoryEnv, AgentEnvNames and Reserved) in
# a tree that ports them. A base and a head must print the same lines and exit the same way.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# story_env_project <config line> <front-matter line>... — the project ROOT/proj (P), a git repo whose
# config is <config line>, with story s of epic e whose front matter holds the other lines. The command,
# from the project, is `swarm.sh _story-env <P>/docs/stories/s.md`, with FX_TOKEN and FX_AGENT set.
story_env_project() {
  local config="$1"; shift
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories"
  git -C "${P}" init -q
  printf '%s\n' "${config}" > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: building" "kind: code" "epic: e" "$@" --- "" "# s" > "${P}/docs/stories/s.md"
  start_bin
  FX_CWD="${P}"
  FX_ENV=(FX_TOKEN=fx FX_AGENT=a)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _story-env "${P}/docs/stories/s.md")
}

# The body, with agent_env set: the config check finds no reserved name, and the story's names print on
# one line, quotes gone, with no newline.
fx_story_env_body() { story_env_project "agent_env = FX_AGENT" "env: [FX_TOKEN, 'FX_AGENT']"; }
