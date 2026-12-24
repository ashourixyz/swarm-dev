# shellcheck shell=bash
# diff_fixtures_lead_stuck.sh — tests/diff_run.sh's fixtures for four of the lines wait --lead prints about
# agents (bin/lib/lifecycle.sh's lead_queue, cmd/swarm/lead_queue.go): stuck:, reported:,
# sign-blocked: and restack:. Each builds on tests/diff_fixtures_lead_prs.sh's project
# (lp_project: origin o/r, the gh and ps stubs, poll.sh, which masks the epoch columns of .swarm/lead/pr-heads
# the runs wrote), and adds a herdr stub that also answers a pane's process info, a claude stub that answers
# `claude agents --json`, and poll-ls.sh around poll.sh, which masks and prints .swarm/restack/. Each runs
# one `swarm.sh wait --lead 0` poll, or two with a change between them, so the lines a poll prints, the seen
# file it leaves and the files it writes under .swarm/ are compared between two trees. Every time a fixture
# seeds is fixed, so the two trees read the same, but for the findings tells the stuck: lines time: an ISO stamp,
# which diff_run.sh masks. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LS_SLUG: the story the stuck: fixtures build, its PR LP_URL and its builder in pane w:b.
LS_SLUG=ls-s
# LS_EARLY: a time before LP_EPOCH, when every head was first seen.
LS_EARLY=2026-09-01T00:00:00Z
# LS_COMMIT: when each sign-blocked: builder's worktree was last committed, the time its incident names.
LS_COMMIT=2026-12-01T00:00:00Z
# LS_HANG: how long the claude stub sleeps once told to hang, past the stuck: lines' 10 s bound on its read.
LS_HANG=20

# ls_project — lp_project's project (merge = human), with ls_herdr_stub's herdr, ls_claude_stub's claude,
# no builder yet (ls_builder adds one) and the command: one wait --lead 0 poll through poll-ls.sh.
ls_project() {
  lp_project
  LS_AGENTS=""; LS_SESSIONS=""
  ls_herdr_stub; ls_claude_stub; ls_poll_script
  : > "${P}/.swarm/agents.tsv"
  ls_runs 0
}

# ls_runs <ms>... — as lp_runs, through poll-ls.sh.
ls_runs() { FX_CMD=(bash "${ROOT}/poll-ls.sh" "${TREE}/bin/swarm.sh" "$@"); }

# ls_poll_script — write ${ROOT}/poll-ls.sh <swarm.sh> <ms>...: lp_poll_script's poll.sh with the same
# arguments, then two more rewrites in place of an epoch second the runs wrote (no earlier than poll-ls.sh's
# start) as <epoch>: each tab-separated field of .swarm/lead/stuck that is one (prompt_lines' read time of
# an idle agent's pane), and the sixth column of each file under .swarm/restack/ (a pushed line's). The
# conflict time ls_recent seeded, ${FXD}/recent, becomes <recent> in pr-heads' fourth column. It then
# prints each restack file after `restack <child>:`, and exits as poll.sh did.
ls_poll_script() {
  cat > "${ROOT}/poll-ls.sh" <<'POLL'
#!/usr/bin/env bash
since="$(date +%s)"; rc=0
bash "$(dirname "$0")/poll.sh" "$@" || rc=$?
R="$(cat "$(dirname "$0")/fx/recent" 2>/dev/null)"
[[ -z "${R}" || ! -f .swarm/lead/pr-heads ]] || R="${R}" perl -i -lane '$F[3] = "<recent>" if defined $F[3] && $F[3] eq $ENV{R}; print "@F"' .swarm/lead/pr-heads
[[ ! -f .swarm/lead/stuck ]] || S="${since}" perl -i -lne 'print join "\t", map { /^\d{10}$/ && $_ >= $ENV{S} ? "<epoch>" : $_ } split /\t/, $_, -1' .swarm/lead/stuck
for f in .swarm/restack/*; do
  [[ -f "${f}" ]] || continue
  S="${since}" perl -i -lane '$F[5] = "<epoch>" if defined $F[5] && $F[5] =~ /^\d{10}$/ && $F[5] >= $ENV{S}; print "@F"' "${f}"
  echo "restack ${f##*/}:"; cat "${f}"
done
exit "${rc}"
POLL
}

# ls_herdr_stub — the herdr stub over lp_herdr_stub's: `agent list` prints ${FXD}/agents (conduct-e working in
# w:c when it is missing) and fails while ${FXD}/list.fail exists; `pane process-info` prints ${FXD}/pi (an
# empty result when it is missing); anything else is an empty result.
ls_herdr_stub() {
  printf '#!/bin/sh\nFX=%s\n' "${FXD}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") [ ! -e "${FX}/list.fail" ] || { echo "herdr: no server" >&2; exit 1; }
                cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' ;;
  "pane process-info") cat "${FX}/pi" 2>/dev/null || echo '{"result":{}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# ls_claude_stub — claude on PATH: it logs each call's arguments, a line each, to ${FXD}/claude.calls, which
# the files stream compares, as the shims log herdr's and gh's; then `agents --json` prints ${FXD}/claude.json
# (an empty list when it is missing), after LS_HANG seconds while ${FXD}/claude.hang exists; any other call fails.
ls_claude_stub() {
  printf '#!/bin/sh\nFX=%s; HANG=%s\n' "${FXD}" "${LS_HANG}" > "${ROOT}/bin/claude"
  cat >> "${ROOT}/bin/claude" <<'STUB'
printf '%s\n' "$*" >> "${FX}/claude.calls"
[ "$*" = "agents --json" ] || exit 1
[ ! -e "${FX}/claude.hang" ] || sleep "${HANG}"
cat "${FX}/claude.json" 2>/dev/null || echo '[]'
STUB
  chmod +x "${ROOT}/bin/claude"
}

# ls_builder <slug> <pane> [session status] [front-matter line]... — a code story ready on the board, its
# builder <slug> live and idle in <pane> in herdr's list, recorded in agents.tsv with session s-<slug>, which
# claude's list gives that status (idle when none is given).
ls_builder() {
  local s="$1" pane="$2" st="${3:-idle}"
  shift 2; [[ $# -eq 0 ]] || shift
  lp_item "${s}" "kind: code" "status: ready" "$@"
  echo "${pane} ${s}" > "${P}/.swarm/state/${s}"
  printf '2026-12-01\tcode\t%s\tclaude\tsonnet\thigh\ts-%s\n' "${s}" "${s}" >> "${P}/.swarm/agents.tsv"
  LS_AGENTS+=",{\"name\":\"${s}\",\"agent_status\":\"idle\",\"pane_id\":\"${pane}\"}"
  LS_SESSIONS+="${LS_SESSIONS:+,}{\"sessionId\":\"s-${s}\",\"status\":\"${st}\"}"
  printf '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}%s]}}\n' "${LS_AGENTS}" > "${FXD}/agents"
  printf '[%s]\n' "${LS_SESSIONS}" > "${FXD}/claude.json"
}

# ls_ago <seconds> — the ISO time that many seconds back.
ls_ago() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - shift))' "$1"; }

# ls_tell <ISO time> — a findings tell to LS_SLUG's builder at that time, which herdr took.
ls_tell() { printf '%s\ttell:findings\t%s\tw:r\tok\n' "$1" "${LS_SLUG}" >> "${P}/.swarm/events.tsv"; }

# ls_stuck <mergeable> <conflict first seen, or -> [session status] — LS_SLUG's builder in w:b (ls_builder)
# and its open PR LP_URL at LP_H with <mergeable>, its head first seen at LP_EPOCH (.swarm/lead/pr-heads)
# and its conflict first seen then too, or not yet with -.
ls_stuck() {
  ls_builder "${LS_SLUG}" w:b "${3:-idle}"
  lp_pr "${LS_SLUG}" "${LP_URL}" "${LP_H}" "$1"
  echo "${LS_SLUG} ${LP_H} ${LP_EPOCH} $2" > "${P}/.swarm/lead/pr-heads"
  FX_CALLS+=("gh pr list -R o/r")
}

# ls_recent — the epoch second half an hour back, which it also writes to ${FXD}/recent for poll-ls.sh to
# mask: a conflict first seen before the poll, so its first heads pass prints the conflict: line, and under
# SWARM_STUCK_MINUTES (60) ago, so no stuck: line for the conflict takes its place.
ls_recent() { echo $(( $(date +%s) - 1800 )) | tee "${FXD}/recent"; }

# ls_not_stuck [session status] — ls_stuck for a PR whose conflict ls_recent first saw, with a findings tell
# an hour and a half old: the poll prints its conflict: line, which a stuck: line for its findings would
# replace, so each fixture that must not see the builder stuck prints the line that shows it.
ls_not_stuck() { ls_stuck CONFLICTING "$(ls_recent)" "${1:-idle}"; ls_tell "$(ls_ago 5400)"; }

# --- stuck: lines (cmd/swarm/lead_stuck.go's leadStuckRun).

# An idle builder whose findings tell is 60.5 minutes old, past SWARM_STUCK_MINUTES (60) by half a minute, on
# a head first seen before it: its stuck: line for findings. A minutes check one minute off reads it as not due.
fx_lead_stuck_findings() {
  ls_project
  ls_stuck MERGEABLE -
  ls_tell "$(ls_ago 3630)"
}
# The same tell 59.5 minutes old: not yet due, so no stuck: line, and none in the seen file.
fx_lead_stuck_findings_early() {
  ls_project
  ls_stuck MERGEABLE -
  ls_tell "$(ls_ago 3570)"
}
# A PR whose conflict was first seen long ago, its builder idle: its stuck: line for the conflict, in place of
# the PR lines' conflict: line.
fx_lead_stuck_conflict() {
  ls_project
  ls_stuck CONFLICTING "${LP_EPOCH}"
}
# A findings tell older than the head (made before wait --lead first saw it): no stuck: line, and the
# conflict: line of a conflict ls_recent first saw.
fx_lead_stuck_tell_old() {
  ls_project
  ls_stuck CONFLICTING "$(ls_recent)"
  ls_tell "${LS_EARLY}"
}
# A review that passed on the head leaves the builder no findings to act on: the conflict: line.
fx_lead_stuck_passed() {
  ls_project
  ls_not_stuck
  lp_reviewed "${LS_SLUG}" "${LP_H}"
}
# The builder's session works (busy in claude's list): the conflict: line.
fx_lead_stuck_working() {
  ls_project
  ls_not_stuck busy
}
# The builder waits on a background task it launched now (bg_running): the conflict: line. That entry's second is
# in the builder's key in .swarm/lead/stuck (idle:<epoch>), which diff_run.sh masks.
fx_lead_stuck_bg() {
  ls_project
  ls_not_stuck
  mkdir -p "${ROOT}/claude-config/projects/p"
  printf '{"type":"user","timestamp":"%s","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"bx-1"}}\n' \
    "$(ls_ago 0)" > "${ROOT}/claude-config/projects/p/s-${LS_SLUG}.jsonl"
}
# A make test runs under the builder's pane shell 4242 (herdr's process info, and the stub ps's tree): the
# conflict: line.
fx_lead_stuck_test_run() {
  ls_project
  ls_not_stuck
  echo '{"result":{"process_info":{"pane_id":"w:b","shell_pid":4242}}}' > "${FXD}/pi"
  printf '%s\n' "    1     0 10-00:00:00 /sbin/launchd" " 4242     1    02:00:00 -zsh" " 6000  4242    01:59:00 claude" \
    " 6100  6000    00:30:00 make test JOBS=4" > "${FXD}/ps"
  FX_CALLS+=("herdr pane process-info")
}
# A second run that reads the PR's mergeable UNKNOWN on the same head: the stuck: line the first run printed
# stands in the seen file.
fx_lead_stuck_unknown() {
  ls_project
  ls_stuck MERGEABLE -
  ls_tell "$(ls_ago 3630)"
  lp_between "perl -pi -e 's/MERGEABLE/UNKNOWN/' ${FXD}/prs.json"
  ls_runs 0 0
}
# A second run whose herdr agent list fails: the stuck: line stands.
fx_lead_stuck_list_fails() {
  ls_project
  ls_stuck MERGEABLE -
  ls_tell "$(ls_ago 3630)"
  lp_between "touch ${FXD}/list.fail"
  ls_runs 0 0
  FX_CALLS+=("herdr agent list")
}
# A second run whose claude agents read hangs past its bound: the builder's state is unknown, so the stuck:
# line stands.
fx_lead_stuck_claude_hangs() {
  ls_project
  ls_stuck MERGEABLE -
  ls_tell "$(ls_ago 3630)"
  lp_between "touch ${FXD}/claude.hang"
  ls_runs 0 0
}

# --- reported: lines (_reported-lines).

# Epic e's conductor wrote its report, and a story of e is still an agent's: e's reported: line.
fx_lead_stuck_reported_epic() {
  ls_project
  lp_epic e active
  lp_item ls-re "kind: code" "status: ready" "epic: e"
  echo "# report" > "${P}/.swarm/conduct-e.report.md"
}
# The backlog conductor's report, with a story of no epic still an agent's: the backlog's reported: line.
fx_lead_stuck_reported_backlog() {
  ls_project
  lp_item ls-rb "kind: code" "status: ready"
  echo "# report" > "${P}/.swarm/conduct-backlog.report.md"
}
# Epic e's report, its one story done: the group has no agent work left, so no reported: line.
fx_lead_stuck_reported_none() {
  ls_project
  lp_epic e active
  lp_item ls-rn "kind: code" "status: done" "epic: e"
  echo "# report" > "${P}/.swarm/conduct-e.report.md"
}

# --- sign-blocked: lines (_sign-blocked-lines).

# ls_git <args> — git for a fixture's worktree, with no global or system config, so it never signs with the
# caller's key.
ls_git() {
  env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
    git -c user.name=Builder -c user.email=builder@example.test -c commit.gpgsign=false "$@"
}

# ls_signer <slug> <pane> <commit time> — builder <slug> (ls_builder) whose worktree, ${ROOT}/proj-wt/<slug>,
# was last committed at <commit time> and holds work.txt uncommitted, and its sign-blocked incident in
# events.tsv, naming LS_COMMIT as the last commit.
ls_signer() {
  local w="${ROOT}/proj-wt/$1"
  ls_builder "$1" "$2"
  mkdir -p "${w}"; ls_git -C "${w}" init -q
  echo one > "${w}/a.txt"; ls_git -C "${w}" add a.txt
  GIT_AUTHOR_DATE="$3" GIT_COMMITTER_DATE="$3" ls_git -C "${w}" commit -q -m one
  echo work > "${w}/work.txt"
  printf '2026-12-01T00:00:00Z\tincident\t%s\t%s\tsign-blocked: %s (unsigned work since %s)\n' "$1" "$2" "$1" "${LS_COMMIT}" \
    >> "${P}/.swarm/events.tsv"
}

# A builder whose worktree holds uncommitted work on the commit its incident names: its sign-blocked: line.
fx_lead_stuck_sign_dirty() {
  ls_project
  ls_signer ls-a w:a "${LS_COMMIT}"
  FX_CALLS+=("herdr agent list")
}
# Two builders, one of which committed after its incident (so it signs again): the line names the other alone.
fx_lead_stuck_sign_committed() {
  ls_project
  ls_signer ls-a w:a 2026-12-02T00:00:00Z
  ls_signer ls-b w:b "${LS_COMMIT}"
}
# A second run whose git read of the worktree fails (its .git names no repository): the builder stays on the
# sign-blocked: line the first run printed.
fx_lead_stuck_sign_git_fails() {
  ls_project
  ls_signer ls-a w:a "${LS_COMMIT}"
  lp_between "rm -rf ${ROOT}/proj-wt/ls-a/.git" "echo 'gitdir: ${ROOT}/nowhere' > ${ROOT}/proj-wt/ls-a/.git"
  ls_runs 0 0
}
# Two blocked builders, their incidents logged z first: one line, the slugs sorted.
fx_lead_stuck_sign_sorted() {
  ls_project
  ls_signer ls-z w:z "${LS_COMMIT}"
  ls_signer ls-a w:a "${LS_COMMIT}"
}

# --- restack: lines (_restack-lines).

# ls_restack <head> — story ls-k, ready, with its open PR LP_URL at LP_H, and a lead line in
# .swarm/restack/ls-k for its parent ls-p's merge of LP_URL2, written at LP_EPOCH while the child was on <head>.
ls_restack() {
  lp_item ls-k "kind: code" "status: ready" "depends_on: [ls-p]"
  lp_pr ls-k "${LP_URL}" "${LP_H}" MERGEABLE
  mkdir -p "${P}/.swarm/restack"
  echo "ls-p ${LP_URL2} ${LP_URL} $1 lead ${LP_EPOCH}" > "${P}/.swarm/restack/ls-k"
  FX_CALLS+=("gh pr list -R o/r")
}
# The child's PR is still on the head it had when its parent merged: its restack: line.
fx_lead_stuck_restack() {
  ls_project
  ls_restack "${LP_H}"
}
# The pass reads the child's PR on a new head, after the lead line was written: no restack: line, and a
# pushed line appended to its record.
fx_lead_stuck_restack_pushed() {
  ls_project
  ls_restack "${LP_H2}"
}
