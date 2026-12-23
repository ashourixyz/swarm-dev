#!/usr/bin/env bash
# lead_queue_wait_test.sh — flow's lead_queue section over fixture events.tsv files (flow run with TZ=UTC
# so the local day is UTC's). A held, an escalated and an awaiting-merge item on each of two days give
# each day's median and maximum minutes, as do an impossible close and a review whose PR closed unmerged
# (reconcile reopened it). A failed reset, a close that held nothing (no held line) and a merge of one
# of an item's two PRs change nothing; the finished reconcile after the last ends its wait. A day before
# --since is left out. An item with no leaving line is open while board-state has its story in review
# (counted up to now, or to midnight after --until), and dropped once its story is gone from the board,
# though git still has it; one that left after --until is open there; an open and a closed item that
# entered in the same second both count. With merge = agent (board_dir under ~, with a space), only a
# review of a story whose costs: is not none (any case, brackets or quotes, a block list, or a deleted
# story's last version, or HEAD's; an unreadable story is money, an epic never) counts. swarm.sh _held-story holds a story for the lead and logs the held line.
# A kept line opens a kept item (ending a stale one for its slug; none for a child held by an open
# parent), which the close that kept it does not end: it is open while its story is in review with
# kept:. A later review (which opens a merge item) or held line ends it at its own time; a close --drop
# ends it at the last close once a new build, a leaving line other than a finish or reconcile, or the
# story no longer kept shows it dropped the build. A finish or reconcile (finished or reopened) ends it
# at its own time.
# No-agent items get their own table: a builder's close to its no-agent wake, a step-up:failed line or
# a review agent's failed start to theirs, each since the story's last start; an alert line with no wake
# is open while the story is ready, and a no-agent wake while a builder was started and not closed
# counts as woken while working (a step-up:failed line closes the builder). A refused step-up opens
# nothing; an upgrade of a story's epic ends its wait, and a reopening reconcile ends it until the next start.
# A later close ends an open item; a failed start while the builder runs opens none; a wait runs from
# the newest close, and a review line restarts it.
# One wait --lead poll with a resend and a prompt candidate reads the process list (ps -A -ww) for
# resend_pass and prompt_lines once, plus resend_pass's re-check before its Enter; the next poll reads it again.
# resend_busy reads only _resend-busy's exit 1 as no delivery under way, so a check that fails skips the agent.
# A prompt stop gets its prompt: line again, naming its wait, once it has waited question_minutes, and
# status lists it under Waiting on you; one that has waited less gets no second line.
# resend_pass with SWARMDEV_BIN naming a missing file returns 0 and reads no pane.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
mkdir -p "${ROOT}/bin"; printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"
# flow_out <project> [flags] — flow's whole output.
flow_out() {
  (cd "$1" && env -u HERDR_ENV -u SWARM_PROJECT TZ=UTC HOME="${ROOT}/home" PATH="${ROOT}/bin:${PATH}" \
    bash "${REPO}/bin/swarm.sh" flow "${@:2}")
}
# flow <project> [flags] — flow's lead_queue section up to its first blank line, which is dropped.
flow() { flow_out "$@" | sed -n '/^## lead_queue$/,/^$/p' | sed '/^$/d'; }
# totals <project> [flags] — the window totals at the end of flow's lead_queue section: header and row.
totals() { flow_out "$@" | awk -F'\t' '/^## / { on = $0 == "## lead_queue" } on && h { print; exit } on && $1 == "items" { print; h = 1 }'; }
# story <board> <slug> <front matter line>... — a story file.
story() { mkdir -p "$1/stories"; printf -- '---\n%s\n---\n\n# %s\n' "$(printf '%s\n' "${@:3}")" "$2" > "$1/stories/$2.md"; }
commit() { git -C "$1" add -A && git -C "$1" -c user.name=t -c user.email=t@t commit -qm "$2"; }

P="${ROOT}/repo"; mkdir -p "${P}/.swarm"; git -C "${P}" init -q
ev() { printf '%s\t%s\t%s\tw:1\t%s\n' "$1" "$2" "$3" "${4:-ok}" >> "${E}"; }
E="${P}/.swarm/events.tsv"
ev 2026-09-30T10:00:00Z review old
ev 2026-09-30T10:05:00Z reconcile old "ok (finished)"
# 2026-10-01: held 30, escalated 120, merge 40, reopened 6, merge 360 (left after 2026-10-01); z's
# close held nothing, so its build ends no wait.
ev 2026-10-01T09:00:00Z close:paused z
ev 2026-10-01T09:30:00Z story z
ev 2026-10-01T10:00:00Z close:paused a
ev 2026-10-01T10:00:00Z held a "ok (paused)"
ev 2026-10-01T10:30:00Z reset:held a "ok (lifted)"
ev 2026-10-01T11:00:00Z escalated b "ok (attempts 3, 1 PRs)"
ev 2026-10-01T11:45:00Z reset b "reset: refuses a second reset"
ev 2026-10-01T13:00:00Z drop b "ok (gone)"
ev 2026-10-01T12:00:00Z review c
ev 2026-10-01T12:05:00Z merge c
ev 2026-10-01T12:39:00Z merge c
ev 2026-10-01T12:40:00Z reconcile c "ok (finished)"
ev 2026-10-01T14:00:00Z review h
ev 2026-10-01T14:06:00Z reconcile h "ok (reopened)"
ev 2026-10-01T23:00:00Z review k
ev 2026-10-02T05:00:00Z reconcile k "ok (finished)"
# 2026-10-02: merge 45 (its first merge failed), held 60, escalated 20, impossible 55.
ev 2026-10-02T09:00:00Z review d
ev 2026-10-02T09:05:00Z merge d "the head is not green"
ev 2026-10-02T09:45:00Z reconcile d "ok (finished by its PR)"
ev 2026-10-02T10:00:00Z held e "ok (cleared-on-error)"
ev 2026-10-02T11:00:00Z reset:held e "ok (lifted)"
ev 2026-10-02T11:05:00Z story e
ev 2026-10-02T08:00:00Z escalated f "ok (attempts 3, 0 PRs)"
ev 2026-10-02T08:20:00Z reset f "ok (re-scoped)"
ev 2026-10-02T12:00:00Z close:impossible i
ev 2026-10-02T12:55:00Z drop i "ok (cannot be met)"
# 2026-10-03: g still waiting (in review in board-state), s closed in the same second, gone deleted.
ev 2026-10-03T12:00:00Z review g
ev 2026-10-03T12:00:00Z review s
ev 2026-10-03T12:10:00Z reconcile s "ok (finished)"
ev 2026-10-03T13:00:00Z review gone
story "${P}/docs" g "status: ready"
mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: review\nstatus@base: ready\n' > "${P}/.swarm/board-state/stories/g"
story "${P}/docs" gone "status: review"; commit "${P}" "add gone"
git -C "${P}" rm -q docs/stories/gone.md; commit "${P}" "remove gone"

section="$(flow "${P}" --since 2026-10-01)"
check "flow prints each day's median and maximum wait" "$(sed -n 1,4p <<< "${section}")" "$(printf '%s\n' \
  "## lead_queue" $'day\titems\tmedian_min\tmax_min\topen' $'2026-10-01\t5\t40\t360\t-' $'2026-10-02\t4\t50\t60\t-')"
open="$(sed -n 5p <<< "${section}")"
check "a still-waiting item is marked open, a deleted one dropped" "$(cut -f1,2,5 <<< "${open}")" $'2026-10-03\t2\tmerge:g'
mins="$(cut -f4 <<< "${open}")"
want="$(python3 -c 'import datetime as d; print(round((d.datetime.now(d.timezone.utc) - d.datetime(2026, 10, 3, 12, tzinfo=d.timezone.utc)).total_seconds() / 60))')"
check "an open item counts up to now" "$([[ "${mins}" =~ ^[0-9]+$ && ${mins} -ge $((want - 1)) && ${mins} -le ${want} ]] && echo yes)" yes
check "with --until, an open item counts to the midnight after it" "$(flow "${P}" --since 2026-10-03 --until 2026-10-03 | tail -1)" \
  $'2026-10-03\t2\t365\t720\tmerge:g'
check "with --until, an item that left after it is open there" "$(flow "${P}" --since 2026-10-01 --until 2026-10-01 | tail -1)" \
  $'2026-10-01\t5\t40\t120\tmerge:k'

# 2026-10-04, kept items (keep_build logs kept inside the close that kept it, so that close ends
# nothing): kk is in review with kept: in board-state, so open to the midnight after --until (840);
# kr's review closes it (30) and enters merge:kr, open while kr is in review (750); kd's close --drop
# closes it (20), as kd is no longer kept; kn's close dropped nothing (gh could not list its PRs), so
# its review closes it (50); kb's close --drop closes it (15), as its next build started before the
# review of that build. kh's close paused --drop logs held before its close: the kept wait ends there
# (25) and held:kh opens, open while kh is held (455).
ev 2026-10-04T10:00:00Z kept kk "ok (https://github.com/o/r/pull/1; not reviewed)"
ev 2026-10-04T10:00:00Z close kk
ev 2026-10-04T11:00:00Z kept kr "ok (https://github.com/o/r/pull/2; not green, not reviewed)"
ev 2026-10-04T11:00:00Z close:stalled kr
ev 2026-10-04T11:30:00Z review kr "ok (https://github.com/o/r/pull/2)"
ev 2026-10-04T12:00:00Z kept kd "ok (https://github.com/o/r/pull/3; not reviewed)"
ev 2026-10-04T12:00:00Z close kd
ev 2026-10-04T12:20:00Z close kd
ev 2026-10-04T13:00:00Z kept kn "ok (https://github.com/o/r/pull/4; not reviewed)"
ev 2026-10-04T13:00:00Z close kn
ev 2026-10-04T13:10:00Z close kn
ev 2026-10-04T13:50:00Z review kn "ok (https://github.com/o/r/pull/4)"
ev 2026-10-04T14:00:00Z kept kb "ok (https://github.com/o/r/pull/5; not reviewed)"
ev 2026-10-04T14:00:00Z close kb
ev 2026-10-04T14:15:00Z close kb
ev 2026-10-04T14:40:00Z story kb
ev 2026-10-04T15:30:00Z review kb "ok (https://github.com/o/r/pull/6)"
ev 2026-10-04T16:00:00Z kept kh "ok (https://github.com/o/r/pull/7; not reviewed)"
ev 2026-10-04T16:00:00Z close kh
ev 2026-10-04T16:25:00Z held kh "ok (paused)"
ev 2026-10-04T16:25:00Z close:paused kh
story "${P}/docs" kk "status: ready"; story "${P}/docs" kr "status: review"; story "${P}/docs" kh "status: ready" "held_for: paused"
printf 'status: review\nstatus@base: ready\nkept: 2026-10-04 close (not reviewed)\n' > "${P}/.swarm/board-state/stories/kk"
check "a kept story in review is open as kept:, and a later review or close --drop ends a kept item" \
  "$(flow "${P}" --since 2026-10-04 --until 2026-10-04 | tail -1)" $'2026-10-04\t8\t40\t840\theld:kh,kept:kk,merge:kr'
# 2026-10-05: kq's first close --drop could not list its PRs (dropped nothing); the second dropped the
# build, so the kept wait ends there (20).
ev 2026-10-05T10:00:00Z kept kq "ok (https://github.com/o/r/pull/8; not reviewed)"
ev 2026-10-05T10:00:00Z close kq
ev 2026-10-05T10:10:00Z close kq
ev 2026-10-05T10:20:00Z close kq
check "a kept wait ends at the last close --drop, not one that dropped nothing" \
  "$(flow "${P}" --since 2026-10-05 --until 2026-10-05 | tail -1)" $'2026-10-05\t1\t20\t20\t-'
# 2026-10-06: kj's first close --drop dropped nothing; its close paused --drop logs held inside the
# close that drops the build, so the kept wait ends at the held line (40), not the earlier close.
ev 2026-10-06T10:00:00Z kept kj "ok (https://github.com/o/r/pull/9; not reviewed)"
ev 2026-10-06T10:00:00Z close kj
ev 2026-10-06T10:10:00Z close kj
ev 2026-10-06T10:40:00Z held kj "ok (paused)"
ev 2026-10-06T10:40:00Z close:paused kj
check "a held line inside the dropping close ends a kept wait at its own time" \
  "$(flow "${P}" --since 2026-10-06 --until 2026-10-06 | tail -1)" $'2026-10-06\t1\t40\t40\t-'
# 2026-10-07: ks was reviewed (merge:ks), sent back to ready by a close --drop (which ends no merge
# item), built again and kept: the kept line ends merge:ks (120) and opens kept:ks, open while ks is in
# review with kept: (720).
ev 2026-10-07T10:00:00Z review ks "ok (https://github.com/o/r/pull/10)"
ev 2026-10-07T10:30:00Z close ks
ev 2026-10-07T11:00:00Z story ks
ev 2026-10-07T12:00:00Z kept ks "ok (https://github.com/o/r/pull/11; not reviewed)"
ev 2026-10-07T12:00:00Z close ks
story "${P}/docs" ks "status: review" "kept: 2026-10-07 close (not reviewed)"
check "a kept line ends a stale merge item for its slug and opens kept:" \
  "$(flow "${P}" --since 2026-10-07 --until 2026-10-07 | tail -1)" $'2026-10-07\t2\t420\t720\tkept:ks'
# 2026-10-08: kc is a child a close kept while its parent kp is open (blocked, held_by: kp), which
# status and wait --lead list as blocked: its kept line opens nothing, so its later close ends nothing.
ev 2026-10-08T10:00:00Z kept kc "ok (https://github.com/o/r/pull/12; not reviewed)"
ev 2026-10-08T10:00:00Z close kc
ev 2026-10-08T10:30:00Z close kc
# kc2, kept while held, was unblocked and reviewed again: the unblock shows it was held, so its kept
# item counts nothing. kc3, kept while held, had its build dropped (blocked still, its held_by: gone):
# blocked at the end, so nothing either.
ev 2026-10-08T11:00:00Z kept kc2 "ok (https://github.com/o/r/pull/15; not reviewed)"
ev 2026-10-08T11:00:00Z close kc2
ev 2026-10-08T12:00:00Z unblock kc2
ev 2026-10-08T13:00:00Z review kc2 "ok (https://github.com/o/r/pull/15)"
ev 2026-10-08T14:00:00Z kept kc3 "ok (https://github.com/o/r/pull/16; not reviewed)"
ev 2026-10-08T14:00:00Z close kc3
ev 2026-10-08T14:30:00Z close kc3
# kc4's stale merge item (reviewed, sent back by a close --drop, rebuilt) meets a kept line while kc4
# is held: that line ends nothing either, so merge:kc4 is dropped with no end, as kc4 is not in review.
ev 2026-10-08T15:00:00Z review kc4 "ok (https://github.com/o/r/pull/17)"
ev 2026-10-08T15:30:00Z close kc4
ev 2026-10-08T16:00:00Z story kc4
ev 2026-10-08T17:00:00Z kept kc4 "ok (https://github.com/o/r/pull/18; not reviewed)"
ev 2026-10-08T17:00:00Z close kc4
story "${P}/docs" kc4 "status: blocked" "held_by: kp" "kept: 2026-10-08 close (not reviewed)"
story "${P}/docs" kc "status: blocked" "held_by: kp" "kept: 2026-10-08 close (not reviewed)"
story "${P}/docs" kc3 "status: blocked"
check "a child held by an open parent opens no kept item, held now, unblocked since or dropped" \
  "$(flow "${P}" --since 2026-10-08 --until 2026-10-08 | tail -1)" $'day\titems\tmedian_min\tmax_min\topen'
# 2026-10-10: kv was kept on an earlier build and reviewed (30); its later build is held by an open
# parent now (no kept line: review held it). That hold is the current build's, so the earlier wait counts.
ev 2026-10-10T10:00:00Z kept kv "ok (https://github.com/o/r/pull/20; not reviewed)"
ev 2026-10-10T10:00:00Z close kv
ev 2026-10-10T10:30:00Z review kv "ok (https://github.com/o/r/pull/20)"
ev 2026-10-10T11:00:00Z story kv
story "${P}/docs" kv "status: blocked" "held_by: kp" "prs: https://github.com/o/r/pull/21"
check "a kept wait on an earlier build counts though the story is held by a parent now" \
  "$(flow "${P}" --since 2026-10-10 --until 2026-10-10 | tail -1)" $'2026-10-10\t1\t30\t30\t-'
# 2026-10-09: kx's close --drop sent it back to ready, so its later drop ends the kept wait at that
# close (5); ky's close dropped nothing and its PR merged, so the finished reconcile ends it there (45);
# kz's close dropped nothing and its PR was closed by hand, so the reopening reconcile, which reopens
# only an item still in review, ends it there (60).
ev 2026-10-09T10:00:00Z kept kx "ok (https://github.com/o/r/pull/13; not reviewed)"
ev 2026-10-09T10:00:00Z close kx
ev 2026-10-09T10:05:00Z close kx
ev 2026-10-09T18:00:00Z drop kx "ok (gone)"
ev 2026-10-09T11:00:00Z kept ky "ok (https://github.com/o/r/pull/14; not reviewed)"
ev 2026-10-09T11:00:00Z close ky
ev 2026-10-09T11:10:00Z close ky
ev 2026-10-09T11:45:00Z reconcile ky "ok (finished)"
ev 2026-10-09T12:00:00Z kept kz "ok (https://github.com/o/r/pull/19; not reviewed)"
ev 2026-10-09T12:00:00Z close kz
ev 2026-10-09T12:10:00Z close kz
ev 2026-10-09T13:00:00Z reconcile kz "ok (reopened)"
check "after a close --drop, a leaving line ends a kept wait at the close; a reconcile, finished or reopened, at its own time" \
  "$(flow "${P}" --since 2026-10-09 --until 2026-10-09 | tail -1)" $'2026-10-09\t3\t45\t60\t-'

# No-agent items, under their own table. 2026-10-11: na's builder closed at 10:00 and wait --lead woke
# the lead 90 s later (1.5 minutes, 2 as the section rounds); a held line's wake (not an alert) measures nothing.
ev 2026-10-11T09:00:00Z story na
ev 2026-10-11T10:00:00Z close na
ev 2026-10-11T10:01:00Z no-agent na
ev 2026-10-11T10:01:30Z lead-woken na "ok (no-agent)"
ev 2026-10-11T10:02:00Z lead-woken z "ok (held)"
nohead=$'no_agent_day\titems\tmedian_min\tmax_min\twoken_while_working\topen'
check "a no-agent item runs from the builder's close to its wake" \
  "$(flow "${P}" --since 2026-10-11 --until 2026-10-11 | tail -2)" "${nohead}"$'\n2026-10-11\t1\t2\t2\t0\t-'
# 2026-10-12: su's step-up closed its builder with no close line and logged step-up:failed at 11:00
# (then its own failed line); woken 11:20 (20). nr's builder closed at 11:45, then its review agent
# failed to start at 12:00; woken as no-review at 12:45 (45, from the failed start, not the close), with
# no builder running. nb's builder closed at 13:00
# and was restarted at 13:05 (an ok start), closed again at 14:00 and woken at 14:03 (3). op's close
# and no-agent line have no wake and op is ready: open to the midnight after --until (510). dn's close and no-agent
# line have no wake, but dn is done; rv's too, but rv is in review, whose alert only the poll can judge;
# fin's close has no wake and no alert line; ff's first start failed, so it has no build: none of them
# is open. A story named review-na is its own, never na's review agent. The
# median of 3, 20, 45 and 510 is 32.5, shown as 32.
ev 2026-10-12T10:30:00Z story su
ev 2026-10-12T11:00:00Z step-up:failed su "ok (exit 1)"
ev 2026-10-12T11:00:01Z step-up su "failed (exit 1)"
ev 2026-10-12T11:20:00Z lead-woken su "ok (step-up failed)"
ev 2026-10-12T11:30:00Z story nr
ev 2026-10-12T11:45:00Z close nr
ev 2026-10-12T12:00:00Z review-agent nr "failed (exit 1)"
ev 2026-10-12T12:45:00Z lead-woken nr "ok (no-review)"
ev 2026-10-12T12:30:00Z story nb
ev 2026-10-12T13:00:00Z close nb
ev 2026-10-12T13:05:00Z restart nb "ok (resumed session x)"
ev 2026-10-12T14:00:00Z close nb
ev 2026-10-12T14:03:00Z lead-woken nb "ok (no-agent)"
ev 2026-10-12T15:00:00Z story op
ev 2026-10-12T15:30:00Z close op
ev 2026-10-12T15:31:00Z no-agent op
ev 2026-10-12T16:00:00Z story dn
ev 2026-10-12T16:10:00Z close dn
ev 2026-10-12T16:11:00Z no-agent dn
ev 2026-10-12T16:20:00Z story rv
ev 2026-10-12T16:30:00Z close rv
ev 2026-10-12T16:31:00Z no-agent rv
ev 2026-10-12T17:00:00Z story fin
ev 2026-10-12T17:20:00Z story ff "failed (exit 1)"
ev 2026-10-12T17:30:00Z story review-na
ev 2026-10-12T17:40:00Z close review-na
ev 2026-10-12T17:41:00Z no-agent review-na
ev 2026-10-12T17:10:00Z close fin
story "${P}/docs" op "status: ready" "kind: code"; story "${P}/docs" dn "status: done" "kind: code"; story "${P}/docs" fin "status: ready"; story "${P}/docs" rv "status: review" "kind: code"
story "${P}/docs" ff "status: ready"; story "${P}/docs" review-na "status: ready"; story "${P}/docs" na "status: done"
check "a step-up item runs from its step-up:failed line, a no-review one from its failed start, and an item since its last start" \
  "$(flow "${P}" --since 2026-10-12 --until 2026-10-12 | tail -1)" $'2026-10-12\t5\t45\t510\t0\tno-agent:op,no-agent:review-na'
# 2026-10-13: wk's builder started at 15:00 and never closed, yet a no-agent line and a wake came for
# it: one alert while its builder was working. sx's step-up logged step-up:failed after closing its
# builder, so its later no-agent wake is not one.
ev 2026-10-13T15:00:00Z story wk
ev 2026-10-13T15:10:00Z no-agent wk
ev 2026-10-13T15:11:00Z lead-woken wk "ok (no-agent)"
ev 2026-10-13T16:00:00Z story sx
ev 2026-10-13T16:30:00Z step-up:failed sx "ok (exit 1)"
ev 2026-10-13T16:40:00Z lead-woken sx "ok (no-agent)"
check "a no-agent wake while its builder was started and not closed counts as woken while working" \
  "$(flow "${P}" --since 2026-10-11 --until 2026-10-13 | tail -3 | cut -f1,5)" $'2026-10-11\t0\n2026-10-12\t0\n2026-10-13\t1'
# 2026-10-14: rs's step-up was refused before it closed its builder (a failed step-up line, no
# step-up:failed): no item. ug and ug2 each had a close and a no-agent line, then an upgrade of ug's
# epic restarted ug's agents: ug2 (another epic) is open, from its close at 10:00 to midnight (840).
# sk's step-up failed at 10:00 in ug's epic, and the upgrade does not end it, as the poll reports its
# marker whatever an upgrade restarts: open too (840).
ev 2026-10-14T09:00:00Z story rs
ev 2026-10-14T09:30:00Z step-up rs "failed (exit 1)"
ev 2026-10-14T09:00:00Z story ug
ev 2026-10-14T09:00:00Z story ug2
ev 2026-10-14T10:00:00Z close ug
ev 2026-10-14T10:00:00Z close ug2
ev 2026-10-14T10:01:00Z no-agent ug
ev 2026-10-14T10:01:00Z no-agent ug2
ev 2026-10-14T09:00:00Z story sk
ev 2026-10-14T10:00:00Z step-up:failed sk "ok (exit 1)"
ev 2026-10-14T10:30:00Z upgrade e1
story "${P}/docs" rs "status: ready"; story "${P}/docs" ug "status: ready" "epic: e1"; story "${P}/docs" ug2 "status: ready" "epic: e2"
story "${P}/docs" sk "status: ready" "epic: e1"
check "a refused step-up opens nothing, and an upgrade of its epic ends a no-agent wait but not a failed step-up's" \
  "$(flow "${P}" --since 2026-10-14 --until 2026-10-14 | tail -1)" $'2026-10-14\t2\t840\t840\t0\tno-agent:ug2,step-up-failed:sk'
# 2026-10-15: sc's builder closed at 10:45 with no wake, then its step-up logged step-up:failed at
# 11:00; woken 11:20: 20 minutes from the step-up:failed line, not 35 from the close.
ev 2026-10-15T09:00:00Z story sc
ev 2026-10-15T10:45:00Z close sc
ev 2026-10-15T11:00:00Z step-up:failed sc "ok (exit 1)"
ev 2026-10-15T11:20:00Z lead-woken sc "ok (step-up failed)"
check "a step-up:failed line restarts the wait an earlier close began" \
  "$(flow "${P}" --since 2026-10-15 --until 2026-10-15 | tail -1)" $'2026-10-15\t1\t20\t20\t0\t-'
# 2026-10-16: ro's review agent failed to start, then a reconcile reopened ro (its PR closed unmerged):
# no item, as the poll leaves ro to unblock --startable. ro2, the same with no reconcile, is open as
# no-review from its failed start at 10:00 (840). ro3 was reopened, then restarted at 12:00 (an ok
# start), and its close at 13:00 and no-agent line open it again (660).
ev 2026-10-16T09:00:00Z story ro
ev 2026-10-16T09:30:00Z close ro
ev 2026-10-16T10:00:00Z review-agent ro "failed (exit 1)"
ev 2026-10-16T10:30:00Z reconcile ro "ok (reopened)"
ev 2026-10-16T09:00:00Z story ro2
ev 2026-10-16T09:30:00Z close ro2
ev 2026-10-16T10:00:00Z review-agent ro2 "failed (exit 1)"
ev 2026-10-16T09:00:00Z story ro3
ev 2026-10-16T10:30:00Z reconcile ro3 "ok (reopened)"
ev 2026-10-16T11:00:00Z close ro3
ev 2026-10-16T12:00:00Z restart ro3 "ok (fresh on opus: no session to resume)"
ev 2026-10-16T13:00:00Z close ro3
ev 2026-10-16T13:01:00Z no-agent ro3
story "${P}/docs" ro "status: ready"; story "${P}/docs" ro2 "status: ready"; story "${P}/docs" ro3 "status: ready"
check "a reopening reconcile ends a wait unmeasured until the next ok start" \
  "$(flow "${P}" --since 2026-10-16 --until 2026-10-16 | tail -1)" $'2026-10-16\t2\t750\t840\t0\tno-agent:ro3,no-review:ro2'
# 2026-10-17: cl's pane died (a no-agent line), then a close cleared its build: not open, as the poll
# would need the build. br's review agent failed to start while its builder ran: no item, as the poll
# stays quiet while herdr lists the builder. bc's builder closed at 11:00 and its review agent failed to
# start at 11:30: open as no-review from 11:30 (750).
ev 2026-10-17T09:00:00Z story cl
ev 2026-10-17T09:10:00Z no-agent cl
ev 2026-10-17T09:30:00Z close cl
ev 2026-10-17T10:00:00Z story br
ev 2026-10-17T10:30:00Z review-agent br "failed (exit 1)"
ev 2026-10-17T10:00:00Z story bc
ev 2026-10-17T11:00:00Z close bc
ev 2026-10-17T11:30:00Z review-agent bc "failed (exit 1)"
story "${P}/docs" cl "status: ready"; story "${P}/docs" br "status: ready"; story "${P}/docs" bc "status: ready"
check "a later close ends an open item, and a failed start while the builder runs opens none" \
  "$(flow "${P}" --since 2026-10-17 --until 2026-10-17 | tail -1)" $'2026-10-17\t1\t750\t750\t0\tno-review:bc'
# 2026-10-20 and 21: ra's builder closed at its review handover (10-20 10:01); a close the next day at
# 10:00 sent it back to ready, and the lead was woken 30 s later: 0.5 minutes from that newest close
# (0 as the section rounds), on 10-21, not 1440 from the handover. rb's builder closed at 09:00 before
# its review at 10:00, which restarts the clock: woken at 10:05, 5 minutes. Median 2.75, shown as 3.
ev 2026-10-20T09:00:00Z story ra
ev 2026-10-20T10:00:00Z review ra "ok (https://github.com/o/r/pull/30)"
ev 2026-10-20T10:01:00Z close ra
ev 2026-10-21T10:00:00Z close ra "ok (dropped)"
ev 2026-10-21T10:00:30Z lead-woken ra "ok (no-agent)"
ev 2026-10-21T08:00:00Z story rb
ev 2026-10-21T09:00:00Z close rb
ev 2026-10-21T10:00:00Z review rb "ok (https://github.com/o/r/pull/31)"
ev 2026-10-21T10:05:00Z lead-woken rb "ok (no-agent)"
story "${P}/docs" ra "status: ready"; story "${P}/docs" rb "status: review"
check "a wait runs from the newest close, and a review line restarts it" \
  "$(flow "${P}" --since 2026-10-20 --until 2026-10-21 | tail -2)" "${nohead}"$'\n2026-10-21\t2\t3\t5\t0\t-'
# 2026-10-22: fr's builder pane went with no close line, then its restart failed at 10:00 and the lead
# was woken at 10:10: 10 minutes from the failed start, and a wake while a builder had started and not
# closed.
ev 2026-10-22T09:00:00Z story fr
ev 2026-10-22T10:00:00Z restart fr "failed (exit 1)"
ev 2026-10-22T10:10:00Z lead-woken fr "ok (no-agent)"
story "${P}/docs" fr "status: ready"
check "a failed start while a builder had started times its wake" \
  "$(flow "${P}" --since 2026-10-22 --until 2026-10-22 | tail -1)" $'2026-10-22\t1\t10\t10\t1\t-'

# merge = agent, the board at "~/my board": m (costs: [Money]) 30, o (deleted, a block list of money) 20,
# held q 50, u (in neither the board nor git, so money) 10; n (costs: "None"), p (no costs:), r (gone
# from the checkout, HEAD's costs: none) and the epic ep are not the lead's.
A="${ROOT}/agent"; B="${ROOT}/home/my board"; mkdir -p "${A}/.claude/swarm" "${A}/.swarm" "${B}"; git -C "${B}" init -q
printf 'board_dir = ~/my board\nmerge = agent  # agents merge\n' > "${A}/.claude/swarm/config"
story "${B}" m "costs: [Money]"; story "${B}" n 'costs: "None"'; story "${B}" p "status: ready"
story "${B}" o "costs:" "  - money  # a cloud bill"; story "${B}" r "costs: none"; commit "${B}" "add"
git -C "${B}" rm -q stories/o.md; commit "${B}" "remove o"; rm "${B}/stories/r.md"
mkdir -p "${B}/epics"; printf -- '---\nstatus: review\n---\n' > "${B}/epics/ep.md"
E="${A}/.swarm/events.tsv"
ev 2026-10-01T10:00:00Z review m
ev 2026-10-01T10:30:00Z reconcile m "ok (finished)"
ev 2026-10-01T11:00:00Z review n
ev 2026-10-01T11:05:00Z reconcile n "ok (finished)"
ev 2026-10-01T12:00:00Z review o
ev 2026-10-01T12:20:00Z reconcile o "ok (finished)"
ev 2026-10-01T13:00:00Z review p
ev 2026-10-01T13:01:00Z reconcile p "ok (finished)"
ev 2026-10-01T14:00:00Z held q "ok (paused)"
ev 2026-10-01T14:50:00Z reset:held q "ok (lifted)"
ev 2026-10-01T15:00:00Z review r
ev 2026-10-01T15:40:00Z reconcile r "ok (finished)"
ev 2026-10-01T16:00:00Z review u
ev 2026-10-01T16:10:00Z reconcile u "ok (finished)"
ev 2026-10-01T17:00:00Z review ep
ev 2026-10-01T17:05:00Z reconcile ep "ok (finished)"
check "with merge = agent only reviews that cost money count" "$(flow "${A}" --since 2026-10-01 | tail -1)" $'2026-10-01\t4\t25\t50\t-'

# The window totals: ten items waiting 1 to 10 minutes on 2026-10-01 (p90 by nearest rank is the
# 9th), one of 7 minutes on 2026-10-02 (the 9th of the eleven over both days is still 9) and none on
# 2026-10-03. The per-day table above them is as it was.
Q="${ROOT}/totals"; mkdir -p "${Q}/.swarm"; git -C "${Q}" init -q; E="${Q}/.swarm/events.tsv"
for n in 1 2 3 4 5 6 7 8 9 10; do
  ev 2026-10-01T10:00:00Z review "t${n}"; ev "$(printf '2026-10-01T10:%02d:00Z' "${n}")" reconcile "t${n}" "ok (finished)"
done
ev 2026-10-02T10:00:00Z review one; ev 2026-10-02T10:07:00Z reconcile one "ok (finished)"
check "ten items waiting 1 to 10 minutes: p90_min 9" "$(totals "${Q}" --since 2026-10-01 --until 2026-10-01)" \
  $'items\tmedian_min\tp90_min\tmax_min\n10\t6\t9\t10'
check "the per-day table over the ten items is unchanged" "$(flow "${Q}" --since 2026-10-01 --until 2026-10-01)" \
  $'## lead_queue\nday\titems\tmedian_min\tmax_min\topen\n2026-10-01\t10\t6\t10\t-'
check "one item: its own minutes in each column" "$(totals "${Q}" --since 2026-10-02 --until 2026-10-02)" \
  $'items\tmedian_min\tp90_min\tmax_min\n1\t7\t7\t7'
check "no item: - in each column" "$(totals "${Q}" --since 2026-10-03 --until 2026-10-03)" \
  $'items\tmedian_min\tp90_min\tmax_min\n-\t-\t-\t-'
check "a two-day window totals both days: 1 to 10 and 7 give p90_min 9" "$(totals "${Q}" --since 2026-10-01 --until 2026-10-02)" \
  $'items\tmedian_min\tp90_min\tmax_min\n11\t6\t9\t10'
# Over P, 2026-10-10 has one queue item of 30 minutes and 2026-10-11 only a no-agent item: the totals
# count the per-day table's items, never the no-agent table's.
check "the totals leave out no-agent items" "$(totals "${P}" --since 2026-10-10 --until 2026-10-11)" \
  $'items\tmedian_min\tp90_min\tmax_min\n1\t30\t30\t30'

# swarm.sh _held-story, on a stand-in project with story s ready, holds s for the lead and logs the held line
# the section reads: its held: line on stdout, the line in events.tsv, and its block, which names no PR.
H="${ROOT}/held"; mkdir -p "${H}/docs/stories" "${H}/.claude/swarm" "${H}/.swarm"; git -C "${H}" init -q
: > "${H}/.claude/swarm/config"; story "${H}/docs" s "status: ready" "kind: code"
held="$(cd "${H}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${REPO}/bin/swarm.sh" _held-story s paused '[]' 2>&1)" || true
check "_held-story prints its held line" "${held}" "held: s is kind: lead now (paused), for the lead to lift the hold with reset, or drop"
check "_held-story logs held" "$(cut -f2,3,5 "${H}/.swarm/events.tsv" 2>/dev/null | no_version)" $'held\ts\tok (paused)'
check "_held-story's block says it paused on its goal, uncounted, and found no PR" \
  "$(grep -c -e '^\*\*Held (paused)\.\*\* The builder stopped because it paused on its goal, and this build was not counted as an attempt\.' \
    -e '^No PR was found on story/s\.$' "${H}/.swarm/escalated/s" 2>/dev/null)" 2

# One wait --lead poll reads the process list (ps -A -ww) once for resend_pass and prompt_lines: a poll
# with a resend candidate (an idle builder, its brief unsent in its box) and a prompt candidate (a
# blocked agent on a permission prompt) resends one and prints the other's prompt: line, with ps and
# herdr stubs logging each call, in order, to one log. resend_pass reads ps twice (the poll's read, then
# its re-check before the Enter); prompt_lines, which runs after the Enter, reads none of its own. No
# other reader in the poll reads ps here: no story is on the board.
W="${ROOT}/ps-poll"; WB="${ROOT}/ps-bin"; WL="${ROOT}/ps-poll.log"; WS=11111111-2222-3333-4444-555555555555
# Names of this run's own: ps is the whole machine's, and a swarm.sh naming one elsewhere skips it.
WR="lqwr$$"; WP="lqwp$$"
mkdir -p "${W}/.claude/swarm" "${W}/docs/stories" "${W}/.swarm/state" "${W}/.swarm/lead" "${WB}" \
  "${CLAUDE_CONFIG_DIR}/projects/ps-poll"
git -C "${W}" init -q; : > "${W}/.claude/swarm/config"; : > "${W}/.swarm/lead/seen"
printf 'w:p1 %s\nw:p2 %s\n' "${WR}" "${WP}" > "${W}/.swarm/state/tab"
printf '2026-10-26\tcode\t%s\tclaude\topus\thigh\t%s\n' "${WR}" "${WS}" > "${W}/.swarm/agents.tsv"
: > "${CLAUDE_CONFIG_DIR}/projects/ps-poll/${WS}.jsonl"   # its session, with no turn since the brief
printf '%s\tstory\t%s\t-\tok\n' "$(python3 -c 'import time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 120)))')" \
  "${WR}" > "${W}/.swarm/events.tsv"
printf '╭───╮\n│ Claude Code │\n╰───╯\n\n────\n❯ [Pasted text #1 +40 lines]\n────\n' > "${ROOT}/ps-p1.txt"
cp "${REPO}/tests/fixtures/panes/prompt.txt" "${ROOT}/ps-p2.txt"
printf '#!/bin/sh\nR="%s"; L="%s"\n' "${ROOT}" "${WL}" > "${WB}/herdr"
cat >> "${WB}/herdr" <<STUB
echo "herdr \$*" >> "\${L}"
case "\$1 \$2" in
  "agent list") printf '{"result":{"agents":[%s,%s]}}\n' \
    '{"name":"${WR}","agent_status":"idle","pane_id":"w:p1"}' '{"name":"${WP}","agent_status":"blocked","pane_id":"w:p2"}' ;;
  "agent read") cat "\${R}/ps-\${3#w:}.txt" ;;
  *) echo '{"result":{}}' ;;
esac
STUB
printf '#!/bin/sh\necho "ps $*" >> "%s"\nexec %s "$@"\n' "${WL}" "$(command -v ps)" > "${WB}/ps"
chmod +x "${WB}/herdr" "${WB}/ps"
out="$(cd "${W}" && env -u SWARM_PROJECT HOME="${ROOT}/home" CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" PATH="${WB}:${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead \
  bash "${REPO}/bin/swarm.sh" wait --lead 0 2>&1)" || true
check "the poll prints the prompt candidate's prompt: line" "$(grep -c "^prompt: ${WP} (prompt), exit: " <<< "${out}")" 1
check "the poll sends the resend candidate's Enter" "$(grep -c '^herdr pane send-keys w:p1 Enter$' "${WL}")" 1
check "one poll reads ps -A -ww twice, both resend_pass's" "$(grep -c '^ps -A -ww ' "${WL}")" 2
check "no ps -A -ww after the resend's Enter: prompt_lines reads none of its own" \
  "$(awk '/^herdr pane send-keys / { on = 1 } on && /^ps -A -ww / { n++ } END { print n + 0 }' "${WL}")" 0
# A wait --lead runs poll after poll in one process: resend_pass, each poll's first reader, drops the last
# poll's list even when it reads none, so each poll reads ps -A -ww afresh. The next run's poll finds the
# brief still unsent after the Enter and prints its unsent brief: line. A run after it has nothing new to
# print, so it polls on; each poll starts with its one herdr agent list. Once the third poll has started,
# the first two are done, and the run is stopped by its pid: each of the two read ps -A -ww for the marked
# builder's pane.
# wrun <timeout-ms> — the run in the W project, which takes the caller's process: call it in a subshell.
wrun() {
  cd "${W}" && exec env -u SWARM_PROJECT HOME="${ROOT}/home" CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" PATH="${WB}:${ROOT}/bin:${PATH}" \
    HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_LEAD_POLL=1 bash "${REPO}/bin/swarm.sh" wait --lead "$1" 2>&1
}
check "the next poll prints the builder's unsent brief: line" "$( (wrun 0) | grep -c "^unsent brief: ${WR}, ")" 1
: > "${WL}"
(wrun 60000 > "${ROOT}/ps-run.out") & wpid=$!
lists() { grep -c '^herdr agent list' "${WL}" || true; }
for ((i = 0; i < 600; i++)); do
  if (( $(lists) >= 3 )) || ! kill -0 "${wpid}" 2>/dev/null; then break; fi
  sleep 0.1
done
kill "${wpid}" 2>/dev/null || true; wait "${wpid}" 2>/dev/null || true
check "a run with nothing new to print polls on until it is stopped" "$(grep -v '^wait-failed: exit 143,' "${ROOT}/ps-run.out")|$(( $(lists) >= 3 ))" "|1"
check "each of its first two polls reads ps -A -ww" \
  "$(awk '/^herdr agent list/ { if (p) printf "%s%d", (p > 1 ? " " : ""), (n > 0); p++; n = 0 } /^ps -A -ww / { n++ }' "${WL}" | cut -d' ' -f1,2)" "1 1"
# resend_busy takes the binary's _resend-busy exit 1 alone as no delivery under way: any other exit, a check
# that failed among them (a usage error, a binary that could not start), reads as busy, so resend_pass skips
# the agent and sends no Enter on a check it could not make.
busy="$(
  PROJECT_DIR="${ROOT}/stale"; SWARM_HOME="${REPO}"; BOARD="${PROJECT_DIR}/board"; CFG_top_rung_rounds=2
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/lifecycle.sh
  source "${REPO}/bin/lib/lifecycle.sh"
  # shellcheck disable=SC2329  # resend_busy calls it, in place of the real binary
  binary_run() { return "${RB_RC}"; }
  NO_AGENT_PS="/bin/bash /x/bin/swarm.sh tell x"   # poll_ps sets it in a poll
  for RB_RC in 0 1 2 127; do if resend_busy x; then printf '%s:busy ' "${RB_RC}"; else printf '%s:free ' "${RB_RC}"; fi; done
)"
check "resend_busy reads only _resend-busy's exit 1 as no delivery under way" "${busy}" "0:busy 1:free 2:busy 127:busy "

# A question that waits: an agent blocked on a permission prompt gets its prompt: line once, and no
# second one while it has waited less than question_minutes (5 here). .swarm/lead/stuck keeps when the
# stop was first found; moved back 11 minutes, the next poll prints the line again naming its wait in
# whole periods (10 min), and status lists the agent under Waiting on you with its wait in minutes.
# Moved back 4 minutes it gets none. The agent is a conductor on a prompt over the manual-mode footer,
# so its exit turns manual mode off too, and status's row keeps that exit. Once its session log shows
# work newer than the record's, status lists it no more: it was answered.
QW="${ROOT}/question"; QB="${ROOT}/question-bin"; QA="lqqa$$"; QS=22222222-3333-4444-5555-666666666666
QL="${CLAUDE_CONFIG_DIR}/projects/question/${QS}.jsonl"
mkdir -p "${QW}/.claude/swarm" "${QW}/docs/stories" "${QW}/.swarm/state" "${QW}/.swarm/lead" "${QB}" "${QL%/*}"
git -C "${QW}" init -q; printf 'question_minutes = 5\n' > "${QW}/.claude/swarm/config"; : > "${QW}/.swarm/lead/seen"
printf 'w:q1 %s\n' "${QA}" > "${QW}/.swarm/state/tab"
printf '2026-12-01\tconduct\t%s\tclaude\topus\thigh\t%s\n' "${QA}" "${QS}" > "${QW}/.swarm/agents.tsv"
qwork() { printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus","content":[]}}\n' "$1" >> "${QL}"; }
qwork 2026-12-01T10:00:00Z
cp "${REPO}/tests/fixtures/panes/ruled-dialog.txt" "${ROOT}/question-q1.txt"
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${QB}/herdr"
cat >> "${QB}/herdr" <<STUB
case "\$1 \$2" in
  "agent list") printf '{"result":{"agents":[%s]}}\n' '{"name":"${QA}","agent_status":"blocked","pane_id":"w:q1"}' ;;
  "agent read") cat "\${R}/question-\${3#w:}.txt" ;;
  *) echo '{"result":{}}' ;;
esac
STUB
chmod +x "${QB}/herdr"
# qrun <command>... — swarm.sh in the question project, under the stub herdr.
qrun() {
  (cd "${QW}" && env -u SWARM_PROJECT HOME="${ROOT}/home" CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" PATH="${QB}:${ROOT}/bin:${PATH}" \
    HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_REPORT_SECONDS=20 bash "${REPO}/bin/swarm.sh" "$@" 2>&1) || true
}
# back <minutes> — move the stop's first-found time in .swarm/lead/stuck back <minutes> from now.
back() {
  awk -v t="$(( $(date +%s) - $1 * 60 ))" 'BEGIN { FS = OFS = "\t" } $4 == "prompt" { $6 = t } 1' "${QW}/.swarm/lead/stuck" > "${ROOT}/question-stuck" \
    && mv "${ROOT}/question-stuck" "${QW}/.swarm/lead/stuck"
}
qexit="exit: the user answers it in pane w:q1, and turns manual mode off there"
check "a new prompt stop gets one prompt: line, naming no wait" "$(qrun wait --lead 0 | grep '^prompt: ')" "prompt: ${QA} (prompt), ${qexit}"
back 4
check "a stop waiting less than question_minutes gets no second line" "$(qrun wait --lead 0 | grep -c '^prompt: ')" 0
back 11
check "a stop waiting past question_minutes gets its line again, naming its wait" "$(qrun wait --lead 0 | grep '^prompt: ')" \
  "prompt: ${QA} (prompt) waiting 10 min, ${qexit}"
check "the next poll in the same period prints it no more" "$(qrun wait --lead 0 | grep -c '^prompt: ')" 0
check "status lists the agent and its wait under Waiting on you" \
  "$(qrun status | sed -n '/^Waiting on you$/,/^$/p' | grep '^  question: ')" "  question: ${QA} waiting 11 min, ${qexit}"
qwork 2026-12-01T11:00:00Z
check "status lists no question for an agent that worked since the record" \
  "$(qrun status | sed -n '/^Waiting on you$/,/^$/p' | grep -c '^  question: ')" 0
# resend_pass picks its rows with the binary's _resend-rows entry. With SWARMDEV_BIN naming a missing
# file, binary_run's die ends only the $(...) around it: the pass returns 0 and reads no pane. A wait --lead 0
# with the run's own binary reads the idle builder's pane, its brief unsent and its session with no turn
# since, once, and sends it Enter: resend_pass read it, since prompt_lines sends no key.
N="${ROOT}/nobin"; NL="${ROOT}/nobin.log"; NR="lqnr$$"; NS=33333333-4444-5555-6666-777777777777
mkdir -p "${N}/.claude/swarm" "${N}/docs/stories" "${N}/.swarm/state" "${N}/.swarm/lead" "${CLAUDE_CONFIG_DIR}/projects/nobin"
git -C "${N}" init -q; : > "${N}/.claude/swarm/config"
printf '2026-10-26\tcode\t%s\tclaude\topus\thigh\t%s\n' "${NR}" "${NS}" > "${N}/.swarm/agents.tsv"
: > "${CLAUDE_CONFIG_DIR}/projects/nobin/${NS}.jsonl"
printf 'w:p1 %s\n' "${NR}" > "${N}/.swarm/state/tab"
printf '2026-10-26T00:00:00Z\tstory\t%s\t-\tok\n' "${NR}" > "${N}/.swarm/events.tsv"
# Its herdr logs each call, lists the builder idle in w:p1 and reads the paste from every pane.
mkdir -p "${ROOT}/nobin-bin"
# shellcheck disable=SC2016 # the stub expands $* and $1 $2
printf '#!/bin/sh\necho "herdr $*" >> "%s"\n[ "$1 $2" != "agent read" ] || exec cat "%s"\n[ "$1 $2" != "agent list" ] || exec echo %s\necho %s\n' \
  "${NL}" "${ROOT}/ps-p1.txt" "'{\"result\":{\"agents\":[{\"name\":\"${NR}\",\"pane_id\":\"w:p1\",\"agent_status\":\"idle\"}]}}'" \
  "'{\"result\":{}}'" > "${ROOT}/nobin-bin/herdr"
chmod +x "${ROOT}/nobin-bin/herdr"
# nobin_pass <binary> — resend_pass's exit and how many panes it read, with SWARMDEV_BIN naming <binary>.
nobin_pass() (
  PROJECT_DIR="${N}"; STATE_DIR="${N}/.swarm/state"; SWARM_HOME="${REPO}"; BOARD="${N}/docs"; AGENT_NAME_MAX=32; CFG_top_rung_rounds=2
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/lifecycle.sh
  source "${REPO}/bin/lib/lifecycle.sh"
  # within, which times each pane read. Not followed: merge.sh's own fails would shadow this test's for shellcheck.
  # shellcheck source=/dev/null
  source "${REPO}/bin/lib/merge.sh"
  # shellcheck source=bin/lib/binary.sh
  source "${REPO}/bin/lib/binary.sh"
  die() { echo "$*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
  conductor_name() { echo conduct-backlog; }
  export SWARMDEV_BIN="$1"
  # shellcheck disable=SC2030 # its own PATH, for this subshell alone
  PATH="${ROOT}/nobin-bin:${PATH}"; : > "${NL}"
  LEAD_AGENTS_OK=1; LEAD_AGENTS="{\"result\":{\"agents\":[{\"name\":\"${NR}\",\"pane_id\":\"w:p1\",\"agent_status\":\"idle\"}]}}"
  local rc=0; resend_pass > /dev/null 2>&1 || rc=$?
  echo "${rc} $(grep -c '^herdr agent read ' "${NL}" || true)"
)
check "resend_pass with SWARMDEV_BIN naming a missing file returns 0 and reads no pane" \
  "$(nobin_pass "${ROOT}/no-such-binary")" "0 0"
: > "${NL}"
# shellcheck disable=SC2031 # nobin_pass sets PATH only in its subshell
(cd "${N}" && env -u SWARM_PROJECT HOME="${ROOT}/home" CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects" PATH="${ROOT}/nobin-bin:${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead \
  bash "${REPO}/bin/swarm.sh" wait --lead 0 > /dev/null 2>&1) || true
check "a wait --lead 0 with the run's binary reads the idle builder's pane once and sends it Enter" \
  "$(grep -c '^herdr agent read w:p1 ' "${NL}" || true)|$(grep -c '^herdr pane send-keys w:p1 Enter$' "${NL}" || true)" "1|1"

[[ ${fails} -eq 0 ]] || { echo "${section}"; echo "${fails} failed"; exit 1; }
echo "all passed"
