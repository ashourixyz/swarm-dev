#!/usr/bin/env bash
# review_start_ahead_test.sh — swarm.sh review-agent <slug> <PR URL> right after a push: gh can still
# report the head before it. The plain start reads the PR's head again, up to 3 more times, only when
# the clean worktree's HEAD descends from gh's head and origin's story/<slug> is at it, and starts once
# gh reports it. Every other worktree not at gh's head, and --next and --recheck, are refused after
# one read, with the text they had. gh's headRefOid reads come from ${ROOT}/heads-<slug>, one line a
# read, the last repeated, each read logged to ${ROOT}/reads-<slug>.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
# No .claude.json here, so require_trusted lets the agent start.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" SWARM_STALL_POLL_MS=200
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/done"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

# herdr: logs every call; panes are w:<n>. agent start records "<name> <pane> <session>" in agents, and
# agent list shows each working.
cat > "${STUB_BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "agent start")  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/') $(echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p')" >> "$H/agents"
                  "$H/sessions" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "pane close")   awk -v p="$3" '$2 != p' "$H/agents" > "$H/agents.new" && mv "$H/agents.new" "$H/agents" ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"working\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
esac
EOF
# sessions: Claude Code's list, one busy entry per agent started.
cat > "${ROOT}/sessions" <<EOF
#!/bin/sh
awk 'BEGIN { printf "[" } { printf "%s{\"sessionId\":\"%s\",\"status\":\"busy\"}", (k++ ? "," : ""), \$3 } END { print "]" }' \
  "${ROOT}/agents" > "${ROOT}/claude.json.new" && mv "${ROOT}/claude.json.new" "${ROOT}/claude.json"
EOF
# gh: the PR is <owner>/<repo>/pull/<n> for story s<n>; its headRefOid reads are heads-<slug>'s lines in
# turn, each "<sha>" or "<sha> <changed file count>". --recheck's read of the PR's base and file count gives main and 1.
cat > "${STUB_BIN}/gh" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${STUB_BIN}/gh" <<'EOF'
case "$*" in
  *"--json baseRefName,changedFiles --jq"*) echo "main 1"; exit 0 ;;
  "api repos/"*" --jq .full_name --hostname github.com") r="$2"; echo "${r#repos/}"; exit 0 ;;
  *"--json headRefOid,changedFiles --jq .headRefOid"*)
    s="$(cat "$H/current")"; echo x >> "$H/reads-$s"; n=$(wc -l < "$H/reads-$s")
    sed -n "${n}p" "$H/heads-$s" | grep . || tail -1 "$H/heads-$s"; exit 0 ;;
esac
echo "gh stub: unexpected call: $*" >&2; exit 1
EOF
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh" "${ROOT}/sessions"; echo '[]' > "${ROOT}/claude.json"; : > "${ROOT}/agents"

# A repo svc with origin a local bare repo, and a project whose board names it.
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
P="$(git -C "${ROOT}/svc" rev-parse HEAD)"
p="${ROOT}/proj"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm" "${p}/.swarm" "${b}/stories"; : > "${p}/.claude/swarm/config"
printf "A PROJECT RULE every agent reads.\n" > "${p}/.claude/swarm/brief.md"
PR=https://github.com/o/svc/pull/1
run() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w SWARM_SLEEP_SCALE=0.01 PATH="${STUB_BIN}:${PATH}" bash "${SWARM}" "$@" 2>&1); }

# story <slug> — a story in review and its worktree on story/<slug> at P, the worktree's path in WT.
story() {
  printf '%s\n' --- "status: review" "kind: code" "epic: e" "repo: svc" --- "" "# $1" "" "**Done when:**" "- $1 holds" > "${b}/stories/$1.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/$1" "${ROOT}/svc-wt/$1" "${P}"
  WT="${ROOT}/svc-wt/$1"; echo "$1" > "${ROOT}/current"
}
# commit <name> — a commit in WT on its HEAD, its sha printed.
commit() { echo "$1" > "${WT}/$1"; "${GIT[@]}" -C "${WT}" add "$1"; "${GIT[@]}" -C "${WT}" commit -qm "$1"; git -C "${WT}" rev-parse HEAD; }
# origin_at <slug> <sha> — origin's story/<slug> is at sha.
origin_at() { "${GIT[@]}" -C "${WT}" push -q -f origin "$2:refs/heads/story/$1"; }
# gh_heads <slug> <sha>... — gh's headRefOid reads for slug, in turn, with none read yet.
gh_heads() { local s="$1"; shift; printf '%s\n' "$@" > "${ROOT}/heads-${s}"; rm -f "${ROOT}/reads-${s}"; }
reads() { wc -l < "${ROOT}/reads-$1" 2>/dev/null | tr -d ' ' || echo 0; }
started() { awk -v n="review-$1" '$1 == n' "${ROOT}/agents" | wc -l | tr -d ' '; }

# --- The race: the worktree's HEAD C is pushed to origin's story/a1, and gh still reports its parent P
# on the first read. The start reads again, gets C and starts the review on it. If AtHead stops reading
# again, the start is refused and this goes red.
story a1; C="$(commit c1)"; origin_at a1 "${C}"; gh_heads a1 "${P}" "${C}"
check "a start whose first read gives the parent of the pushed HEAD reads again, gets the HEAD and starts the review, after exactly two reads" \
  "0|2|1|${C}" "$(set +e; run review-agent a1 "${PR}" >/dev/null; echo "$?")|$(reads a1)|$(started a1)|$(cat "${p}/.swarm/reviews/a1.head" 2>/dev/null)"

# refused <slug> <text> — review-agent <slug>'s exit, whether it printed text, its reads and its starts.
refused() { local o rc=0; o="$(run review-agent "$1" "${PR}")" || rc=$?; echo "${rc}|$(has "$2" "${o}")|$(reads "$1")|$(started "$1")"; }

# --- An unpushed HEAD: origin's story/a2 is still at gh's head.
story a2; C="$(commit c2)"; origin_at a2 "${P}"; gh_heads a2 "${P}" "${C}"
check "a HEAD origin does not hold is refused after one read, as before" "1|yes|1|0" \
  "$(refused a2 "review-agent: a2's worktree is at ${C}, not the PR's head ${P}; nothing was started: wait for its builder, then start the review again")"

# --- Behind gh's head by a plain commit, with origin at the worktree's HEAD and gh reporting it on a
# second read. If AtHead stops checking the HEAD descends from gh's head, this starts and goes red.
story a3; C="$(commit c3)"; "${GIT[@]}" -C "${WT}" reset -q --hard "${P}"; origin_at a3 "${P}"; gh_heads a3 "${C}" "${P}"
check "a HEAD behind gh's head by a plain commit is refused after one read, though origin holds it" "1|yes|1|0" \
  "$(refused a3 "review-agent: a3's worktree is at ${P}, not the PR's head ${C}; nothing was started")"

# --- Diverged from gh's head: D and C are both on P.
story a4; C="$(commit c4)"; "${GIT[@]}" -C "${WT}" reset -q --hard "${P}"; D="$(commit d4)"; origin_at a4 "${D}"; gh_heads a4 "${C}" "${D}"
check "a HEAD diverged from gh's head is refused after one read, though origin holds it" "1|yes|1|0" \
  "$(refused a4 "review-agent: a4's worktree is at ${D}, not the PR's head ${C}; nothing was started")"

# --- gh never catches up: one read and the three more.
story a5; C="$(commit c5)"; origin_at a5 "${C}"; gh_heads a5 "${P}"
check "a start gh never catches up with is refused after exactly 4 reads, with the refusal's text" "1|yes|4|0" \
  "$(refused a5 "review-agent: a5's worktree is at ${C}, not the PR's head ${P}; nothing was started: wait for its builder, then start the review again")"

# --- Dirty, in the race.
story a6; C="$(commit c6)"; origin_at a6 "${C}"; gh_heads a6 "${P}" "${C}"; echo wip > "${WT}/wip.txt"
check "a dirty worktree in the race is refused after one read, naming its uncommitted changes" "1|yes|1|0" \
  "$(refused a6 "review-agent: a6's worktree is at ${C}, not the PR's head ${P}, and has uncommitted changes, so it was not fast-forwarded")"

# --- gh's first head is GitHub's merge of the base (events.tsv's base-merged), in the race.
story a7; C="$(commit c7)"; origin_at a7 "${C}"; gh_heads a7 "${P}" "${C}"
printf '2026-12-21T00:00:00Z\tmerge\ta7\t-\tbase-merged %s\n' "${P}" >> "${p}/.swarm/events.tsv"
check "a base-merged head in the race is refused after one read, as before" "1|yes|1|0" \
  "$(refused a7 "review-agent: a7's worktree is at ${C}, not the PR's head ${P}, which is GitHub's merge of the base into the PR (events.tsv's base-merged ${P})")"

# --- --next and --recheck in the race keep their one read. review-a8 started on C1, its findings went
# to the builder, who pushed C2; gh still reports C1. If the catch-up runs for every mode, --next reads
# again and goes on, and this goes red.
story a8; C1="$(commit c8)"; origin_at a8 "${C1}"; gh_heads a8 "${C1}"
run review-agent a8 "${PR}" >/dev/null
printf '2026-12-21T00:00:00Z\ttell:findings\ta8\t-\tok\n' >> "${p}/.swarm/events.tsv"
A8P="$(awk '$1 == "review-a8" { print $2 }' "${ROOT}/agents")"
C2="$(commit c8b)"; origin_at a8 "${C2}"; gh_heads a8 "${C1}" "${C2}"
check "--next in the race is refused after one read" "1|yes|1" \
  "$(set +e; o="$(HERDR_PANE_ID="${A8P}" run review-agent --next a8 "${PR}")"; echo "$?|$(has "review-agent --next: a8's worktree is at ${C2}, not the PR's head ${C1}; no round was started" "${o}")")|$(reads a8)"
gh_heads a8 "${C1}" "${C2}"
check "--recheck in the race is refused after one read" "1|yes|1" \
  "$(set +e; o="$(HERDR_PANE_ID="${A8P}" run review-agent --recheck a8 "${PR}" "${C1}" c8b:1)"; echo "$?|$(has "review-agent --recheck: a8's worktree is at ${C2}, not the PR's head ${C1}; nothing was written" "${o}")")|$(reads a8)"

# --- A clean worktree behind gh's head by merges alone is still fast-forwarded after one read.
story a9; TREE="$(git -C "${WT}" rev-parse "HEAD^{tree}")"
X="$("${GIT[@]}" -C "${WT}" commit-tree "${TREE}" -p "${P}" -m "on main since")"
M="$("${GIT[@]}" -C "${WT}" commit-tree "${TREE}" -p "${P}" -p "${X}" -m "Merge branch main into story/a9")"
origin_at a9 "${M}"; gh_heads a9 "${M}"
check "a clean worktree behind gh's head by merges alone is fast-forwarded after one read and the review starts" "0|yes|1|1|${M}" \
  "$(set +e; o="$(run review-agent a9 "${PR}")"; echo "$?|$(has "review-agent: fast-forwarded ${WT} from ${P} to the PR's head ${M}, which adds only merges to it" "${o}")")|$(reads a9)|$(started a9)|$(git -C "${WT}" rev-parse HEAD)"

# --- A PR in another repo than the worktree's GitHub origin is refused before any head read is repeated.
story a10; C="$(commit c10)"; origin_at a10 "${C}"; gh_heads a10 "${P}" "${C}"
git -C "${ROOT}/svc" remote set-url origin https://github.com/o/svc.git
check "a PR in another repo, in the race, is refused as such after one read" "1|yes|1|0" \
  "$(set +e; o="$(run review-agent a10 https://github.com/o/tmpl/pull/7)"; echo "$?|$(has "review-agent: https://github.com/o/tmpl/pull/7 is in o/tmpl, not in o/svc, the repo of a10's worktree" "${o}")")|$(reads a10)|$(started a10)"
git -C "${ROOT}/svc" remote set-url origin "${ROOT}/svc.git"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
