#!/usr/bin/env bash
# swarm.sh — run agents in herdr panes so every one can be watched.
# Its usage is cmd/swarm/usage.txt, which the binary prints for no command or an unknown one.
#
# The project is, first match wins: $SWARM_PROJECT; the nearest directory up from here with
# .claude/swarm/config (mapped to the main checkout when it is in a git worktree); the main checkout
# of the git repo you are in. With SWARM_FORBID_PROJECT naming a directory (the test runner and
# tests/test_helpers.sh name the checkout the tests run from), that project and its worktrees are refused.
# Settings live in .claude/swarm/config (see config below). Must run
# inside herdr (HERDR_ENV=1). An epic gets a tab named for it: the conductor's pane, then a pane per
# story, each named. A story outside any epic gets its own tab. Tabs hold at most four panes (a 2x2
# grid); a fifth agent opens "<tab>-2", and so on, so no pane gets too small to follow.
set -euo pipefail

# die <message> — stop. No event is logged for it: the binary logs each command it runs (cmd/swarm's mainLogged).
die() { echo "swarm: $*" >&2; exit 1; }
# CALL_LINE: this swarm.sh's command and its arguments, as dispatch was given them, which a board lock's
# holder file names (state_lock); set only by dispatch.
CALL_LINE=""

# wait-pr's exit 1 means a check is red, and dropped-lines' that base lines were dropped, so a die before
# dispatch execs the binary, such as a bad config line, no binary or no swarm project,
# exits 2. The binary's own exit code is final: no trap runs after the exec.
if [[ "${1:-}" == wait-pr || "${1:-}" == dropped-lines ]]; then
  trap 'rc=$?; [[ ${rc} -eq 0 ]] || exit 2' EXIT
fi

# SWARM_SLEEP_SCALE multiplies the fixed sleeps (nap; default 1, make test sets 0.01). It is checked
# here, before anything runs: a bad one found at its first sleep would stop a command halfway, after a
# merge, a started agent or a started codex. At least 0.001, so the shortest of them (1 s) still
# sleeps a millisecond: 0, or a scale that rounds to it, would make a poll loop a busy one.
awk -v k="${SWARM_SLEEP_SCALE:-1}" 'BEGIN { exit !(k ~ /^[0-9]*\.?[0-9]+$/ && k + 0 >= 0.001) }' \
  || die "SWARM_SLEEP_SCALE: '${SWARM_SLEEP_SCALE}' is not a number of at least 0.001"

# The framework itself: this script's repo, whose docs/method.md the briefs point at.
SWARM_HOME="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# plugin_id <plugin root> — set PLUGIN, the plugin's ID in Claude Code (<plugin>@<marketplace>), and
# MARKETPLACE, the marketplace it was installed from, from <root>'s path. Claude Code installs a plugin
# at <dir>/plugins/cache/<marketplace>/<plugin>/<version>, so swarm-dev@swarm-dev-pre sits at
# plugins/cache/swarm-dev-pre/swarm-dev/<version>. Only whole path segments count: the two above
# <marketplace> must be exactly plugins, then cache, and PLUGIN_CACHED is then set. Any other path (a
# git checkout, a test's tree) leaves swarm-dev@swarm-dev and swarm-dev, and PLUGIN_CACHED empty: an
# update or a release's upgrade reads the install from Claude Code's record then (plugin.Installed in
# the update and _release-upgrade entries). It uses parameter expansion alone, as every call pays for it.
PLUGIN=swarm-dev@swarm-dev
MARKETPLACE=swarm-dev
PLUGIN_CACHED=""
plugin_id() {
  local up="${1%/*}" plugin market
  plugin="${up##*/}"; up="${up%/*}"
  market="${up##*/}"; up="${up%/*}"
  [[ -n "${plugin}" && -n "${market}" && "${up}" == */plugins/cache ]] || return 0
  PLUGIN="${plugin}@${market}"; MARKETPLACE="${market}"; PLUGIN_CACHED=1
}
plugin_id "${SWARM_HOME}"

# plugin_version — the top-level "version" string of the plugin.json on stdin, as python3's json.load
# reads it, in bash builtins alone: each process start counts in the speed job. It scans the text,
# keeping a stack of the open objects and arrays and reading each string to its closing quote, escapes
# included, so a "version" key in a nested object is never taken. With two top-level "version" keys the
# last wins, as in json.load. It exits 1 with nothing on stdout when the input is empty or not an
# object, the object never closes or has more than whitespace after it, it has no top-level "version",
# or that value is not a string. A \u escape in the value outside ASCII, or of NUL, also exits 1: bash
# 3.2's printf has no \u. It checks the brackets pair up and the escapes are JSON's, and no more of the
# grammar than that.
plugin_version() {
  local ws=$' \t\n\r' s rest c str chunk esc oct ch
  local stack="" key=0 want=0 found=0 bad ver="" closed=0
  local stop="[]\"{}[,:${ws}]"
  IFS= read -r -d '' s || true
  rest="${s#"${s%%[!"${ws}"]*}"}"
  [[ "${rest:0:1}" == "{" ]] || return 1
  while [[ -n "${rest}" ]]; do
    c="${rest:0:1}"
    case "${c}" in
      '"')
        rest="${rest:1}"; str=""; bad=0
        while :; do
          chunk="${rest%%[\"\\]*}"; str+="${chunk}"; rest="${rest:${#chunk}}"
          [[ -n "${rest}" ]] || return 1
          [[ "${rest:0:1}" == '"' ]] && { rest="${rest:1}"; break; }
          esc="${rest:1:1}"; rest="${rest:2}"
          case "${esc}" in
            '"'|"\\"|/) str+="${esc}" ;;
            b) str+=$'\b' ;;
            f) str+=$'\f' ;;
            n) str+=$'\n' ;;
            r) str+=$'\r' ;;
            t) str+=$'\t' ;;
            u)
              chunk="${rest:0:4}"; rest="${rest:4}"
              [[ "${chunk}" == [0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F] ]] || return 1
              if (( 16#${chunk} > 0 && 16#${chunk} < 128 )); then
                printf -v oct '%03o' "$((16#${chunk}))"; printf -v ch '%b' "\\0${oct}"; str+="${ch}"
              else
                bad=1
              fi ;;
            *) return 1 ;;
          esac
        done
        if [[ "${stack}" == "{" ]] && (( key )); then
          key=0; want=0
          if [[ "${str}" == version ]] && (( ! bad )); then want=1; fi
        elif (( want )); then
          want=0; ver="${str}"; found=$(( ! bad ))
        fi ;;
      '{'|'[')
        (( want )) && { want=0; found=0; }
        stack+="${c}"; key=0; [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      '}'|']')
        case "${stack:${#stack}-1}${c}" in '{}'|'[]') ;; *) return 1 ;; esac
        stack="${stack%?}"; key=0; rest="${rest:1}"
        [[ -n "${stack}" ]] || { closed=1; break; } ;;
      ,)
        [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      :|' '|$'\t'|$'\n'|$'\r')
        rest="${rest:1}" ;;
      *)
        (( want )) && { want=0; found=0; }
        # shellcheck disable=SC2295 # stop is a pattern: the characters a scalar ends at
        chunk="${rest%%${stop}*}"; rest="${rest:${#chunk}}" ;;
    esac
  done
  (( closed && found )) && [[ -z "${rest//["${ws}"]/}" ]] || return 1
  printf '%s\n' "${ver}"
}

# The binary's lib comes first: binary_ensure, below, in the version and update arms, runs before a
# project is looked for. It starts no process when sourced.
# shellcheck source=bin/lib/binary.sh
source "${SWARM_HOME}/bin/lib/binary.sh"

# Neither needs a project: they run before one is looked for. update runs in this copy's binary, as
# every other ported call does: with none, after binary_ensure's or binary_exe's line, it names the two
# claude commands to run, runs neither and exits 0. binary_ensure runs in a subshell, so the SWARMDEV_BIN
# it exports never reaches the new copy's swarm.sh version, which must fetch that copy's own binary.
case "${1:-}" in
  # version prints the installed version; then, in an installed copy with no binary, binary_ensure fetches
  # this version's binary or builds it from source; then the binary's version entry (cmd/swarm/version.go)
  # looks up the published version on the ref MARKETPLACE follows, or at SWARM_LATEST_URL, and warns when
  # it is newer. No failure is an error, so /swarm-dev:swarm still runs: with no binary, what binary_ensure
  # or binary_exe printed stays on stderr and version stops there, exit 0; a failed lookup prints nothing.
  # The binary gets no frame: there is no project yet.
  version)
    have="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"
    echo "swarm-dev ${have}"
    binary_ensure "${SWARM_HOME}" || exit 0
    version_bin="$(binary_exe)" || exit 0
    "${version_bin}" version "${SWARM_HOME}" "${MARKETPLACE}" "${SWARM_LATEST_URL:-}"; exit ;;
  # update execs the binary's update entry (cmd/swarm/update.go) with no frame, so a TERM, HUP or INT to
  # swarm.sh reaches the binary, which stops the claude or new copy it runs. It passes the plugin ID and
  # marketplace plugin_id set, whether the copy is in the plugin cache, and SWARM_UPDATE_WAIT's raw value.
  update)
    if ! (binary_ensure "${SWARM_HOME}") || ! update_bin="$(binary_exe)"; then
      echo "warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update ${MARKETPLACE}, then claude plugin update ${PLUGIN}"
      exit 0
    fi
    exec "${update_bin}" update "${PLUGIN}" "${MARKETPLACE}" "${PLUGIN_CACHED}" "${SWARM_UPDATE_WAIT:-}" ;;
esac

# Every other call, inside a project or not, first makes sure an installed copy has its checked binary
# (binary_ensure). When it cannot, its one line is the call's last: no command's bash runs.
binary_ensure "${SWARM_HOME}" || exit 1

# main_checkout <dir> — <dir> as it sits in its repo's main checkout, so a worktree resolves to the
# same project as the checkout it came from. Fails when <dir> is not in a git repo.
main_checkout() {
  local common top rel
  common="$(git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" || return 1
  top="$(git -C "$1" rev-parse --show-toplevel)"
  rel="${1#"${top}"}"
  echo "$(dirname "${common}")${rel}"
}

find_project() {
  local d
  if [[ -n "${SWARM_PROJECT:-}" ]]; then
    (cd "${SWARM_PROJECT}" 2>/dev/null && pwd -P) || die "SWARM_PROJECT ${SWARM_PROJECT} is not a directory"
    return
  fi
  d="$(pwd -P)"
  while [[ "${d}" != / ]]; do
    if [[ -f "${d}/.claude/swarm/config" ]]; then
      main_checkout "${d}" || echo "${d}"
      return
    fi
    d="$(dirname "${d}")"
  done
  main_checkout "$(pwd -P)" || die "not in a swarm project: no .claude/swarm/config above here and not in a git repo"
}

PROJECT_DIR="$(find_project)"
# A test names the checkout it runs from in SWARM_FORBID_PROJECT (scripts/test.sh and tests/test_helpers.sh
# set it to the main checkout): swarm.sh refuses to act on that project, named directly (a cd into it,
# SWARM_PROJECT) or through a worktree of it (SWARM_PROJECT naming the worktree, which find_project
# takes as given, so its main checkout is compared too). The hooks' own event lines (hooks/merge-guard.sh
# through the binary's _guard, hooks/lead-stop.sh through its _lead-stop) are not swarm.sh calls; each entry
# checks it itself and writes no line there.
if [[ -n "${SWARM_FORBID_PROJECT:-}" ]]; then
  forbid_dir="$(cd "${SWARM_FORBID_PROJECT}" 2>/dev/null && pwd -P)" || forbid_dir=""
  forbid_main="$(main_checkout "${PROJECT_DIR}" 2>/dev/null)" || forbid_main=""
  [[ -z "${forbid_main}" ]] || forbid_main="$(cd "${forbid_main}" 2>/dev/null && pwd -P)" || forbid_main=""
  if [[ -n "${forbid_dir}" ]] && [[ "$(cd "${PROJECT_DIR}" && pwd -P)" == "${forbid_dir}" || "${forbid_main}" == "${forbid_dir}" ]]; then
    die "SWARM_FORBID_PROJECT: ${PROJECT_DIR} is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in SWARM_PROJECT"
  fi
  unset forbid_dir forbid_main
fi
CONFIG_FILE="${PROJECT_DIR}/.claude/swarm/config"

# Settings and the project's config: load_settings and load_config, which run as the file is sourced.
# shellcheck source=bin/lib/config.sh
source "${SWARM_HOME}/bin/lib/config.sh"

# abs_path <path> — <path>, relative to the project dir unless it is absolute.
abs_path() { if [[ "$1" == /* ]]; then echo "$1"; else echo "${PROJECT_DIR}/$1"; fi; }
# board_rel — the board's path from the project root with a trailing /, empty for a board at the root
# (a board outside the repo gives its full path, with the /).
board_rel() { [[ "${BOARD}" == "${PROJECT_DIR}" ]] || echo "${BOARD#"${PROJECT_DIR}"/}/"; }
# shellcheck disable=SC2154 # CFG_<key> is set from bin/settings/ by load_settings
BOARD="$(abs_path "${CFG_board_dir}")"
[[ -d "${BOARD}" ]] && BOARD="$(cd "${BOARD}" && pwd -P)"   # so a board_dir with .. is compared as the real path
# shellcheck disable=SC2034 # binary_run hands it to the binary as the repos_dir setting (bin/lib/binary.sh)
{ REPOS_DIR="$(dirname "${PROJECT_DIR}")"; [[ -z "${CFG_repos_dir}" ]] || REPOS_DIR="$(abs_path "${CFG_repos_dir}")"; }
PROJECT_IS_GIT=0; [[ -e "${PROJECT_DIR}/.git" ]] && PROJECT_IS_GIT=1
# A builder can change the board in its own PR only when the board is in the project's repo.
BOARD_IN_REPO=0; [[ ${PROJECT_IS_GIT} == 1 && "${BOARD}/" == "${PROJECT_DIR}/"* ]] && BOARD_IN_REPO=1

STATE_DIR="${PROJECT_DIR}/.swarm/state"
# Project rules every builder gets after the standard ones: commit trailers, secrets, ADR rules.
PROJECT_BRIEF="${PROJECT_DIR}/.claude/swarm/brief.md"
PANES_PER_TAB=4

# repo_dir <name> — where a story's repo is: the project itself when <name> is empty or the
# project's own name, else <repos_dir>/<name>. Fails, printing why on stdout, when there is no such
# repo. The rule is the binary's (internal/base's RepoDir, through cmd/swarm/reader_repodir.go).
repo_dir() { binary_run _reader repo-dir "$1"; }

# worktree_for <repo-dir> <slug> — where a story's worktree goes: beside its repo, in <repo>-wt/.
# shellcheck disable=SC2329 # hld_pr_open calls it
worktree_for() { echo "$(dirname "$1")/$(basename "$1")-wt/$2"; }

# base_for <repo-dir> — the branch a story starts from and merges into, fetched: the first
# base_branches entry origin has, or origin's default branch when the list is empty. Each is asked
# of origin itself, not the clone's cached refs, which a single-branch clone or a changed default
# would get wrong. A listed branch origin has but that will not fetch stops it, never falling back
# to the next. Never a guess. The rule is the binary's (internal/base's Pick, through cmd/swarm/base.go).
base_for() { binary_run _base "$1"; }

# ROLE_GROUPS: every role, by group, as internal/policy's table lists them; the binary's policy entry
# gives each role's model and effort (`binary_run policy <role>`). internal/policy's tests pin the two
# lists, and its ladder to LADDER_MODELS below, by running bash over this line.
ROLE_GROUPS="design:epic,epic-review,hld,hld-review,hld-lead planning:survey,lead,skeptic,critic,codex building:code,code-risky,code-sonnet,docs,chore,escalate conducting:conduct,review,review-fallback"
# BUILDER_ROLES: the building group, the roles that build a story (outcomes, builder_subagent_model),
# plus LEGACY_BUILDER_ROLES: roles nothing starts now, kept so agents.tsv's past builds still count.
# They are in neither policy nor the ladder.
LEGACY_BUILDER_ROLES="verify"
BUILDER_ROLES="${ROLE_GROUPS#*building:}"; BUILDER_ROLES="${BUILDER_ROLES%% *}"; BUILDER_ROLES="${BUILDER_ROLES//,/ } ${LEGACY_BUILDER_ROLES}"

# LADDER_MODELS: the models a building role runs on, low to high (the policy's). escalate_ladder names
# some of them, each once and rising, so a step-up never steps down or back; a build on a model below
# the ladder's first rung (a chore on haiku) steps to it.
LADDER_MODELS="haiku sonnet opus fable"
# model_rank <model> — how many of LADDER_MODELS come before <model>; fails for any other model.
model_rank() {
  local p=" ${LADDER_MODELS} " w
  [[ "${p}" == *" $1 "* ]] || return 1
  read -r -a w <<< "${p%%" $1 "*}"
  echo "${#w[@]}"
}
_rank=-1
# shellcheck disable=SC2154 # load_config assigns CFG_escalate_ladder and SRC_escalate_ladder with printf -v
for _m in ${CFG_escalate_ladder//,/ }; do
  _r="$(model_rank "${_m}")" \
    || die "${SRC_escalate_ladder}: escalate_ladder: '${_m}' is not one of the models building roles run on (${LADDER_MODELS})"
  (( _r > _rank )) \
    || die "${SRC_escalate_ladder}: escalate_ladder: '${_m}' comes after a model as high or higher; name each model once, from low to high, such as sonnet,opus,fable"
  _rank=${_r}
done

# agent_name <name> — the herdr agent name for anything started or waited on. start_agent and
# `wait` both map through here, so every caller agrees: lowercase, [a-z0-9_-], starting with a letter, at most AGENT_NAME_MAX characters.
AGENT_NAME_MAX=32
agent_name() {
  local n
  n=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')
  [[ "${n}" =~ ^[a-z] ]] || n="s${n}"
  printf '%s' "${n:0:${AGENT_NAME_MAX}}"
}

# cut_record <herdr-name> [names] — the one full name this project's records hold (cut_names; <names>
# is their lines read once, for a caller that asks about many) whose agent name is <herdr-name>. Fails,
# printing nothing: 1 when none does, 2 when more than one does, since names that share their first
# AGENT_NAME_MAX characters share herdr's name, which then never says whose it is.
cut_record() {
  local n c hit="" k=0
  while IFS= read -r n; do
    [[ -n "${n}" ]] || continue
    # A slug, the usual name, is its own agent name up to the cut; only another name pays agent_name's forks.
    if [[ "${n}" =~ ^[a-z][a-z0-9_-]*$ ]]; then c="${n:0:${AGENT_NAME_MAX}}"; else c="$(agent_name "${n}")"; fi
    [[ "${c}" == "$1" ]] || continue
    hit="${n}"; k=$((k + 1))
  done < <(printf '%s\n' "${2-$(cut_names)}" | sort -u)
  [[ ${k} -gt 0 ]] || return 1
  [[ ${k} -eq 1 ]] || return 2
  echo "${hit}"
}

# cut_names — the full names this project's records hold, one a line: the tab records' pane names
# (.swarm/state; a conductor's line names its role, and its brief its name), the briefs'
# (.swarm/briefs/<name>.md; <name>.held-findings.md and the like are a build's other files) and the
# board's stories'. Of .swarm/state it reads the tab records alone, whose names are labels with no
# dot: a file whose name has one is skipped, since codex's brief copies there (brief-<name>.md) hold
# prose that can be shaped like a tab record's line, and .tmp files and watch-seen's temporary
# files are no pane's. An epic named brief-<x> keeps its record brief-<x>,
# with no dot, so only the dot tells them apart. Like own_panes, it reads only lines shaped like a
# tab record, and always succeeds.
cut_names() {
  local f b files=()
  for f in "${STATE_DIR}"/*; do
    b="${f##*/}"
    [[ -f "${f}" && "${b}" != *.* ]] || continue
    files+=("${f}")
  done
  [[ ${#files[@]} -eq 0 ]] \
    || awk 'NF == 2 && $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/ && $2 != "conductor" { print $2 }' "${files[@]}" 2>/dev/null || true
  for f in "${PROJECT_DIR}/.swarm/briefs"/*.md "${BOARD}/stories"/*.md; do
    f="${f##*/}"; f="${f%.md}"
    [[ "${f}" == *[.*]* ]] || echo "${f}"
  done
}

# shellcheck source=bin/lib/agents.sh
source "${SWARM_HOME}/bin/lib/agents.sh"
# shellcheck source=bin/lib/reports.sh
source "${SWARM_HOME}/bin/lib/reports.sh"
# shellcheck source=bin/lib/build.sh
source "${SWARM_HOME}/bin/lib/build.sh"
# shellcheck source=bin/lib/board.sh
source "${SWARM_HOME}/bin/lib/board.sh"
# shellcheck source=bin/lib/merge.sh
source "${SWARM_HOME}/bin/lib/merge.sh"
# shellcheck source=bin/lib/lifecycle.sh
source "${SWARM_HOME}/bin/lib/lifecycle.sh"
# agent_env's names, each checked for its form by load_config: the binary's _reserved-env
# (cmd/swarm/story_env.go) names the first reserved one, in one call over them all, made only when
# agent_env is set, so a board without it starts no binary here.
# shellcheck disable=SC2154 # load_config assigns both with printf -v
if [[ -n "${CFG_agent_env}" ]]; then
  # shellcheck disable=SC2086 # split on purpose: load_config took each name as [A-Z_][A-Z0-9_]*, which globs nothing
  _key="$(binary_run _reserved-env ${CFG_agent_env})" \
    || die "${SRC_agent_env}: agent_env: ${_key} is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code"
fi

# Everything runs from dispatch, called on the last line with `exit` beside it: bash reads a
# script as it executes, so a `git pull` that rewrites this file while an arm below runs would
# otherwise make it resume reading the new file mid-line.
# dispatch <command> [args] — run one command. A ported command, one with a marker bin/ported/<name>
# (is_ported), runs in the binary in place of this process (binary_exec), inside this frame: the project,
# the board and the settings are resolved above, and SWARM_FORBID_PROJECT already applies. So a TERM, HUP or
# INT to swarm.sh's pid or group reaches the binary, its exit code is final, its pid is the one a lock
# or a ps line names as swarm.sh's (BINARY_EXEC_NAME), and it logs the command's line in events.tsv
# (cmd/swarm/main.go's mainLogged). Every other name goes to its arm below, and one with no arm, or no
# name, to the binary, which prints the usage.
dispatch() {
  CALL_LINE="$*"
  cmd="${1:-}"; shift || true
  # status gets its one argument, as its bash arm gave it, and NO_AGENT_ASKS and STARTS_PER_REVIEW
  # (cmd/swarm/status_cmd.go).
  # tell's _findings-goal (cmd/swarm/tell.go) goes through findings_goal, which adds reply_sentence, bare under set -e;
  # with its marker, the _findings-goal arm below is never reached. merge gets what its release upgrade
  # takes from bash (merge_frame).
  if is_ported "${cmd}"; then
    case "${cmd}" in
      # status gets its one argument, NO_AGENT_ASKS and STARTS_PER_REVIEW (cmd/swarm/status_cmd.go).
      status) binary_exec status "${1:-}" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" ;;
      # tell's (cmd/swarm/findings_goal.go), with the reply the goal asks for.
      _findings-goal) binary_exec _findings-goal "${1:?slug}" "${2:?since}" "${3:?goal file}" "${4:?from}" "$(reply_sentence)" ;;
      merge) merge_frame ;;   # what its release upgrade takes from bash
    esac
    binary_exec "${cmd}" "$@"
  fi
  case "${cmd}" in
    # tell's _findings-goal (cmd/swarm/tell.go), which its bash ran bare, under set -e.
    _findings-goal) findings_goal "${1:?slug}" "${2:?since}" "${3:?goal file}" "${4:?from}" ;;
    # reconcile's (cmd/swarm/reconcile_arms.go): it runs bare, as its bash caller ran it, with no stdin.
    _restack-children) restack_children "${1:?slug}" "${@:2}" </dev/null ;;
    _name)  agent_name "${1:?slug}"; echo ;;                      # test hook: the agent name for a slug
    _next-reads) next_bridge_reads "$@" ;;                       # the binary's batched reads of the rules next has not ported (next_bridge_reads)
    _board-rel) board_rel ;;                                      # test hook: the board's path from the project root
    _target) own_target "$(agent_name "${1:?name}")" ;;          # this project's pane for an agent name, to address herdr by
    _mtime) session_mtime "${1:?name}" ;;                         # test hook: the session-log mtime the stall rule reads
    _trusted) require_trusted "${1:?cwd}"; echo trusted ;;        # test hook: whether Claude Code trusts a folder
    _pane)  require_herdr; next_pane "${1:?tab}" "${2:?cwd}" "${3:-}" ;;   # layout test hook: a pane, no agent
    _lead-reads) lead_bridge_reads "$@" ;;                       # the binary's batched reads of the bash the lead's PR and agent lines need (lead_bridge_reads)
    *) binary_run "${cmd}" ;;                                     # no command or an unknown one: the binary prints the usage and exits 2
  esac
}

# story_items <story file> <heading> — the items under a story's bold **<heading>** line: any text on
# that line, then the non-blank lines under it, up to the next bold line or markdown heading. The
# binary's _story-items entry (cmd/swarm/story_readers.go, internal/brief's Items) prints them.
# shellcheck disable=SC2329 # no bash caller left; tests/diff_fixtures_review_brief.sh reads it from this file
story_items() { binary_run _story-items "$1" "$2"; }

dispatch "$@"; exit
