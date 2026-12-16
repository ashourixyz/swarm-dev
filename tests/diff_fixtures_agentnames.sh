# shellcheck shell=bash
# diff_fixtures_agentnames.sh — tests/diff_run.sh's body fixture for own_panes, agent_field and
# list_field (bin/lib/agents.sh) and name_clash (bin/lib/build.sh), which the binary's _own-panes,
# _agent-field and _name-clash entries (cmd/swarm/agentnames.go, internal/agentnames) run. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with bin/ported/_agent-field
# runs its binary straight, with the arguments and the herdr list the bash hands it, never through
# swarm.sh, whose own start runs awk. An older tree runs its own bash functions, their lines taken from bin/swarm.sh,
# bin/lib/agents.sh and bin/lib/build.sh into a file the command sources, so the base runs its bash and
# not a copy. Once the entries are on main every base has the markers, so that side runs only on the PR
# that ported them. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# AN_DONE: the line the body prints once every read has run.
AN_DONE="agent names body: done"

# AN_HOLDER: the full name tab t's record gives pane w:1, past herdr's 32 characters; herdr lists its
# agent under the first 32. AN_CLASH shares those 32 and differs after.
AN_HOLDER="builder-long-name-aaaaaaaaaaaaaaaaaa-one"
AN_CLASH="builder-long-name-aaaaaaaaaaaaaaaaaa-two"

# AN_LIST: what the herdr stub prints for herdr agent list: AN_HOLDER's cut name in w:1, working; rev in
# w:2 with no agent_status; theirs in another project's pane x:9, idle, in /there.
AN_LIST='{"result":{"agents":[{"name":"builder-long-name-aaaaaaaaaaaaaa","pane_id":"w:1","agent_status":"working"},{"name":"rev","pane_id":"w:2"},{"name":"theirs","pane_id":"x:9","agent_status":"idle","cwd":"/there"}]}}'

# AN_CHECK: the body's program, after the tree's own_p, field, listf and clash functions. Each read
# prints its name, what it printed as a caller's $( ) reads it, on lines of their own, and its exit
# status; name_clash's die line goes to stderr.
# shellcheck disable=SC2016 # the program's own $1 and names
AN_CHECK='done_line="$1"
look() { local name="$1" out rc=0; shift; out="$("$@")" || rc=$?; printf "%s:\n%s\n%s exit=%s\n" "${name}" "${out}" "${name}" "${rc}"; }
look own own_p
look rev-status field rev agent_status
look holder-pane field builder-long-name-aaaaaaaaaaaaaa pane_id
look theirs-status field theirs agent_status
look theirs-any field theirs agent_status any
look theirs-cwd field theirs cwd any
look list-theirs listf theirs agent_status any <<< "${AN_LIST}"
look list-rev listf rev pane_id <<< "${AN_LIST}"
look list-bad listf rev pane_id <<< "herdr: not json"
look clash-none clash agent short-name
look clash-same clash agent "${AN_HOLDER}"
look clash-cut clash agent "${AN_CLASH}"
printf "%s\n" "${done_line}"'

# The body. The state folder holds tab t's records (AN_HOLDER in w:1, rev in w:2, and a line with
# leading blanks naming w:5, which own_panes' awk took and PANE_RECORD refuses: the allow entry's one
# line), a codex brief, a watch-seen .tmp, a dot file and a folder whose file names a pane. Every read
# but list_field's is one herdr agent list call.
fx_agentnames_body() {
  local s="${ROOT}/proj/.swarm/state"
  mkdir -p "${s}/sub" "${ROOT}/proj/.claude/swarm"
  : > "${ROOT}/proj/.claude/swarm/config"
  printf '%s\n' "w:1 ${AN_HOLDER}" "w:2 rev" "  w:5 indented" > "${s}/t"
  printf '%s\n' "Review the diff." "w:7 is named in prose here" > "${s}/codex-brief-x.md"
  printf '%s\n' "pr 12 abc123" > "${s}/watch-seen.tmp"
  printf '%s\n' "w:6 dot" > "${s}/.dot"
  printf '%s\n' "w:8 inside" > "${s}/sub/t"
  printf '%s\n' '#!/bin/sh' "printf '%s\\n' '${AN_LIST}'" > "${ROOT}/herdr"
  chmod +x "${ROOT}/herdr"
  FX_HERDR="${ROOT}/herdr"; FX_EXPECT="${AN_DONE}"
  FX_CALLS=("herdr agent list")
  FX_ENV=("AN_STATE=${s}" "AN_LIST=${AN_LIST}" "AN_HOLDER=${AN_HOLDER}" "AN_CLASH=${AN_CLASH}")
  if [[ -f "${TREE}/bin/ported/_agent-field" ]]; then
    FX_ENV+=("AN_BIN=$(moved_bin)" "SWARMDEV_PROJECT=${ROOT}/proj" "SWARMDEV_AGENT_NAME_MAX=32")
    # shellcheck disable=SC2016 # the program expands AN_BIN and AN_STATE
    FX_CMD=(bash -c 'own_p() { "${AN_BIN}" _own-panes "${AN_STATE}"; }
field() { herdr agent list 2>/dev/null | "${AN_BIN}" _agent-field "${AN_STATE}" "$@"; }
listf() { "${AN_BIN}" _agent-field "${AN_STATE}" "$@"; }
clash() { local list; list="$(herdr agent list 2>/dev/null)" || true; "${AN_BIN}" _name-clash "${AN_STATE}" "$@" <<< "${list}"; }
'"${AN_CHECK}" _ "${AN_DONE}")
  else
    local fns="${ROOT}/agentnames.sh"
    { sed -n -e '/^json() {/p' -e '/^agent_name() {/,/^}/p' -e '/^pane_name_of() {/,/^}/p' -e '/^record_name() {/p' "${TREE}/bin/swarm.sh"
      sed -n -e '/^own_panes() {/,/^}/p' -e '/^agent_field() {/p' -e '/^list_field() {/,/^}/p' "${TREE}/bin/lib/agents.sh"
      sed -n '/^name_clash() {/,/^}/p' "${TREE}/bin/lib/build.sh"; } > "${fns}"
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'source "$1"; shift
die() { echo "swarm: $*" >&2; exit 1; }
AGENT_NAME_MAX=32; STATE_DIR="${AN_STATE}"
own_p() { own_panes; }
field() { agent_field "$@"; }
listf() { list_field "$@"; }
clash() { ( name_clash "$@" ); }
'"${AN_CHECK}" _ "${fns}" "${AN_DONE}")
  fi
}
