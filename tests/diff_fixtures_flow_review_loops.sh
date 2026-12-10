# shellcheck shell=bash
# diff_fixtures_flow_review_loops.sh — tests/diff_run.sh's fixtures for flow's review_loops section
# (internal/sections/flow_review_loops.go, once bin/lib/flow_review_loops.py). review_loops_scene adds
# review loops to flow_rows_scene's project; fx_flow_review_loops runs the section through swarm.sh
# flow, and fx_flow_review_loops_body runs it alone through flow_body, over the same inputs.
# fx_flow_review_loops_fails makes the section fail through flow's runner. The section makes no gh call
# of its own, so FX_CALLS names only the calls outcomes makes under swarm.sh flow. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The escalate ladder both fixtures hand the section: fable, its last, is the top rung.
REVIEW_LOOPS_LADDER=sonnet,opus,fable

# review_loops_scene — flow_rows_scene's project, with the review, tell, escalate, merge and finding
# lines tests/flow_review_loops_test.sh's stories log added to its builders, and escalate_ladder set:
#   beta     steps up sonnet -> opus before any review (outcomes_scene's line), then one round on opus
#   gamma    a findings round, then a round that ends decline-only (ok (round 2)); the bare review
#            after it closes no round
#   omega    a retried PR: two builds on #11, so the second build's round is #11's round 2, and each
#            build takes its own round's finding; the second merges after a fix on fable
#   psi      a findings round, then a decline-only round, handed over on #12 and merged: decline-only;
#            its deferred finding no escaped row repeats exactly
#   s-held   no builder line: its review-finished verdict is held and its PR, #14, is no row's, so it
#            is held for the lead
#   s-part   a findings tell whose step-up failed partway, after its builder was closed
# A finding on #11 is declined deferred, and an escaped row on #11 repeats its text: proved real. An
# escaped row on #12 only starts with psi's deferred text: no match.
review_loops_scene() {
  local P="${ROOT}/proj" t=$'\t' d=2026-11-1
  flow_rows_scene
  echo "escalate_ladder = ${REVIEW_LOOPS_LADDER}" >> "${P}/.claude/swarm/config"
  {
    printf '%s\n' "${d}4T12:30:00Z${t}review-agent${t}beta${t}-${t}ok" \
      "${d}4T13:00:00Z${t}tell:findings${t}beta${t}-${t}ok" \
      "${d}4T13:30:00Z${t}review${t}beta${t}-${t}ok (${OUTCOMES_PR}/2)" \
      "${d}7T10:30:00Z${t}review-agent${t}gamma${t}-${t}ok" \
      "${d}7T10:40:00Z${t}tell:findings${t}gamma${t}-${t}ok" \
      "${d}7T11:00:00Z${t}review-agent${t}gamma${t}-${t}ok" \
      "${d}7T11:20:00Z${t}decline-only${t}gamma${t}-${t}ok (round 2)" \
      "${d}2T09:00:00Z${t}story${t}omega${t}-${t}ok" \
      "${d}2T09:30:00Z${t}review-agent${t}omega${t}-${t}ok" \
      "${d}2T09:52:30Z${t}tell:findings${t}omega${t}-${t}ok" \
      "${d}2T10:40:00Z${t}story${t}omega${t}-${t}ok" \
      "${d}2T10:41:00Z${t}escalate${t}omega${t}-${t}ok (stalled: opus -> fable)" \
      "${d}2T10:50:00Z${t}review-agent${t}omega${t}-${t}ok" \
      "${d}2T10:55:00Z${t}review${t}omega${t}-${t}ok (${OUTCOMES_PR}/11)" \
      "${d}2T11:00:00Z${t}merge${t}omega${t}-${t}ok" \
      "${d}3T09:40:00Z${t}review-agent${t}psi${t}-${t}ok" \
      "${d}3T09:45:00Z${t}tell:findings${t}psi${t}-${t}ok" \
      "${d}3T09:50:00Z${t}review-agent${t}psi${t}-${t}ok" \
      "${d}3T09:55:00Z${t}decline-only${t}psi${t}-${t}ok (round 2)" \
      "${d}3T10:00:00Z${t}review${t}psi${t}-${t}ok (${OUTCOMES_PR}/12)" \
      "${d}3T12:00:00Z${t}review-agent${t}s-held${t}-${t}ok" \
      "${d}3T12:20:00Z${t}review-finished${t}s-held${t}-${t}ok ~~ verdict=held" \
      "${d}3T12:30:00Z${t}review${t}s-held${t}-${t}ok (${OUTCOMES_PR}/14)" \
      "${d}3T14:00:00Z${t}review-agent${t}s-part${t}-${t}ok" \
      "${d}3T14:10:00Z${t}tell:findings${t}s-part${t}-${t}tell: s-part was not told: its step-up failed partway, after its builder was closed; list it for the lead"
  } >> "${P}/.swarm/events.tsv"
  {
    printf '%s\n' "${d}2${t}missing-case${t}${OUTCOMES_PR}/11${t}the retry drops a line${t}fixed${t}codex${t}${t}1" \
      "${d}2${t}bug${t}o/r#11${t}the merge skips a check${t}fixed${t}codex${t}${t}2" \
      "${d}2${t}nit${t}${OUTCOMES_PR}/11${t}the log line is long${t}declined${t}codex${t}deferred${t}1" \
      "${d}5${t}regression${t}o/r#11${t}the log line is long${t}escaped${t}escaped" \
      "${d}3${t}nit${t}${OUTCOMES_PR}/12${t}a slow path${t}declined${t}fallback${t}deferred${t}1" \
      "${d}6${t}regression${t}o/r#12${t}a slow path in the cache${t}escaped${t}escaped" \
      "${d}7${t}nit${t}o/r#3${t}a name could be shorter${t}declined${t}codex${t}nit${t}2"
  } >> "${P}/.swarm/findings.tsv"
}

# swarm.sh flow's review_loops section over review_loops_scene. Tokyo's local day is nine hours ahead
# of UTC, which no line here crosses the window's edge by.
fx_flow_review_loops() {
  review_loops_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=review_loops TZ=Asia/Tokyo)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The section alone, through flow_body, over the same scene, with outcomes' rows written out as flow
# makes them for these builders: a head with the marker runs the Go and starts no python3, which
# tests/nopy_list.txt's flow_review_loops_body line checks.
fx_flow_review_loops_body() {
  review_loops_scene
  local t=$'\t' pr="${OUTCOMES_PR}" m
  m="${t}MERGED${t}"
  FX_CALLS=()   # no outcomes run makes them
  FX_ENV+=(TZ=Asia/Tokyo "SWARM_LADDER=${REVIEW_LOOPS_LADDER}" "SWARM_ROWS=slug${t}epic${t}pr${t}pr_state${t}merged_at
alpha${t}e1${t}${pr}/1${m}2026-11-02T15:00:00Z
beta${t}e1${t}${t}${t}
beta${t}e1${t}${pr}/2${m}2026-11-05T10:00:00Z
gamma${t}e2${t}${t}${t}
gamma${t}e2${t}${pr}/3${m}2026-11-07T12:00:00Z
delta${t}e2${t}${pr}/4${m}2026-11-08T15:00:00Z
delta${t}e2${t}${pr}/4${m}2026-11-08T15:00:00Z
omega${t}all${t}${pr}/11${m}2026-11-12T11:00:00Z
omega${t}all${t}${pr}/11${m}2026-11-12T11:00:00Z
psi${t}all${t}${pr}/12${m}2026-11-13T11:00:00Z")
  FX_EXPECT=$'prs\trounds_median\trounds_p90\tmin_round3_on\tfixes\tround1\tround2\tround3_on\ttop_rung\tstepped_up\tfixes_per_round_before\tfixes_per_round_after\tfailed_step_ups\tdeferred\tdeferred_proved_real\tprs_4plus_rounds'
  flow_body review_loops "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}

# A failing section through flow's runner: the one review-agent line is at 0001-01-01T00:00:00Z, and
# Los Angeles' local time of it falls in year 0, so the section cannot read its local day. Both trees
# print `error: review_loops: date value out of range` under `## review_loops` and exit 1; the Python
# base also prints a traceback on stderr.
fx_flow_review_loops_fails() {
  diff_empty_project
  printf '0001-01-01T00:00:00Z\treview-agent\ts-a\t-\tok\n' > "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=(TZ=America/Los_Angeles)
  flow_runner review_loops
}
