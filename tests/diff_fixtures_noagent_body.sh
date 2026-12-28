# shellcheck shell=bash
# diff_fixtures_noagent_body.sh — tests/diff_run.sh's body fixtures for two of the binary's entries behind
# wait --lead's agent lines (cmd/swarm/no_agent.go): _no-agent-lines (no_agent_lines' no-agent:, step-up
# failed: and no-review: lines) and _unsent-lines (unsent_lines' unsent brief: lines). They are for
# tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for them. Each runs the tree's binary
# straight, with the frame the tree's swarm.sh hands that entry, never through swarm.sh, whose own start
# runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub plugin root whose swarm.sh
# answers the review-agent start an in-process restart of a review cut short makes (started) and the
# _lead-reads builder-model (every builder on opus) and review-pass (every pair a pass) an older tree's
# binary asks, starts no program, and fails every other call. This tree's makes those two reads in process,
# off agents.tsv and the review file.
# ps on PATH prints no process. Each fixture runs its entry on non-empty work, checks its exit and that its
# output is the lines it must print there, and for _no-agent-lines record the events.tsv line it writes,
# which it then puts back as it was, then prints NAB_DONE, which its FX_EXPECT names. A tree with no marker
# for the entry (bin/ported/<entry>) prints NAB_DONE alone, so a --base run against a tree from before the
# switch matches; tests/diff_fixtures_lead_noagent.sh compares the real lines through wait --lead, status
# and next on both trees. No fixture makes a gh or herdr call. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# NAB_DONE: the line each body prints once its entry did its work.
NAB_DONE="no-agent body: done"
# NAB_H: a reviewed PR head. NAB_URL*: two PRs of o/r. NAB_GONE: a pid no process can have, past Linux's
# highest pid_max and macOS's 99999: a step-up that ended.
NAB_H=1111111111111111111111111111111111111111
NAB_URL1=https://github.com/o/r/pull/7
NAB_URL2=https://github.com/o/r/pull/8
NAB_GONE=4999999

# NAB_CHECK: the body's command, as bash -c's program: run <binary> <entry> [arg...] with stdin, and print
# <done line> when it exits 0, prints <want>, and, with a <log> named, adds exactly <line> to it, which it
# then writes back as it was; else say what it did on stderr and exit 1. Bash's own tests and builtins
# only, so it starts no program the fixture bars. Its words: <binary> <entry> <want> <done line> <log>
# <line> [arg...], <log> and <line> empty for none.
# shellcheck disable=SC2016 # the program's own $1 to $6 and names
NAB_CHECK='bin="$1" entry="$2" want="$3" done="$4" log="$5" line="$6"; shift 6
before=""; [[ -z "${log}" ]] || before="$(< "${log}")"
out="$("${bin}" "${entry}" "$@")" && rc=0 || rc=$?
after=""; [[ -z "${log}" ]] || { after="$(< "${log}")"; printf "%s\n" "${before}" > "${log}"; }
if [[ ${rc} -ne 0 || "${out}" != "${want}" ]]; then
  printf "%s exited %s and printed:\n%s\nnot:\n%s\n" "${entry}" "${rc}" "${out}" "${want}" >&2; exit 1
fi
added="${after#"${before}"$'\''\n'\''}"
if [[ -n "${log}" && ( "${after}" == "${before}" || "${added}" == *$'\''\n'\''* || "${added}" != *"${line}"* ) ]]; then
  printf "%s added to %s:\n%s\nnot one line holding:\n%s\n" "${entry}" "${log}" "${added}" "${line}" >&2; exit 1
fi
printf "%s\n" "${done}"'

# nab_item <slug> <front-matter line>... — a story file.
nab_item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; }
# nab_ev <command> <target> <outcome> — one more events.tsv line, as append_event writes it.
nab_ev() { printf '2026-12-01T00:00:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${P}/.swarm/events.tsv"; }
# nab_closed <slug> <front-matter line>... — a code story whose builder started, then closed, and its
# worktree, where worktree_for puts it: beside the project, in proj-wt/; agents.tsv has the builder on opus.
nab_closed() {
  nab_item "$1" "kind: code" "${@:2}"
  mkdir -p "${ROOT}/proj-wt/$1"
  nab_ev story "$1" ok; nab_ev close "$1" ok
  printf '2026-12-01\tcode\t%s\tclaude\topus\thigh\ts-%s\n' "$1" "$1" >> "${P}/.swarm/agents.tsv"
}

# nab_project — the project the bodies read, under merge = agent, and the stub plugin root and ps stub.
# Stories: nab-e, ready, its builder started and gone with no event that says why, so record writes its
# no-agent line; nab-m, in review on NAB_URL1 with its review a pass on NAB_H, its builder closed: the
# merge exit; nab-r, ready, its builder closed with its worktree there: the restart exit; nab-s, ready,
# with a .step-up marker whose step-up ended: step-up failed:; nab-v, in review on NAB_URL2, its builder
# listed in pane w:p1, its review agent's start failed naming the PR: no-review:.
nab_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/briefs" "${P}/.swarm/reviews" \
    "${ROOT}/bin" "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects"
  git -C "${P}" init -q
  echo "merge = agent" > "${P}/.claude/swarm/config"
  : > "${P}/.swarm/events.tsv"
  nab_item nab-e "kind: code" "status: ready"
  nab_ev story nab-e ok
  nab_closed nab-m "status: review" "prs: ${NAB_URL1}"
  printf 'head: %s\n\n## Findings\n\nnone\n' "${NAB_H}" > "${P}/.swarm/reviews/nab-m.md"
  nab_closed nab-r "status: ready"
  nab_closed nab-s "status: ready"
  printf 'stall opus opus code\npid %s\n' "${NAB_GONE}" > "${P}/.swarm/briefs/nab-s.step-up"
  nab_item nab-v "kind: code" "status: review" "prs: ${NAB_URL2}"
  nab_ev story nab-v ok
  nab_ev review-agent nab-v "review-agent: could not read ${NAB_URL2}'s head (gh pr view --json headRefOid); nothing was started"
  printf '{"result":{"agents":[{"name":"nab-v","pane_id":"w:p1","agent_status":"working"}]}}\n' > "${ROOT}/agents.json"
  # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads builder-model") shift 2; for s in "$@"; do printf "builder-model\t%s\topus\n" "${s}"; done; exit 0 ;;' \
    '  "_lead-reads review-pass") shift 2; while [ $# -ge 2 ]; do printf "review-pass\t%s\t%s\t0\n" "$1" "$2"; shift 2; done; exit 0 ;;' \
    '  "review-agent "*) exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
  # A read of every process prints none, never the machine's own, where another test's swarm.sh merge may run.
  printf '#!/bin/sh\nexit 0\n' > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
}

# nab_body <entry> <want> <log> <line> [arg...] — the body's command: <entry> as the tree's binary (ll_bin,
# tests/diff_fixtures_lead_lines.sh's), with [arg...], whose output must be <want>, and with a <log> named,
# that adds <line> to it. Its frame is the one the tree's swarm.sh hands the binary for <entry> in the
# project, read in the build through a stand-in binary: it passes every other call (such as
# _settings-load) to the real one, and for <entry> writes its SWARMDEV_ names alone and exits; the file
# goes once read. So the run gets every setting and log path swarm.sh would give it, and no other name of
# the build's. SWARMDEV_BIN is left out, and SWARMDEV_HOME is the stub plugin root. That swarm.sh runs
# in the build with diff_run.sh's CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none of the caller's
# names that move a frame path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names the fixture's
# own Claude projects folder and gh cache, never the caller's session logs. A tree with no marker for
# <entry> prints NAB_DONE alone.
nab_body() {
  local entry="$1" want="$2" log="$3" line="$4" bin env_line
  shift 4
  FX_CALLS=(); FX_EXPECT="${NAB_DONE}"
  if [[ ! -f "${TREE}/bin/ported/${entry}" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${NAB_DONE}")
    return 0
  fi
  bin="$(ll_bin)"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = %q ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${entry}" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" "${entry}" < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home" "PATH=${ROOT}/bin:${PATH}")
  while IFS= read -r env_line; do
    case "${env_line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${env_line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${NAB_CHECK}" _ "${bin}" "${entry}" "${want}" "${NAB_DONE}" "${log}" "${line}" "$@")
}

# _no-agent-lines record over herdr's list, with w:p1 the project's own pane: nab-s's step-up failed:
# line, nab-m's and nab-r's no-agent: lines (their exits off nab-m's review file and nab-r's
# agents.tsv line), and nab-v's no-review: line; nab-e gets its no-agent events.tsv line.
fx_no_agent_lines_body() {
  nab_project
  FX_STDIN="${ROOT}/agents.json"
  nab_body _no-agent-lines "step-up failed: nab-s, exit: swarm.sh step-up --resume nab-s
no-agent: nab-m, exit: swarm.sh merge --head ${NAB_H} ${NAB_URL1}
no-agent: nab-r, exit: swarm.sh restart nab-r, or swarm.sh hold nab-r <reason>
no-review: nab-v ${NAB_URL2}, exit: swarm.sh review-agent nab-v ${NAB_URL2}, or the fallback reviewer" \
    "${P}/.swarm/events.tsv" "	no-agent	nab-e	-	ok" 1 "w:p1" "tell story review-agent step-up _step-up restart agent" 3 record
}

# _unsent-lines over four markers: nab-r's builder (ready: its pane closed, then the restart exit), nab-m's review agent (close, then review-agent on its PR), and two conductors
# (conduct-backlog closed by its agent name, conduct-e by its stem).
fx_unsent_lines_body() {
  nab_project
  printf 'nab-r w:b1 builder\npid 1\n' > "${P}/.swarm/briefs/nab-r.unsent"
  printf 'review-nab-m w:b2 review\npid 1\n' > "${P}/.swarm/briefs/review-nab-m.unsent"
  printf 'conduct-backlog-x1 w:b3 conductor\npid 1\n' > "${P}/.swarm/briefs/conduct-backlog.unsent"
  printf 'conduct-e w:b4 conductor\npid 1\n' > "${P}/.swarm/briefs/conduct-e.unsent"
  nab_body _unsent-lines "unsent brief: conduct-backlog, exit: swarm.sh close conduct-backlog-x1 then swarm.sh conduct --backlog
unsent brief: conduct-e, exit: swarm.sh close conduct-e then swarm.sh conduct e
unsent brief: nab-r, exit: herdr pane close w:b1 then swarm.sh restart nab-r, or swarm.sh hold nab-r <reason>
unsent brief: review-nab-m, exit: swarm.sh close review-nab-m then swarm.sh review-agent nab-m ${NAB_URL1}" "" "" 1
}
