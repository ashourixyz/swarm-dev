# shellcheck shell=bash
# diff_fixtures_codex_web.sh — tests/diff_run.sh's fixtures for a pane codex's start flags: the web
# search codex_web and codex's own model_provider give it (codex_web_search, bin/lib/agents.sh), and
# the fixed flags beside its sandbox. A base that worked them out in bash, with awk reading the
# provider, and a head that runs the binary's _codex-web entry must make the same herdr agent start
# call, print the same lines and exit the same way. Each starts `swarm.sh agent t cx <work> codex
# <brief>` on diff_fixtures_cmds.sh's empty project, with a herdr stub that opens a pane and takes the
# start and the brief, and CODEX_HOME holding the config.toml the fixture writes. <work> is outside any
# git repo (GIT_CEILING_DIRECTORIES stops the search at ROOT), so the start sets no project trust and
# reads the config only for the provider. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# codex_web_bin — build the tree's binary as binary_path finds or builds it, so a run times its command
# and not the build. A tree that is a git checkout builds its own, as diff_run.sh passes it no
# SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
codex_web_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) \
    > /dev/null 2>&1 || true
}

# codex_web_project <setting> [config.toml] — the empty project with <setting> as its config (empty for
# none), codex's config.toml as given (none when omitted), the herdr stub and the start of pane codex
# cx.
codex_web_project() {
  diff_empty_project
  mkdir -p "${ROOT}/work" "${ROOT}/codexhome"
  [[ -z "$1" ]] || printf '%s\n' "$1" > "${ROOT}/proj/.claude/swarm/config"
  [[ $# -lt 2 ]] || printf '%s\n' "$2" > "${ROOT}/codexhome/config.toml"
  echo brief > "${ROOT}/brief.md"
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
  codex_web_bin
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("CODEX_HOME=${ROOT}/codexhome" "GIT_CEILING_DIRECTORIES=${ROOT}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" agent t cx "${ROOT}/work" codex "${ROOT}/brief.md")
  FX_CALLS=("herdr agent start cx")
}

# A top-level model_provider of bedrock, with a comment before it and a table after: search off, said
# once by name. fx_codex_web_body runs its provider read alone, which tests/nopy_list.txt bars awk for.
fx_codex_web() {
  codex_web_project "" "$(printf '%s\n' '# a comment' 'model_provider = "bedrock"' '[model_providers.bedrock]' 'name = "x"')"
}
# codex's built-in id, in single quotes: search off, said.
fx_codex_web_amazon() { codex_web_project "" "model_provider = 'amazon-bedrock'"; }
# openai: search on, nothing said.
fx_codex_web_openai() { codex_web_project "" 'model_provider = "openai"'; }
# No config.toml at all: search on.
fx_codex_web_no_file() { codex_web_project ""; }
# A model_provider only inside a [profiles] table is not codex's own: search on.
fx_codex_web_profile() {
  codex_web_project "" "$(printf '%s\n' 'model = "o3"' '[profiles.aws]' 'model_provider = "bedrock"')"
}
# codex_web = off: search off on a provider that could search, and nothing said.
fx_codex_web_off() { codex_web_project "codex_web = off" 'model_provider = "openai"'; }
# codex_web = off on Bedrock: search off, and nothing said, as off is the user's choice.
fx_codex_web_off_bedrock() { codex_web_project "codex_web = off" 'model_provider = "bedrock"'; }
# codex_web = live, set: search on.
fx_codex_web_live() { codex_web_project "codex_web = live" 'model_provider = "openai"'; }

# The body: the tree's binary's _codex-web on fx_codex_web's Bedrock config, run directly with the frame
# it needs, its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar awk for the
# provider read that codex_provider's awk did. Not through swarm.sh, which starts awk itself on every run
# (its SWARM_SLEEP_SCALE check). A tree with no bin/ported/_codex-web runs nothing, so both trees match.
fx_codex_web_body() {
  local bin
  fx_codex_web
  FX_CALLS=()
  if tree_runs "${TREE}" _codex-web; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    bin="$( ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) 2>/dev/null)"
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c '"$@" > /dev/null 2>&1; exit 0' _ env "SWARMDEV_PROJECT=${ROOT}/proj" SWARMDEV_CFG_codex_web=live \
      "${bin}" _codex-web cx high "${ROOT}/codexhome/config.toml")
  else
    FX_CMD=(true)
  fi
}
