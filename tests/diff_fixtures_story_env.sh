# shellcheck shell=bash
# diff_fixtures_story_env.sh — tests/diff_run.sh's fixtures for story_env, agent_env_names (bin/lib/agents.sh)
# and bin/swarm.sh's check that agent_env names nothing reserved: the binary's _story-env, _agent-env-names
# and _reserved-env (cmd/swarm/story_env.go, internal/agentenv's StoryEnv, AgentEnvNames and Reserved) in
# a tree that ports them. A base and a head must print the same lines and exit the same way.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# A block list at two indents is refused as no one-line list, exit 1.
fx_story_env_block() { story_env_project "" "env:" "  - FX_TOKEN"; }

# A name the session lacks is refused, naming the epic's conductor to restart.
fx_story_env_unset() { story_env_project "agent_env = FX_AGENT" "env: [FX_TOKEN, FX_GONE]"; }

# A name that loads code is reserved, so a story cannot name it.
fx_story_env_reserved() { story_env_project "" "env: [DYLD_INSERT_LIBRARIES]"; }

# agent_env naming a reserved name stops swarm.sh at its config check, naming the config's line and
# the first reserved name, before the command runs.
fx_story_env_agent_reserved() { story_env_project "agent_env = FX_AGENT LD_PRELOAD CLAUDECODE" "env: [FX_TOKEN]"; }

# A builder of story s started with agent_env set (diff_fixtures_start.sh's start_project): its launch
# wrapper exports agent_env's FX_AGENT beside the story's FX_TOKEN, and agent_env_names warns on stderr
# of FX_GONE, which the session lacks.
fx_story_env_agent_start() {
  start_project code
  echo "agent_env = FX_AGENT FX_GONE" > "${P}/.claude/swarm/config"
  FX_ENV+=(FX_AGENT=a)
}
