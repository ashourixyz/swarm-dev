# shellcheck shell=bash
# diff_fixtures_review.sh — tests/diff_run.sh's fixtures for swarm.sh review (cmd/swarm/review.go:
# internal/review's Mark and Heads with its twin rule, the thread gate, the note and the held record).
# Each runs a script of review calls, in turn, on one project: tests/merge_fixture.sh's (through
# diff_fixtures_ci_gate.sh's diff_ci_gate_project), with its gh, herdr and claude stubs, and conductor
# conduct-e of epic e running in pane w:c, its inbox woken just now, so a note starts no wake and
# prompts no one. Every background call goes in one step (FX_STEPS=one), as the calls run one review at
# a time. Before each call the script prints `== <case>` and after it
# `exit=<status>`, so stdout, stderr, the board's state, events.tsv and the conductor's inbox are
# compared case by case:
#   fx_review         without --head: a story under merge = human, noted to its conductor, and one the
#                     conductor reviews itself (SWARM_AGENT), not noted; under merge = agent a story that
#                     costs money, noted, and one that does not; an epic; a story held for open parents,
#                     one of which costs money; and a URL that is no PR
#   fx_review_held    a --head review held for an open parent, its .swarm/review-held record printed,
#                     then passed once the parent is done, which removes it
#   fx_review_head    --head on a real origin (o/r.git, the clone ${ROOT}/r): the reviewed head; a head
#                     that adds a clean merge of the base and is green (accepted:, base-accepted); one
#                     whose merge leaves the PR's own diff as it was (carried); a clean merge that is red;
#                     a head with a commit of its own (moved); a short sha; a second open PR on the
#                     story's branch; the PR named under its repo's former owner; a review bot's open
#                     thread; and threads that cannot be read
#   fx_review_decline a --head pass of a findings round whose builder pushed nothing: decline-only
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# review_fx_project <merge> — diff_ci_gate_project with merge = <merge>, epic e active, no story s, the
# tree's binary built here (so the command spends no time on the build), and ${ROOT}/run.sh started:
# its step function and the project's paths. A fixture appends its steps, and the command runs it.
review_fx_project() {
  diff_ci_gate_project
  printf '%s\n' "merge = $1" > "${P}/.claude/swarm/config"
  rm -f "${P}/docs/stories/s.md"
  mkdir -p "${P}/docs/epics"
  printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
  diff_ci_gate_bin > /dev/null 2>&1 || true
  mkdir -p "${P}/.swarm/inbox"
  date +%s > "${P}/.swarm/inbox/conduct-e.woke"; echo "$(date +%s).1" > "${P}/.swarm/inbox/conduct-e.later"
  FX_ENV+=(SWARM_NOTE_WAKE_SECS=3600); FX_STEPS=one
  printf '#!/usr/bin/env bash\nSW=%q; P=%q; FX=%q\n' "${TREE}/bin/swarm.sh" "${P}" "${FX}" > "${ROOT}/run.sh"
  cat >> "${ROOT}/run.sh" <<'RUN'
# step <case> [NAME=value...] <review args...> — one swarm.sh review call, its stderr on stdout,
# between its case line and its exit line.
step() {
  local rc=0 envs=(); echo "== $1"; shift
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  env ${envs[@]+"${envs[@]}"} bash "${SW}" review "$@" 2>&1 || rc=$?
  echo "exit=${rc}"
}
RUN
  FX_CMD=(bash "${ROOT}/run.sh")
}

# fx_review: no --head. The note cases name the conductor's inbox in FX_CALLS through herdr's list.
fx_review() {
  review_fx_project human
  item h "status: ready" "kind: code" "epic: e"
  item own "status: ready" "kind: code" "epic: e"
  item m "status: ready" "kind: code" "epic: e" "costs: money"
  item plain "status: ready" "kind: code" "epic: e"
  item p1 "status: ready" "kind: code" "epic: e"
  item p2 "status: ready" "kind: code" "epic: e" "costs: money"
  item k "status: ready" "kind: code" "epic: e" "depends_on: [p1, p2]"
  cat >> "${ROOT}/run.sh" <<'RUN'
U=https://github.com/o/r/pull
step "merge = human: noted to conduct-e" h "${U}/7"
step "merge = human, reviewed by conduct-e itself: no note" SWARM_AGENT=conduct-e own "${U}/7"
printf 'merge = agent\n' > "${P}/.claude/swarm/config"
step "merge = agent, costs money: noted" m "${U}/7"
step "merge = agent, no cost: no note" plain "${U}/7"
step "an epic: no note" e "${U}/9"
step "held for open parents, one of which costs money" k "${U}/7"
step "a URL that is no PR" plain https://github.com/o/r/issues/7
RUN
  FX_CALLS=("herdr agent list")
}

# fx_review_held: under merge = agent, story hh, which costs nothing, waits on p3: a --head review is
# held and writes .swarm/review-held/hh, printed; with p3 done, the next --head review passes and
# removes it. No note goes out, so every call is gh's.
fx_review_held() {
  review_fx_project agent
  item p3 "status: ready" "kind: code" "epic: e"
  item hh "status: ready" "kind: code" "epic: e" "depends_on: [p3]"
  cat >> "${ROOT}/run.sh" <<'RUN'
U=https://github.com/o/r/pull
step "--head held for an open parent" hh --head "$(cat "${FX}/head")" "${U}/7"
echo "record:"; cat "${P}/.swarm/review-held/hh" 2>&1 || true
sed 's/^status: ready$/status: done/' "${P}/docs/stories/p3.md" > "${P}/docs/stories/p3.new" && mv "${P}/docs/stories/p3.new" "${P}/docs/stories/p3.md"
step "--head again, its parent done: a pass, the record removed" hh --head "$(cat "${FX}/head")" "${U}/7"
ls "${P}/.swarm/review-held" 2>&1 || true
RUN
  FX_CALLS=("gh pr view")
}

# review_fx_git <args>... — diff_ci_gate_git in the project.
review_fx_git() { diff_ci_gate_git -C "${P}" "$@"; }
# review_fx_commit <file> <line> <message> — <file> holds <line>, committed; prints the commit.
review_fx_commit() {
  mkdir -p "$(dirname "${P}/$1")"; echo "$2" > "${P}/$1"
  review_fx_git add -A; review_fx_git commit -q -m "$3"; review_fx_git rev-parse HEAD
}

# fx_review_head: the project's repo is o/r, its origin the bare ${ROOT}/o/r.git and its clone
# ${ROOT}/r (a link to the project). The reviewed head R adds d1/new to main's first commit. main then
# adds b.txt (B1), and N and NR are two clean merges of B1 into R, N green and NR red; then main moves
# d1 to d2 (B2), and C is git's conflicted merge of B2 into R resolved with d1/new kept where the PR put
# it, so the PR's own diff is the same (carried); O is R plus a commit of its own. Every head but NR has
# one green check run. Origin holds each head under a ref of its own, so each is there to fetch.
fx_review_head() {
  local b0 r b1 n nr b2 c o
  review_fx_project agent
  git init -q --bare "${ROOT}/o/r.git"; git -C "${P}" remote set-url origin "${ROOT}/o/r.git"; ln -s proj "${ROOT}/r"
  printf '%s\n' docs/ .claude/ .swarm/ > "${P}/.git/info/exclude"
  review_fx_commit d1/a a base > /dev/null; b0="$(review_fx_git rev-parse HEAD)"
  review_fx_git checkout -q -b story/s
  r="$(review_fx_commit d1/new n story)"
  review_fx_git checkout -q -b base "${b0}"
  b1="$(review_fx_commit b.txt b main)"
  review_fx_git checkout -q story/s
  review_fx_git merge -q --no-ff -m "Merge main" "${b1}"; n="$(review_fx_git rev-parse HEAD)"
  review_fx_git checkout -q --detach "${r}"
  review_fx_git merge -q --no-ff -m "Merge main again" "${b1}"; nr="$(review_fx_git rev-parse HEAD)"
  review_fx_git checkout -q base
  review_fx_git mv d1 d2; review_fx_git commit -q -m "d1 to d2"; b2="$(review_fx_git rev-parse HEAD)"
  review_fx_git checkout -q --detach "${r}"
  review_fx_git merge -q --no-ff --no-commit "${b2}" > /dev/null 2>&1 || true
  mkdir -p "${P}/d1"; echo n > "${P}/d1/new"; rm -f "${P}/d2/new"
  review_fx_git add -A; review_fx_git commit -q -m "Merge main, d1/new kept"; c="$(review_fx_git rev-parse HEAD)"
  review_fx_git checkout -q --detach "${r}"
  o="$(review_fx_commit own.txt o "own change")"
  review_fx_git checkout -q story/s
  git -C "${P}" push -q origin "${b2}:refs/heads/main" "${n}:refs/pull/7/head" "${nr}:refs/pull/70/head" \
    "${c}:refs/pull/71/head" "${o}:refs/pull/72/head"
  printf 'OR=%q\n' "${ROOT}/o/r.git" >> "${ROOT}/run.sh"
  diff_ci_gate_head "${r}"; diff_ci_gate_head "${n}"; diff_ci_gate_head "${c}"; diff_ci_gate_head "${o}"
  diff_ci_gate_head "${nr}"; checks "${FX}/${nr}.checks" "$(run test completed failure)"
  local slug
  for slug in at accepted carried red moved short two owner thread unread; do item "${slug}" "status: ready" "kind: code" "epic: e"; done
  printf '[{"url":"%s"},{"url":"https://github.com/o/r/pull/8"}]\n' "${URL}" > "${FX}/prlist.two"
  printf '[{"url":"%s"}]\n' "${URL}" > "${FX}/prlist.owner"
  printf 'R=%s; N=%s; NR=%s; C=%s; O=%s\n' "${r}" "${n}" "${nr}" "${c}" "${o}" >> "${ROOT}/run.sh"
  cat >> "${ROOT}/run.sh" <<'RUN'
U=https://github.com/o/r/pull
# at <sha> — the PR's head is <sha>: gh reads it, and origin's refs/pull/7/head, which
# base_merges_only fetches, holds it.
at() { echo "$1" > "${FX}/head"; git --git-dir="${OR}" update-ref refs/pull/7/head "$1"; }
at "${R}"; step "the reviewed head" at --head "${R}" "${U}/7"
at "${N}"; step "a clean merge of the base, green: accepted" accepted --head "${R}" "${U}/7"
at "${C}"; step "a merge that leaves the PR's own diff: carried" carried --head "${R}" "${U}/7"
at "${NR}"; step "a clean merge of the base, red" red --head "${R}" "${U}/7"
at "${O}"; step "a commit of the PR's own: moved" moved --head "${R}" "${U}/7"
at "${R}"; step "a short sha" short --head "${R:0:7}" "${U}/7"
step "a second open PR on the story's branch" two --head "${R}" "${U}/7"
step "the PR under its repo's former owner" owner --head "${R}" https://github.com/old/r/pull/7
printf '%s' '{"id":"T1","isResolved":false,"path":"a.go","line":12,"originalLine":12,"comments":{"nodes":[{"body":"_Potential issue_","author":{"__typename":"Bot","login":"coderabbitai"}}]}}' > "${FX}/threads"
step "a review bot's open thread" thread --head "${R}" "${U}/7"
rm -f "${FX}/threads"; : > "${FX}/threads.fail"
step "the threads cannot be read" unread --head "${R}" "${U}/7"
rm -f "${FX}/threads.fail"
RUN
  FX_CALLS=("gh pr view" "gh pr list" "gh repo view")
}

# fx_review_decline: story d's build started, its review agent started, and a findings tell went out
# on H1, which is still the head (.swarm/reviews/d.head and the round's findings), so review --head H1
# ends a decline-only round.
fx_review_decline() {
  review_fx_project agent
  item d "status: ready" "kind: code" "epic: e"
  mkdir -p "${P}/.swarm/reviews"
  echo "${H1}" > "${P}/.swarm/reviews/d.head"
  printf '%s\n' "head: ${H1}" "" "## Findings" "" "a.go:1 misstates it" > "${P}/.swarm/reviews/d.round.md"
  printf '2026-12-01T10:00:00Z\t%s\td\tw:p1\tok\n' story review-agent tell:findings > "${P}/.swarm/events.tsv"
  cat >> "${ROOT}/run.sh" <<'RUN'
step "a decline-only round" d --head "$(cat "${FX}/head")" https://github.com/o/r/pull/7
RUN
  FX_CALLS=("gh pr view")
}
