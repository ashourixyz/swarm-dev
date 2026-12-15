#!/usr/bin/env bash
# stacked_test.sh — stacked builds: unblock readies a story whose open parents all have open PRs,
# story starts it on their branches (or refuses and blocks it again), story --strict leaves its own
# parents out of the overlap check, review holds it while a parent is on the board (and merge then
# refuses it), and the conductor briefs say so. The repo is a local bare remote; herdr, gh and claude
# are stubs on PATH. gh pr list answers from ${ROOT}/open/<branch>, one URL, reads a merged PR from
# ${ROOT}/merged/<branch>, or fails with ${ROOT}/ghfail. Parents that conflict leave one out. A parent
# whose design moved to a newer PR on another branch gives its child that branch.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
# No trust file here, so require_trusted lets the fixture agents start whatever ~/.claude.json says.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
# The user's settings allow swarm.sh merge, so a conductor may start under merge = agent (merge_rule_stop).
mkdir -p "${CLAUDE_CONFIG_DIR}"; echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${CLAUDE_CONFIG_DIR}/settings.json"
# swarm.sh's own merges commit too: a known identity, and none of the user's settings (signing).
printf '[user]\n\tname = t\n\temail = t@t\n[init]\n\tdefaultBranch = main\n' > "${ROOT}/gitconfig"
export GIT_CONFIG_GLOBAL="${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
export PATH="${STUB_BIN}:${PATH}"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
hasnt() { if grep -qF -- "$1" <<< "$2"; then echo "has '$1'"; else echo no; fi; }
item() { # <board> <path> <front-matter line>... — a fresh item: its file, and no state file
  local path="$1/$2" title; rm -f "$(dirname "$1")/.swarm/board-state/${2%.md}"; shift 2
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

# herdr: logs every call; each new pane is w:<n>, each tab t<n>; agent start and list track agents.
mkdir -p "${ROOT}/bin" "${ROOT}/open"
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       next; echo "t$n $(echo "$*" | sed 's/.*--label \([^ ]*\).*/\1/')" >> "$H/tabs"
                      echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")         awk 'BEGIN { printf "{\"result\":{\"tabs\":[" }
                           { printf "%s{\"tab_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/tabs" 2>/dev/null || echo '{"result":{"tabs":[]}}' ;;
  "agent prompt")     echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent start")      echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent list")       awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                           { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  "pane close"|"tab close") p=$3; [ "$1" = tab ] && p="w:${3#t}"
                      [ -e "$H/agents" ] && awk -v p="$p" '$2 != p' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents" ;;
esac
EOF
# gh: logs every call. pr list reads ${ROOT}/open/<head, / as ->, the open PR's URL: with --jq it
# prints the URL (or nothing), as gh's jq would; without, the JSON list close reads. For merge, every
# PR is open with one green check and any merge method, so only the board stops it before gh pr merge,
# which fails.
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "$*" >> "$H/gh.log"
[ ! -e "$H/ghfail" ] || exit 1
case "$1 $2" in
  "pr list") jq=""; while [ $# -gt 0 ]; do [ "$1" = --head ] && h="$2"; [ "$1" = --jq ] && jq=1; shift; done
             f="$H/open/$(echo "$h" | tr / -)"
             if [ -n "$jq" ]; then [ ! -e "$f" ] || cat "$f"
             elif [ -e "$f" ]; then echo "[{\"number\":1,\"state\":\"OPEN\",\"url\":\"$(cat "$f")\",\"autoMergeRequest\":null}]"
             elif [ -e "$H/merged/${f##*/}" ]; then echo '[{"number":2,"state":"MERGED"}]'
             else echo '[]'; fi ;;
  # pr view <url>: ${ROOT}/view-<n> for the PR whose URL ends in /<n>, or a failure with ${ROOT}/viewfail-<n>.
  "pr view") n="${3##*/}"; [ ! -e "$H/viewfail-$n" ] || { echo "gh: Could not resolve to a PullRequest" >&2; exit 1; }
             if [ -e "$H/view-$n" ]; then cat "$H/view-$n"
             else echo '{"state":"OPEN","headRefOid":"1111111111111111111111111111111111111111","baseRefName":"main","changedFiles":1}'; fi ;;
  "repo view") echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' ;;
  "pr merge") exit 1 ;;
  api*) case "$*" in
          *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"t","status":"completed","conclusion":"success"}]}' ;;
          *status*) echo '{"total_count":0,"statuses":[]}' ;;
          # No merge ref (a 422) and no .github/workflows at the head (a 404): ci_gate head waits on no pull_request workflow.
          */commits/refs/pull/*) echo "gh: No commit found (HTTP 422)" >&2; exit 1 ;;
          *"contents/.github/workflows?ref="*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
        esac ;;
esac
EOF
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"

# The repo svc: main with f.txt, and a bare origin. The project is not a git repo; its stories name svc.
git init -q --bare "${ROOT}/svc.git"
git clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
echo base > "${ROOT}/svc/f.txt"; git -C "${ROOT}/svc" add f.txt; git -C "${ROOT}/svc" commit -q -m init; git -C "${ROOT}/svc" push -q origin main
git init -q "${ROOT}/other"   # another repo in repos_dir
p="${ROOT}/proj"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm"; : > "${p}/.claude/swarm/config"
run() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
outside() { (cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
URL=https://github.com/o/svc/pull
# parent <slug> <file> <text> [open] — story/<slug> pushed with one commit writing <text> to <file>;
# with open, an open PR on it (${URL}/<slug>).
parent() {
  git -C "${ROOT}/svc" checkout -q -b "story/$1" main
  echo "$3" > "${ROOT}/svc/$2"; git -C "${ROOT}/svc" add "$2"; git -C "${ROOT}/svc" commit -q -m "$1"
  git -C "${ROOT}/svc" push -q origin "story/$1"; git -C "${ROOT}/svc" checkout -q main
  [[ -z "${4:-}" ]] || echo "${URL}/$1" > "${ROOT}/open/story-$1"
}
head_of() { git -C "${ROOT}/svc" rev-parse "story/$1"; }
# fm <slug> <key> — <key> as swarm.sh reads it: the value the story's board-state file holds for it
# (an empty one clears it), unless that file has no line for it or its <key>@base: is no longer the
# story file's value; else the story file's front matter. swarm.sh writes status, prs, held_by and
# attempts to that file, never to the story file, so a read of the front matter alone would miss them.
fm() {
  local state="${p}/.swarm/board-state/stories/$1"
  [[ -f "${state}" ]] || state=/dev/null
  awk -v k="$2" 'function val(l, n) { l = substr(l, n + 1); sub(/^ +/, "", l); return l }
    FILENAME == ARGV[1] { if (!h && index($0, k ":") == 1) { v = val($0, length(k) + 1); h = 1 }
      if (!hb && index($0, k "@base:") == 1) { base = val($0, length(k) + 6); hb = 1 }
      next }
    /^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { t = val($0, length(k) + 1); exit }
    END { print ((h && !(hb && t != base)) ? v : t) }' "${state}" "${b}/stories/$1.md" 2>/dev/null || true
}
st() { fm "$1" status; }
# held_ready <brief> — the held-child rule, as has prints its parts: the ready line, never story, the
# Stacked line for the same child as the one instruction (at most one builder), and the backlog
# brief's started-story rule deferring to it; a could-not-check line as no answer, and a not stacked
# line listed for the lead.
HELD_READY="yes|yes|yes|yes|yes|yes"
held_ready() {
  # shellcheck disable=SC2016 # the backticks are the brief's
  printf '%s|%s|%s|%s|%s|%s' "$(has 'When `swarm.sh unblock` prints `ready: <slug> (held: merge origin/<base>, review again)`' "$1")" \
    "$(has 'its build is kept: never run `swarm.sh story` for it' "$1")" \
    "$(has 'the Stacked line `<slug>: merge origin/<base> (<parents> merged)` that `swarm.sh status` prints for it: the same instruction, so act on that line alone, as the Stacked rule above says, and start at most one builder for it' "$1")" \
    "$(has 'A held child unblock readied (`(held: ...)`, with `held_by:` in its front matter) is the exception: follow the rule for `(held: ...)` below instead.' "$1")" \
    "$(has 'A `<slug>: could not check ...` line in its place means nothing is known: read status again after your next wait. Only with no Stacked line for it at all does its branch have the base already.' "$1")" \
    "$(has 'A `not stacked: <slug>` line names a story whose old build is in the way: list it in your report for the lead.' "$1")"
}
exists() { if [[ -e "$1" ]]; then echo yes; else echo no; fi; }
branch() { if git -C "${ROOT}/svc" show-ref -q --verify "refs/heads/story/$1"; then echo yes; else echo no; fi; }

# --- Start: one parent with an open PR.
item "${b}" stories/p.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/child.md "status: blocked" "kind: code" "repo: svc" "depends_on: [p]" "touches: [bin/y.sh:g]"
parent p p.txt p open
check "unblock readies a child whose one parent has an open PR, stacked on it" "ready: child (stacked on p)|ready" \
  "$(run unblock)|$(st child)"
run story child >/dev/null || true   # a start that fails shows as the FAIL, not an abort
check "story makes a worktree whose HEAD is origin/story/p's head" "$(head_of p)" \
  "$(git -C "${ROOT}/svc-wt/child" rev-parse HEAD 2>&1)"
check "events.tsv gains stacked child, ok (on p)" "ok (on p)" \
  "$(awk -F'\t' '$2 == "stacked" && $3 == "child" { print $5 }' "${p}/.swarm/events.tsv" | no_version)"
brief="$(cat "${p}/.swarm/briefs/child.md" 2>&1 || true)"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the child's brief says to open the PR against the base, with Merge after and the parent's PR URL" "yes" \
  "$(has 'Open your PR against `main` all the same, with `Merge after '"${URL}/p"'` in its body.' "${brief}")"

# --- Two parents: the worktree holds both heads; conflicting parents leave nothing behind.
item "${b}" stories/q.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/two.md "status: blocked" "kind: code" "repo: svc" "depends_on: [p, q]"
parent q q.txt q open
check "unblock readies a child of two parents with open PRs" "ready: two (stacked on p q)" "$(run unblock)"
run story two >/dev/null || true
check "the worktree contains both parents' heads" "yes|yes" \
  "$(git -C "${ROOT}/svc-wt/two" merge-base --is-ancestor "$(head_of p)" HEAD && echo yes || echo no)|$(
  git -C "${ROOT}/svc-wt/two" merge-base --is-ancestor "$(head_of q)" HEAD && echo yes || echo no)"
rc=0; out="$(run story two)" || rc=$?
check "story refuses a story whose build exists, saying so, and starts no second builder" "fail|yes|1" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "two has a build already" "${out}")|$(grep -c '^agent start two ' "${ROOT}/herdr.log")"
# Why: an org that requires every commit and merge GPG-signed sets sign_commits = true.
# Boards outside swarm-dev and infrafactory set this key, so checking those two configs is not
# enough to remove it.
# sign_commits = true: the merge of the second parent passes -S. git signs with a throwaway SSH key
# here and commit.gpgsign is unset, so only -S can sign it; two's merge above, made with it off, is not signed.
ssh-keygen -q -t ed25519 -N '' -C stacked-test -f "${ROOT}/signkey"
merge_signed() { git -C "${ROOT}/svc-wt/$1" cat-file commit HEAD | grep '^gpgsig ' > /dev/null && echo signed || echo unsigned; }
item "${b}" stories/two-signed.md "status: blocked" "kind: code" "repo: svc" "depends_on: [p, q]"
run unblock >/dev/null || true
printf '%s\n' "sign_commits = true" > "${p}/.claude/swarm/config"
GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=gpg.format GIT_CONFIG_VALUE_0=ssh GIT_CONFIG_KEY_1=user.signingkey \
  GIT_CONFIG_VALUE_1="${ROOT}/signkey" run story two-signed >/dev/null || true
: > "${p}/.claude/swarm/config"
check "a stacked start merges its second parent with -S only with sign_commits = true" "merge|signed|merge|unsigned" \
  "$(git -C "${ROOT}/svc-wt/two-signed" rev-parse -q --verify HEAD^2 >/dev/null && echo merge || echo "no merge")|$(merge_signed two-signed)|$(
  git -C "${ROOT}/svc-wt/two" rev-parse -q --verify HEAD^2 >/dev/null && echo merge || echo "no merge")|$(merge_signed two)"
# --- Conflicting parents: a parent whose branch conflicts with one merged in is left out, and the
# worktree stays on the parents merged so far. r1 and r2 both write f.txt.
for s in r3 r1 r2; do item "${b}" "stories/${s}.md" "status: ready" "kind: code" "repo: svc"; done
item "${b}" stories/pair.md "status: blocked" "kind: code" "repo: svc" "depends_on: [r1, r2]"
item "${b}" stories/clash.md "status: blocked" "kind: code" "repo: svc" "depends_on: [r3, r1, r2]"
parent r3 r3.txt three open; parent r1 f.txt one open; parent r2 f.txt two open
run unblock >/dev/null || true
stacked_of() { awk -F'\t' -v c="$1" '$2 == "stacked" && $3 == c { print $5 }' "${p}/.swarm/events.tsv" | no_version; }
in_wt() { git -C "${ROOT}/svc-wt/$1" merge-base --is-ancestor "$(head_of "$2")" HEAD && echo yes || echo no; }
# clean_wt <child> — the left-out merge was aborted: no MERGE_HEAD, and status (unmerged entries included) is empty.
clean_wt() {
  if git -C "${ROOT}/svc-wt/$1" rev-parse -q --verify MERGE_HEAD >/dev/null; then echo "MERGE_HEAD"; return; fi
  echo "status '$(git -C "${ROOT}/svc-wt/$1" status --porcelain 2>&1)'"
}
# shellcheck disable=SC2016 # the backticks are the brief's
LEFT_R2='r2 is left out, as its branch conflicts with r1 in f.txt: its code is not in yours. It reaches your branch through `main` once its PR merges, when `swarm.sh status` says to merge `origin/main` in.'
# An earlier build's record named r2: the new start must drop it, as r2 is left out this time.
mkdir -p "${p}/.swarm/stack" && echo story/r2 > "${p}/.swarm/stack/pair"
rc=0; out="$(run story pair)" || rc=$?
brief="$(cat "${p}/.swarm/briefs/pair.md" 2>&1 || true)"
# shellcheck disable=SC2016 # the backticks are the brief's
check "two parents that conflict in f.txt: story exits 0, the worktree sits on the first parent's branch, clean with no merge in progress, and the stacked event and the brief name the one left out" \
  "0|$(head_of r1)|status ''|ok (on r1; left r2: conflicts with r1 in f.txt)|yes|yes|yes" \
  "${rc}|$(git -C "${ROOT}/svc-wt/pair" rev-parse HEAD 2>&1)|$(clean_wt pair)|$(stacked_of pair)|$(has "${LEFT_R2}" "${brief}")|$(
  has 'your branch starts on the branches of r1, whose PRs are still open.' "${brief}")|$(
  has 'with `Merge after '"${URL}/r1 ${URL}/r2"'` in its body.' "${brief}")"
rc=0; out="$(run story clash)" || rc=$?
check "three parents, only the third conflicting: the second is merged in and the third left out, the worktree clean with no merge in progress" \
  "0|yes|yes|no|status ''|ok (on r3 r1; left r2: conflicts with r1 in f.txt)|yes" \
  "${rc}|$(in_wt clash r3)|$(in_wt clash r1)|$(in_wt clash r2)|$(clean_wt clash)|$(stacked_of clash)|$(has "${LEFT_R2}" "$(cat "${p}/.swarm/briefs/clash.md" 2>&1 || true)")"
# If a stacked start stops recording its parents for the guard, or records one it left out, the guard
# refuses the Stacked line's merge or lets the conflicting one through, and this goes red.
check "the stacked starts record each parent merged in, and not r2, in .swarm/stack/<slug>, an earlier build's line dropped" "story/p|story/r3 story/r1|story/r1" \
  "$(cat "${p}/.swarm/stack/child" 2>&1)|$(paste -sd ' ' - < "${p}/.swarm/stack/clash" 2>&1)|$(cat "${p}/.swarm/stack/pair" 2>&1)"
# parents_of <child> — swarm.sh _stacked-parents with no mode (every parent, merged in then left out,
# as a handover's Merge after names them) over this project's events.tsv: the entry stacked_parents
# runs, so no bin/lib file is sourced here. The merged-in and left-out answers are read from status's
# Stacked lines below.
parents_of() { (cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV bash "${SWARM}" _stacked-parents "$1" 2>/dev/null); }
# status's Stacked lines for pair and clash (stacked_status_test.sh reads the section the same way).
# A long report deadline: on a loaded machine a gh read past the 30-second default reads as could not check.
stacked_for() { (export SWARM_REPORT_SECONDS=300; run status || true) | awk '/^Stacked$/ { s = 1; next } s && /^  / { sub(/^  /, ""); print; next } { s = 0 }' \
  | grep -E '^(pair|clash): ' | sed 's/ (no builder)$//' || true; }
check "while the left-out r2's PR is open, status prints no Stacked line to merge it" "" "$(stacked_for)"
git -C "${ROOT}/svc" checkout -q story/r1; echo r1b > "${ROOT}/svc/r1b.txt"; git -C "${ROOT}/svc" add r1b.txt
git -C "${ROOT}/svc" commit -q -m r1b; git -C "${ROOT}/svc" push -q origin story/r1; git -C "${ROOT}/svc" checkout -q main
check "stacked_parents reads the stacked event with a left-out parent: r1 moved, so status says to merge it, and nothing for r2" \
  "pair: merge origin/story/r1"$'\n'"clash: merge origin/story/r1" "$(stacked_for | sort -r)"
# move <parent> — one more commit on story/<parent>, pushed: its head is in no child's branch.
move() {
  git -C "${ROOT}/svc" checkout -q "story/$1"; echo "$1b" > "${ROOT}/svc/$1b.txt"; git -C "${ROOT}/svc" add "$1b.txt"
  git -C "${ROOT}/svc" commit -q -m "$1b"; git -C "${ROOT}/svc" push -q origin "story/$1"; git -C "${ROOT}/svc" checkout -q main
}
# Every parent has moved now, r2's PR still open: a parent merged in gets its Stacked line, a left-out one none.
move r3; move r2
moved="$(stacked_for)"
# r2's PR squash-merges: the stub reads it MERGED, and main gains its change.
rm "${ROOT}/open/story-r2"; mkdir -p "${ROOT}/merged"; : > "${ROOT}/merged/story-r2"
echo two > "${ROOT}/svc/f.txt"; git -C "${ROOT}/svc" commit -q -am "r2 (#2)"; git -C "${ROOT}/svc" push -q origin main
merged="$(stacked_for)"
check "once r2 merges, status says to merge origin/main in for it" \
  "pair: merge origin/story/r1"$'\n'"pair: merge origin/main (r2 merged)"$'\n'"clash: merge origin/story/r3"$'\n'"clash: merge origin/story/r1"$'\n'"clash: merge origin/main (r2 merged)" \
  "$(sort -r <<< "${merged}")"
# on_of <child> — the parents status's Stacked lines said to merge once every parent moved: those merged
# in. left_of <child> — the parents its base line named once r2 merged: those left out, whose code
# reaches the child only through the base (r1 and r3 have not merged). If stacked_parents' on mode also
# returns the left-out parents, status checks r2 twice, and its base line says (r2, r2 merged).
on_of() { sed -n "s|^$1: merge origin/story/||p" <<< "${moved}" | paste -sd ' ' -; }
left_of() { sed -n "s|^$1: merge origin/main (\(.*\) merged)\$|\1|p" <<< "${merged}" | sed 's/, / /g'; }
check "stacked_parents reads the stacked event with a left-out parent: every parent (a handover's Merge after), those merged in, and those left out" \
  "r1 r2|r1|r2|r3 r1 r2|r3 r1|r2" \
  "$(parents_of pair)|$(on_of pair)|$(left_of pair)|$(parents_of clash)|$(on_of clash)|$(left_of clash)"
rm -r "${ROOT}/merged"
# A parent whose history is unrelated: the merge fails with no conflicted file.
git -C "${ROOT}/svc" checkout -q --orphan story/ux && git -C "${ROOT}/svc" rm -q -rf . && echo ux > "${ROOT}/svc/ux.txt"
git -C "${ROOT}/svc" add ux.txt && git -C "${ROOT}/svc" commit -q -m ux && git -C "${ROOT}/svc" push -q origin story/ux && git -C "${ROOT}/svc" checkout -q -f main
item "${b}" stories/ux.md "status: ready" "kind: code" "repo: svc"; echo "${URL}/ux" > "${ROOT}/open/story-ux"
item "${b}" stories/odd.md "status: blocked" "kind: code" "repo: svc" "depends_on: [r3, ux]"
run unblock >/dev/null || true
rc=0; out="$(run story odd)" || rc=$?
check "a merge that fails with no conflicted file names what the parent was merged into, and git's reason" "fail|yes|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "cannot merge origin/story/ux into origin/story/r3 (fatal: refusing to merge unrelated histories)" "${out}")|$(
  exists "${ROOT}/svc-wt/odd")"

# --- A parent ready with no open PR, blocked, or in another repo, or gh failing, keeps the child blocked.
item "${b}" stories/nopr.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/held.md "status: blocked" "kind: code" "repo: svc"
item "${b}" stories/away.md "status: ready" "kind: code" "repo: other"
item "${b}" stories/gh.md "status: ready" "kind: code" "repo: svc"
parent nopr n.txt n; parent held h.txt h open; parent gh g.txt g open; echo "${URL}/away" > "${ROOT}/open/story-away"
for s in nopr held away gh; do item "${b}" "stories/on-${s}.md" "status: blocked" "kind: code" "repo: svc" "depends_on: [${s}]"; done
touch "${ROOT}/ghfail"; out="$(run unblock)"; rm "${ROOT}/ghfail"
check "a gh failure keeps the child blocked" "|blocked" "$(grep 'on-gh' <<< "${out}" || true)|$(st on-gh)"
check "a parent with no open PR, a blocked one, or one in another repo keeps the child blocked" "|blocked|blocked|blocked" \
  "$(run unblock | grep -E 'on-(nopr|held|away)' || true)|$(st on-nopr)|$(st on-held)|$(st on-away)"
item "${b}" stories/mk.md "status: ready" "kind: code" "repo: svc"
# marked: held, its build gone; brh: held, only its branch left; built: not held, with a branch already.
item "${b}" stories/marked.md "status: blocked" "kind: code" "repo: svc" "depends_on: [mk]" "held_by: mk" "prs: ${URL}/13"
item "${b}" stories/brh.md "status: blocked" "kind: code" "repo: svc" "depends_on: [mk]" "held_by: mk" "prs: ${URL}/14"
item "${b}" stories/built.md "status: blocked" "kind: code" "repo: svc" "depends_on: [mk]"
parent mk m.txt m open
git -C "${ROOT}/svc" branch -q story/brh main; git -C "${ROOT}/svc" branch -q story/built main
out="$(run unblock)"
check "a child review held (held_by:) is not stacked again, even with no worktree" "|blocked|blocked" \
  "$(grep -E 'marked|brh' <<< "${out}" || true)|$(st marked)|$(st brh)"
check "a story whose story/<slug> branch is already there is not stacked, and unblock says why" "yes|blocked" \
  "$(has "not stacked: built (its worktree or story/built is already there, so it cannot start on mk; remove them, or let it wait until they merge)" "${out}")|$(st built)"
git -C "${ROOT}/svc" branch -q -D story/built; rm "${b}/stories/built.md" "${b}/stories/mk.md"
out="$(run unblock)"
check "once its parents finish, a held story with no worktree (a branch alone too) is readied plainly, without held_by: or prs:" \
  "yes|yes|||" "$(grep -qx 'ready: marked' <<< "${out}" && echo yes || echo no)|$(grep -qx 'ready: brh' <<< "${out}" && echo yes || echo no)|$(
  fm marked held_by)$(fm brh held_by)|$(fm marked prs)$(fm brh prs)|"
echo story/old > "${p}/.swarm/stack/marked"   # an earlier stacked build's record
run story marked >/dev/null || true
check "and one with no build left starts fresh" "yes" "$(exists "${ROOT}/svc-wt/marked")"
# If a build on the base keeps an earlier build's record, or leaves none (which allows every merge),
# the guard lets its builder merge a parent no Stacked line names, and this goes red.
check "  ... and its start on the base empties the record an earlier stacked build left" "yes|0" \
  "$(exists "${p}/.swarm/stack/marked")|$(wc -c < "${p}/.swarm/stack/marked" 2>&1 | tr -d ' ')"

# --- story --strict leaves the child's own parents out of the overlap check, and no other story.
item "${b}" stories/pa.md "status: review" "kind: code" "repo: svc" "prs: ${URL}/pa" "touches: [bin/x.sh:f]"
item "${b}" stories/kid.md "status: blocked" "kind: code" "repo: svc" "depends_on: [pa]" "touches: [bin/x.sh:f]"
item "${b}" stories/u.md "status: review" "kind: code" "repo: svc" "prs: ${URL}/u" "touches: [bin/x.sh:f]"
parent pa pa.txt pa open
check "a parent in review with a prs: line readies its child" "yes" "$(has "ready: kid (stacked on pa)" "$(run unblock)")"
rc=0; out="$(run story --strict kid)" || rc=$?
check "an unrelated no-epic story in review that touches the function still makes --strict refuse" "fail|yes|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "u (epic none) is open and touches bin/x.sh:f" "${out}")|$(hasnt "pa (epic none)" "${out}")"
rm "${b}/stories/u.md"
rc=0; out="$(run story --strict kid)" || rc=$?
check "story --strict succeeds when only its no-epic parent, in review, touches the same function" "0|yes" \
  "${rc}|$(exists "${ROOT}/svc-wt/kid")"
# pa's build failed and was cleared, so it is ready again: its running stacked child does not hold it back.
# swarm.sh close clears story/pa here and on origin, as an origin branch alone is another machine's build.
item "${b}" stories/pa.md "status: ready" "kind: code" "repo: svc" "touches: [bin/x.sh:f]"
git -C "${ROOT}/svc" branch -q -D story/pa; git -C "${ROOT}/svc" push -q origin --delete story/pa
rc=0; out="$(run story --strict pa)" || rc=$?
check "a parent ready again starts with --strict while its stacked child, touching the same function, runs" "0|yes" \
  "${rc}|$(exists "${ROOT}/svc-wt/pa")"

# --- The parent's PR closes after unblock readied the child: story refuses, makes nothing, blocks it.
item "${b}" stories/pc.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/late.md "status: blocked" "kind: code" "repo: svc" "depends_on: [pc]"
parent pc c.txt c open
run unblock >/dev/null || true
rm "${ROOT}/open/story-pc"
rc=0; out="$(run story late)" || rc=$?
check "story exits non-zero naming pc, makes no worktree or branch, and leaves late blocked" "fail|yes|no|no|blocked|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "pc has no open PR on story/pc" "${out}")|$(exists "${ROOT}/svc-wt/late")|$(
  branch late)|$(st late)|$(grep -q '^agent start late ' "${ROOT}/herdr.log" && echo yes || echo no)"

# --- The parent moved to a new PR: pv's first PR, on story/pv, is still open, and its prs: line names
# a newer one on story/pv-v2. The child starts on story/pv-v2. If stack_start goes back to
# origin/story/<parent>, the worktree is at story/pv's head and this goes red.
view() { echo "{\"url\":\"${URL}/$1\",\"state\":\"OPEN\",\"headRefName\":\"$2\",\"createdAt\":\"$3\"}" > "${ROOT}/view-$1"; }
item "${b}" stories/pv.md "status: review" "kind: code" "repo: svc" "prs: ${URL}/pv ${URL}/42"
item "${b}" stories/moved.md "status: blocked" "kind: code" "repo: svc" "depends_on: [pv]"
parent pv v.txt v1 open; parent pv-v2 v.txt v2
view pv story/pv 2026-12-01T10:00:00Z; view 42 story/pv-v2 2026-12-02T10:00:00Z
run unblock >/dev/null || true
rc=0; out="$(run story moved)" || rc=$?
# shellcheck disable=SC2016 # the backticks are the brief's
check "story starts the child at the newer PR's branch, story/pv-v2, names that PR and lets the guard merge that branch" \
  "0|$(head_of pv-v2)|yes|story/pv-v2" \
  "${rc}|$(git -C "${ROOT}/svc-wt/moved" rev-parse HEAD 2>&1)|$(has 'with `Merge after '"${URL}/42"'` in its body' "$(cat "${p}/.swarm/briefs/moved.md" 2>&1)")|$(
  cat "${p}/.swarm/stack/moved" 2>&1)"
# The newer PR's head cannot be read: the start cannot tell which PR is current, so it names both and makes nothing.
item "${b}" stories/pu.md "status: review" "kind: code" "repo: svc" "prs: ${URL}/pu ${URL}/43"
item "${b}" stories/unread.md "status: blocked" "kind: code" "repo: svc" "depends_on: [pu]"
parent pu u.txt u1 open; parent pu-v2 u.txt u2
view pu story/pu 2026-12-01T10:00:00Z; : > "${ROOT}/viewfail-43"
run unblock >/dev/null || true
rc=0; out="$(run story unread)" || rc=$?
check "with the newer PR unreadable, story exits non-zero naming both PRs, makes no worktree or branch, and leaves it blocked" \
  "fail|yes|yes|no|no|blocked" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "cannot read ${URL}/43" "${out}")|$(has "${URL}/pu, ${URL}/43" "${out}")|$(
  exists "${ROOT}/svc-wt/unread")|$(branch unread)|$(st unread)"

# --- Hold: while p is on the board, review holds the child and merge refuses it.
rc=0; out="$(run review child "${URL}/9")" || rc=$?
check "review child exits non-zero naming p, sets it blocked with held_by: p and its prs: kept, and keeps its worktree and branch" \
  "fail|yes|blocked|p|${URL}/9|yes|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "held: child waits for p to merge; once it has, act on the Stacked line swarm.sh status prints for it, then review it again" "${out}")|$(
  st child)|$(fm child held_by)|$(fm child prs)|$(exists "${ROOT}/svc-wt/child")|$(branch child)"
item "${b}" stories/ov.md "status: ready" "kind: code" "repo: svc" "epic: e2" "touches: [bin/y.sh:g]"
rc=0; out="$(run story --strict ov)" || rc=$?
check "the held child counts as open: another epic's story touching its function is refused" "fail|yes|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "child (epic none) is open and touches bin/y.sh:g" "${out}")|$(exists "${ROOT}/svc-wt/ov")"
rm "${b}/stories/ov.md"
: > "${ROOT}/gh.log"
rc=0; out="$(outside merge "${URL}/9")" || rc=$?
check "merge on the held child's PR refuses before gh pr merge runs" "fail|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(grep -q '^pr merge' "${ROOT}/gh.log" && echo yes || echo no)"
run close child >/dev/null || true
check "a bare close of the held child's builder counts nothing and keeps its build" "|yes|yes" \
  "$(sed -n 's/^attempts: //p' "${b}/stories/child.md")|$(exists "${ROOT}/svc-wt/child")|$(branch child)"
check "unblock does not ready the held child while p's PR is open" "|blocked" \
  "$(run unblock | grep -E '^ready: child( |$)' || true)|$(st child)"
rm "${b}/stories/p.md"
check "once p's file is gone, unblock readies it, saying to merge the base in and review it again" "yes" \
  "$(grep -qx 'ready: child (held: merge origin/main, review again)' <<< "$(run unblock)" && echo yes || echo no)"
rc=0; out="$(run story child)" || rc=$?
check "story refuses the readied held child, saying what to do, and starts no second builder" "fail|yes|1" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "child was held until its parents merged, and its build is kept in ${ROOT}/svc-wt/child: never start it again. Act on the Stacked line swarm.sh status prints for child" "${out}")|$(
  grep -c '^agent start child ' "${ROOT}/herdr.log")"
run review child "${URL}/9" >/dev/null || true
check "and review child puts it in review, its hold cleared" "review|${URL}/9|" "$(st child)|$(fm child prs)|$(fm child held_by)"

# --- A held child whose build is cleared (a counted close --drop once it is ready again) is held no more.
item "${b}" stories/hp.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/hc.md "status: blocked" "kind: code" "repo: svc" "depends_on: [hp]" "touches: [bin/z.sh:h]"
parent hp hp.txt hp open
run unblock >/dev/null || true
run story hc >/dev/null || true
echo "${URL}/12" > "${ROOT}/open/story-hc"
run review hc "${URL}/12" >/dev/null || true
held="$(fm hc held_by)|$(fm hc prs)"
rm "${b}/stories/hp.md"
run unblock >/dev/null || true
run close hc --drop >/dev/null || true
item "${b}" stories/ov2.md "status: ready" "kind: code" "repo: svc" "epic: e2" "touches: [bin/z.sh:h]"
rc=0; run story --strict ov2 >/dev/null || rc=$?
check "a counted close --drop of a readied held child drops held_by: and its prs:, so it no longer holds other stories back" \
  "hp|${URL}/12|1||no|0" "${held}|$(fm hc attempts)|$(fm hc held_by)$(fm hc prs)|$(exists "${ROOT}/svc-wt/hc")|${rc}"

# --- The conductor briefs: start stacked stories and act on a held child unblock readies. A stacked
# story's review, and the hold review puts on it, are its review agent's, so the brief says nothing of them.
run conduct --backlog >/dev/null || true
cb="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/conduct-backlog.md")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the merge = human brief drops 'stays blocked until the human merges' and the hold review puts on a stacked story, and names stacked starts and the held child readied" \
  "no|no|yes|${HELD_READY}" \
  "$(hasnt "stays blocked until the human merges" "${cb}")|$(hasnt 'When `swarm.sh review` holds a stacked story instead' "${cb}")|$(
  has 'A story printed `(stacked on <parents>)` starts on its parents'"'"' branches' "${cb}")|$(held_ready "${cb}")"
run close "$(sed -n 's/^agent start \(conduct-backlog-[^ ]*\) .*/\1/p' "${ROOT}/herdr.log" | tail -1)" >/dev/null || true
echo "merge = agent" > "${p}/.claude/swarm/config"
run conduct --backlog >/dev/null || true
cb="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/conduct-backlog.md")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the merge = agent brief says what to do once unblock readies a held child" "${HELD_READY}" "$(held_ready "${cb}")"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
