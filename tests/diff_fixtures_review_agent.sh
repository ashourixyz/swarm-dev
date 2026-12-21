# shellcheck shell=bash
# diff_fixtures_review_agent.sh — tests/diff_run.sh's fixtures for `swarm.sh review-agent` past its plain
# start (tests/diff_fixtures_start_callers.sh's fx_start_review_agent has that one, and OUTER_START_RETRY):
# --next (reviewagent's Next), --recheck (Recheck), a start that fails (StartFailed) and a pane with
# no herdr (require_herdr). A base and a head that port review-agent must print the same lines, exit the
# same way, write the same files under .swarm/reviews and .swarm/briefs and the same events.tsv lines, and
# make the same gh and herdr calls. The --next and start fixtures run in callers_project's project, with a
# gh stub that gives the PR's head; the --recheck ones in diff_ci_gate_project's, whose gh stub gives the
# PR's head, its base and its changed file count too, as fx_ci_gate_recheck does. A fixture that runs
# review-agent more than once runs it from one bash -c, which prints `exit <n>` after each run.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets FX and the rest

# review_events <command>|<outcome>... — append each as one of story s's events.tsv lines, at
# CALLERS_GIT_DATE in pane w:lead.
review_events() {
  local e
  for e in "$@"; do printf '%s\t%s\ts\tw:lead\t%s\n' "${CALLERS_GIT_DATE}" "${e%%|*}" "${e#*|}"; done >> "${P}/.swarm/events.tsv"
}

# review_project <command>|<outcome>... — callers_project's project with story s in review, its worktree
# ROOT/proj-wt/s on story/s at origin/main (HEAD0), whose head gh's pr view gives (ROOT/gh's line, which
# a fixture may put another before), round 1's findings file .swarm/reviews/s.md with s.head at HEAD0,
# review-s listed by herdr in the command's pane w:lead and in tab e's record, and events.tsv holding
# the build's start, round 1's ok review-agent start, then each <command>|<outcome>.
review_project() {
  callers_project review code
  callers_git -C "${P}" worktree add -q -b story/s "${ROOT}/proj-wt/s" origin/main 2>/dev/null
  HEAD0="$(git -C "${P}" rev-parse HEAD)"
  echo "pr view|${HEAD0}" >> "${ROOT}/gh"
  mkdir -p "${P}/.swarm/reviews" "${P}/.swarm/state"
  echo "w:lead review-s" > "${P}/.swarm/state/e"
  echo "review-s w:lead idle" >> "${H}/agents"
  echo "${HEAD0}" > "${P}/.swarm/reviews/s.head"
  printf '%s\n' "head: ${HEAD0}" "" "## Findings" "" "a.sh:1 misstates it" > "${P}/.swarm/reviews/s.md"
  review_events "story|ok" "review-agent|ok ~~ round=1"
  [[ $# -eq 0 ]] || review_events "$@"
}

# --next after round 1's findings went to the builder (a tell:findings ok): round 2 on the same head, its
# findings file put aside as s.md.prev, s.head written again, and the round's lines with round 2's cap.
fx_review_next_round2() {
  review_project "tell:findings|ok"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent --next s "${CALLERS_PR}")
  FX_CALLS=("herdr agent list" "gh pr view")
}

# --next with no findings sent since round 1 started, but the PR's head moved to HEAD1, a commit the
# builder pushed: the round is followed, and stays 1, naming both heads.
fx_review_next_followed() {
  local head1
  review_project
  echo b > "${ROOT}/proj-wt/s/b.txt"
  callers_git -C "${ROOT}/proj-wt/s" add b.txt
  callers_git -C "${ROOT}/proj-wt/s" commit -qm more
  head1="$(git -C "${ROOT}/proj-wt/s" rev-parse HEAD)"
  printf '%s\n' "pr view|${head1}" > "${ROOT}/gh"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent --next s "${CALLERS_PR}")
  FX_CALLS=("herdr agent list" "gh pr view")
}

# --next refused three times, touching nothing under .swarm/reviews: from pane w:9, not review-s's; on
# round 1, with no findings sent and the head unmoved; and, once round 2's findings tell and its ok
# --next are on record, on round 2 already started.
# shellcheck disable=SC2016 # the inner bash expands its arguments
fx_review_next_refusals() {
  review_project
  local ev="${P}/.swarm/events.tsv"
  cp "${ev}" "${ROOT}/round1.tsv"
  review_events "tell:findings|ok" "review-agent:next|ok (round 2) ~~ round=2"
  mv "${ev}" "${ROOT}/started.tsv"; mv "${ROOT}/round1.tsv" "${ev}"
  FX_CMD=(bash -c 'HERDR_PANE_ID=w:9 bash "$1" review-agent --next s "$2"; echo "exit $?"
    bash "$1" review-agent --next s "$2"; echo "exit $?"
    cp "$3" "$4"; bash "$1" review-agent --next s "$2"; echo "exit $?"' _ \
    "${TREE}/bin/swarm.sh" "${CALLERS_PR}" "${ROOT}/started.tsv" "${ev}")
  FX_CALLS=("herdr agent list" "gh pr view")
}

# review_recheck_project <awk program> — fx_ci_gate_recheck's project: doc.md's ten lines on OLD, the
# worktree's NEW commit the awk program's rewrite of them, which ci_gate head finds green, and review-s,
# in pane w:r, which the command runs from, with round 1's findings on OLD (s.round.md) naming doc.md:3.
review_recheck_project() {
  local wt="${ROOT}/proj-wt/s"
  diff_ci_gate_project
  seq 1 10 | sed 's/^/line /' > "${P}/doc.md"
  diff_ci_gate_git -C "${P}" add doc.md; diff_ci_gate_git -C "${P}" commit -q -m doc
  OLD="$(git -C "${P}" rev-parse HEAD)"
  diff_ci_gate_git -C "${P}" worktree add -q -b story/s "${wt}" "${OLD}"
  awk "$1" "${wt}/doc.md" > "${wt}/doc.new"; mv "${wt}/doc.new" "${wt}/doc.md"
  diff_ci_gate_git -C "${wt}" commit -q -am fix
  NEW="$(git -C "${wt}" rev-parse HEAD)"
  diff_ci_gate_head "${NEW}"
  mkdir -p "${P}/.swarm/reviews"
  echo "${OLD}" > "${P}/.swarm/reviews/s.head"
  printf '%s\n' "head: ${OLD}" "" "## Findings" "" "doc.md:3 misstates it" > "${P}/.swarm/reviews/s.round.md"
  echo 'w:r review-s' > "${P}/.swarm/state/review-s"; echo 'review-s w:r' >> "${ROOT}/agents"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:r)
}

# REVIEW_LINE3: the awk program of a wording fix that rewrites doc.md's line 3 alone.
# shellcheck disable=SC2016 # awk's own fields
REVIEW_LINE3='$0 == "line 3" { $0 = "line three" } { print }'

# --recheck that passes, with a point the round declined under ## Handled by the review agent and an
# earlier findings file there: s.md is written for NEW with that point carried, the old one is kept as
# s.md.prev, and s.head moves to NEW.
fx_review_recheck_pass() {
  review_recheck_project "${REVIEW_LINE3}"
  printf '%s\n' "" "## Handled by the review agent" "" "- doc.md:9 declined: out of scope" >> "${P}/.swarm/reviews/s.round.md"
  printf '%s\n' "head: ${OLD}" "" "## Findings" "" "Stopped: see s.round.md" > "${P}/.swarm/reviews/s.md"
  diff_ci_gate_calls "${NEW}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent --recheck s "${URL}" "${OLD}" doc.md:3)
}

# --recheck refused twice on a fix that rewrites line 3 as two lines, writing nothing: first for
# doc.md:5, a point no finding names (RecheckNamed), then for doc.md:3 alone, as its hunk adds a line
# (RecheckHunks); each names a full round.
# shellcheck disable=SC2016 # the inner bash expands its arguments
fx_review_recheck_refusals() {
  review_recheck_project '$0 == "line 3" { print "line three"; $0 = "line three, again" } { print }'
  FX_CMD=(bash -c 'bash "$1" review-agent --recheck s "$2" "$3" doc.md:3 doc.md:5; echo "exit $?"
    bash "$1" review-agent --recheck s "$2" "$3" doc.md:3; echo "exit $?"' _ "${TREE}/bin/swarm.sh" "${URL}" "${OLD}")
  FX_CALLS=("gh pr view")
}

# --recheck on a wording fix whose head is red: ci_gate head (fx_ci_gate_recheck's stub) finds NEW's one
# check failed, so it is refused, naming a full round, and writes nothing.
fx_review_recheck_red() {
  review_recheck_project "${REVIEW_LINE3}"
  checks "${FX}/${NEW}.checks" "$(run test completed failure)"
  diff_ci_gate_calls "${NEW}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent --recheck s "${URL}" "${OLD}" doc.md:3)
}

# REVIEW_EARLIER: the head an earlier review's findings file names, one the PR has left.
REVIEW_EARLIER=1111111111111111111111111111111111111111

# review_start_project — callers_project's project with story s in review and its worktree, as
# fx_start_review_agent has it, an earlier review's findings file .swarm/reviews/s.md on REVIEW_EARLIER,
# and the command review-agent s.
review_start_project() {
  callers_project review code
  callers_worktree
  mkdir -p "${P}/.swarm/reviews"
  printf '%s\n' "head: ${REVIEW_EARLIER}" "" "## Findings" "" "a.sh:1 misstates it" > "${P}/.swarm/reviews/s.md"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent s "${CALLERS_PR}")
}

# herdr's agent start fails with pane_not_found on the start's first two tries, three times each (the
# start's own notFoundRetries), then starts: each try's review-agent:try line, the first two each a
# review-agent event ending (try N of 3), and the third's agent takes its brief and records the head.
fx_review_start_retry() {
  local i
  review_start_project
  for i in 1 2 3 4 5 6; do echo '{"error":{"code":"pane_not_found","message":"pane not found"}}'; done > "${H}/start-fail"
  FX_CALLS=("herdr agent start review-s" "herdr agent prompt")
}

# A start whose brief's one send herdr gives no reply to that can be read, while herdr reads the agent
# starting, a status the send cannot be settled against, and Claude Code lists its session busy: the
# start is unclear, but the agent runs, so the head is recorded and the last findings file stays aside
# as s.md.prev. The brief goes once, so its text is in the herdr log and the calls once.
# shellcheck disable=SC2016 # the wrapper expands its own arguments
fx_review_start_unclear() {
  review_start_project
  { printf '#!/bin/sh\n'
    printf 'case "$1 $2" in\n'
    printf '  "agent prompt") %q "$@" > /dev/null; echo "herdr: connection reset" >&2; exit 1 ;;\n' "${ROOT}/herdr-stub"
    printf '  "agent get") %q "$@" > /dev/null; echo %q; exit 0 ;;\n' "${ROOT}/herdr-stub" '{"result":{"agent":{"agent_status":"starting"}}}'
    printf 'esac\n'
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-unread"
  # Every session agents.tsv records reads busy.
  { printf '#!/bin/sh\nA=%q\n' "${P}/.swarm/agents.tsv"
    cat <<'STUB'
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") awk -F'\t' 'BEGIN { printf "[" } $7 ~ /-/ { printf "%s{\"sessionId\":\"%s\",\"status\":\"busy\"}", (n++ ? "," : ""), $7 }
    END { print "]" }' "$A" 2>/dev/null || echo '[]' ;;
  *) exit 1 ;;
esac
STUB
  } > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/herdr-unread" "${ROOT}/bin/claude"
  FX_HERDR="${ROOT}/herdr-unread"
  FX_CALLS=("herdr agent start review-s" "herdr agent prompt")
}

# A start herdr refuses twice (the start's own second try) with a code that is no retry's
# (invalid_request): the start dies before any brief goes, and StartFailed puts the last findings
# file back from s.md.prev and dies on try 1, recording no head.
fx_review_start_dies() {
  review_start_project
  printf '%s\n' '{"error":{"code":"invalid_request","message":"bad agent"}}' \
    '{"error":{"code":"invalid_request","message":"bad agent"}}' > "${H}/start-fail"
  FX_CALLS=("herdr agent start review-s" "herdr pane close w:1")
}

# Outside herdr (no HERDR_ENV), the plain start, --next and --recheck each stop at require_herdr's die,
# exit 1, before any read: no gh or herdr call, no file under .swarm/reviews or .swarm/briefs.
# shellcheck disable=SC2016 # the inner bash expands its arguments
fx_review_agent_no_herdr() {
  callers_project review code
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead SWARM_SLEEP_SCALE=0.01
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
  FX_CMD=(bash -c 'bash "$1" review-agent s "$2"; echo "exit $?"
    bash "$1" review-agent --next s "$2"; echo "exit $?"
    bash "$1" review-agent --recheck s "$2" "$3" a.sh:1; echo "exit $?"' _ \
    "${TREE}/bin/swarm.sh" "${CALLERS_PR}" "$(git -C "${P}" rev-parse HEAD)")
}

# review_body_run <slug> <arg>... — REVIEW_BODY_RUN, one run of the body's command: a tree with
# bin/ported/review-agent runs its binary directly as `review-agent <arg>...`, with the frame bash's
# binary_run hands it and the tree's bin/gh-shim first on PATH, as swarm.sh puts it, never through
# swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl and curl for
# it. The frame comes from the tree's swarm.sh review-agent run in the build, from FX_CWD with FX_ENV,
# with SWARMDEV_BIN a wrapper that writes its environment for `review-agent` and runs the tree's binary
# for every other entry (main's review_round among them), as story_body's does (diff_fixtures_story.sh);
# that run's .swarm/ is put back as it was. An older tree runs `swarm.sh review-agent <arg>...`, the
# bash, then drops main's events.tsv line, its last (and the file, left empty where it had none): main
# logs the command's outcome, and the binary run alone never does. So stdout, stderr, exit, files and
# calls are all compared, with events.tsv holding the lines review-agent itself wrote.
# shellcheck disable=SC2016 # the wrapper's and the inner bash's own shells expand their variables
review_body_run() {
  local slug="$1"; shift
  local wrap="${ROOT}/review-frame" out="${ROOT}/review-frame.env" sw="${FX_CWD:?review_body_run needs FX_CWD}/.swarm"
  local kept="${ROOT}/review-frame.swarm" bin line
  if [[ ! -f "${TREE}/bin/ported/review-agent" ]]; then
    REVIEW_BODY_RUN=(bash -c 'ev=$1 slug=$2; shift 2; had=; t="$(printf "\t")"; [ -e "${ev}" ] && had=1; bash "$@"; rc=$?
      case "$(tail -n 1 "${ev}" 2>/dev/null)" in
        *"${t}review-agent${t}${slug}${t}"*|*"${t}review-agent:next${t}${slug}${t}"*|*"${t}review-agent:recheck${t}${slug}${t}"*)
          sed "\$d" "${ev}" > "${ev}.tmp" && mv "${ev}.tmp" "${ev}"
          [ -s "${ev}" ] || [ -n "${had}" ] || rm -f "${ev}" ;;
      esac
      exit "${rc}"' _ "${sw}/events.tsv" "${slug}" "${TREE}/bin/swarm.sh" review-agent "$@")
    return 0
  fi
  bin="$(moved_bin)"
  printf '%s\n' '#!/bin/sh' '[ "$1" = review-agent ] || exec "${REVIEW_FRAME_REAL}" "$@"' 'env > "${REVIEW_FRAME_OUT}"' > "${wrap}"
  chmod +x "${wrap}"
  rm -rf "${kept}"; [[ ! -e "${sw}" ]] || cp -Rp "${sw}" "${kept}"
  (cd "${FX_CWD}" && env -i HOME="${HOME}" TMPDIR="${ROOT}" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    HERDR_BIN_PATH="${FX_HERDR}" "${FX_ENV[@]}" SWARMDEV_BIN="${wrap}" REVIEW_FRAME_REAL="${bin}" REVIEW_FRAME_OUT="${out}" \
    bash "${TREE}/bin/swarm.sh" review-agent "$@") > /dev/null 2>&1 || true
  rm -rf "${sw}"; [[ ! -e "${kept}" ]] || mv "${kept}" "${sw}"
  rm -f "${wrap}"
  [[ -s "${out}" ]] || { echo "review body: ${TREE}/bin/swarm.sh review-agent $* never ran the binary's review-agent" >&2; return 1; }
  while IFS= read -r line; do FX_ENV+=("${line}"); done < <(grep -E '^(SWARMDEV_|SWARM_GH_)' "${out}" \
    | grep -vE '^SWARMDEV_(BIN|DIE_FILE|FIELDS_FILE)='; printf '%s\n' SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=)
  rm -f "${out}"
  REVIEW_BODY_RUN=(bash -c 'PATH="$1:${PATH}"; b=$2; shift 2; exec "${b}" review-agent "$@"' _ "${TREE}/bin/gh-shim" "${bin}" "$@")
}

# review_body <slug> <arg>... — the body's command: review_body_run's one run.
review_body() { review_body_run "$@"; FX_CMD=("${REVIEW_BODY_RUN[@]}"); }

# The body of fx_review_next_round2: round 2 on the same head, through the binary on a tree that ports
# review-agent.
fx_review_next_body() {
  fx_review_next_round2
  # nopy_test.sh reads the kept stdout, after diff_run.sh's masks: the round line holds no path.
  FX_EXPECT="This is review round 2 of the story: its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it."
  review_body s --next s "${CALLERS_PR}"
}

# The body of fx_review_recheck_pass: the wording recheck passes and writes s.md for NEW.
fx_review_recheck_body() {
  fx_review_recheck_pass
  # As nopy_test.sh reads the kept stdout: the project's path masked as diff_run.sh masks it.
  FX_EXPECT="wording recheck passed: <root>/proj/.swarm/reviews/s.md holds the findings for ${NEW}"
  review_body s --recheck s "${URL}" "${OLD}" doc.md:3
}

# A plain start of story s of epic e, through the binary on a tree that ports review-agent: the agent
# starts in tab e, its brief's stop note names conduct-e, the PR's head goes in s.head, and the earlier
# review's findings file goes once the agent has started. A fix-main story with no epic would name the
# backlog conductor, whose name ends in a hash of the project's path, which differs between the two
# trees' fixture roots and no mask covers; and one whose build's conductor is on record reads its agent
# fields through the bash bridge, which starts awk (fx_review_brief_body and fx_review_brief_fix_main).
fx_review_start_body() {
  review_start_project
  FX_CALLS=("gh pr view" "herdr agent start review-s" "herdr agent prompt")
  review_body s s "${CALLERS_PR}"
}

# REVIEW_NOT_FOUND: herdr's refusal of an agent start in a pane it cannot find, which a start tries again.
REVIEW_NOT_FOUND='{"error":{"code":"pane_not_found","message":"pane not found"}}'

# Two starts of review-s, through the binary on a tree that ports review-agent: the first as
# fx_review_start_dies has it (herdr refuses the start twice, so it dies on try 1, its pane closed and the
# last findings file put back), then, with herdr's start failing pane_not_found three times on each of
# the next two tries, a start that takes its third try and records the head. Each run's exit follows it.
# shellcheck disable=SC2016 # the inner bash expands its arguments
fx_review_start_failed_body() {
  fx_review_start_dies
  FX_CALLS=("herdr agent start review-s" "herdr pane close w:1" "herdr agent prompt")
  FX_EXPECT="exit 0"
  review_body_run s s "${CALLERS_PR}"
  FX_CMD=(bash -c 'f=$1 line=$2; shift 2; "$@"; echo "exit $?"
    for i in 1 2 3 4 5 6; do printf "%s\n" "${line}"; done > "${f}"; "$@"; echo "exit $?"' _ \
    "${H}/start-fail" "${REVIEW_NOT_FOUND}" "${REVIEW_BODY_RUN[@]}")
}
