# shellcheck shell=bash
# diff_fixtures_close_cut.sh — tests/diff_run.sh's fixtures for close_cut (bin/lib/lifecycle.sh): the
# name `swarm.sh close <name>` acts on, as given or the one recorded name its 32-character cut stands
# for, and the refusal of a cut two recorded names share. A base whose close_cut reads the records in
# bash and a head that runs the binary's _close-cut entry must print the same lines, exit the same way,
# write the same files and make the same herdr calls. Each fixture runs close in diff_fixtures_cmds.sh's
# empty project, with a scope tab whose record names its panes, a herdr stub that lists the fixture's
# agents and records each close, a gh stub that lists no PR and a claude stub that fails.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CC_LONG: a skeptic's name past 32 characters, and CC_CUT its first 32, the name herdr lists it by.
CC_LONG=close-cut-skeptic-of-a-long-slug-epx
CC_CUT=close-cut-skeptic-of-a-long-slug
# CC_BUILDER: a builder's slug that starts with conduct- and runs past 32 characters, and CC_BCUT its cut.
CC_BUILDER=conduct-close-cut-builder-of-a-long-slug
CC_BCUT=conduct-close-cut-builder-of-a-l

# close_cut_project <record> <agents> <name> — the empty project, its tab record scope (<record>, its
# lines split at ;) for herdr's tab w:t4 and its panes w:p40 and w:p41, herdr's agents (<agents>,
# "<name> <pane>" lines split at ;) and the stubs. The command is `swarm.sh close <name>`.
close_cut_project() {
  diff_empty_project
  local p="${ROOT}/proj"
  mkdir -p "${p}/.swarm/state" "${p}/.swarm/briefs" "${p}/docs/stories" "${ROOT}/stub-bin"
  tr ';' '\n' <<< "$1" > "${p}/.swarm/state/scope"
  tr ';' '\n' <<< "$2" > "${ROOT}/agents"
  : > "${ROOT}/closed"
  { printf '#!/bin/sh\nH=%q\n' "${ROOT}"
    cat <<'STUB'
case "$1 $2" in
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t4","label":"scope"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:p40","tab_id":"w:t4"},{"pane_id":"w:p41","tab_id":"w:t4"}]}}' ;;
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     NF { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (n++ ? "," : ""), $1, $2 }
                     END { print "]}}" }' "$H/agents" ;;
  "pane close"|"tab close") echo "$1 $3" >> "$H/closed" ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/stub-bin/gh"
  printf '#!/bin/sh\necho "claude stub: no listing" >&2\nexit 1\n' > "${ROOT}/stub-bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/stub-bin/gh" "${ROOT}/stub-bin/claude"
  FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/stub-bin/gh"
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" close "$3")
  FX_CALLS=("herdr agent list")
}

# A recorded name of 32 characters that is also the cut of a longer recorded name: a full name, so
# close takes its own pane, w:p40, not the longer name's.
fx_close_cut_full() {
  close_cut_project "w:p40 ${CC_CUT};w:p41 ${CC_LONG}" "${CC_CUT} w:p40;${CC_CUT} w:p41" "${CC_CUT}"
  FX_CALLS=("herdr pane close w:p40")
}

# The cut of one recorded name: close says it takes that name, closes its pane, w:p41, and logs the
# close under the full name.
fx_close_cut_unique() {
  close_cut_project "w:p40 lead-epx;w:p41 ${CC_LONG}" "lead-epx w:p40;${CC_CUT} w:p41" "${CC_CUT}"
  FX_CALLS=("herdr pane close w:p41")
}

# The cut of one name recorded only as a story and a brief, with no pane line under it: it stands for
# that name, so close says it takes the story's name.
fx_close_cut_story() {
  close_cut_project "w:p40 lead-epx" "lead-epx w:p40;${CC_CUT} w:p41" "${CC_CUT}"
  printf -- '---\nstatus: review\nkind: code\n---\n\n# %s\n' "${CC_LONG}" > "${ROOT}/proj/docs/stories/${CC_LONG}.md"
  : > "${ROOT}/proj/.swarm/briefs/${CC_LONG}.md"
}

# The cut of two recorded names: close is refused, naming both, and closes nothing.
fx_close_cut_shared() {
  close_cut_project "w:p40 ${CC_LONG}-two;w:p41 ${CC_LONG}" "${CC_CUT} w:p40;${CC_CUT} w:p41" "${CC_CUT}"
  FX_CALLS=()
}

# A name shorter than the cut: as given, so close takes its pane, w:p41.
fx_close_cut_short() {
  close_cut_project "w:p40 lead-epx;w:p41 cc-short" "lead-epx w:p40;cc-short w:p41" cc-short
  FX_CALLS=("herdr pane close w:p41")
}

# A name shorter than the cut that is the agent name of a recorded name, Cc-Short: still as given, as
# only a name of 32 characters is a cut, so close takes no pane of Cc-Short's.
fx_close_cut_short_agent_name() {
  close_cut_project "w:p40 lead-epx;w:p41 Cc-Short" "lead-epx w:p40;cc-short w:p41" cc-short
}

# A 32-character name no recorded name is under: as given, so close looks for it in the records and
# finds none.
fx_close_cut_none() {
  close_cut_project "w:p40 lead-epx" "lead-epx w:p40;${CC_CUT} w:p41" "${CC_CUT}"
}

# The cut of a builder whose slug starts with conduct-, on its own pane line: it stands for the builder,
# so close takes the builder's pane, w:p41.
fx_close_cut_conduct_pane() {
  close_cut_project "w:p40 conductor;w:p41 ${CC_BUILDER}" "conduct-scope w:p40;${CC_BCUT} w:p41" "${CC_BCUT}"
  FX_CALLS=("herdr pane close w:p41")
}

# A conduct- cut whose one recorded name is a brief alone, with no pane line: it is left to close_epic
# as given.
fx_close_cut_conduct_brief() {
  close_cut_project "w:p40 conductor" "conduct-scope w:p40" "${CC_BCUT}"
  : > "${ROOT}/proj/.swarm/briefs/${CC_BUILDER}.md"
}
