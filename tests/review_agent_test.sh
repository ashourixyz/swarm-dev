#!/usr/bin/env bash
# review_agent_test.sh — swarm.sh review-agent <slug> <PR>: it starts review-<slug> in the story's
# worktree with role review and returns at once, with a brief scoped to the story and its PR's head;
# several run side by side, and each is waited on alone. herdr is a stub on PATH whose agents stay
# working until the test marks them done (done <name>): its agent wait blocks until then, or its
# timeout. The claude stub lists their sessions busy until then, idle after. gh's PR head is the
# file ${ROOT}/head, and its check runs on any commit the file ${ROOT}/checks. review-agent --next runs
# a later round in review-<slug>'s own session, and --recheck passes a wording fix on its diff alone.
# It runs in two parts, to stay well under its 600 s cap on a loaded machine: this file is part 1, and
# tests/review_agent_part2_test.sh, which sets TEST_PART and sources this one, runs the rounds, rechecks and
# hand-offs after it. scripts/select_tests.py picks part 2 wherever it picks this file.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
# No .claude.json here, so require_trusted lets the agents start. A wait checks the session often.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" SWARM_STALL_POLL_MS=200
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
fails=0
PARTS=2
PART="${TEST_PART:-1}"
[[ ${PART} -ge 1 && ${PART} -le ${PARTS} ]] || { echo "TEST_PART=${PART} is not 1 to ${PARTS}" >&2; exit 1; }

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
# round_line <n> — the line RoundLine gives round <n>: its gates, and no codex.
round_line() { echo "This is review round $1 of the story: its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it."; }

# herdr: logs every call; panes are w:<n>. agent start records "<name> <pane> <session>" in agents;
# agent list shows each working, or idle once done/<name> exists. agent wait <pane> blocks until its
# agent is done, or fails with a timeout error after --timeout ms. With the file envmiss, pane wait-output
# fails: the pane's shell never shows that it took the agent's environment.
cat > "${STUB_BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "agent start")  [ -e "$H/startfail" ] && { echo '{"error":{"code":"start_failed"}}' >&2; exit 1; }
                  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/') $(echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p')" >> "$H/agents"
                  "$H/sessions" ;;
  "agent prompt") # prompt holds how the brief goes: fail or blocked (herdr surely sent nothing), unread
                  # (no reply read), unreadgone (unread, and the agent's pane gone), unreadunlisted
                  # (unread, and herdr's agent list failing from then on), or sent (sent, never taken up).
                  case "$(cat "$H/prompt" 2>/dev/null)" in
                    fail) echo '{"error":{"code":"server_unavailable"}}' >&2; exit 1 ;;
                    blocked) echo '{"error":{"code":"agent_blocked"}}' >&2; exit 1 ;;
                    unread) exit 1 ;;
                    unreadgone) [ -e "$H/quick" ] && echo "head: NEW-REVIEW" > "$(echo "$4" | grep -o '/[^ ]*/\.swarm/reviews/[a-z0-9-]*\.md' | head -1)"
                                awk -v p="$3" '$2 != p' "$H/agents" > "$H/agents.new" && mv "$H/agents.new" "$H/agents"; exit 1 ;;
                    unreadunlisted) touch "$H/listfail"; exit 1 ;;
                    unreadlogged) # no reply read, and the agent's session log has the brief
                                  sid=$(awk -v p="$3" '$2 == p { print $3 }' "$H/agents"); mkdir -p "$H/projects/p"
                                  python3 -c 'import json, sys; print(json.dumps({"type": "user", "message": {"content": sys.argv[1]}}))' "$4" >> "$H/projects/p/$sid.jsonl"
                                  exit 1 ;;
                    latelog) touch "$H/sentprompt"; printf '%s' "$4" > "$H/lastbrief"; exit 1 ;;   # no reply read; the log has the brief once herdr lists agents
                    sent) exit 0 ;;
                  esac
                  # With quick, the agent writes its findings file while its brief is still being delivered.
                  [ -e "$H/quick" ] && echo "head: NEW-REVIEW" > "$(echo "$4" | grep -o '/[^ ]*/\.swarm/reviews/[a-z0-9-]*\.md' | head -1)"
                  printf '%s\n' "$4" > "$H/prompted-$(echo "$3" | tr : -)"   # what the agent in pane $3 received last
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait")   name=$(awk -v p="$3" '$2 == p { print $1 }' "$H/agents")
                  ms=$(echo "$*" | sed -n 's/.*--timeout \([0-9]*\).*/\1/p'); ticks=$(( ${ms:-10000} / 100 ))
                  while [ ! -e "$H/done/$name" ]; do
                    [ "$ticks" -gt 0 ] || { echo '{"error":{"code":"timeout"}}' >&2; exit 1; }
                    ticks=$((ticks - 1)); sleep 0.1
                  done
                  echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent get")    [ -e "$H/getidle" ] && echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "pane wait-output") if [ -e "$H/envmiss" ]; then echo '{"error":{"code":"timeout"}}' >&2; exit 1; fi ;;   # the pane's shell never takes the environment
  "pane close")   awk -v p="$3" '$2 != p' "$H/agents" > "$H/agents.new" && mv "$H/agents.new" "$H/agents" ;;
  "agent list")   [ -e "$H/listfail" ] && { echo '{"error":{"code":"server_unavailable"}}' >&2; exit 1; }
                  if [ -e "$H/sentprompt" ] && [ ! -e "$H/latelogged" ]; then
                    touch "$H/latelogged"; sid=$(awk '{ s = $3 } END { print s }' "$H/agents"); mkdir -p "$H/projects/p"
                    python3 -c 'import json, sys; print(json.dumps({"type": "user", "message": {"content": sys.argv[1]}}))' "$(cat "$H/lastbrief")" >> "$H/projects/p/$sid.jsonl"
                    # With authfail, the turn the brief started stopped on an expired login.
                    [ ! -e "$H/authfail" ] || echo '{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"Login expired · Please run /login"}]}}' >> "$H/projects/p/$sid.jsonl"
                  fi
                  awk -v d="$H/done" 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { s = system("test -e " d "/" $1) == 0 ? "idle" : "working"
                      printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, s, $2 }
                    END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
esac
EOF
# sessions: Claude Code's list, one entry per agent started, busy until done/<name> exists, waiting
# while waiting/<name> does, and left out (gone) while gone/<name> does. Written aside, then moved, so a
# wait reading it meanwhile never finds it empty.
cat > "${ROOT}/sessions" <<EOF
#!/bin/sh
awk -v d="${ROOT}" 'BEGIN { printf "[" }
  system("test -e " d "/gone/" \$1) == 0 { next }
  { s = system("test -e " d "/done/" \$1) == 0 ? "idle" : "busy"
    if (system("test -e " d "/waiting/" \$1) == 0) s = "waiting"
    printf "%s{\"sessionId\":\"%s\",\"status\":\"%s\"}", (k++ ? "," : ""), \$3, s }
  END { print "]" }' "${ROOT}/agents" > "${ROOT}/claude.json.new" && mv "${ROOT}/claude.json.new" "${ROOT}/claude.json"
EOF
# With ghhang its api reads hang for 300s, and with ghfail they fail. A PR head in headonce is read once,
# in place of head's, then gone. --recheck's read of the PR's base and file count gives main and 1. For
# the workflows a pull_request runs (ci_gate head with those): no merge ref yet (a 422), so they are read
# at the head, where .github/workflows lists the files in ${ROOT}/wf (a 404 without that folder), none
# disabled; the PR changes doc.md, and the head's workflow runs are ${ROOT}/runs, else none.
cat > "${STUB_BIN}/gh" <<EOF
#!/bin/sh
if [ "\$1" = api ]; then
  [ ! -e "${ROOT}/ghhang" ] || sleep 300
  [ ! -e "${ROOT}/ghfail" ] || { echo "HTTP 502: Bad Gateway" >&2; exit 1; }
fi
for a in "\$@"; do last="\$a"; done
case "\$*" in
  *"--json baseRefName,changedFiles --jq"*) echo "main 1"; exit 0 ;;
  "api repos/"*" --jq .full_name --hostname github.com") r="\$2"; echo "\${r#repos/}"; exit 0 ;;
  *commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/1/merge (HTTP 422)" >&2; exit 1 ;;
  *"contents/.github/workflows?ref="*) [ -d "${ROOT}/wf" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
    printf '['; s=""
    for f in "${ROOT}"/wf/*; do printf '%s{"type":"file","name":"%s","path":".github/workflows/%s"}' "\$s" "\${f##*/}" "\${f##*/}"; s=,; done
    echo ']'; exit 0 ;;
  *contents/.github/workflows/*) f="\${last##*/}"; cat "${ROOT}/wf/\${f%%\?*}"; exit 0 ;;
  *"actions/workflows?"*) echo '{"total_count":0,"workflows":[]}'; exit 0 ;;
  */compare/main...*) echo '{"files":[{"filename":"doc.md","status":"modified"}]}'; exit 0 ;;
  *"actions/runs?head_sha="*) cat "${ROOT}/runs" 2>/dev/null || echo '{"total_count":0,"workflow_runs":[]}'; exit 0 ;;
esac
case "\$1 \$3" in
  "api "*/check-runs*) cat "${ROOT}/checks" ;;
  "api "*/status*) echo '{"total_count":0,"statuses":[]}' ;;
  *) if [ -e "${ROOT}/headonce" ]; then cat "${ROOT}/headonce"; rm -f "${ROOT}/headonce"; else cat "${ROOT}/head"; fi ;;
esac
EOF
GREEN='{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success"}]}'
echo "${GREEN}" > "${ROOT}/checks"
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh" "${ROOT}/sessions"; mkdir -p "${ROOT}/done" "${ROOT}/waiting" "${ROOT}/gone"; echo '[]' > "${ROOT}/claude.json"
done_agent() { touch "${ROOT}/done/$1"; echo "done $1" >> "${ROOT}/herdr.log"; "${ROOT}/sessions"; }

# A repo svc, built stories s1..s4 of epic e (each with a worktree at the PR's head), and a project
# whose board names it, with a brief.
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
git -C "${ROOT}/svc" rev-parse HEAD > "${ROOT}/head"; HEAD_SHA="$(cat "${ROOT}/head")"
p="${ROOT}/proj"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm" "${b}/stories"; : > "${p}/.claude/swarm/config"
printf "A PROJECT RULE every agent reads.\n" > "${p}/.claude/swarm/brief.md"
for s in s1 s2 s3 s4; do
  printf '%s\n' --- "status: review" "kind: code" "epic: e" "repo: svc" "touches: [bin/${s}.sh:fn_${s}]" --- "" "# ${s}" "" \
    "**Done when:**" "- ${s} DONE-ONE holds" "- ${s} DONE-TWO holds" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
done
PR=https://github.com/o/svc/pull/1
run() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUB_BIN}:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# start <slug> — review-agent <slug> in the background, its output in start-<slug>.out: back:<rc>
# once it returns, or blocked when it has not within 10s (it finishes once its agent is done), so a
# review-agent that waits on its agent fails a check instead of hanging the test.
start() {
  local pid rc=0
  run review-agent "$1" "${PR}" > "${ROOT}/start-$1.out" & pid=$!
  for _ in $(seq 100); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.1; done
  if kill -0 "${pid}" 2>/dev/null; then echo blocked; return; fi
  wait "${pid}" || rc=$?; echo "back:${rc}"
}
# started — the panes and agents herdr opened since the last mark line in its log.
started() { awk '/^mark$/ { n = 0; next } /^(agent start|tab create|pane split)/ { n++ } END { print n + 0 }' "${ROOT}/herdr.log" 2>/dev/null || echo 0; }
working() { # the agents herdr lists, with their status, but <except>
  PATH="${STUB_BIN}:${PATH}" herdr agent list | python3 -c 'import json, sys
print("|".join(a["name"] + " " + a["agent_status"] for a in json.load(sys.stdin)["result"]["agents"] if a["name"] != sys.argv[1]))' "${1:-}"
}

# reviews_now — every file under .swarm/reviews with its checksum, so a refusal is seen to change none.
reviews_now() { (cd "${p}/.swarm/reviews" && cksum -- * | sort); }

if [[ ${PART} -eq 1 ]]; then   # part 1, up to its fi
# --- Refusals that start nothing. A story named review-s1 would share s1's review agent's name; no
# review agent runs yet, so only the refusal can stop it. A worktree not at the PR's head is not
# the commit the PR asks to review.
printf '%s\n' --- "status: ready" "kind: code" --- > "${b}/stories/review-s1.md"
check "a board with a story named review-s1 makes review-agent s1 fail with nothing started" "1|0" \
  "$(set +e; run review-agent s1 "${PR}" >/dev/null; echo "$?")|$(started)"
rm "${b}/stories/review-s1.md"
echo 0123456789abcdef0123456789abcdef01234567 > "${ROOT}/head"
check "a PR head the worktree is not at makes review-agent s1 fail with nothing started" "1|yes|0" \
  "$(set +e; o="$(run review-agent s1 "${PR}")"; echo "$?|$(has "not the PR's head 0123456789abcdef" "${o}")")|$(started)"
# A PR in another repo than the worktree's GitHub origin (a template repo beside the app) is no review
# agent's: refused as such, with nothing started, and recorded under s1's epic for the report. A PR of
# the origin's own repo still gets the worktree refusal, and so does any PR while origin is a local path.
git -C "${ROOT}/svc" remote set-url origin https://github.com/o/svc.git
check "a PR in another repo makes review-agent s1 fail, naming both repos, with nothing started" "1|yes|0" \
  "$(set +e; o="$(run review-agent s1 https://github.com/o/tmpl/pull/7)"; echo "$?|$(has "review-agent: https://github.com/o/tmpl/pull/7 is in o/tmpl, not in o/svc, the repo of s1's worktree; nothing was started: review-agent reviews a PR only in its story's worktree" "${o}")")|$(started)"
check "the PR in another repo is recorded under epic e" "e|https://github.com/o/tmpl/pull/7" \
  "$(cut -f2,3 "${p}/.swarm/unreviewed/s1" | tr '\t' '|')"
echo "${HEAD_SHA}" > "${ROOT}/head"
check "a PR in another repo at the worktree's own commit (a fork or a mirror) is refused the same way" "1|yes|0|2" \
  "$(set +e; o="$(run review-agent s1 https://github.com/o/tmpl/pull/7)"; echo "$?|$(has "is in o/tmpl, not in o/svc" "${o}")")|$(started)|$(wc -l < "${p}/.swarm/unreviewed/s1" | tr -d ' ')"
echo 0123456789abcdef0123456789abcdef01234567 > "${ROOT}/head"
check "a PR of the origin's own repo still gets the worktree refusal" "1|yes|2" \
  "$(set +e; o="$(run review-agent s1 "${PR}")"; echo "$?|$(has "not the PR's head 0123456789abcdef" "${o}")")|$(wc -l < "${p}/.swarm/unreviewed/s1" | tr -d ' ')"
# A record that cannot be written leaves the repo unchecked: refused, with nothing started, never let through.
echo "${HEAD_SHA}" > "${ROOT}/head"
rm -r "${p}/.swarm/unreviewed"; echo "a file, not a folder" > "${p}/.swarm/unreviewed"
check "a recorder that fails refuses review-agent s1 at the worktree's commit, with nothing started" "1|yes|0" \
  "$(set +e; o="$(run review-agent s1 https://github.com/o/tmpl/pull/7)"; echo "$?|$(has "review-agent: the binary's _unreviewed record failed (exit 3), so whether https://github.com/o/tmpl/pull/7 is in s1's worktree's repo is unknown; nothing was started" "${o}")")|$(started)"
echo 0123456789abcdef0123456789abcdef01234567 > "${ROOT}/head"
git -C "${ROOT}/svc" remote set-url origin "${ROOT}/svc.git"
rm -f "${p}/.swarm/unreviewed"
echo "${HEAD_SHA}" > "${ROOT}/head"
# Uncommitted work in the worktree would be reviewed as if it were the head.
echo wip > "${ROOT}/svc-wt/s1/wip.txt"
check "a worktree with uncommitted changes makes review-agent s1 fail with nothing started" "1|yes|0" \
  "$(set +e; o="$(run review-agent s1 "${PR}")"; echo "$?|$(has "has uncommitted changes" "${o}")")|$(started)"
rm "${ROOT}/svc-wt/s1/wip.txt"
check "no refused start records a reviewed head for watch and next" "no" "$([[ -e "${p}/.swarm/reviews/s1.head" ]] && echo yes || echo no)"

# --- One review agent: started in s1's worktree with role review, its brief scoped to s1.
check "review-agent s1 returns at once, its agent still working" "back:0" "$(start s1)"
out="$(cat "${ROOT}/start-s1.out")"
check "review-agent s1 starts review-s1 in s1's worktree, with review's model and effort" "yes|yes|yes" \
  "$(has "tab create --workspace w --cwd ${ROOT}/svc-wt/s1 --label e" "$(cat "${ROOT}/herdr.log")")|$(has "agent start review-s1 " "$(cat "${ROOT}/herdr.log")")|$(has "review-s1 w:1 claude:opus:high" "${out}")"
check "agents.tsv records review-s1 with role review" "review" "$(awk -F'\t' '$3 == "review-s1" { print $2 }' "${p}/.swarm/agents.tsv")"
brief="$(cat "${p}/.swarm/briefs/review-s1.md")"
check "the brief holds s1's touches, each Done when item, no /code-review, not a finding and the absolute reviews file" \
  "yes|yes|yes|no|yes|yes" \
  "$(has "bin/s1.sh:fn_s1" "${brief}")|$(has "- s1 DONE-ONE holds" "${brief}")|$(has "- s1 DONE-TWO holds" "${brief}")|$(grep -qF "/code-review" <<< "${brief}" && echo yes || echo no)|$(has "not a finding" "${brief}")|$(has "${p}/.swarm/reviews/s1.md" "${brief}")"
check "the brief names the head it reviews, lists out-of-scope points apart, and carries the project's brief" "yes|yes|yes" \
  "$(has "at its head ${HEAD_SHA}" "${brief}")|$(has '## Out of scope' "${brief}")|$(has "A PROJECT RULE every agent reads." "${brief}")"
check "the brief has the agent write the file, starting with the head reviewed and the PR body's codex skip, and the reviews directory exists" "yes|yes|yes" \
  "$(has "Its first line is \`head: ${HEAD_SHA}\`; when the PR body says codex was skipped, its second is that \`codex skipped: <why>\` line." "$(tr -s '[:space:]' ' ' <<< "${brief}")")|$(has "prints nothing" "${brief}")|$([[ -d "${p}/.swarm/reviews" ]] && echo yes || echo no)"
# The green step comes before the review: wait-pr, then the triage of check-run notes and alerts.
# Each swarm.sh call names the project: the agent runs in the story's worktree, outside it.
flat="$(tr -s '[:space:]' ' ' <<< "${brief}")"; sw="SWARM_PROJECT=${p} ${SWARM}"
# The follow the brief gives at each place the PR's head moves under a round (internal/brief's FollowMoved).
FOLLOW="run the green step above on the new head, waiting with \`${sw} wait-pr --head <that head, from git rev-parse HEAD> ${PR}\`, then run \`${sw} review-agent --next s1 ${PR}\` and do the round it prints in this session, as following a moved head says above"
# codex runs once per story, in the builder, never again on the PR: the review agent's brief names no
# codex-review call. Its one codex-review left is finding_rule's name for where a codex finding came
# from, which is no call. If the brief's codex-review line comes back, this goes red.
# perl cuts the two, as macOS's bash 3.2 took over 5 minutes for ${brief//${SWARM}/} on a brief this long.
# shellcheck disable=SC2016 # perl's own variable, and the brief's backticks
nocodex="$(SW="${SWARM}" perl -pe 's/\Q$ENV{SW}\E//g; s/`swarm\.sh codex-review`//g' <<< "${brief}")"
check "the brief names no codex-review call: its only codex-review is finding_rule's name for codex's findings" "0|1" \
  "$(grep -c 'codex-review' <<< "${nocodex}" || true)|$(grep -cF "\`swarm.sh codex-review\`" <<< "${brief}" || true)"
# The builder's codex loop is the PR's one codex review, so the review agent checks the PR body records
# it and nudges the builder when it does not. If the brief drops the check, the nudge or the stop on a
# nudge that added nothing, a PR no codex reviewed passes unseen, and this goes red.
check "the brief reads the PR body for the builder's codex loop (a failed read twice is a stop, not a missing loop), nudges the builder once when it is missing, follows a push, and stops when the nudge added nothing" "yes|yes|yes|yes" \
  "$(has "Read the body with \`gh pr view ${PR} --json body --jq .body\`. When that read fails, run it once more: a second failure is no missing loop, so stop with \`stopped: could not read the PR body: <gh's last line>\`, as above. It records the loop when it names a codex run that came back clean, a \`codex skipped: <why>\` line or a \`reviewed by fallback <model>: <why>\` line." "${flat}")|$(has "When it has none of them, nudge the builder, which is no round: write ${p}/.swarm/reviews/s1.nudge.md as the green step says, asking it to add its codex loop to the PR body with \`gh pr edit ${PR} --body-file <file>\` and to change no code, run \`${sw} tell s1 nudge ${p}/.swarm/reviews/s1.nudge.md\`, and wait for it with \`${sw} wait --stall --past <HEAD before the tell> s1\`, as above." "${flat}")|$(has "On \`pushed <sha>\`, the head moved: ${FOLLOW}." "${flat}")|$(has "Send this nudge once in this session: when the body still records no loop after it, on that head or one pushed since, stop with \`stopped: the PR body records no codex loop\`, as above." "${flat}")"
# The builder's brief is where codex runs: before it commits, once per story, with the loop recorded in
# the PR body that the check above reads. If story_brief drops that line, no codex reviews the story.
bbrief="$(run _brief s1 | tr -s '[:space:]' ' ')"
check "the builder's brief still runs codex-review against its story before it commits, and records the loop in the PR body" "yes" \
  "$(has "Run \`SWARM_STORY=s1 SWARM_PROJECT=${p} ${SWARM} codex-review main\` before committing; fix real findings, decline nits with a reason, converge on one clean pass, and record the loop in the PR body." "${bbrief}")"
# A codex round counts as clean when all it raised are nits, repeats of findings declined in an earlier
# round, or low value, and both briefs give that rule in the same words. The gate is the review agent
# reading the PR body against its brief, so these two checks pin the brief's verdict on two bodies.
# Passing body: its last round raised only declined repeats and a P3. If either brief drops the rule,
# or the gate stops counting such a round as clean, a codex loop runs on with nothing left to fix:
# this goes red.
CLEAN="A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on this story with the reason the PR body names, or low value (a P3, or a case the builder shows cannot happen)."
check "a PR body whose last codex round raised only declined repeats and a P3 passes the gate: both briefs count that round as clean, the builder stops there and names each cleared finding" "yes|yes|yes|yes" \
  "$(has "${CLEAN}" "${flat}")|$(has "So a body whose last round raised only findings it clears that way, each named with why, records a clean run." "${flat}")|$(has "${CLEAN}" "${bbrief}")|$(has "Stop the loop at a clean round, and name each finding it cleared and why in the PR body's codex section." "${bbrief}")"
# Failing body: its last round raised a new P2. If the rule stops holding a new P1 or P2 back, or the
# gate's nudge stops asking for a fix and another run, a PR passes with a real finding open: this goes red.
check "a PR body whose last codex round raised a new P2 does not pass the gate: it records no clean run, and the nudge asks for a fix or a decline and another codex run" "yes|yes|yes|yes" \
  "$(has "A new P1 or P2 finding is never cleared this way, even when the body declines it. So a body" "${flat}")|$(has "One whose last round raised a new P1 or P2 records none." "${flat}")|$(has "When the last round raised a new P1 or P2, the nudge asks instead that the builder fix it or decline it with a reason, run codex again, and record the round that comes back clean." "${flat}")|$(has "Fix a new P1 or P2, or decline it with a reason, and run codex-review again." "${bbrief}")"
# A builder pushes after a clean codex round, then starts its tests in the background,
# and after review fixes pushes once the test files for its change pass, or once its run reaches
# stall_minutes (the config's value, 30 by default), leaving the rest of the run going. If
# review_tests_rule drops the sentence, or stops reading stall_minutes from the config, builders wait
# hours on a mapped run again: this goes red.
pushsoon() { echo "Leave that run going: it is the one run the stop before a push below does not cover. Say in the PR body that the run starts after the push. If a file fails later, fix it, commit and push. After review fixes, start the project's own tests for the change again in the background, and commit and push once the test files for what you changed (those you edited, and those that test the code you changed) have passed, or the run has gone on for \`stall_minutes\` ($1 minutes), leaving the rest of the run going."; }
echo "stall_minutes = 45" > "${p}/.claude/swarm/config"
bbrief45="$(run _brief s1 | tr -s '[:space:]' ' ')"
: > "${p}/.claude/swarm/config"
check "the builder's brief leaves its test run going after the push, and after review fixes pushes once the change's test files pass or the run reaches stall_minutes, naming the config's value" "yes|yes" \
  "$(has "$(pushsoon 30)" "${bbrief}")|$(has "$(pushsoon 45)" "${bbrief45}")"
# The sentence finding_rule gives every review agent: which --reviewer value names which reviewer.
MAPPING="<who> is the reviewer that first raised it, whoever passed it on: codex for a finding from \`swarm.sh codex-review\` (fallback when it printed \"reviewed by fallback\"), ci for the PR review bot's or a \`swarm.sh findings\` note's, conductor for a line the dropped-lines check printed (the review agent's check keeps the conductor's old value), and lead only for one from the lead's own reading."
# logs_findings <brief> — the brief's log-finding lines, filled in with --reviewer codex, a kind, a PR
# and text and run as written: the outcome and reviewer of the row each logs, then has for MAPPING.
logs_findings() {
  local f="${p}/.swarm/findings.tsv" line n
  while IFS= read -r line; do
    line="${line//<who>/codex}"; line="${line//<kind>/brief-kind}"; line="${line//<PR URL>/o/r#9}"; line="${line//<reason>/nit}"; line="${line//<n>/1}"
    line="${line%%\"<*}\"text\""   # the text placeholder is the last word
    n=0; [[ ! -f "${f}" ]] || n="$(wc -l < "${f}")"
    if ! (cd "${ROOT}" && env -u SWARM_PROJECT bash -c "${line}" >/dev/null 2>&1); then printf 'failed: %s|' "${line}"; continue; fi
    [[ "$(wc -l < "${f}")" -eq $((n + 1)) ]] && printf '%s|' "$(tail -1 "${f}" | cut -f5,6 | tr '\t' ' ')" || printf 'no row|'
  done < <(grep -E '^    SWARM_PROJECT=.* log-finding ' <<< "$1")
  has "${MAPPING}" "$(tr -s '[:space:]' ' ' <<< "$1")"
}
LOGS_FINDINGS="fixed codex|declined codex|yes"
check "the review agent's log-finding lines name the reviewer, and log codex's findings as codex" "${LOGS_FINDINGS}" "$(logs_findings "${brief}")"
# A base line the PR's own merge dropped reaches the base unseen unless the review agent checks for it
# on the PR's owner/repo, number, head and base before its PR body check. If ReviewBrief drops the
# rule, or fills it from the wrong place, this goes red.
dl_cmd="${sw} dropped-lines o/svc 1 ${HEAD_SHA} main"
dl_at="$(grep -bo -F "${dl_cmd}" <<< "${flat}" | head -1 | cut -d: -f1 || true)"
body_at="$(grep -bo -F "Then check the PR body, the round's last gate." <<< "${flat}" | head -1 | cut -d: -f1 || true)"
check "the round-1 brief runs dropped-lines on o/svc 1, its head and main, in the background before its PR body check, logs a drop as conductor's dropped-lines, has the builder restore it in a commit of its own, and stops with no pass on a second exit 2" \
  "yes|yes|yes|yes|yes" \
  "$( [[ -n "${dl_at}" && -n "${body_at}" && "${dl_at}" -lt "${body_at}" ]] && echo yes || echo "no, at '${dl_at}', the PR body check at '${body_at}'")|$(has "log-finding --reviewer conductor --round <n> dropped-lines ${PR} \"<the first line it printed>\"" "${flat}")|$(has "Each line it printed is a regression this PR brings in, and a finding to fix this round, whatever else the round finds and whatever its round: list it under \`## Findings\`, from conductor, and send it to the builder with the round's findings, telling it to restore the line in a commit of its own (never by rewriting the merge)." "${flat}")|$(has "Exit 2: it could not check. Run it once more first: a GitHub or fetch error, or a PR head GitHub has not updated yet, can clear on a second run. A second exit 2 means the round cannot pass. Nudge the builder with its last line as the green step says, without waiting on the builder, then stop as above:" "${flat}")|$(has "Run it in the background (Bash run_in_background) and wait for it to exit: its reads of GitHub and git can outlast a foreground Bash call. A run that is killed, or that exits with anything but 0 or 1, counts as exit 2." "${flat}")"
# The kinds command finding_rule gives, run as written against another log: only kinds with a fixed,
# escaped or pre-outcome row (never one only declined or filed), and no error with no log at all.
kinds_cmd="$(grep -B1 '^already lists when it fits' <<< "${brief}" | head -1 | tr -d '`')"
kinds_log="${ROOT}/kinds/.swarm/findings.tsv"; mkdir -p "${kinds_log%/*}"
printf '2026-01-01\tfixed-kind\to/r#1\tx\tfixed\tcodex\n2026-01-01\tdeclined-kind\to/r#2\tx\tdeclined\tcodex\tnit\n2026-01-01\told-kind\to/r#3\tx\n2026-01-01\tescaped-kind\to/r#4\tx\tescaped\tescaped\n2026-01-01\tfiled-kind\to/r#5\tx\tfiled\tcodex\n' > "${kinds_log}"
check "finding_rule's kinds command lists only kinds with a fixed, escaped or pre-outcome row" "escaped-kind|fixed-kind|old-kind" \
  "$(bash -c "${kinds_cmd//${p}/${ROOT}/kinds}" | paste -sd'|' -)"
check "finding_rule's kinds command prints nothing, not an error, with no findings log" "" "$(bash -c "${kinds_cmd//${p}/${ROOT}/none}" 2>&1)"
# A failed merge after the pass (a base merged in whose CI goes red, a moved base merge refuses on) has
# nobody else to act on it: the conductor reads no review reply. If the handoff drops the agent's own
# nudge, or names the conductor as the one that acts, the PR sits unmerged, and this goes red.
# The conductor reads no review file, so a stop before a pass reaches it only as a note; and a PR whose
# builder's codex was skipped merges with no codex review, so the skip goes on to whoever merges. If the
# brief drops the note or the pass-on, this goes red.
check "a stop tells the story's conductor in a note, the lead takes it when that fails, and a skipped codex in the PR body is passed on, never read in its place" "yes|yes|yes" \
  "$(has "write ${p}/.swarm/reviews/s1.stop.md with the Write tool holding one line, \`review-s1 stopped on <that head>: <the stopped: line's why>\`, and run \`${sw} tell conduct-e note ${p}/.swarm/reviews/s1.stop.md\`." "${flat}")|$(has "When that tell fails (no conductor runs for the story), your reply's first line says so: the lead takes it." "${flat}")|$(has "A \`codex skipped: <why>\` line passes this gate too, though no codex reviewed the diff: you still do not read it, and pass the line on instead, as your review's second line and in your reply, so whoever merges sees it." "${flat}")"
# No one reads a review agent's pane: one whose background wait-pr was killed ended its turn on a
# question and sat there 5 hours with its PR green. If the brief drops the one rerun, the stop after a
# second miss, the pass file a stop after a pass keeps, or the ban on a question, this goes red.
check "a killed or answerless background wait or merge runs once more, a second miss is a stop that keeps a pass file, and the agent never ends its turn on a question" "yes|yes|yes|yes" \
  "$(has "When a wait or merge you run in the background is killed, or exits without any of the endings this brief names for it, run the same command again once." "${flat}")|$(has "If that run ends the same way too, stop with \`stopped: <the command> ended twice with no answer: <what it printed last>\`, as above." "${flat}")|$(has "After a pass, that stop leaves the pass file as it is and sends only the stop note, as this brief says for a merge that fails." "${flat}")|$(has "Never end your turn on a question or a list of choices: no one reads your pane, so a question waits there for good." "${flat}")"
# The review agent never reads the diff, not even when codex was skipped: its own reads were mostly
# declined, and a fix is logged from the gates on its head, never from a git diff. If a sentence that has
# it read the diff, or the lead's checklist it would read against, comes back into the brief, this goes red. finding_rule's "the lead's own reading" is the lead's, not the agent's.
check "the brief has no sentence that has the review agent read the diff itself, and no checklist to read it against" "0" \
  "$(grep -ciE "your own reading|diff yourself|read it yourself|yourself in codex|read the new diff|git diff|Hold the PR to these|The user's decisions" <<< "${flat}" || true)"
# A dequeue, an unconfirmed merge or a red base after the merge used to reach the conductor's wait on
# the review; with no such wait, the stop note is their only way to an owner. If the handoff drops it,
# the PR sits with nobody on it, and this goes red.
# A merge hold comes after a pass, so it sends no stop note, but a passed on note: the conductor still
# closes the builder. If the handoff sends the stop note on it again, this goes red.
check "the handoff sends the conductor the stop note after a base-merged nudge, and a passed on note on a merge hold" "yes|yes" \
  "$(has "Then send the conductor the stop note, as for any other refusal below, naming that line, and stop:" "${flat}")|$(has "When merge refuses with \`held:\`, the user merges the PR: the review is the handoff, and your round ends as passed, so write no stop note" "${flat}")"
# GitHub's request to merge the base in failed with no conflict known: merge brings the base in on its
# next run, so the agent runs it once more and nudges nobody. If the handoff sent the builder to merge
# the base in instead, each such blip would cost a merge-in and a CI run, and this goes red.
check "the handoff runs merge once more, nudging nobody, on a refusal that says merge brings the base in itself" "yes" \
  "$(has "When it refuses with a line that ends \`merge brings <base> in itself, with no merge-in from the builder: run merge --head <sha> <PR URL> again\`, GitHub did not merge the base in and nothing is known to conflict: nudge nobody, and run \`${sw} merge --head <sha> ${PR}\`, with the <sha> it names, once more, in the background as before. A second such refusal is one of the other refusals below." "${flat}")"
check "the handoff sends the conductor the stop note on any other refusal or failure, keeping the pass file" "yes|yes" \
  "$(has "On any other refusal or failure (a merge \`dequeued\` or \`unconfirmed\`, CI on the base red or timed out after the merge, a story held until its parents merge, a story with a PR you did not review), first send the conductor the stop note, leaving ${p}/.swarm/reviews/s1.md as it is" "${flat}")|$(has "\`review-s1 stopped on <the PR's head>: <the line that command printed>\`, and run \`${sw} tell conduct-e note ${p}/.swarm/reviews/s1.stop.md\`. Then reply the same way." "${flat}")"
check "the handoff nudges the builder on a red or conflicting base-merged head and a moved base, and names the conductor's restart on the new head" "yes|yes|yes|yes|no" \
  "$(has "When it refuses with \`base merged, red:\` or \`base merged, conflict:\`, or with a line that ends \`merge origin/<base> in, push, and merge the new head\`, it merged nothing: nudge the builder as the green step says" "${flat}")|$(has "telling it to pull its branch first (\`git pull --ff-only origin story/s1\`): the PR's head may be GitHub's merge commit, which its worktree does not have. Then send the conductor the stop note" "${flat}")|$(has "the head the builder pushes gets a new review agent from the conductor once watch reports its checks finished." "${flat}")|$(has "the conductor starts a new review agent on the new head on that note" "${flat}")|$(grep -qF "the conductor or the lead acts on it" <<< "${flat}" && echo yes || echo no)"
# If the handoff's nudge to merge the base in drops the push line, the builder re-runs its tests before
# it pushes the merge while the base moves on: this goes red.
check "the handoff's nudge to merge the base in carries the push line" "yes" \
  "$(has "A nudge to merge the base in carries this line as it stands, the base named in place of <base>: Once you have merged \`origin/<base>\` into your branch with no change of your own (git merged it clean), push that merge at once" "${flat}")"
check "the brief waits for green with wait-pr on the PR, naming the project, before its PR body check, and again after each push" "yes|yes|yes" \
  "$(has "Before you review, wait for the PR's checks to go green. Run \`${sw} wait-pr ${PR}\` in the background and wait for it to exit, never a loop of your own" "${flat}")|$(awk '/ wait-pr / && !w { w = NR } / --json body / && !c { c = NR } END { print (w && c && w < c) ? "yes" : "no" }' <<< "${brief}")|$(has "After each nudge, wait for the builder's fix with \`${sw} wait --stall --past <HEAD before the tell> s1\`, as above, then wait for green again on the head it pushed." "${flat}")"
check "the brief triages check-run notes and code-scanning alerts before the head counts green" "yes|yes|yes|yes" \
  "$(has "Exit 0: the head counts green only once you have triaged what \`${sw} findings svc 1\` prints: the notes on every check run, whatever its conclusion, and the PR's open code-scanning alerts." "${flat}")|$(has "Nudge the builder with each real one. Rebut the rest with a reason in the PR (\`gh pr comment ${PR} --body" "${flat}")|$(has "Never dismiss an alert." "${flat}")|$(has "\`${sw} tell s1 nudge ${p}/.swarm/reviews/s1.nudge.md\` (never findings, which count as a review round)" "${flat}")"
# GitHub's runner-migration notice sits on every check of every PR. If the brief stops saying it is no
# finding, review agents go back to rebutting and logging it on each PR, and this goes red.
check "the brief says GitHub's runner-migration notice is no finding, to nudge, rebut or log" "yes" \
  "$(has "GitHub's runner-migration notice (a runner image such as \`ubuntu-latest\` moving to a new version) is not about the PR and is not a finding: never nudge, rebut or log it." "${flat}")"
check "a red head or a conflict is a nudge naming the check or the base, and with the ladder off no step-up, running or done, is named" "yes|0|0" \
  "$(has "Exit 1 (a red check) or a conflict: nudge the builder, naming the red check or the base to merge in." "${flat}")|$(grep -c 'stepped up' <<< "${brief}" || true)|$(grep -c 'stepping up' <<< "${brief}" || true)"
# The green step ends: two nudges or two red heads at most, then a findings file the agent sends the
# builder as any finding (a file with no ## Findings is a review started again, for ever on a PR that
# stays red); and each nudge file is removed before the Write tool writes it (an earlier round's
# survives, and the tool refuses to overwrite a file the session has not read).
check "the green step is bounded per round, its not-green file names the head it ran on and holds the red check as its one finding to fix, and the nudge file is removed before each write" "yes|yes|yes" \
  "$(has "The green step runs once per round: on the first head, then on the head the builder pushes after each findings tell. Each run is bounded: at most two nudges, and at most two heads that wait-pr calls red. Write the not-green file, which ends the green step," "${flat}")|$(has "The not-green file is ${p}/.swarm/reviews/s1.round.md, written with the Write tool after \`rm -f ${p}/.swarm/reviews/s1.round.md\`: \`head: <the head wait-pr waited on last>\`, then a \`## Findings\` heading with one line for the builder, \`wait-pr: not green: <the red check, the conflict, or what wait-pr printed last>\`, then a \`## Handled by the review agent\` heading with \`none\`. Its one finding is to fix, from ci: send it to the builder as findings, as below, and log it as any finding to fix." "${flat}")|$(has "first remove any earlier nudge file (\`rm -f ${p}/.swarm/reviews/s1.nudge.md\`: the Write tool refuses to overwrite a file this session has not read), then write ${p}/.swarm/reviews/s1.nudge.md with the Write tool" "${flat}")"
# After each review the agent triages its own findings: it fixes (through the builder) or declines each,
# logs each with its round, and tells the builder only once the builder is idle. A round with nothing
# to fix is a pass. The conductor no longer triages this file, and the agent still edits nothing.
check "the brief has the agent fix or decline each finding and log each with log-finding --round, its round 1 here, then --next's" "yes|yes|yes|yes" \
  "$(has "Otherwise, fix or decline each finding. One that is real and inside the story is to fix: the builder fixes it, never you." "${flat}")|$(has "log-finding --declined <reason> --reviewer <who> --round <n> <kind> <PR URL>" "${flat}")|$(has "Log each declined one now, as below; log each one to fix only once the builder has pushed, as below. A finding's round is 1 on this first review, then the round \`review-agent --next\` prints." "${flat}")|$(has "Log nothing before then: a fix in this worktree is not on the PR until the push lands. With the PR at that head, log each finding you sent from the gates on it, never from its diff: a red check or a conflict as fixed once the green step finds that head green, and a dropped line as fixed once a later round's dropped-lines check no longer prints it, as that check says. Log one as declined, with the reason that fits and \`--because \"<the builder's reason, one line>\"\`, when the builder declined it with a reason you accept;" "${flat}")"
check "the declined findings are rebutted in one PR comment with its body given" "yes" \
  "$(has "Rebut the declined ones in the PR, in one comment: \`gh pr comment ${PR} --body '<each declined finding and its reason>'\`." "${flat}")"
check "the brief waits for the builder before its findings tell and then runs --next on the green head; a push before any findings went out is followed with the green step and --next" "yes|yes|yes|yes" \
  "$(has "With findings to fix, write it to ${p}/.swarm/reviews/s1.round.md instead, after \`rm -f ${p}/.swarm/reviews/s1.round.md\` (the Write tool refuses to overwrite a file this session has not read), and never to ${p}/.swarm/reviews/s1.md, which would end the round as a finished review." "${flat}")|$(has "Otherwise wait before you tell, so the findings go at once and count their round now: wait for the builder as above, then run \`${sw} tell s1 findings ${p}/.swarm/reviews/s1.round.md\`." "${flat}")|$(has "run \`${sw} review-agent --next s1 ${PR}\` and do the round it prints (its gates again, and no codex)" "${flat}")|$(has "When the builder pushed past ${HEAD_SHA} before any findings or wording nudge went to it, that head has had no review: ${FOLLOW}; once findings went to it, run \`review-agent --next\` on the green head, and once a wording nudge did, \`review-agent --recheck\` first, as below." "${flat}")"
# The two other places a head moves under a round: the worktree at the review's end, and review --head's
# refusal of the pass. Each follows the new head in the same session, as the green step's push does; if
# one went back to writing head moved: and stopping, the new head would wait on the conductor's restart.
check "a worktree whose HEAD moved by the review's end is followed with the green step and --next, writing no review file" "yes" \
  "$(has "If HEAD moved, the worktree moved under you, so this review is of a head the PR no longer has: drop its findings, wait for the builder as above, and ${FOLLOW}." "${flat}")"
# Uncommitted changes at the head the review started on are no moved head: --next would refuse them with
# its round error (no next round, or the round started already), which the follow does not handle. If the
# brief followed them, the agent would drop its findings and stop on that misleading line. Round 1's
# tests under full run in the worktree and may have read code the head does not have: if the brief kept
# what they found, a pass could land on a head nobody tested as it is. The gates read GitHub and the PR's
# merges, never the worktree: if the brief dropped what they found too, the second review could pass a
# head whose merge still drops a base line.
check "uncommitted changes at the start head keep what the gates found and drop what the tests found, wait for the builder and check again: follow a moved HEAD, review a clean head again as the same round, else stop with head moved:" "yes" \
  "$(has "If HEAD is still ${HEAD_SHA} but the worktree has uncommitted changes, the PR's head has not moved: the builder is at work in it. The gates read GitHub and the PR's merges, never the worktree, so what they found for ${HEAD_SHA} still holds. The tests this round's line may let you run read the worktree, so drop what they found. Wait for the builder as above, then check again. If HEAD moved by then, follow it as just said. If the worktree is clean at ${HEAD_SHA}, review ${HEAD_SHA} again in this session, as the same round: read the PR body and the review-bot threads again and run what this round's line has you run, then make this check again. Otherwise write ${p}/.swarm/reviews/s1.md with the Write tool holding two lines, \`head: ${HEAD_SHA}\` and \`head moved: <what changed>\`, then stop." "${flat}")"
check "the follow is said once: no review file for the old head, and a second worktree refusal of --next on one head ends it with head moved:" "yes|yes" \
  "$(has "To follow a moved head, write no review file for the head you were on, run the green step below on the new head, then \`review-agent --next\`" "${flat}")|$(has "When --next refuses because the worktree is not at the PR's head or has uncommitted changes, the builder is still at work: wait for its fix with \`${sw} wait --stall --past <the head the green step ran on> s1\`, as above, then follow again from the green step. A second such refusal on the same head ends the follow: write ${p}/.swarm/reviews/s1.md with the Write tool holding two lines, \`head: <the head you were on>\` and \`head moved: <that refusal line>\`, then stop." "${flat}")"
# Every wait on the builder is wait --stall, which a stall steps up with the ladder on, and one that
# ends any other way than idle ends the agent's turn: a tell refused as still working then cannot loop.
check "the brief waits on the builder with wait --stall, carries on when it prints idle or done, and stops when it ends any other way" "yes|yes|yes" \
  "$(has "To wait for the builder, run \`${sw} wait --stall s1\` in the background and wait for it to exit, never a loop of your own." "${flat}")|$(has "It prints \`idle\`, or \`done\` for a builder with no Claude session, once the builder's turn has ended." "${flat}")|$(has "When it ends any other way (\`stalled:\`, \`stuck:\`, a timeout or an error), stop with what it printed, as below" "${flat}")"
# A wait for a fix adds --past <head>, so it ends on the builder's push, not only once its turn ends: if
# a fix wait went back to the plain turn wait, the agent would sit out every turn after a pushed fix.
check "a wait for a fix is the same wait with --past <head>, after a tell the HEAD just before it goes (or before a queued one's delivery wait), which ends on pushed <sha> while the builder's turn may still run, and the agent goes on at once from it" "yes|yes" \
  "$(has "A wait for a fix, at each place this brief names one, is that wait with \`--past <head>\` added, <head> the full sha the fix goes on top of. After a tell, <head> is what \`git rev-parse HEAD\` prints just before the tell goes, or, for a queued tell, just before you wait for its delivery, once the builder's turn has ended: a push the builder made before it had the tell is no fix of it, and would end the wait at once, while one it makes as the delivery lands must still end it. It ends every way the wait above does, and also exits 0 with \`pushed <sha>\` as soon as this worktree is clean at a new commit <sha> that is the PR's head, while the builder's turn may still be running." "${flat}")|$(has "On \`pushed <sha>\`, go on at once with <sha> as the head the builder pushed, as this brief says for a pushed head: its turn need not have ended, and read its pane" "${flat}")"
# The wait before a findings tell and the wait before a queued tell's delivery stay the plain turn wait
# ("as above" is wait --stall s1): with --past, a push would end the first and the tell would queue
# behind the builder's turn, and end the second before the delivery, so the queued tell lands on another head.
check "the wait before a findings tell and the wait before a queued tell's delivery are still the plain wait --stall s1" "yes|yes|yes" \
  "$(has "Otherwise wait before you tell, so the findings go at once and count their round now: wait for the builder as above, then run \`${sw} tell s1 findings ${p}/.swarm/reviews/s1.round.md\`" "${flat}")|$(has "After a queued tell, wait for the builder as above, then for the delivery" "${flat}")|$(has "Every other wait on the builder is the plain wait above. Before a tell it must be" "${flat}")"
check "each wait for a fix uses --past: after findings, after a wording nudge, after a green-step nudge, after a queued tell is delivered, and on --next's worktree refusal" "yes|yes|yes|yes|yes" \
  "$(has "Once the findings are sent, wait for the fix with \`${sw} wait --stall --past <HEAD before the tell> s1\`" "${flat}")|$(has "once the nudge is sent, wait for the fix with \`${sw} wait --stall --past <HEAD before the tell> s1\`" "${flat}")|$(has "After each nudge, wait for the builder's fix with \`${sw} wait --stall --past <HEAD before the tell> s1\`" "${flat}")|$(has "Otherwise the builder has the tell: wait for its fix with \`${sw} wait --stall --past <HEAD before the delivery> s1\`" "${flat}")|$(has "the builder is still at work: wait for its fix with \`${sw} wait --stall --past <the head the green step ran on> s1\`, as above, then follow again from the green step." "${flat}")"
check "guard_rule's waits list names the --past form" "yes" \
  "$(has "Wait with \`${sw} wait --stall <slug>\`, for a fix \`${sw} wait --stall --past <sha> <slug>\`, \`${sw} wait-pr <PR URL>\`" "${flat}")"
# The review file is read as a finished review of its head the moment it exists (review_pass, the
# conductor's wait review-<slug>): a round with findings to fix goes to the round file, which the builder
# is told, and the review file is written only on a pass or a stop, whose file has no ## Findings.
check "the brief writes the review file only on a pass or a stop, tells the round file, never the review file, a stop file has head: and stopped: lines, and declines the builder gives reasons for can pass the round" "yes|yes|yes|yes|0" \
  "$(has "${p}/.swarm/reviews/s1.md is read as a finished review of the head on its \`head:\` line the moment it exists, so write it only when a round passes, or when you stop." "${flat}")|$(has "To stop before a round passes, write ${p}/.swarm/reviews/s1.md with the Write tool holding two lines, \`head: <the PR's head as you last saw it>\` and \`stopped: <why: what tell or wait printed, or that no fix was pushed>\`. Then tell the conductor, which reads no review file:" "${flat}")|$(has "When \`git rev-parse HEAD\` is still the head you reviewed (no fix was committed), and the builder declined each finding you sent with a reason you accept, the round passes on that head, as one with nothing to fix does: log each as declined, with \`--because \"<the builder's reason, one line>\"\`, rebut them in the PR as above, in one comment with each finding and the builder's reason, and do the pass step above on that head, its review listing them under \`## Handled by the review agent\` with those reasons." "${flat}")|$(has "When HEAD is still the same otherwise, stop with \`no fix pushed: <the builder's reply, in one line>\`, as above." "${flat}")|$(grep -c "tell s1 findings ${p}/.swarm/reviews/s1.md" <<< "${flat}" || true)"
# A findings tell herdr sent but did not see taken up fails, yet counts as a round: the agent carries on,
# and resends the findings as a nudge only when the builder's pane shows they never arrived.
# A wait right after the builder's push names the pushed head, since GitHub can still report the old one;
# and the pass file's declined and out-of-scope points sit under the agent's own heading, logged and
# rebutted already.
check "the brief waits on a just-pushed head with wait-pr --head, names the exit for a push that never landed, and ends the green step on a builder idle without a commit" "yes|yes|yes|yes" \
  "$(has "A wait on a head the builder has just pushed is \`${sw} wait-pr --head <that head, from git rev-parse HEAD> ${PR}\`: right after a push GitHub can still report the old head, which the plain wait-pr would call green." "${flat}")|$(has "When HEAD moved, run the green step above on it, with wait-pr --head as there: its first line names the head it waits on, so once it has run on that head the PR has it" "${flat}")|$(has "when wait-pr exits 2 with \`the PR's head is <X>, not <sha>\`, the PR never got the head you named (a push that did not land): never wait on <X> instead; nudge the builder naming both shas, so it pushes again, then wait for it and run wait-pr --head again on its HEAD, which a push alone does not change." "${flat}")|$(has "when the builder goes idle without a commit (\`git rev-parse HEAD\` is still the head you waited on) after a nudge that asked for a fix (after one that asked for a push, run wait-pr --head on that HEAD first, as above, and only a second miss ends the step)" "${flat}")"
# The agent's declined and out-of-scope points go under one heading of its own: it has logged and
# rebutted them, and no ## Declined or ## Out of scope heading asks anyone to again.
check "the brief puts declined and out-of-scope points under one heading of the review agent's own, and has the agent write no ## Declined or ## Out of scope heading" "yes|0|0" \
  "$(has "Under a \`## Handled by the review agent\` heading, the same for each finding you declined, with its reason, and for each point a reviewer raised that only a change to a file outside the touches can fix, marked out of scope; with none, say so. Use no \`## Declined\` or \`## Out of scope\` heading: you have logged and rebutted those already." "${flat}")|$(grep -c "a \`## Declined\` heading" <<< "${flat}" || true)|$(grep -c "a \`## Out of scope\` heading" <<< "${flat}" || true)"
# A tell to a busy builder is queued, not refused (main's tell queue): the brief tells nothing again,
# and waits out the turn the tell was queued behind and its delivery before it waits for the fix.
# shellcheck disable=SC2016 # the brief's command, pinned as the text it prints
check "the brief treats a queued tell as sent later: no second tell, one bounded background command for the delivery, and a stop on a dropped one" "yes|yes|yes|yes|yes" \
  "$(has "A tell to a busy builder is queued, not refused: it prints \`queued: s1 (busy); delivered when its turn ends, so do not tell it again\` and exits 0, and its queue's check sends it once the builder's turn has ended (a findings tell counts its round then, not before). After a queued tell, wait for the builder as above, then for the delivery, with this one command in the background (Bash run_in_background), waiting for it to exit, never a loop of your own:" "${flat}")|$(has 'for i in $(seq 90); do ls '"${p}"'/.swarm/tells/ 2>/dev/null | grep '"'"'^s1\.findings'"'"' | grep -qv -e '"'"'\.sent$'"'"' -e undelivered || break; [ -e '"${p}"'/.swarm/tells/s1.findings.undelivered.md ] && break; sleep 10; done; ls '"${p}"'/.swarm/tells/` (for a queued nudge, `nudge` in place of `findings`, in both places).' "${flat}")|$(has "when \`s1.<kind>.undelivered.md\` appears, which means the check dropped the tell, which \`wait --lead\` tells the lead: stop with that, as below;" "${flat}")|$(has "When tell prints \`queued:\` (the builder took a turn meanwhile), do as above, and tell it nothing more." "${flat}")|$(has "When tell prints \`queued:\`, the nudge goes when the builder's turn ends: do as above." "${flat}")"  # grep-q-pipe: ok, the brief's text
check "the delivery wait has a limit and a stop line, and a delivery that held the story or stepped the build up is seen before the agent waits on the builder, a step-up's new builder with a wait --past for its fix" "yes|yes|yes" \
  "$(has "or after 15 minutes with the marks still there: a check that has not looked for 10 minutes counts as stopped, and \`wait --lead\` then hands its tells to the lead: stop with \`stopped: the queued <kind> tell was not delivered in 15 minutes\`, as below." "${flat}")|$(has "when ${b}/stories/s1.md now has a \`held_for:\` line, stop with \`held for the lead: <that line>\`, as below" "${flat}")|$(has "when ${p}/.swarm/events.tsv gained an \`escalate\` line for s1 since your tell whose outcome starts \`ok (findings-\`, the delivery stepped the build up with the findings in its handover brief: tell it nothing, and wait for the new builder's fix with \`${sw} wait --stall --past <HEAD before the delivery> s1\`, as above." "${flat}")"
check "a builder's decline is logged only when the agent accepts its reason, and is rebutted in the PR" "yes" \
  "$(has "as declined, with the reason that fits and \`--because \"<the builder's reason, one line>\"\`, when the builder declined it with a reason you accept; rebut those in the PR as above, in one comment with each finding and the builder's reason. One it did neither to, or declined with a reason you do not accept, is not logged; the next round raises it again if it still holds." "${flat}")"
check "a findings tell that fails but counts as delivered is sent: never told again, a nudge only if they never arrived" "yes|yes" \
  "$(has "When tell fails but says the findings count as delivered or as a round, herdr sent them: never tell them as findings again." "${flat}")|$(has "if they never arrived, send them as a nudge, which is no round: write ${p}/.swarm/reviews/s1.nudge.md as above holding what ${p}/.swarm/reviews/s1.round.md holds, and run \`${sw} tell s1 nudge ${p}/.swarm/reviews/s1.nudge.md\`. Then wait on it as below." "${flat}")"
check "a round with nothing to fix is a pass that marks the draft ready and hands the PR on, and the agent still never edits, commits or pushes" "yes|yes|yes|yes" \
  "$(has "A round with nothing to fix is a pass, of ${HEAD_SHA}, the head on ${p}/.swarm/reviews/s1.md's \`head:\` line. Write the review to ${p}/.swarm/reviews/s1.md first" "${flat}")|$(has "Then hand the PR on. The builder opened it as a draft, which nobody can merge, so first run \`${sw} _pr-ready s1 ${PR}\`." "${flat}")|$(has "Then run \`${sw} review s1 --head ${HEAD_SHA} ${PR}\`, which puts the story in review." "${flat}")|$(has "Never edit, commit or push here: the builder changes the code." "${flat}")"
# The conductor's wait ends once the review file exists, and once the PR merges, the merge's reconcile
# (run from the review pane) retires the agent and removes its worktree: on a pass the file comes
# first, and nothing runs in the worktree once merge has exited.
check "on a pass the review file is written before the handoff, and nothing runs in the worktree after it" "yes|yes" \
  "$(python3 -c 'import sys; t = sys.argv[1]; a = t.find(sys.argv[2]); b = t.find(sys.argv[3]); print("yes" if 0 <= a < b else "no")' "${flat}" "Write the review to ${p}/.swarm/reviews/s1.md first" "review s1 --head ${HEAD_SHA}")|$(has "Once the last of these commands has exited, run nothing more in this worktree (a merge removes it): reply with ${p}/.swarm/reviews/s1.md, what the last command printed, and the PR body's \`codex skipped: <why>\` line when it has one, then stop." "${flat}")"
check "the brief leaves no finding for the conductor to decline or send" "0|0" \
  "$(grep -c 'the conductor can decline' <<< "${flat}" || true)|$(grep -c 'The conductor sends it' <<< "${flat}" || true)"
# Findings that are all wording go as a nudge, no round, and the pushed head is rechecked on its diff
# alone; a refused recheck counts the round, and --next runs the full round (#560 spent a round on two).
check "the brief sends all-wording findings as a nudge, rechecks the pushed head with --recheck, hands the PR on after its pass, and runs --next on its refusal" "yes|yes|yes|yes" \
  "$(has "When every finding to fix is wording (a comment, doc or error-text line that misstates the code) and each cites the one file:line it rewrites, send them as a wording nudge in place of the findings tell below: a nudge is no round, so the ladder does not move. Write ${p}/.swarm/reviews/s1.nudge.md as above holding what ${p}/.swarm/reviews/s1.round.md holds, wait for the builder as above, run \`${sw} tell s1 nudge ${p}/.swarm/reviews/s1.nudge.md\`, and from there go on as below for a findings tell, a \`queued:\` one included: once the nudge is sent, wait for the fix with \`${sw} wait --stall --past <HEAD before the tell> s1\`, as above." "${flat}")|$(has "Once that head is green and triaged with nothing to nudge, after a wording nudge run \`${sw} review-agent --recheck s1 ${PR} <the head you reviewed> <each file:line ${p}/.swarm/reviews/s1.round.md cites>\`, each path relative to the repo root (never under the worktree's path), which counts no round." "${flat}")|$(has "When it prints \`wording recheck passed\`, it has written ${p}/.swarm/reviews/s1.md, a pass of the head it names: do the pass step above from \`Then hand the PR on\`, with that head in place of ${HEAD_SHA}." "${flat}")|$(has "When it refuses naming \`review-agent --next\` (the diff changes more than those lines, say), a full round is due, and the refusal counts the round the nudge did not. Then, or after a findings tell, run \`${sw} review-agent --next s1 ${PR}\`" "${flat}")"
check "a started review agent records the head it reviews, so watch and next do not call the PR queued" "${HEAD_SHA}" \
  "$(cat "${p}/.swarm/reviews/s1.head")"
check "events.tsv gains a review-agent line whose target is s1 (the newest, after the refusals'), with round=1, the round it starts" "s1	ok ~~ round=1" \
  "$(awk -F'\t' '$2 == "review-agent" { l = $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)"

# --- A refused second start leaves the findings file and the brief as they were.
echo "head: ${HEAD_SHA} FINDINGS-KEPT" > "${p}/.swarm/reviews/s1.md"; echo BRIEF-KEPT >> "${p}/.swarm/briefs/review-s1.md"
echo mark >> "${ROOT}/herdr.log"
check "with review-s1 still working, review-agent s1 fails, starts nothing, and keeps its findings file and brief" "1|0|yes|yes" \
  "$(set +e; run review-agent s1 "${PR}" >/dev/null; echo "$?")|$(started)|$(has FINDINGS-KEPT "$(cat "${p}/.swarm/reviews/s1.md")")|$(has BRIEF-KEPT "$(cat "${p}/.swarm/briefs/review-s1.md")")"

# --- Four at once: each start returns while every agent still works (herdr's wait would block),
# and each is waited on alone.
# s2's build stacked on s1 (#215's stacked event, then its story line).
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T10:00:00Z stacked s2 - "ok (on s1)" 2026-10-16T10:01:00Z story s2 - ok >> "${p}/.swarm/events.tsv"
# s3's builder was sent findings once since its build started (one before it, from an older build,
# does not count), then stepped up, which keeps its PR: its review is round 2. s4 is on round 2 too,
# with no step-up.
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T09:00:00Z tell:findings s3 - ok 2026-10-16T10:00:00Z story s3 - ok \
  2026-10-16T10:30:00Z tell:findings s3 - ok 2026-10-16T10:40:00Z escalate s3 - ok \
  2026-10-16T10:00:00Z story s4 - ok 2026-10-16T10:30:00Z tell:findings s4 - ok >> "${p}/.swarm/events.tsv"
back=""; echo "head: STALE" > "${p}/.swarm/reviews/s2.md"
# s3 is risk: high, so its brief holds a codex skip alone for the lead (the codex skipped hold case below).
awk '{ print } /^kind: code$/ { print "risk: high" }' "${b}/stories/s3.md" > "${b}/stories/s3.md.new" && mv "${b}/stories/s3.md.new" "${b}/stories/s3.md"
# With the ladder on, the briefs say what a step-up printed by wait-pr means.
echo "escalate_ladder = sonnet,opus" > "${p}/.claude/swarm/config"
for s in s2 s3 s4; do back+="${s}:$(start "${s}") "; done
: > "${p}/.claude/swarm/config"
check "a start removes the story's findings file from an earlier head, and leaves no copy aside, so its wait cannot end on it" "no|no" \
  "$([[ -e "${p}/.swarm/reviews/s2.md" ]] && echo yes || echo no)|$([[ -e "${p}/.swarm/reviews/s2.md.prev" ]] && echo yes || echo no)"
check "review-agent s2 to s4 each return within 10s while no review is done" "s2:back:0 s3:back:0 s4:back:0 " "${back}"
check "a stacked story's brief leaves its parents' code out; another's says nothing of stacking" "yes|yes|0" \
  "$(has "This story is stacked on s1: their branches (origin/story/s1) are in its diff against origin/main" "$(cat "${p}/.swarm/briefs/review-s2.md")")|$(has "it is neither a finding nor out of scope" "$(cat "${p}/.swarm/briefs/review-s2.md")")|$(grep -c stacked "${p}/.swarm/briefs/review-s3.md" || true)"
r1="$(cat "${p}/.swarm/briefs/review-s1.md")"; r3="$(cat "${p}/.swarm/briefs/review-s3.md")"; r4="$(cat "${p}/.swarm/briefs/review-s4.md")"
# The codex skipped hold case: board-pr-switch (risk: high) merged with no reviewer having read its
# diff, its body's `codex skipped:` line passed on as the only record. A risk: high story's brief stops
# on a skip alone, and still passes a fallback's review; another story's still passes the skip. If the
# gate stops reading the story's risk, or holds every story, this goes red.
SKIP_PASS="A \`codex skipped: <why>\` line passes this gate too, though no codex reviewed the diff: you still do not read it, and pass the line on instead, as your review's second line and in your reply, so whoever merges sees it."
SKIP_HOLD="stop with \`stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)\`, as above, so the merge waits until a reviewer has read it."
FALLBACK_PASS="It records the loop when it names a codex run that came back clean, a \`codex skipped: <why>\` line or a \`reviewed by fallback <model>: <why>\` line."
f1="$(tr -s '[:space:]' ' ' <<< "${r1}")"; f3="$(tr -s '[:space:]' ' ' <<< "${r3}")"
check "a risk: high story's brief stops on a codex skip alone, with the stopped: line, and never passes it on" "yes|no" \
  "$(has "${SKIP_HOLD}" "${f3}")|$(grep -qF -- "${SKIP_PASS}" <<< "${f3}" && echo yes || echo no)"
check "a story without risk: high still passes a codex skip on, never stops on it, and its skip rule is not the risk: high story's" "yes|no|differs" \
  "$(has "${SKIP_PASS}" "${f1}")|$(grep -qF -- "stopped: no reviewer read the diff" <<< "${f1}" && echo yes || echo no)|$([[ "$(grep -cF -- "${SKIP_PASS}" <<< "${f1}")" != "$(grep -cF -- "${SKIP_PASS}" <<< "${f3}")" ]] && echo differs || echo same)"
check "a risk: high story's brief still passes a reviewed by fallback line" "yes|yes" \
  "$(has "${FALLBACK_PASS}" "${f3}")|$(has "This story is risk: high, so a \`codex skipped: <why>\` line passes this gate only beside a codex run that came back clean or a \`reviewed by fallback <model>: <why>\` line." "${f3}")"
# The review agent runs no codex on any round, and no /code-review: the builder ran codex. If a round's
# brief runs codex-review or asks for /code-review again, this goes red.
check "round 1's brief, for a PR that changes code, runs no codex-review and no /code-review, and its round line names the gates" "0|yes|no" \
  "$(grep -c " codex-review " <<< "${r1}" || true)|$(has "$(round_line 1)" "$(tr -s '[:space:]' ' ' <<< "${r1}")")|$(grep -qF "/code-review" <<< "${r1}" && echo yes || echo no)"
check "a round after a step-up is still round 2, and runs no codex" "0|yes|yes|no" \
  "$(grep -c " codex-review " <<< "${r3}" || true)|$(has "review round 2 of the story" "${r3}")|$(has "$(round_line 2)" "${r3}")|$(grep -qF "/code-review" <<< "${r3}" && echo yes || echo no)"
# A step-up from wait-pr leaves no head to review (stop with head moved:); one that failed after the
# builder closed leaves no builder to nudge (stop with that line as the one finding, which tell refuses).
check "with escalate_ladder set, the brief says a stepped-up build gets no nudge and ends the review, and a step-up failed partway ends it with that line as its finding" "yes|yes" \
  "$(has "When it also prints \`stepped up: s4\`, the build's red heads handed it to the next model on the escalation ladder, and the head it waited on is gone: send no nudge; write ${p}/.swarm/reviews/s4.md with the Write tool holding two lines, \`head: <the head wait-pr waited on>\` and \`head moved: <that stepped up: line>\`, then stop." "$(tr -s '[:space:]' ' ' <<< "${r4}")")|$(has "When it prints \`step-up failed: s4\` instead, the builder was closed and no new one runs, so no nudge can reach it: write ${p}/.swarm/reviews/s4.md with the Write tool holding \`head: <the head wait-pr waited on>\`, a \`## Findings\` heading with that \`step-up failed:\` line as its one item, and a \`## Handled by the review agent\` heading with \`none\`, then stop." "$(tr -s '[:space:]' ' ' <<< "${r4}")")"
check "with escalate_ladder set, the brief's builder wait says a stalled build stepped up, or a step-up still running, is waited on again, and one stepped up after the findings were told gets the round file as a nudge, then a wait --past for its fix" "yes|yes" \
  "$(has "When it prints \`stepped up: s4\`, the stalled build went to the next model on the escalation ladder, and when it prints \`stepping up: s4\`, another step-up or a restart of it is running: in both cases, wait on it the same way." "$(tr -s '[:space:]' ' ' <<< "${r4}")")|$(has "A build stepped up after this round's findings were told has none of them in its handover brief (that brief pastes ${p}/.swarm/reviews/s4.md, which holds no findings to fix): once the new builder is idle, send it ${p}/.swarm/reviews/s4.round.md as a nudge, which is no round (write ${p}/.swarm/reviews/s4.nudge.md as below holding what ${p}/.swarm/reviews/s4.round.md holds, then \`${sw} tell s4 nudge ${p}/.swarm/reviews/s4.nudge.md\`), and wait for its fix with \`${sw} wait --stall --past <HEAD before the tell> s4\`, as below." "$(tr -s '[:space:]' ' ' <<< "${r4}")")"
check "round 2 runs no codex either" "0|yes|yes|no" \
  "$(grep -c " codex-review " <<< "${r4}" || true)|$(has "review round 2 of the story" "${r4}")|$(has "$(round_line 2)" "${r4}")|$(grep -qF "/code-review" <<< "${r4}" && echo yes || echo no)"
check "herdr lists review-s1 to review-s4 working at once" "review-s1 working|review-s2 working|review-s3 working|review-s4 working" "$(working)"
# done_review <slug> — the agent writes its findings file, then goes idle.
done_review() { echo "head: ${HEAD_SHA}" > "${p}/.swarm/reviews/$1.md"; done_agent "review-$1"; }
done_review s3
check "the stub's log shows four starts before any review is marked done" "4" \
  "$(awk '/^done / { exit } /^agent start review-s[1-4] / { n++ } END { print n + 0 }' "${ROOT}/herdr.log")"
check "with review-s3 done first, wait review-s3 returns idle" "idle" "$(run wait review-s3 5000)"
check "while the other three still work: a wait on review-s1 times out busy" "busy|1" \
  "$(set +e; o="$(run wait review-s1 600 2>/dev/null)"; echo "${o}|$?")"
check "and herdr still lists them working" "review-s1 working|review-s2 working|review-s4 working" "$(working review-s3)"
for s in s1 s2 s3 s4; do
  check "review-${s}'s brief names only its own story's reviews file" "${p}/.swarm/reviews/${s}.md" \
    "$(grep -o "${p}/.swarm/reviews/[a-z0-9-]*\.md" "${p}/.swarm/briefs/review-${s}.md" | sort -u | paste -sd' ' -)"
done
# An idle review agent with no findings file has not finished (its waits run in the background):
# wait holds on until the file is written or the timeout.
done_agent review-s4
check "an idle review-s4 with no findings file is still waited on, to the timeout, and then fails" "yes|yes|1" \
  "$(t0=${SECONDS}; o="$(SWARM_CONDUCTOR_POLL=1 run wait review-s4 2500)"; rc=$?; echo "$(has "idle with no findings file" "${o}")|$( (( SECONDS - t0 >= 2 )) && echo yes || echo no)|${rc}")"
echo mark >> "${ROOT}/herdr.log"
check "and review-agent s4 again refuses to replace it while it has no findings file, starting nothing" "1|yes|0" \
  "$(set +e; o="$(run review-agent s4 "${PR}")"; echo "$?|$(has "review-s4 is still reviewing" "${o}")")|$(started)"
for s in s1 s2; do done_review "${s}"; done
wait

# fast_wait <name> — wait on <name> (10s timeout, polling each second): its state, and fast when it
# returned within 5s, well before a wait held to the timeout would (a wait costs nearly 2s on a slow
# machine).
fast_wait() {
  local t0=${SECONDS} o
  o="$(SWARM_CONDUCTOR_POLL=1 run wait "$1" 10000)"
  echo "${o}|$( (( SECONDS - t0 < 5 )) && echo fast || echo slow)"
}
# --- A slug long enough that review-<slug> is cut at 32 characters: its wait still finds the file.
sl=s5-a-long-slug-past-the-name-cut
sed "s/s4/${sl}/g" "${b}/stories/s4.md" > "${b}/stories/${sl}.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${sl}" "${ROOT}/svc-wt/${sl}" origin/main
check "review-agent on a long slug returns at once" "back:0" "$(start "${sl}")"
cut="$(run _name "review-${sl}")"
echo "head: ${HEAD_SHA}" > "${p}/.swarm/reviews/${sl}.md"; done_agent "${cut}"
check "its name is cut, and wait review-<long slug> returns once the full slug's file exists" "yes|idle|fast" \
  "$([[ ${#cut} -eq 32 && "review-${sl}" != "${cut}" ]] && echo yes || echo no)|$(fast_wait "review-${sl}")"
# --- A builder whose slug starts review- is waited on as a builder, not held for a findings file.
echo brief > "${ROOT}/builder-brief.md"
run agent e review-s9 "${ROOT}/svc" code "${ROOT}/builder-brief.md" >/dev/null || { echo "FAIL agent review-s9 failed"; exit 1; }
done_agent review-s9
check "a code agent named review-s9, idle, is not held for a findings file" "idle|fast" "$(fast_wait review-s9)"
# --- Two slugs whose review agents' names share their first 32 characters (#819 and #828): herdr
# would hold both as review-review-pane-closes-after-, so the second start is refused, naming both
# and the limit, rather than reading the first agent as its own review still running.
cm=review-pane-closes-after-merge; ch=review-pane-closes-after-handover
for s in "${cm}" "${ch}"; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
done
check "review-agent ${cm} returns at once, its agent still working" "back:0" "$(start "${cm}")"
CLASH="review-${ch} would run as review-review-pane-closes-after-, its first 32 characters (herdr's limit on an agent name), and review-${cm} already runs under that name; nothing was started"
echo mark >> "${ROOT}/herdr.log"
check "review-agent ${ch}, whose agent name cuts to the same 32 characters, refuses naming both and the limit, not as still reviewing, and starts nothing" "1|yes|no|0" \
  "$(set +e; o="$(run review-agent "${ch}" "${PR}")"; echo "$?|$(has "review-agent: ${CLASH}" "${o}")|$(grep -qF "still reviewing" <<< "${o}" && echo yes || echo no)")|$(started)"
check "swarm.sh agent refuses review-${ch} the same way, starting nothing" "1|yes|0" \
  "$(set +e; o="$(run agent e "review-${ch}" "${ROOT}/svc-wt/${ch}" review "${ROOT}/builder-brief.md")"; echo "$?|$(has "agent: ${CLASH}" "${o}")")|$(started)"
echo "head: ${HEAD_SHA}" > "${p}/.swarm/reviews/${cm}.md"; done_agent review-review-pane-closes-after-

# --- A start herdr refuses leaves the last review's findings file as it was.
sed "s/s4/s6/g" "${b}/stories/s4.md" > "${b}/stories/s6.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/s6 "${ROOT}/svc-wt/s6" origin/main
echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/s6.md"; touch "${ROOT}/startfail"
check "when herdr cannot start review-s6, review-agent fails and s6's last findings file is put back" "1|head: OLD-REVIEW|no" \
  "$(set +e; run review-agent s6 "${PR}" >/dev/null; echo "$?")|$(cat "${p}/.swarm/reviews/s6.md")|$([[ -e "${p}/.swarm/reviews/s6.md.prev" ]] && echo yes || echo no)"
rm "${ROOT}/startfail"
# --- A pane whose shell never takes the agent's environment: review-agent's own 3 starts, one pane each.
# start_agent's fresh-pane retry stays off inside them (OUTER_START_RETRY), so 3 panes, not 6.
sed "s/s4/cold1/g" "${b}/stories/s4.md" > "${b}/stories/cold1.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/cold1 "${ROOT}/svc-wt/cold1" origin/main
echo mark >> "${ROOT}/herdr.log"; touch "${ROOT}/envmiss"
check "when review-cold1's pane never takes the environment, review-agent fails after 3 panes and no fresh-pane retry inside a start" "1|3|no" \
  "$(set +e; o="$(run review-agent cold1 "${PR}")"; echo "$?|$(started)|$(grep -q 'tried once more' <<< "${o}" && echo yes || echo no)")"
rm "${ROOT}/envmiss"
# --- A start that fails once review-<slug>'s pane exists. herdr surely sent nothing: the pane is
# closed, the last review put back, and a new start is not refused as still reviewing.
for s in s8 s10 s11; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
  echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/${s}.md"
done
echo fail > "${ROOT}/prompt"; touch "${ROOT}/done/review-s8"   # a new agent with no brief is idle
check "when herdr sends review-s8 no brief, review-agent closes its pane, fails and puts s8's last findings back" "1|yes|head: OLD-REVIEW|no|no|" \
  "$(set +e; o="$(run review-agent s8 "${PR}")"; echo "$?|$(has "is closed)" "${o}")")|$(cat "${p}/.swarm/reviews/s8.md")|$([[ -e "${p}/.swarm/reviews/s8.md.prev" ]] && echo yes || echo no)|$([[ -e "${p}/.swarm/reviews/s8.head" ]] && echo yes || echo no)|$(working | tr '|' '\n' | grep review-s8 || true)"
rm "${ROOT}/prompt"
check "and review-agent s8 again starts it" "back:0|${HEAD_SHA}" "$(start s8)|$(cat "${p}/.swarm/reviews/s8.head" 2>/dev/null)"
# The brief may have gone out: herdr's reply could not be read, and the agent reads working. It runs,
# so the last review stays aside, its head goes on record, and its wait holds for a new file.
echo unread > "${ROOT}/prompt"
check "when review-s10's brief may or may not have gone out and it works, review-agent exits 0, says it runs, and the old findings stay aside" "0|yes|no|head: OLD-REVIEW|${HEAD_SHA}" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s10 "${PR}")"; echo "$?|$(has "the agent is running" "${o}")")|$([[ -e "${p}/.swarm/reviews/s10.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/s10.md.prev")|$(cat "${p}/.swarm/reviews/s10.head" 2>/dev/null)"
# Sent twice and not taken up, the agent idle: it may have the brief, so the old findings stay aside,
# but review-agent fails, with no head on record, and says how to clear the pane.
echo sent > "${ROOT}/prompt"; touch "${ROOT}/getidle" "${ROOT}/done/review-s11"
check "when review-s11's brief was not taken up after 2 tries, review-agent fails, says to close the pane, keeps the old findings aside and records no head" "1|yes|yes|no|head: OLD-REVIEW|no" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s11 "${PR}")"; echo "$?|$(has "may have its brief" "${o}")|$(has "herdr pane close" "${o}")")|$([[ -e "${p}/.swarm/reviews/s11.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/s11.md.prev")|$([[ -e "${p}/.swarm/reviews/s11.head" ]] && echo yes || echo no)"
# A .prev an earlier unclear start left, with no findings file now, is the last real review: a failed
# start neither puts it back nor removes it.
sed "s/s4/s12/g" "${b}/stories/s4.md" > "${b}/stories/s12.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/s12 "${ROOT}/svc-wt/s12" origin/main
echo "head: OLDER-REVIEW" > "${p}/.swarm/reviews/s12.md.prev"; echo fail > "${ROOT}/prompt"; touch "${ROOT}/done/review-s12"
check "a failed start of review-s12 leaves an earlier start's findings aside, neither put back nor removed, and says so" "1|yes|no|head: OLDER-REVIEW" \
  "$(set +e; o="$(run review-agent s12 "${PR}")"; echo "$?|$(has "the last review is kept aside in ${p}/.swarm/reviews/s12.md.prev" "${o}")")|$([[ -e "${p}/.swarm/reviews/s12.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/s12.md.prev" 2>/dev/null)"
rm "${ROOT}/prompt" "${ROOT}/getidle"
# With no pane left, an error that says the brief may have gone out still fails and puts the file back.
sed "s/s4/s13/g" "${b}/stories/s4.md" > "${b}/stories/s13.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/s13 "${ROOT}/svc-wt/s13" origin/main
echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/s13.md"; echo unreadgone > "${ROOT}/prompt"
check "when review-s13's brief may have gone out but its pane is gone, review-agent fails and puts the findings back" "1|head: OLD-REVIEW|no" \
  "$(set +e; SWARM_SLEEP_SCALE=0.02 run review-agent s13 "${PR}" >/dev/null; echo "$?")|$(cat "${p}/.swarm/reviews/s13.md")|$([[ -e "${p}/.swarm/reviews/s13.md.prev" ]] && echo yes || echo no)"
rm "${ROOT}/prompt"
# A definite no-send to an agent waiting on a startup question is no review: its pane is closed, and
# the findings go back. So is an unclear start whose session is gone.
for s in s14 s15; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
  echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/${s}.md"
done
echo blocked > "${ROOT}/prompt"; touch "${ROOT}/waiting/review-s14"
check "when herdr sends review-s14 no brief while it waits on a question, review-agent closes it, fails, puts the findings back and records no head" "1|yes|head: OLD-REVIEW|no|no" \
  "$(set +e; o="$(run review-agent s14 "${PR}")"; echo "$?|$(has "is closed)" "${o}")")|$(cat "${p}/.swarm/reviews/s14.md")|$([[ -e "${p}/.swarm/reviews/s14.md.prev" ]] && echo yes || echo no)|$([[ -e "${p}/.swarm/reviews/s14.head" ]] && echo yes || echo no)"
echo unread > "${ROOT}/prompt"; touch "${ROOT}/gone/review-s15"
check "when review-s15's start is unclear but its session is gone, review-agent closes it, fails and puts the findings back" "1|yes|head: OLD-REVIEW|no" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s15 "${PR}")"; echo "$?|$(has "is closed)" "${o}")")|$(cat "${p}/.swarm/reviews/s15.md")|$([[ -e "${p}/.swarm/reviews/s15.head" ]] && echo yes || echo no)"
rm "${ROOT}/prompt"
# An unclear start whose pane is gone, after its agent wrote a review of the new head: that review
# stays, and the old one stays aside.
for s in s16 s17; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
  echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/${s}.md"
done
echo unreadgone > "${ROOT}/prompt"; touch "${ROOT}/quick"
check "when review-s16's pane is gone after it wrote a new review, review-agent fails, keeps the new review, and the old one stays aside" "1|head: NEW-REVIEW|head: OLD-REVIEW" \
  "$(set +e; SWARM_SLEEP_SCALE=0.02 run review-agent s16 "${PR}" >/dev/null; echo "$?")|$(cat "${p}/.swarm/reviews/s16.md")|$(cat "${p}/.swarm/reviews/s16.md.prev" 2>/dev/null)"
rm "${ROOT}/quick"
# An unclear start while herdr cannot list its agents: no answer is not no pane, so the old review
# stays aside and the state is said to be unknown.
echo unreadunlisted > "${ROOT}/prompt"
check "when herdr cannot list agents after review-s17's unclear start, review-agent fails, says its state is unknown, and keeps the old review aside" "1|yes|no|head: OLD-REVIEW" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s17 "${PR}")"; echo "$?|$(has "its state is unknown" "${o}")")|$([[ -e "${p}/.swarm/reviews/s17.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/s17.md.prev" 2>/dev/null)"
rm -f "${ROOT}/prompt" "${ROOT}/listfail"

# An unclear start whose agent took the brief, though herdr never said so: the session's log has it,
# and the agent sits idle (its waits run). review-agent returns 0 and records the head. s18's session
# is not listed (gone) while the brief goes, which is the old start reading's blind spot; s19's log
# gets the brief only after the start's reads, so only the failure's own check finds it.
for s in s18 s19 s20 s21; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
  echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/${s}.md"
done
echo unreadlogged > "${ROOT}/prompt"; touch "${ROOT}/getidle" "${ROOT}/done/review-s18" "${ROOT}/gone/review-s18"
check "when review-s18's session took the brief (it is in the log) though herdr read no reply, review-agent exits 0, closes nothing, records the head and drops the old findings" "0|no|${HEAD_SHA}|no" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s18 "${PR}")"; echo "$?|$(grep -qF 'is closed)' <<< "${o}" && echo yes || echo no)")|$(cat "${p}/.swarm/reviews/s18.head" 2>/dev/null)|$([[ -e "${p}/.swarm/reviews/s18.md" ]] && echo yes || echo no)"
echo latelog > "${ROOT}/prompt"; touch "${ROOT}/done/review-s19"
check "when review-s19 sits idle with the brief in its session log after the start's reads, review-agent exits 0 and records the head" "0|yes|${HEAD_SHA}" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s19 "${PR}")"; echo "$?|$(has "the agent is running" "${o}")")|$(cat "${p}/.swarm/reviews/s19.head" 2>/dev/null)"
# The same idle agent whose log has no brief did not take it: that start still fails.
rm -f "${ROOT}/sentprompt" "${ROOT}/latelogged"; echo unread > "${ROOT}/prompt"; touch "${ROOT}/done/review-s20"
check "when review-s20 sits idle and its log has no brief, review-agent still fails, and records no head" "1|yes|no" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s20 "${PR}")"; echo "$?|$(has "may have its brief" "${o}")")|$([[ -e "${p}/.swarm/reviews/s20.head" ]] && echo yes || echo no)"
# An idle agent that took the brief and then stopped on an expired login runs nothing: that start fails.
echo latelog > "${ROOT}/prompt"; touch "${ROOT}/authfail" "${ROOT}/done/review-s21"
check "when review-s21 took the brief and stopped on an expired login, review-agent fails, says so, and records no head" "1|yes|no" \
  "$(set +e; o="$(SWARM_SLEEP_SCALE=0.02 run review-agent s21 "${PR}")"; echo "$?|$(has "took its brief and stopped on an expired login" "${o}")")|$([[ -e "${p}/.swarm/reviews/s21.head" ]] && echo yes || echo no)"
rm -f "${ROOT}/sentprompt" "${ROOT}/latelogged" "${ROOT}/authfail"
rm -f "${ROOT}/prompt" "${ROOT}/getidle"

# --- An agent that writes its findings before review-agent returns keeps them: only the last
# review's file is removed.
sed "s/s4/s7/g" "${b}/stories/s4.md" > "${b}/stories/s7.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/s7 "${ROOT}/svc-wt/s7" origin/main
echo "head: OLD-REVIEW" > "${p}/.swarm/reviews/s7.md"; touch "${ROOT}/quick"
check "a review written while its brief is delivered survives the start, and the old one is gone" "back:0|head: NEW-REVIEW|no" \
  "$(start s7)|$(cat "${p}/.swarm/reviews/s7.md" 2>/dev/null)|$([[ -e "${p}/.swarm/reviews/s7.md.prev" ]] && echo yes || echo no)"
rm "${ROOT}/quick"

# --- review-agent --next: review-n1's next round, run from its own pane in the same session.
for s in n1 n2; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
done
# Started in the foreground, so its pane is on record (and its files written) before the checks below.
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T11:00:00Z story n1 - ok >> "${p}/.swarm/events.tsv"
check "review-agent n1 starts review-n1 for round 1" "0" "$(set +e; run review-agent n1 "${PR}" >/dev/null; echo "$?")"
NP="$(awk '$1 == "review-n1" { p = $2 } END { print p }' "${ROOT}/agents")"
check "review-n1 has a pane on record" "yes" "$([[ -n "${NP}" ]] && echo yes || echo no)"
echo "head: ${HEAD_SHA} ROUND-ONE" > "${p}/.swarm/reviews/n1.md"; done_agent review-n1
echo mark >> "${ROOT}/herdr.log"; was="$(reviews_now)"
check "review-n1's start left the PR's head in n1.head, so the refusals below see an unmoved head" "${HEAD_SHA}" "$(cat "${p}/.swarm/reviews/n1.head")"
check "--next before any findings tell refuses, as round 1 is a plain review-agent start, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "there is no next round" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# --- A push during round 1, with no findings tell since: --next follows the new head as round 1 again,
# once the worktree is at it with nothing uncommitted (AtHead's refusals, changing nothing, until then).
NWT="${ROOT}/svc-wt/n1"; H2="$("${GIT[@]}" -C "${NWT}" commit-tree "HEAD^{tree}" -p HEAD -m h2)"; echo "${H2}" > "${ROOT}/head"
check "a moved head with the worktree behind it is refused as review_at_head refuses it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "n1's worktree is at ${HEAD_SHA}, not the PR's head ${H2}" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
"${GIT[@]}" -C "${NWT}" reset -q --hard "${H2}"; echo wip > "${NWT}/wip.txt"
check "a moved head with uncommitted changes in the worktree is refused as review_at_head refuses it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "n1's worktree has uncommitted changes, so it is not the PR's head ${H2}" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${NWT}/wip.txt"
check "a moved head during round 1, with no findings tell since: --next exits 0 and prints round 1 again, naming both heads, the round-1 line and dropped-lines on the new head" "0|yes|yes|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "Review round 1 of story n1 again: ${PR}'s head moved from ${HEAD_SHA} to ${H2}" "${o}")|$(has "review ${PR} at its new head ${H2}" "${o}")|$(has "$(round_line 1)" "${o}")|$(has "dropped-lines o/svc 1 ${H2} main" "${o}")")"
check "and it leaves the new head in n1.head and the old findings at n1.md.prev, and starts no agent" "${H2}|no|head: ${HEAD_SHA} ROUND-ONE|0" \
  "$(cat "${p}/.swarm/reviews/n1.head")|$([[ -e "${p}/.swarm/reviews/n1.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/n1.md.prev")|$(started)"
check "events.tsv logs the follow as review-agent:next n1 ok (round 1), with round=1" "review-agent:next	n1	ok (round 1) ~~ round=1" \
  "$(awk -F'\t' '$3 == "n1" && $2 ~ /^review-agent/ { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)"
# Back to round 1's head and files for the checks below: the follow is a round-1 start, as the start was.
"${GIT[@]}" -C "${NWT}" reset -q --hard "${HEAD_SHA}"; echo "${HEAD_SHA}" > "${ROOT}/head"
echo "${HEAD_SHA}" > "${p}/.swarm/reviews/n1.head"; echo "head: ${HEAD_SHA} ROUND-ONE" > "${p}/.swarm/reviews/n1.md"
rm -f "${p}/.swarm/reviews/n1.md.prev"; echo mark >> "${ROOT}/herdr.log"; was="$(reviews_now)"
# A head that reads as moved once, then is back at n1.head's when AtHead reads it: nothing to follow.
echo "${H2}" > "${ROOT}/headonce"
check "a head back at n1.head's by review_at_head's read is refused, naming it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "${PR}'s head is back at ${HEAD_SHA}, the head round 1 of n1 started on" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T11:30:00Z tell:findings n1 - ok >> "${p}/.swarm/events.tsv"
check "--next from another pane refuses, naming review-n1's pane, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID=w:999 run review-agent --next n1 "${PR}")"; echo "$?|$(has "only review-n1, in its pane ${NP}" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
check "--next with no review-n2 listed refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n2 "${PR}")"; echo "$?|$(has "herdr lists no review-n2" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
echo 0123456789abcdef0123456789abcdef01234567 > "${ROOT}/head"
check "--next with the worktree off the PR's head refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "not the PR's head 0123456789abcdef" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
echo "${HEAD_SHA}" > "${ROOT}/head"
printf '%s\n' --- "status: ready" "kind: code" --- > "${b}/stories/review-n1.md"
check "--next with a board story named review-n1 refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "the board has a story named review-n1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${b}/stories/review-n1.md"; touch "${ROOT}/listfail"
check "--next when herdr cannot list its agents says to run --next again, not to start a review agent, and changes no file under .swarm/reviews" "1|yes|no|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "run swarm.sh review-agent --next n1 <PR URL> again once herdr answers" "${o}")|$(grep -qF "start one with" <<< "${o}" && echo yes || echo no)")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${ROOT}/listfail"; echo wip > "${ROOT}/svc-wt/n1/wip.txt"
check "--next with uncommitted work refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "has uncommitted changes" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${ROOT}/svc-wt/n1/wip.txt"; echo STALE > "${p}/.swarm/reviews/n1.head"
o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")" || echo "FAIL review-agent --next n1 exited non-zero: ${o}"
check "after one ok findings tell, --next from review-n1's pane prints round 2 as a plain next round, not a follow, and its round line" "yes|yes" \
  "$(has "Review round 2 of story n1: review ${PR} at its new head" "${o}")|$(has "$(round_line 2)" "${o}")"
check "and it writes the PR's head, moves n1.md to n1.md.prev, and starts no agent" "${HEAD_SHA}|no|head: ${HEAD_SHA} ROUND-ONE|0" \
  "$(cat "${p}/.swarm/reviews/n1.head")|$([[ -e "${p}/.swarm/reviews/n1.md" ]] && echo yes || echo no)|$(cat "${p}/.swarm/reviews/n1.md.prev")|$(started)"
check "events.tsv gets review-agent:next n1 ok (round 2), with round=2 to match, and no review-agent line for it" "review-agent:next	n1	ok (round 2) ~~ round=2|1" \
  "$(awk -F'\t' '$3 == "n1" && $2 ~ /^review-agent/ { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)|$(awk -F'\t' '$2 == "review-agent" && $3 == "n1"' "${p}/.swarm/events.tsv" | wc -l | tr -d ' ')"
check "with review-n1 live and no findings file, a plain review-agent n1 still refuses, starting nothing" "1|yes|0" \
  "$(set +e; o="$(run review-agent n1 "${PR}")"; echo "$?|$(has "review-n1 is still reviewing" "${o}")")|$(started)"
# Round 2's review is written; a second --next with no findings tell since would put it aside unread.
echo "head: ${HEAD_SHA} ROUND-TWO" > "${p}/.swarm/reviews/n1.md"; was="$(reviews_now)"
check "a second --next with no findings tell since refuses and keeps round 2's review" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "round 2 of n1 has started already" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# A push during round 2, with no findings tell since: round 2 again, not round 3, logged as round 2.
"${GIT[@]}" -C "${NWT}" reset -q --hard "${H2}"; echo "${H2}" > "${ROOT}/head"
check "a head that moves during round 2 gets round 2 again, not round 3, and the old findings go aside" "0|yes|no|${H2}|head: ${HEAD_SHA} ROUND-TWO" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "Review round 2 of story n1 again: ${PR}'s head moved from ${HEAD_SHA} to ${H2}" "${o}")|$(grep -qF "round 3" <<< "${o}" && echo yes || echo no)")|$(cat "${p}/.swarm/reviews/n1.head")|$(cat "${p}/.swarm/reviews/n1.md.prev")"
check "events.tsv's new review-agent:next line for it is ok (round 2), with round=2, the second such line" "review-agent:next	n1	ok (round 2) ~~ round=2|2" \
  "$(awk -F'\t' '$3 == "n1" && $2 ~ /^review-agent/ { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)|$(awk -F'\t' '$2 == "review-agent:next" && $3 == "n1" && $5 ~ /^ok \(round 2\)/' "${p}/.swarm/events.tsv" | wc -l | tr -d ' ')"
# A findings tell herdr sent but did not see taken up is a round, as the ladder counts it.
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T12:00:00Z tell:findings n1 - "review-n1: the brief was not taken up: herdr sent it the brief twice" >> "${p}/.swarm/events.tsv"
check "after a findings tell logged 'herdr sent it the brief', --next prints round 3, not round 2 again" "yes" \
  "$(has "Review round 3 of story n1" "$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")")"
# A new build: two ok findings tells, then a findings-3 step-up whose brief carried the third findings.
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T13:00:00Z story n1 - ok 2026-10-16T13:05:00Z review-agent n1 - ok 2026-10-16T13:10:00Z tell:findings n1 - ok \
  2026-10-16T13:20:00Z tell:findings n1 - ok 2026-10-16T13:30:00Z escalate n1 - "ok (findings-3: sonnet -> opus)" >> "${p}/.swarm/events.tsv"
check "after two ok findings tells and a findings-3 step-up, --next prints round 4" "yes" \
  "$(has "Review round 4 of story n1" "$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")")"
# A new build starts while review-n1's pane is still open: its story event resets the count, so no
# findings went to this build and --next has no round to start. Once findings go to it, the open
# review-n1 is still the earlier build's: no review-agent start is on record in this one.
echo "head: ${HEAD_SHA} ROUND-FOUR" > "${p}/.swarm/reviews/n1.md"
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T14:00:00Z story n1 - ok >> "${p}/.swarm/events.tsv"; was="$(reviews_now)"
check "after a new build's story event, --next refuses, as round 1 is a plain review-agent start, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "there is no next round" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T14:10:00Z tell:findings n1 - ok >> "${p}/.swarm/events.tsv"
check "after findings to a new build with no review-agent start in it, --next refuses the earlier build's review-n1 and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${NP}" run review-agent --next n1 "${PR}")"; echo "$?|$(has "review-n1 is from an earlier build" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
echo "${HEAD_SHA}" > "${ROOT}/head"   # gh's head back to the one every later story's worktree starts at

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"; exit 0
fi

# --- Part 2.
# --- A findings round run as the brief writes it: review-f1's wait, tell and --next commands, taken
# from its brief and run from its pane, in f1's worktree. f1's builder, in pane w:900 of f1's tab, has
# a Claude session that is busy until done/f1 exists.
sed "s/s4/f1/g" "${b}/stories/s4.md" > "${b}/stories/f1.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/f1 "${ROOT}/svc-wt/f1" origin/main
mkdir -p "${p}/.swarm/state"; echo "w:900 f1" >> "${p}/.swarm/state/f1"; echo "f1 w:900 sess-f1" >> "${ROOT}/agents"
printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' 2026-10-16 code f1 claude sonnet high sess-f1 >> "${p}/.swarm/agents.tsv"; "${ROOT}/sessions"
check "review-agent f1 starts review-f1 for round 1" "0" "$(set +e; run review-agent f1 "${PR}" >/dev/null; echo "$?")"
FP="$(awk '$1 == "review-f1" { p = $2 } END { print p }' "${ROOT}/agents")"
fbrief="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/review-f1.md")"
# brief_cmd <words> — the one backquoted command in review-f1's brief that holds <words>, or nothing.
brief_cmd() { { grep -o "\`[^\`]*$1[^\`]*\`" <<< "${fbrief}" || true; } | sort -u | tr -d '\`'; }
wait_cmd="$(brief_cmd " wait --stall f1")"; tell_cmd="$(brief_cmd " tell f1 findings ")"; next_cmd="$(brief_cmd " review-agent --next f1 ")"
delivery_cmd="$(brief_cmd "for i in ")"   # the queued tell's delivery wait, one bounded command
check "review-f1's brief has one turn wait, three waits for a fix, one findings tell, one --next command and one delivery wait, each naming the project" "yes|3|yes|yes|yes" \
  "$(has "SWARM_PROJECT=${p} ${SWARM} wait --stall f1" "${wait_cmd}")|$(brief_cmd " wait --stall --past <[^>]*> f1" | grep -c "^SWARM_PROJECT=${p} ${SWARM} wait --stall --past <" || true)|$(has "SWARM_PROJECT=${p} ${SWARM} tell f1 findings ${p}/.swarm/reviews/f1.round.md" "${tell_cmd}")|$(has "SWARM_PROJECT=${p} ${SWARM} review-agent --next f1 ${PR}" "${next_cmd}")|$(has "ls ${p}/.swarm/tells/ 2>/dev/null | grep '^f1\.findings'" "${delivery_cmd}")"
# in_review_pane <command> — <command> as review-f1 runs it: from its pane, in f1's worktree.
in_review_pane() { (cd "${ROOT}/svc-wt/f1" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID="${FP}" SWARM_NOTE_WAKE_SECS=1 PATH="${STUB_BIN}:${PATH}" bash -c "$1" 2>&1); }
# until_ok <test...> — wait (60 s at most) until <test> succeeds. settle — wait (60 s at most) for a queued
# tell's check to end, so none outlives this test.
until_ok() { local i; for ((i = 0; i < 300; i++)); do "$@" && return 0; sleep 0.2; done; return 1; }
settle() { local i; for ((i = 0; i < 300; i++)); do compgen -G "${p}/.swarm/tells/*.later" >/dev/null || compgen -G "${p}/.swarm/tells/*.lock" >/dev/null || return 0; sleep 0.2; done; }
QF="queued: f1 (busy); delivered when its turn ends, so do not tell it again"
# The round file the agent wrote, after its triage: findings to fix go there, never to f1.md.
printf '%s\n' "head: ${HEAD_SHA}" "## Findings" "- codex: bin/f1.sh:3 F1-FIX-ME" "## Handled by the review agent" "none" > "${p}/.swarm/reviews/f1.round.md"
check "with f1's builder busy, the brief's tell is queued: exit 0, the queued: line, nothing sent, logged as queued and no round yet" "0|yes|no|${QF}|0" \
  "$(set +e; o="$(in_review_pane "${tell_cmd}")"; echo "$?|$(has "${QF}" "${o}")")|$([[ -e "${ROOT}/prompted-w-900" ]] && echo yes || echo no)|$(awk -F'\t' '$2 == "tell:findings" && $3 == "f1" { l = $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)|$(awk -F'\t' '$2 == "tell:findings" && $3 == "f1" { o = $5; sub(/ ~~ .*/, "", o); if (o == "ok") n++ } END { print n + 0 }' "${p}/.swarm/events.tsv")"
# The brief's wait returns once the builder goes idle, not before (60 s at most, for a loaded machine).
in_review_pane "${wait_cmd} 60000" > "${ROOT}/wait-f1.out" & wpid=$!
sleep 1; check "the brief's wait on f1 holds while f1's builder works" "yes" "$(kill -0 "${wpid}" 2>/dev/null && echo yes || echo no)"
done_agent f1
rc=0; for _ in $(seq 600); do kill -0 "${wpid}" 2>/dev/null || break; sleep 0.1; done; wait "${wpid}" || rc=$?
check "and returns 0, idle, once it is idle" "0|idle" "${rc}|$(tail -1 "${ROOT}/wait-f1.out")"
# The queued tell's check (looking every second here) delivers it now that f1 is idle: no second tell runs.
# The brief's delivery wait, run as the brief writes it, ends once only f1.findings.sent is left (the .sending
# and .claimed marks go once herdr has the prompt, a moment after the stub records it), and prints the queue dir.
in_review_pane "${delivery_cmd}" > "${ROOT}/delivery-f1.out" & dpid=$!
delivered_f1() { [[ "$(compgen -G "${p}/.swarm/tells/f1.findings*" | sed 's#.*/##' | tr '\n' ' ')" == "f1.findings.sent " ]]; }
until_ok test -e "${ROOT}/prompted-w-900" || echo "FAIL the queued findings never reached f1's builder"
until_ok delivered_f1 || echo "FAIL the queued tell's marks never cleared: $(compgen -G "${p}/.swarm/tells/f1.*" | sed 's#.*/##' | tr '\n' ' ')"
rc=0; for _ in $(seq 300); do kill -0 "${dpid}" 2>/dev/null || break; sleep 0.1; done; wait "${dpid}" || rc=$?
check "the brief's delivery wait ends within 30 s of the delivery, exit 0, listing the sent mark and no mark still on its way" "0|yes|no" \
  "${rc}|$(has "f1.findings.sent" "$(cat "${ROOT}/delivery-f1.out")")|$(grep -qE 'f1\.findings(\.sending|\.claimed|$)' "${ROOT}/delivery-f1.out" && echo yes || echo no)"
check "once f1's builder is idle, its queue's check delivers the tell: logged tell:findings f1 ok, round=1 verdict=findings, from the review agent, the queue left with its sent mark" "tell:findings	f1	ok ~~ round=1 verdict=findings|yes|f1.findings.sent" \
  "$(awk -F'\t' '$2 ~ /^tell/ && $3 == "f1" { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)|$(has "From the review agent:" "$(cat "${ROOT}/prompted-w-900" 2>/dev/null)")|$(compgen -G "${p}/.swarm/tells/f1.findings*" | sed 's#.*/##' | tr '\n' ' ' | sed 's/ $//')"
# Through a pipe: bash 3.2 can close a <( )'s descriptor before diff opens it, which reads as a difference.
check "and f1's builder receives the round file" "yes" \
  "$(tail -n +3 "${ROOT}/prompted-w-900" | diff - "${p}/.swarm/reviews/f1.round.md" 2>&1 && echo yes)"
# The brief's delivery wait on a mark renamed as it looks: its ls runs once the shell has read the command's
# names, so this ls claims the mark first, then lists. The mark goes at the first look after a (cut short) sleep.
RACE="${ROOT}/race"; RQ="${RACE}/.swarm/tells"; mkdir -p "${RACE}/bin" "${RQ}"
touch "${RQ}/f1.findings.sent" "${RQ}/f1.findings.sending.7.7"
cat > "${RACE}/bin/ls" <<EOF
#!/usr/bin/env bash
if [[ -e "${RQ}/f1.findings.sending.7.7" ]]; then mv "${RQ}/f1.findings.sending.7.7" "${RQ}/f1.findings.claimed.7.7"
elif [[ -e "${RACE}/slept" ]]; then rm -f "${RQ}/f1.findings.claimed.7.7"; fi
exec "$(command -v ls)" "\$@"
EOF
printf '#!/usr/bin/env bash\ntouch "%s"\n' "${RACE}/slept" > "${RACE}/bin/sleep"; chmod +x "${RACE}/bin/ls" "${RACE}/bin/sleep"
check "the brief's delivery wait looks again when a mark is renamed as it looks, and ends listing only the sent mark" "f1.findings.sent" \
  "$(PATH="${RACE}/bin:${PATH}" bash -c "${delivery_cmd//"${p}"/${RACE}}" 2>&1 | tr '\n' ' ' | sed 's/ $//')"
o="$(in_review_pane "${next_cmd}")" || echo "FAIL the brief's --next for f1 exited non-zero: ${o}"
check "the brief's --next then prints round 2, with its round line, names the round file for findings to fix and the review file for a pass or a stop, and the tell and --next left no review file for f1 (no pass on record)" "yes|yes|yes|no" \
  "$(has "Review round 2 of story f1" "${o}")|$(has "$(round_line 2)" "${o}")|$(has "write this round's findings to fix to ${p}/.swarm/reviews/f1.round.md, and ${p}/.swarm/reviews/f1.md only on a pass or a stop, each afresh with \`head: ${HEAD_SHA}\` as its first line" "${o}")|$([[ -e "${p}/.swarm/reviews/f1.md" ]] && echo yes || echo no)"
settle
# --- The brief's waits for a fix, each run from review-f1's pane with its head filled in while f1's
# builder stays busy. Each must end with pushed <sha> once a commit in f1's worktree is gh's head, well
# before its 20 s timeout: a fix wait with no --past holds until the builder's turn ends, and times out here.
rm -f "${ROOT}/done/f1"; "${ROOT}/sessions"   # f1's builder busy again
FW="${ROOT}/svc-wt/f1"
# fix_cmd <lead-in> — the backquoted command right after <lead-in> in review-f1's brief, or nothing.
fix_cmd() {
  # shellcheck disable=SC2016 # python's code, with backticks to match
  python3 -c 'import re, sys
m = re.search(re.escape(sys.argv[1]) + r" `([^`]*)`", sys.argv[2])
print(m.group(1) if m else "")' "$1" "${fbrief}"
}
# fix_wait <command> [push] — <command>, its <...> head filled in as f1's HEAD (as the brief has it read
# just before the tell, or before a queued one's delivery wait, so a push from before is no fix), run from review-f1's pane
# with a 20 s timeout while f1's builder works. With push, once the wait has held a second, a commit in
# f1's worktree becomes gh's head. Prints the wait's exit code, its last line and the commit (or none).
fix_wait() {
  local cmd pid rc=0 sha=none
  cmd="${1/<*>/$(git -C "${FW}" rev-parse HEAD)}"
  in_review_pane "${cmd} 20000" > "${ROOT}/fix-wait-f1.out" & pid=$!
  sleep 1
  if [[ -n "${2:-}" ]] && kill -0 "${pid}" 2>/dev/null; then
    "${GIT[@]}" -C "${FW}" commit -q --allow-empty -m fix; sha="$(git -C "${FW}" rev-parse HEAD)"; echo "${sha}" > "${ROOT}/head"
  fi
  [[ -n "${2:-}" ]] || done_agent f1
  for _ in $(seq 300); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.1; done; wait "${pid}" || rc=$?
  echo "${rc}|$(tail -1 "${ROOT}/fix-wait-f1.out")|${sha}"
}
for lead in "Once the findings are sent, wait for the fix with" "once the nudge is sent, wait for the fix with" \
  "After each nudge, wait for the builder's fix with" "Otherwise the builder has the tell: wait for its fix with" \
  "the builder is still at work: wait for its fix with"; do
  cmd="$(fix_cmd "${lead}")"
  got="$(fix_wait "${cmd}" push)"
  check "the brief's wait after '${lead%% wait*}', run while f1's builder works, ends 0 with pushed <sha> once its commit is gh's head" \
    "0|pushed ${got##*|}" "${got%|*}"
done
# On a fix wait that sees no push, the turn's end still ends it: the decline-only pass and the
# no fix pushed stop run from there.
check "the brief's wait after findings, with no new commit, ends 0 with idle once f1's builder is done" "0|idle|none" \
  "$(fix_wait "$(fix_cmd "Once the findings are sent, wait for the fix with")")"
echo "${HEAD_SHA}" > "${ROOT}/head"
# --- review-agent --recheck: review-r1 passes a wording fix to the named lines on its diff alone.
RW="${ROOT}/svc-wt/r1"
sed "s/s4/r1/g" "${b}/stories/s4.md" > "${b}/stories/r1.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/r1 "${RW}" origin/main
seq 1 10 | sed 's/^/line /' > "${RW}/doc.md"
"${GIT[@]}" -C "${RW}" add doc.md && "${GIT[@]}" -C "${RW}" commit -q -m doc
OLD="$(git -C "${RW}" rev-parse HEAD)"; echo "${OLD}" > "${ROOT}/head"
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T14:00:00Z story r1 - ok >> "${p}/.swarm/events.tsv"
check "review-agent r1 starts review-r1 for round 1 at the old head" "0|${OLD}" \
  "$(set +e; run review-agent r1 "${PR}" >/dev/null; echo "$?")|$(cat "${p}/.swarm/reviews/r1.head")"
RP="$(awk '$1 == "review-r1" { p = $2 } END { print p }' "${ROOT}/agents")"
# findings <line>... — round 1's round file for OLD, those lines under ## Findings; was, its state now.
findings() { printf '%s\n' "head: ${OLD}" "## Findings" "$@" > "${p}/.swarm/reviews/r1.round.md"; was="$(reviews_now)"; }
ROUND1="doc.md:3 misstates it (ROUND-ONE)"   # the point at the start of the line
findings "${ROUND1}"; done_agent review-r1
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T14:30:00Z tell:findings r1 - ok >> "${p}/.swarm/events.tsv"
# fix <sed script> [new file] — a commit on OLD in r1's worktree that edits doc.md (and adds the new file); prints it.
fix() {
  "${GIT[@]}" -C "${RW}" reset -q --hard "${OLD}"
  sed -e "$1" "${RW}/doc.md" > "${RW}/doc.new" && mv "${RW}/doc.new" "${RW}/doc.md"
  [[ -z "${2:-}" ]] || echo new > "${RW}/$2"
  "${GIT[@]}" -C "${RW}" add -A && "${GIT[@]}" -C "${RW}" commit -q -m fix && git -C "${RW}" rev-parse HEAD
}
WIDE="$(fix 's/^line 3$/line three/; s/^line 8$/line eight/')"
ADJ="$(fix 's/^line [34]$/line three-ish/')"
OTHER="$(fix 's/^line 3$/line three/' other.txt)"
NARROW="$(fix 's/^line 3$/line three/')"
GROW="$(fix '3s/$/ X/; 3G')"   # line 3 reworded, and a line added after it
# at <sha> — r1's worktree and its PR's head at <sha>. recheck [old head] — review-r1's recheck of doc.md:3.
at() { "${GIT[@]}" -C "${RW}" reset -q --hard "$1"; echo "$1" > "${ROOT}/head"; }
recheck() { HERDR_PANE_ID="${RP}" run review-agent --recheck r1 "${PR}" "${1:-${OLD}}" doc.md:3; }
was="$(reviews_now)"
at "${WIDE}"
check "--recheck on a diff that also changes an unnamed line refuses, naming the line and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "changes doc.md at line 8, which no file:line point names" "${o}")|$(has "a full round is due: swarm.sh review-agent --next r1 ${PR}" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# git joins edits to lines 3 and 4 into one hunk, which holds the named line 3.
at "${ADJ}"
check "--recheck on a diff that also changes the unnamed line next to the named one refuses, naming it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "changes doc.md at line 4, which no file:line point names" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# Line 8 passes the hunk check once named, but round 1's findings named only doc.md:3.
at "${WIDE}"
check "--recheck naming a point round 1's findings never named refuses, naming it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${RP}" run review-agent --recheck r1 "${PR}" "${OLD}" doc.md:3 doc.md:8)"; echo "$?|$(has "doc.md:8 is no point the ## Findings of" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
at "${OTHER}"
check "--recheck on a diff that also adds another file refuses, naming it and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "changes more than lines of a/other.txt b/other.txt" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
at "${GROW}"
check "--recheck on a diff that rewords a named line and adds one after it refuses, naming --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "adds 1 line(s) to doc.md at line 3, more than it removes" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
at "${NARROW}"
findings "${ROUND1}" "codex: the summary misstates the flow"
check "--recheck that leaves a finding with no file:line refuses, naming it and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "names no point given, which a pass would drop: codex: the summary misstates the flow" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# One finding citing two points, rechecked with one: the other half would go unfixed.
findings "codex, doc.md:3 and doc.md:8 misstate it"
check "--recheck of one point of a finding that cites two refuses, naming the other and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "cite doc.md:8, which is no point given, so a pass would drop it: codex, doc.md:3 and doc.md:8 misstate it" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# The same two lines in shorthand: a list after the citation, and a bare :8 later in the finding.
findings "codex, doc.md:3,8 misstate it"
check "--recheck of doc.md:3 when a finding cites doc.md:3,8 refuses, naming the list and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "cite doc.md:3,8, which is no point given" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
findings "codex, doc.md:3 (and :8) misstate it"
check "--recheck of doc.md:3 when a finding cites doc.md:3 (and :8) refuses, naming :8 and --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "cite :8, which is no point given" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
findings "${ROUND1}" "codex, doc.md:5, also misstates it"
check "--recheck naming a point the diff does not change refuses, naming it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(HERDR_PANE_ID="${RP}" run review-agent --recheck r1 "${PR}" "${OLD}" doc.md:3 doc.md:5)"; echo "$?|$(has "does not change doc.md:5, a named point" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
findings "codex, other/doc.md:3, misstates it"
check "--recheck of doc.md:3 when the findings name other/doc.md:3 refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "doc.md:3 is no point the ## Findings of" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
findings "${ROUND1}"
echo '{"total_count":1,"check_runs":[{"name":"test","status":"in_progress","conclusion":null}]}' > "${ROOT}/checks"
check "--recheck while CI runs refuses, saying to wait and run --recheck again, not --next, and changes no file under .swarm/reviews" "1|yes|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "CI on ${NARROW:0:7} has not finished: test (in_progress)" "${o}")|$(has "wait for it (swarm.sh wait-pr ${PR}), then run swarm.sh review-agent --recheck r1" "${o}")|$([[ "${o}" != *--next* ]] && echo yes || echo "no, got: ${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
echo "${GREEN}" > "${ROOT}/checks"; touch "${ROOT}/ghfail"
check "--recheck when gh cannot read CI refuses, saying to run --recheck again, not --next, and changes no file under .swarm/reviews" "1|yes|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "could not read CI on ${NARROW:0:7}: error gh api" "${o}")|$(has "run swarm.sh review-agent --recheck r1" "${o}")|$([[ "${o}" != *--next* ]] && echo yes || echo "no, got: ${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${ROOT}/ghfail"; touch "${ROOT}/ghhang"
# The stub's read sleeps 300s; with SWARM_RECHECK_CI_SECONDS=1 the recheck ends long before it, under 120s
# on a loaded machine too. The kill can reach gh first, so ci_gate's own error may come back in place of
# the timeout: either says the same.
t0=${SECONDS}
check "--recheck whose CI read hangs ends after SWARM_RECHECK_CI_SECONDS, saying to run it again, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(SWARM_RECHECK_CI_SECONDS=1 recheck)"; echo "$?|$(has "could not read CI on ${NARROW:0:7}: " "${o}")|$( (( SECONDS - t0 < 120 )) && echo yes || echo "no, took $((SECONDS - t0))s")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
rm "${ROOT}/ghhang"
echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure","html_url":"u"}]}' > "${ROOT}/checks"
check "--recheck on a head that is not green refuses, naming --next, and changes no file under .swarm/reviews" "1|yes|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "the head ${NARROW:0:7} is not green: test (failure)" "${o}")|$(has "swarm.sh review-agent --next r1" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
echo "${GREEN}" > "${ROOT}/checks"
check "--recheck from an old head other than the one review-r1 last reviewed refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(recheck "${WIDE}")"; echo "$?|$(has "${WIDE} is not the head review-r1 last reviewed" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# .head names OLD from the moment round 1 started: until its round file is written there is no review to recheck.
mv "${p}/.swarm/reviews/r1.round.md" "${ROOT}/r1.round.md.aside"; was="$(reviews_now)"
check "--recheck before the old head's round wrote its findings refuses and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "holds no finished review of ${OLD}" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
mv "${ROOT}/r1.round.md.aside" "${p}/.swarm/reviews/r1.round.md"
# The head's one check is green, but pr.yml, which every pull_request runs, has no run on it: CI has not
# finished, as wait-pr reads it. If --recheck's ci_gate head drops the PR's base, number and file count,
# it passes this head.
mkdir -p "${ROOT}/wf"; printf 'name: pr\non: pull_request\n' > "${ROOT}/wf/pr.yml"; was="$(reviews_now)"
check "--recheck on a green head whose pull_request workflow has no run refuses as CI not finished, naming it, and changes no file under .swarm/reviews" "1|yes|yes" \
  "$(set +e; o="$(recheck)"; echo "$?|$(has "CI on ${NARROW:0:7} has not finished: .github/workflows/pr.yml (no run on ${NARROW:0:7})" "${o}")")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
# With pr.yml's pull_request run green on the head, the pass below goes through.
printf '{"total_count":1,"workflow_runs":[{"id":1,"name":"pr","path":".github/workflows/pr.yml","event":"pull_request","head_sha":"%s","status":"completed","conclusion":"success"}]}\n' "${NARROW}" > "${ROOT}/runs"
o="$(recheck)" || echo "FAIL review-agent --recheck r1 exited non-zero: ${o}"
rm -rf "${ROOT}/wf" "${ROOT}/runs"
check "a green head whose diff changes only doc.md:3, named at the start of its finding, passes: the new head's findings file and .head, the round file kept" \
  "head: ${NARROW}|yes|yes|${NARROW}|head: ${OLD}" \
  "$(head -1 "${p}/.swarm/reviews/r1.md")|$(grep -qx '## Findings' "${p}/.swarm/reviews/r1.md" && echo yes || echo no)|$(has "the wording recheck passed" "$(cat "${p}/.swarm/reviews/r1.md")")|$(cat "${p}/.swarm/reviews/r1.head")|$(head -1 "${p}/.swarm/reviews/r1.round.md")"
check "events.tsv gets review-agent:recheck r1 ok" "review-agent:recheck	r1	ok" \
  "$(awk -F'\t' '$3 == "r1" && $2 ~ /^review-agent/ { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)"
# A round on NARROW names doc.md:10, the last line; its fix leaves it with no newline, which git marks after it.
printf '%s\n' "head: ${NARROW}" "## Findings" "codex, ${RW}/doc.md:10, misstates it" > "${p}/.swarm/reviews/r1.round.md"
sed '$d' "${RW}/doc.md" > "${RW}/doc.new" && printf 'line ten' >> "${RW}/doc.new" && mv "${RW}/doc.new" "${RW}/doc.md"
"${GIT[@]}" -C "${RW}" commit -q -am "fix 10" && TEN="$(git -C "${RW}" rev-parse HEAD)" && echo "${TEN}" > "${ROOT}/head"
check "a fix to a named last line that leaves no newline at its end, its finding under the worktree's path, passes, keeping the first pass aside as r1.md.prev" "0|head: ${TEN}|head: ${NARROW}" \
  "$(set +e; HERDR_PANE_ID="${RP}" run review-agent --recheck r1 "${PR}" "${NARROW}" doc.md:10 >/dev/null; echo "$?")|$(head -1 "${p}/.swarm/reviews/r1.md")|$(head -1 "${p}/.swarm/reviews/r1.md.prev")"
o="$(HERDR_PANE_ID="${RP}" run review-agent --next r1 "${PR}")" || echo "FAIL review-agent --next r1 exited non-zero: ${o}"
check "the recheck counts no round: the next --next prints round 2, as the one findings tell gives" "yes" "$(has "Review round 2 of story r1" "${o}")"
# Round 2 reviews the head --next pinned, which a builder's merge of the base may have made: a check left
# on round 1's head would pass a drop that merge brought in. If --next stops printing the check, or
# names another head, this goes red.
check "--next's round 2 runs dropped-lines on the new head it pins, ${TEN:0:7}, not an earlier head" "yes|no" \
  "$(has "run \`SWARM_PROJECT=${p} ${SWARM} dropped-lines o/svc 1 ${TEN} main\` in the background and act on its exit" "${o}")|$(grep -qF -e "dropped-lines o/svc 1 ${OLD}" -e "dropped-lines o/svc 1 ${NARROW}" <<< "${o}" && echo yes || echo no)"

# --- The wording route run as the brief writes it: the nudge and --recheck commands, taken from the
# review agents' briefs and run from their panes, in their worktrees. w1's one finding is wording, so it
# goes to w1's builder (idle in pane w:901) as a nudge, and --recheck passes the wording-only fix. w2's
# fix also changes code: the same --recheck refuses, counting the round, and the brief's --next runs it.
for s in w1 w2; do
  sed "s/s4/${s}/g" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
  seq 1 10 | sed 's/^/line /' > "${ROOT}/svc-wt/${s}/doc.md"; echo 'echo one' > "${ROOT}/svc-wt/${s}/code.sh"
  "${GIT[@]}" -C "${ROOT}/svc-wt/${s}" add -A && "${GIT[@]}" -C "${ROOT}/svc-wt/${s}" commit -q -m base
  printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T15:00:00Z story "${s}" - ok >> "${p}/.swarm/events.tsv"
done
echo "w:901 w1" >> "${p}/.swarm/state/w1"; echo "w1 w:901 sess-w1" >> "${ROOT}/agents"
printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' 2026-10-16 code w1 claude sonnet high sess-w1 >> "${p}/.swarm/agents.tsv"; done_agent w1
# wording_start <slug> — review-<slug> started on its worktree's head, its round file holding one wording
# finding at doc.md:3; sets WOLD to that head, WPANE to its pane and WBRIEF to its brief, flattened.
wording_start() {
  WOLD="$(git -C "${ROOT}/svc-wt/$1" rev-parse HEAD)"; echo "${WOLD}" > "${ROOT}/head"
  run review-agent "$1" "${PR}" >/dev/null || echo "FAIL review-agent $1 exited non-zero"
  WPANE="$(awk -v n="review-$1" '$1 == n { p = $2 } END { print p }' "${ROOT}/agents")"
  WBRIEF="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/review-$1.md")"
  printf '%s\n' "head: ${WOLD}" "## Findings" "- codex: doc.md:3 misstates what the code does" "## Handled by the review agent" \
    "- codex: code.sh:1 could name its echo (declined: nit)" > "${p}/.swarm/reviews/$1.round.md"
}
# wording_cmd <words> — the one backquoted command in WBRIEF that holds <words>.
wording_cmd() { { grep -o "\`[^\`]*$1[^\`]*\`" <<< "${WBRIEF}" || true; } | sort -u | tr -d '\`'; }
# push <slug> <sed script> — the builder's fix, committed in <slug>'s worktree and made the PR's head.
push() {
  sed -e "$2" "${ROOT}/svc-wt/$1/doc.md" > "${ROOT}/doc.new" && mv "${ROOT}/doc.new" "${ROOT}/svc-wt/$1/doc.md"
  "${GIT[@]}" -C "${ROOT}/svc-wt/$1" commit -q -am fix && git -C "${ROOT}/svc-wt/$1" rev-parse HEAD > "${ROOT}/head"
}
# in_pane <slug> <command> — <command> as review-<slug> runs it: from its pane, in <slug>'s worktree.
in_pane() { (cd "${ROOT}/svc-wt/$1" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID="${WPANE}" PATH="${STUB_BIN}:${PATH}" bash -c "$2" 2>&1); }
# recheck_of <slug> — the brief's --recheck command, its placeholders filled in: WOLD and doc.md:3.
recheck_of() { local c; c="$(wording_cmd " review-agent --recheck $1 ")"; echo "${c%%<the head you reviewed>*}${WOLD} doc.md:3"; }

wording_start w1
cp "${p}/.swarm/reviews/w1.round.md" "${p}/.swarm/reviews/w1.nudge.md"
nudge_cmd="$(wording_cmd " tell w1 nudge ")"
check "review-w1's brief has one nudge and one --recheck command, each naming the project" "SWARM_PROJECT=${p} ${SWARM} tell w1 nudge ${p}/.swarm/reviews/w1.nudge.md|SWARM_PROJECT=${p} ${SWARM} review-agent --recheck w1 ${PR} <the head you reviewed> <each file:line ${p}/.swarm/reviews/w1.round.md cites>" \
  "${nudge_cmd}|$(wording_cmd " review-agent --recheck w1 ")"
check "the brief's nudge to w1's idle builder exits 0 and is logged tell:nudge w1 ok, with no findings tell, so no round is counted" "0|tell:nudge	w1	ok|0|yes" \
  "$(set +e; in_pane w1 "${nudge_cmd}" >/dev/null; echo "$?")|$(awk -F'\t' '$2 ~ /^tell/ && $3 == "w1" { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)|$(awk -F'\t' '$2 == "tell:findings" && $3 == "w1"' "${p}/.swarm/events.tsv" | wc -l | tr -d ' ')|$(has "doc.md:3 misstates what the code does" "$(cat "${ROOT}/prompted-w-901" 2>/dev/null)")"
check "and counts no review round: the brief's --next from review-w1's pane still refuses, as round 1 is a plain review-agent start" "1|yes" \
  "$(set +e; o="$(in_pane w1 "$(wording_cmd " review-agent --next w1 ")")"; echo "$?|$(has "there is no next round" "${o}")")"
push w1 's/^line 3$/line three/'; WNEW="$(cat "${ROOT}/head")"
check "the brief's --recheck on w1's wording-only fix passes, writing the pass on the new head, logged review-agent:recheck w1 ok" "0|yes|head: ${WNEW}|review-agent:recheck	w1	ok" \
  "$(set +e; o="$(in_pane w1 "$(recheck_of w1)")"; echo "$?|$(has "wording recheck passed" "${o}")")|$(head -1 "${p}/.swarm/reviews/w1.md")|$(awk -F'\t' '$3 == "w1" && $2 ~ /^review-agent/ { l = $2 "\t" $3 "\t" $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)"
# The conductor reads the pass: the round's declined point goes under the agent's own heading, logged and
# rebutted already, and no ## Out of scope heading, which the conductor's rules would log and rebut again.
check "the pass carries the round's declined point under ## Handled by the review agent, marked logged and rebutted, with no ## Out of scope heading" "yes|yes|0" \
  "$(has "## Handled by the review agent" "$(cat "${p}/.swarm/reviews/w1.md")")|$([[ "$(cat "${p}/.swarm/reviews/w1.md")" == *"Carried from the round on ${WOLD:0:7}, each logged and rebutted then:"$'\n'"- codex: code.sh:1 could name its echo (declined: nit)"* ]] && echo yes || echo "no, got: $(cat "${p}/.swarm/reviews/w1.md")")|$(grep -c '^## Out of scope' "${p}/.swarm/reviews/w1.md" || true)"

wording_start w2
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T15:10:00Z tell:nudge w2 - ok >> "${p}/.swarm/events.tsv"
push w2 's/^line 3$/line three/'
echo 'echo two' > "${ROOT}/svc-wt/w2/code.sh"; "${GIT[@]}" -C "${ROOT}/svc-wt/w2" commit -q -am code
git -C "${ROOT}/svc-wt/w2" rev-parse HEAD > "${ROOT}/head"; was="$(reviews_now)"
# Refused twice: the round counts once.
for _ in 1 2; do o="$(set +e; in_pane w2 "$(recheck_of w2)"; echo "rc:$?")"; done
check "the same --recheck on a fix that also changes code is refused, naming the code file and --next, and changes no file under .swarm/reviews" "yes|yes|yes|yes" \
  "$(has "rc:1" "${o}")|$(has "changes code.sh, which no file:line point names" "${o}")|$(has "a full round is due: swarm.sh review-agent --next w2 ${PR}" "${o}")|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)"
next_cmd="$(wording_cmd " review-agent --next w2 ")"
check "the brief's next step on that refusal is its --next, which runs round 2 from review-w2's pane: the refusals count that round once" "SWARM_PROJECT=${p} ${SWARM} review-agent --next w2 ${PR}|yes|yes" \
  "${next_cmd}|$(has "When it refuses naming \`review-agent --next\` (the diff changes more than those lines, say), a full round is due, and the refusal counts the round the nudge did not. Then, or after a findings tell, run \`${next_cmd}\`" "${WBRIEF}")|$(has "Review round 2 of story w2" "$(in_pane w2 "${next_cmd}")")"
# --- The handoff on a pass: the brief's review --head, grants and merge --head commands, taken from
# its brief and run from the review pane, in the story's worktree. gh is the merge tests' stub
# (tests/merge_fixture.sh): it answers every read swarm.sh merge makes from ${FXH}, its PR head
# ${FXH}/head, and logs each call to ${MX}/gh.log. h1 is reviewed under merge = agent, h2 under
# merge = human with no HLD, so no grant; each story is still ready, as while its builder works.
echo "${HEAD_SHA}" > "${ROOT}/head"
MX="${ROOT}/mx"; FXH="${MX}/fx"; MGH="${ROOT}/mgh"; mkdir -p "${MX}" "${MGH}"
# In a bash of its own, so the fixture's names stay out of this file's.
# shellcheck disable=SC2016 # expanded by that bash
ROOT="${MX}" CLAUDE_CONFIG_DIR="${MX}/claude-config" H="${HEAD_SHA}" bash -c 'source "$1"; fresh; echo "${H}" > "${FX}/head"
  checks "${FX}/${H}.checks" "$(run test completed success)"; statuses "${FX}/${H}.status"' _ "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh" > /dev/null
cp "${MX}/bin/gh" "${MGH}/gh"   # its gh alone: the herdr and claude stubs here stay this file's
PRA=https://github.com/o/svc/pull/11; PRB=https://github.com/o/svc/pull/12
for s in h1 h2; do
  sed -e "s/s4/${s}/g" -e "s/^status: review$/status: ready/" "${b}/stories/s4.md" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
done
: > "${p}/.claude/swarm/config"
check "review-agent h2 starts review-h2 under merge = human" "0" "$(set +e; run review-agent h2 "${PRB}" >/dev/null; echo "$?")"
echo "merge = agent" > "${p}/.claude/swarm/config"
check "review-agent h1 starts review-h1 under merge = agent" "0" "$(set +e; run review-agent h1 "${PRA}" >/dev/null; echo "$?")"
abrief="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/review-h1.md")"; hbrief="$(tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/review-h2.md")"
# cmd_in <brief> <words> — the backquoted commands in <brief> that hold <words>, one per line.
cmd_in() { { grep -o "\`[^\`]*$2[^\`]*\`" <<< "$1" || true; } | sort -u | tr -d '\`'; }
# unpinned <brief file> — each swarm.sh mention left once every SWARM_PROJECT=<project> <swarm.sh> is
# taken out, one per line: only finding_rule's names for where a finding came from.
unpinned() { python3 -c 'import re, sys; t = open(sys.argv[1]).read().replace(sys.argv[2], ""); print("\n".join(sorted(set(re.findall(r"\S*swarm\.sh \S+", t)))))' "$1" "SWARM_PROJECT=${p} ${SWARM}"; }
fwhere=$'`swarm.sh codex-review`\n`swarm.sh findings`'
check "every swarm.sh call in both briefs names the project, and the only bare mentions are finding_rule's two sources" "yes|${fwhere}|${fwhere}" \
  "$( [[ "$(grep -o "${SWARM} " "${p}/.swarm/briefs/review-h1.md" | wc -l)" == "$(grep -o "SWARM_PROJECT=${p} ${SWARM} " "${p}/.swarm/briefs/review-h1.md" | wc -l)" ]] && echo yes || echo no)|$(unpinned "${p}/.swarm/briefs/review-h1.md")|$(unpinned "${p}/.swarm/briefs/review-h2.md")"
check "both briefs' first line is still the one the no-review: line reads, and neither says never merge" "yes|yes|0|0" \
  "$(has "Review ${PRA}, the PR of story h1, at its head ${HEAD_SHA}, in this worktree." "$(head -1 "${p}/.swarm/briefs/review-h1.md")")|$(has "Review ${PRB}, the PR of story h2, at its head ${HEAD_SHA}, in this worktree." "$(head -1 "${p}/.swarm/briefs/review-h2.md")")|$(grep -ci 'never merge' <<< "${abrief}" || true)|$(grep -ci 'never merge' <<< "${hbrief}" || true)"
a_review="$(cmd_in "${abrief}" "swarm.sh review h1 --head ")"; a_merge="$(cmd_in "${abrief}" "swarm.sh merge --head ")"
h_review="$(cmd_in "${hbrief}" "swarm.sh review h2 --head ")"; h_grants="$(cmd_in "${hbrief}" "swarm.sh grants ")"; h_merge="$(cmd_in "${hbrief}" "swarm.sh merge --head ${HEAD_SHA} ")"
# Besides the head it reviews, the merge = agent brief names merge --head only with a placeholder: the
# <new head> it never merges itself, and the <sha> a run-merge-again refusal names.
check "the merge = agent brief has one review --head and one merge --head command on the head it reviews; the merge = human one adds a grants command and none to merge outside it" \
  "SWARM_PROJECT=${p} ${SWARM} review h1 --head ${HEAD_SHA} ${PRA}|SWARM_PROJECT=${p} ${SWARM} merge --head ${HEAD_SHA} ${PRA}|SWARM_PROJECT=${p} ${SWARM} review h2 --head ${HEAD_SHA} ${PRB}|SWARM_PROJECT=${p} ${SWARM} grants ${PRB}|0" \
  "${a_review}|$(grep -v -e '<new head>' -e 'merge --head <sha> ' <<< "${a_merge}")|${h_review}|${h_grants}|$(grep -c "grants ${PRA}" <<< "${abrief}" || true)"
check "a grants lookup that fails twice hands the PR to the user, saying so" "yes" \
  "$(has "When it fails, run it once more; a second failure hands the PR to the user too, and your reply says grants failed." "${hbrief}")"
HELD_SENTENCE="When it prints a \`held:\` line, put that line in your reply: it is the reason the PR waits on the user's merge."
check "the merge = human brief tells the agent to pass on grants' held: line, and the merge = agent brief, which runs no grants, does not" "yes|0" \
  "$(has "${HELD_SENTENCE}" "${hbrief}")|$(grep -cF -- "${HELD_SENTENCE}" <<< "${abrief}" || true)"
# A head pushed since the review: review --head's refusal is followed in this session (the story is not
# in review yet), once the agent has moved its pass of the old head aside. merge's refusal comes once review put
# the story in review, so it still ends the agent with head moved: and a stop note, on which the
# conductor starts a new review agent on the new head.
AFOLLOW="run the green step above on the new head, waiting with \`SWARM_PROJECT=${p} ${SWARM} wait-pr --head <that head, from git rev-parse HEAD> ${PRA}\`, then run \`SWARM_PROJECT=${p} ${SWARM} review-agent --next h1 ${PRA}\` and do the round it prints in this session, as following a moved head says above"
check "review's moved-head refusal moves the pass aside first, then follows in the same session with the green step and --next" "yes" \
  "$(has "When review refuses because the PR's head is no longer ${HEAD_SHA} (a push since your review), that head has had no review, and the story is not in review. First move your pass of ${HEAD_SHA} aside, with \`mv ${p}/.swarm/reviews/h1.md ${p}/.swarm/reviews/h1.md.prev\`, so no review file is there while you follow: a wait on you, or a review agent's start, would read it as a finished review. Then write no review file for the new head yet, and ${AFOLLOW}." "${abrief}")"
check "merge's moved-head refusal writes head moved:, sends the stop note and stops, names who restarts the review, and flags the story left in review" "yes|yes" \
  "$(has "When merge refuses because the PR's head is no longer ${HEAD_SHA}, review had already put the story in review, and you do not review that head in this session. Write ${p}/.swarm/reviews/h1.md again with the Write tool, holding two lines, \`head: ${HEAD_SHA}\` and \`head moved: <the head merge named>\`, then send the conductor the stop note, as below, naming that \`head moved:\` line, and stop: the conductor starts a new review agent on the new head on that note (the lead does when no conductor runs)." "${abrief}")|$(has "Your reply's first line says \`h1 is in review on <the new head>, which nobody reviewed\`" "${abrief}")"
# A merge whose base moved merges the base in, waits and merges the new head itself: the review agent
# leaves it running, reads already merged: as done, nudges the builder on a red or conflicting
# base-merged head, takes any other base merged, <cause>: refusal as any other, and never runs
# wait-pr or merge --head on a new head of its own.
check "the hand-off says merge may merge the base in, wait and merge the new head itself, which the agent leaves to finish" "yes|yes|yes|0" \
  "$(has "When the base gained code since ${HEAD_SHA}'s CI ran, it first has GitHub merge the base into the PR's branch and waits up to 30 minutes for that new head's CI, 3 rounds at most; after the merge it waits up to 30 minutes for CI on the base, then reconciles." "${abrief}")|$(has "When merge prints \`base merged: <PR URL> is now ...\`, GitHub merged the base into the PR's branch: that head needs no new review, and merge goes on to wait for its CI and merge it, so leave it running until it exits." "${abrief}")|$(has "When it prints \`already merged:\`, the PR merged elsewhere while it waited, and merge reconciled the board. When it refuses with \`base merged, red:\` or \`base merged, conflict:\`," "${abrief}")|$(grep -c "merge --head <new head>" <<< "${abrief}" || true)"
# from_pane <slug> <command> — <command> as review-<slug> runs it: from its pane, in its story's
# worktree, with SWARM_AGENT its name as start_agent gives it, the merge stub's gh first and merge's
# CI waits cut short.
from_pane() {
  local pane; pane="$(awk -v n="review-$1" '$1 == n { p = $2 } END { print p }' "${ROOT}/agents")"
  (cd "${ROOT}/svc-wt/$1" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID="${pane}" PATH="${MGH}:${STUB_BIN}:${PATH}" \
    SWARM_AGENT="review-$1" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=5 bash -c "$2" 2>&1)
}
# fm_of <slug> <key> — <key> of the story as swarm.sh reads it: its state over its front matter.
# shellcheck source=/dev/null
fm_of() { (export BOARD="${b}" PROJECT_DIR="${p}"; . "${SWARM%/*}/lib/board.sh"; get_fm "${b}/stories/$1.md" "$2"); }
: > "${p}/.claude/swarm/config"
echo bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb > "${FXH}/head"
check "merge = human: the brief's review --head on a PR whose head moved exits non-zero, names review-agent --next, and leaves h2 ready" "1|yes|ready" \
  "$(set +e; o="$(from_pane h2 "${h_review}")"; echo "$?|$(has "swarm.sh review-agent --next h2 ${PRB}, after a pass as after findings; with review-h2 gone, a new swarm.sh review-agent h2 ${PRB}" "${o}")")|$(fm_of h2 status)"
echo "${HEAD_SHA}" > "${FXH}/head"
# One review agent passes one PR, and prs: is empty until review: a second open PR from story/h2 would be
# left behind when the first merged and the story finished.
echo '[{"url":"https://github.com/o/svc/pull/14"}]' > "${FXH}/prlist.h2"
check "review --head while story/h2 has another open PR refuses, naming it, and leaves h2 ready" "1|yes|ready" \
  "$(set +e; o="$(from_pane h2 "${h_review}")"; echo "$?|$(has "h2 also has https://github.com/o/svc/pull/14, which this review did not cover; h2 is unchanged" "${o}")")|$(fm_of h2 status)"
rm "${FXH}/prlist.h2"
o="$(from_pane h2 "${h_review}")" || echo "FAIL the brief's review --head for h2 exited non-zero: ${o}"
check "with the head the review passed, h2 goes to review with its PR, logged as review h2 ok (<PR URL>) with round=1 verdict=pass" "review|${PRB}|ok (${PRB}) ~~ round=1 verdict=pass" \
  "$(fm_of h2 status)|$(fm_of h2 prs)|$(awk -F'\t' '$2 == "review" && $3 == "h2" { l = $5 } END { print l }' "${p}/.swarm/events.tsv" | no_version)"
# One review agent passes one PR: a review --head that does not name every PR on prs: would replace the
# line and drop the others, so the story could finish without them.
check "review --head naming one PR while prs: lists another refuses, naming it, and leaves prs: as it was" "1|yes|${PRB}" \
  "$(set +e; o="$(from_pane h2 "SWARM_PROJECT=${p} ${SWARM} review h2 --head ${HEAD_SHA} https://github.com/o/svc/pull/13")"; echo "$?|$(has "h2 also has ${PRB}, which this review did not cover; h2 is unchanged" "${o}")")|$(fm_of h2 prs)"
# The grants step as the brief writes it: merge only when grants prints a merge line. Read from
# outside: h2's story file, its state file (.swarm/board-state/stories/h2, where a status change goes
# while the story file stays as committed) and events.tsv are as they were before it, so nothing moved h2.
# h2_files — a checksum of each of those three files, or absent.
h2_files() {
  local f
  for f in "${b}/stories/h2.md" "${p}/.swarm/board-state/stories/h2" "${p}/.swarm/events.tsv"; do
    if [[ -f "${f}" ]]; then cksum < "${f}"; else echo absent; fi
  done | paste -sd'|' -
}
before="$(h2_files)"
g="$(from_pane h2 "${h_grants}")"
if grep -qx merge <<< "${g}"; then from_pane h2 "${h_merge}" > /dev/null || true; fi
check "merge = human with no grant: grants prints its held line, no gh pr merge runs, and h2's story file, state file and events.tsv are unchanged" "held: docs/stories/h2.md is under no agreed HLD|0|${before}" \
  "${g}|$(grep -c '^pr merge' "${MX}/gh.log" || true)|$(h2_files)"
echo "merge = agent" > "${p}/.claude/swarm/config"
# The pass as the brief orders it: the review file first, so the conductor's wait returns on it before
# the merge's reconcile retires review-h1 (a wait on a retired name has no agent to wait on).
check "the brief writes h1's review file before its review --head" "yes" \
  "$(python3 -c 'import sys; t = sys.argv[1]; a = t.find(sys.argv[2]); b = t.find(sys.argv[3]); print("yes" if 0 <= a < b else "no")' "${abrief}" "Write the review to ${p}/.swarm/reviews/h1.md first" "review h1 --head ${HEAD_SHA}")"
# The steps the brief puts before its review --head, in its order: the review file is written there
# only when the brief writes it first.
before="${abrief%%"review h1 --head ${HEAD_SHA}"*}"
if [[ "${before}" == *"Write the review to ${p}/.swarm/reviews/h1.md first"* ]]; then
  printf '%s\n' "head: ${HEAD_SHA}" "## Findings" "none" "## Handled by the review agent" "none" > "${p}/.swarm/reviews/h1.md"
fi
done_agent review-h1
check "with the pass file written and review-h1 idle while its merge runs, the conductor's wait on it returns idle" "idle" \
  "$(run wait review-h1 5000)"
o="$(from_pane h1 "${a_review}")" || echo "FAIL the brief's review --head for h1 exited non-zero: ${o}"
from_pane h1 "$(grep -v '<new head>' <<< "${a_merge}")" > "${ROOT}/merge-h1.out" || true
check "merge = agent: the brief's merge --head from review-h1's pane reaches gh pr merge, pinned to the head it reviewed" \
  "pr merge 11 --repo o/svc --squash --match-head-commit ${HEAD_SHA}" "$(grep '^pr merge' "${MX}/gh.log" || cat "${ROOT}/merge-h1.out")"
# The lead's backlog review arm (commands/swarm.md's kept: line) starts the review agent and leaves the
# PR to it: no findings tell or merge of its own beside the agent's.
# shellcheck disable=SC2016 # the backticks are the doc's
kept="$(python3 -c 'import re, sys; t = " ".join(open(sys.argv[1]).read().split()); m = re.search(r"`kept: <slug> <PR URL>\.\.\. \(not reviewed\)` line.*?Run `swarm\.sh close <slug> --drop`", t); print(m.group(0) if m else "")' "$(dirname "${SWARM}")/../commands/swarm.md")"
# The lead merges only on the multi-PR path, once every PR's agent has stopped.
single="${kept%%Once every PR has passed*}"
check "the lead's kept arm starts review-agent once, waits on it (again while busy, and with no file checks the board before a restart), restarts it on a moved head, and never tells findings or merges beside it" "yes|yes|yes|yes|0|0" \
  "$(has "Then run \`swarm.sh review-agent <slug> <PR URL>\` for the line's first PR, unless \`review-<slug>\` is already open on it, and wait on it with \`swarm.sh wait review-<slug>\` in the background." "${kept}")|$(has "When the wait returns with no review file and printed \`busy\`, it ran its 60 minutes while the agent works: wait again. When it returns with no review file any other way (the agent waits on a prompt, is gone, or a merge's reconcile, or the \`swarm.sh review\` that handed its PR to the user, retired it), check the board first" "${kept}")|$(has "Once the file is there, read it before the board. If it has a \`head moved:\` line, the PR has a head nobody reviewed and the agent stopped: once the worktree is at the PR's head, start \`swarm.sh review-agent <slug> <PR URL>\` again" "${kept}")|$(has "While it is open, never triage its review file, tell the builder findings or merge the PR yourself" "${kept}")|$(grep -c 'tell <slug> findings' <<< "${kept}" || true)|$(grep -c 'swarm.sh merge' <<< "${single}" || true)"
# A story in review is no pass while its file says head moved: (merge refused a push after review put it
# there), and a multi-PR line's heads may have moved since each agent passed its PR.
check "the kept arm reads head moved: and stopped: before taking a story in review as a pass, and re-reads each PR's head before a multi-PR review" "yes|yes" \
  "$(python3 -c 'import sys; t = sys.argv[1]; a = t.find(sys.argv[2]); b = t.find(sys.argv[3]); c = t.find(sys.argv[4]); print("yes" if 0 <= a < b < c else "no")' "${kept}" "If it has a \`head moved:\` line" "If the file has a \`stopped:\` line" "Otherwise the file is a pass. If the story is in review with no \`kept:\` line")|$(has "Once every PR has passed, read each PR's head again (\`gh pr view <PR URL> --json headRefOid --jq .headRefOid\`) and compare it with the head noted for it: a PR whose head moved since has had no review, so start the review agent on it again. Only when every PR's head is still the one that passed, run \`swarm.sh review <slug>\` with every PR URL on the line" "${kept}")"

# --- A head that moves under round 1 with no findings tell is followed in the same session (FollowMoved):
# the brief's green step on the new head, its review-agent --next, the round that prints (its dropped-lines
# check and its PR body check), then its pass step on the new head. The LLM's own steps are not run: each
# command is taken from the brief or from what --next prints, and run from the review pane. The stubs log
# what reached them to ${FLOWLOG}: the CI stub (the merge stub's gh) the head each check-run read named,
# and the PR body read the commit the worktree was at; the driver adds the dropped-lines head and the
# verdict. codex is a stub that logs each call too: the review agent runs none, so a codex line is a fail.
FLOWBIN="${ROOT}/flow-bin"; FLOWLOG="${ROOT}/flow.log"; mkdir -p "${FLOWBIN}"
# gh: --next's and AtHead's head read (--jq .headRefOid, which the merge stub does not filter) is
# ${FXH}/head; every other call goes to the merge stub, a check-run read logged with its head first.
cat > "${FLOWBIN}/gh" <<EOF
#!/bin/sh
case "\$*" in
  *"--jq .headRefOid"*) cat "${FXH}/head"; exit ;;
  *"--json body"*) echo "body \$(git rev-parse HEAD)" >> "${FLOWLOG}"; echo "codex: one run, no findings left: a clean pass"; exit ;;
  *"/check-runs"*) for a in "\$@"; do [ "\${a}" = -i ] || p="\${a}"; done; s="\${p#*/commits/}"; echo "ci \${s%%/*}" >> "${FLOWLOG}" ;;   # the gh shim appends -i to a conditional read
esac
exec "${MGH}/gh" "\$@"
EOF
cat > "${FLOWBIN}/codex" <<EOF
#!/bin/sh
cat > /dev/null; echo "codex \$(git rev-parse HEAD)" >> "${FLOWLOG}"; echo "No findings."
EOF
chmod +x "${FLOWBIN}/gh" "${FLOWBIN}/codex"
# dropped-lines fetches the PR's head from an origin whose URL ends in o/svc: for this block, svc's clone
# points at such a copy of svc.git, each push published as refs/pull/<n>/head (push_to), put back after.
FLOWORIGIN="${ROOT}/flow-origin/o/svc.git"; mkdir -p "${FLOWORIGIN%/*}"
git clone -q --bare "${ROOT}/svc.git" "${FLOWORIGIN}"; git -C "${ROOT}/svc" remote set-url origin "${FLOWORIGIN}"
# flow_pane <slug> <command> — <command> from review-<slug>'s pane, as from_pane runs it, with the flow
# stubs first and a minute for a CI read: a slow read is no failure of the follow.
flow_pane() {
  local pane; pane="$(awk -v n="review-$1" '$1 == n { p = $2 } END { print p }' "${ROOT}/agents")"
  (cd "${ROOT}/svc-wt/$1" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID="${pane}" PATH="${FLOWBIN}:${MGH}:${STUB_BIN}:${PATH}" \
    SWARM_AGENT="review-$1" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 SWARM_MERGE_CI_SECONDS=60 bash -c "$2" 2>&1)
}
# push_to <slug> <PR URL> — the builder's push: a new commit on <slug>'s worktree, which the PR's head (both
# gh stubs, and the origin's refs/pull/<n>/head) now names, its CI green as the first head's. Prints it.
push_to() {
  local wt="${ROOT}/svc-wt/$1" h
  h="$("${GIT[@]}" -C "${wt}" commit-tree "HEAD^{tree}" -p HEAD -m "push $1")"; "${GIT[@]}" -C "${wt}" reset -q --hard "${h}"
  git -C "${wt}" push -q -f origin "${h}:refs/pull/${2##*/}/head"
  echo "${h}" > "${ROOT}/head"; echo "${h}" > "${FXH}/head"
  cp "${FXH}/${HEAD_SHA}.checks" "${FXH}/${h}.checks"; cp "${FXH}/${HEAD_SHA}.status" "${FXH}/${h}.status"
  echo "${h}"
}
# follow <slug> <PR URL> <brief> <site sentence> — the follow at one moved-head site: the backquoted
# commands of <site sentence> (that site's own words and its follow, found whole in <brief> first, so a
# site that stops instead runs nothing here), run in order with the worktree's HEAD for the head
# placeholder, then the dropped-lines command --next prints, the brief's PR body read and the pass: the
# review file written as --next's line says, then the brief's review --head on the new head. Prints
# --next's output; a step that fails says so on stderr, and the stub log the caller checks lacks it.
follow() {
  local cmds c h nxt dl out rc
  [[ "$3" == *"$4"* ]] || { echo "follow $1: the brief has no such sentence: $4" >&2; return; }
  # shellcheck disable=SC2016 # the backticks are the brief's
  cmds="$(grep -o '`[^`]*`' <<< "$4" | tr -d '`')"
  while IFS= read -r c; do
    h="$(git -C "${ROOT}/svc-wt/$1" rev-parse HEAD)"; c="${c//<that head, from git rev-parse HEAD>/${h}}"
    case "${c}" in
      # Before the green step: a review file still there would be read as a finished review meanwhile.
      *" wait-pr --head "*) printf 'review-file %s prev %s\n' "$(head -1 "${p}/.swarm/reviews/$1.md" 2>/dev/null || echo none)" \
                              "$(head -1 "${p}/.swarm/reviews/$1.md.prev" 2>/dev/null || echo none)" >> "${FLOWLOG}"
                            flow_pane "$1" "${c}" > /dev/null || echo "follow $1: the follow's wait-pr exited non-zero" >&2 ;;
      *" review-agent --next "*) nxt="$(flow_pane "$1" "${c}")" || echo "follow $1: the brief's --next exited non-zero: ${nxt}" >&2 ;;
      *) flow_pane "$1" "${c}" > /dev/null || echo "follow $1: the follow's ${c##* swarm.sh } exited non-zero" >&2 ;;
    esac
  done <<< "${cmds}"
  # The command on --next's dropped-lines line, between its first pair of backticks.
  # shellcheck disable=SC2016 # the backticks are --next's
  dl="$(sed -n 's/^This round.s dropped-lines check: run `\([^`]*\)`.*/\1/p' <<< "${nxt}")"
  # Logged with its exit and, on a failure, its last line: a check that could not run is no check.
  out="$(flow_pane "$1" "${dl}")" && rc=0 || rc=$?
  if [[ ${rc} -eq 0 ]]; then out=""; else out=" exit ${rc}: $(tail -1 <<< "${out}")"; fi
  printf 'dropped-lines %s%s\n' "$(awk '{ print $(NF - 1) }' <<< "${dl}")" "${out}" >> "${FLOWLOG}"
  flow_pane "$1" "$(cmd_in "$3" " --json body ")" > /dev/null || echo "follow $1: the brief's PR body read exited non-zero" >&2
  h="$(git -C "${ROOT}/svc-wt/$1" rev-parse HEAD)"
  printf '%s\n' "head: ${h}" "## Findings" "none" "## Handled by the review agent" "none" > "${p}/.swarm/reviews/$1.md"
  c="$(cmd_in "$3" " review $1 --head ${HEAD_SHA} ")"; c="${c//--head ${HEAD_SHA}/--head ${h}}"
  if flow_pane "$1" "${c}" > /dev/null; then echo "verdict pass ${h}" >> "${FLOWLOG}"; else echo "verdict refused ${h}" >> "${FLOWLOG}"; fi
  printf '%s' "${nxt}"
}
# m_start <slug> <PR URL> — <slug>, ready under epic e, its worktree at the first head, with review-<slug>
# started on it (round 1, no findings tell) and idle in its pane. Prints its flattened brief.
m_start() {
  sed -e "s/s4/$1/g" -e "s/^status: review$/status: ready/" "${b}/stories/s4.md" > "${b}/stories/$1.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/$1" "${ROOT}/svc-wt/$1" origin/main
  echo "${HEAD_SHA}" > "${ROOT}/head"; echo "${HEAD_SHA}" > "${FXH}/head"
  printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-17T09:00:00Z story "$1" - ok >> "${p}/.swarm/events.tsv"
  run review-agent "$1" "$2" > /dev/null || echo "FAIL review-agent $1 exited non-zero"
  done_agent "review-$1"
  tr -s '[:space:]' ' ' < "${p}/.swarm/briefs/review-$1.md"
}
# flow_after <head> — the flow log from its last move line on, with <head> as H2 and the first head as H1.
flow_after() { awk '/^moved$/ { n = 0; delete l; next } { l[++n] = $0 } END { for (i = 1; i <= n; i++) print l[i] }' "${FLOWLOG}" | sed -e "s/$1/H2/g" -e "s/${HEAD_SHA}/H1/g" | awk '!s[$0]++' | paste -sd'|' -; }
# no_pass_on_h1 <slug> — "none" when <slug>'s review file is no pass of the first head as review_pass
# (watch's and next's test) reads it, "a pass of H1" when it is. Its libraries load only with set +u.
# binary.sh, die and the settings are binary_run's frame, as swarm.sh sets it, for review_pass's
# _review-pass entry; EVENTS_LOG is the project's, which the entry's base reads take.
# shellcheck disable=SC1090 # swarm.sh's libraries, in this subshell alone
# shellcheck disable=SC2034,SC2329 # the frame's names and functions, which the sourced binary_run reads
no_pass_on_h1() {
  (set +u; BOARD="${b}"; PROJECT_DIR="${p}"; for f in build merge board binary; do . "${SWARM%/*}/lib/${f}.sh"; done
   SWARM_HOME="${SWARM%/bin/swarm.sh}"; EVENTS_LOG="${p}/.swarm/events.tsv"
   die() { echo "$*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
   if review_pass "$1" "${HEAD_SHA}"; then echo "a pass of H1"; else echo none; fi)
}
# reviews_of <slug> — the ok review lines events.tsv has for <slug>: each one a story put in review.
reviews_of() { awk -F'\t' -v s="$1" '$2 == "review" && $3 == s && $5 ~ /^ok/' "${p}/.swarm/events.tsv" | wc -l | tr -d ' '; }
: > "${p}/.claude/swarm/config"; : > "${FLOWLOG}"
PRM=https://github.com/o/svc/pull/15
mbrief="$(m_start m1 "${PRM}")"
# mfollow <slug> <PR URL> — the follow the brief gives at each moved-head site (internal/brief's FollowMoved).
mfollow() { echo "run the green step above on the new head, waiting with \`SWARM_PROJECT=${p} ${SWARM} wait-pr --head <that head, from git rev-parse HEAD> $2\`, then run \`SWARM_PROJECT=${p} ${SWARM} review-agent --next $1 $2\` and do the round it prints in this session"; }
MFOLLOW="$(mfollow m1 "${PRM}")"
# Site 1, the green step: the builder pushed past the first head before any findings went out. The brief's
# plain wait-pr reports the new head green, and the agent follows it.
M2="$(push_to m1 "${PRM}")"
flow_pane m1 "$(cmd_in "${mbrief}" " wait-pr ${PRM}")" > /dev/null || echo "FAIL the brief's wait-pr for m1 exited non-zero"
echo moved >> "${FLOWLOG}"   # after the plain wait-pr: the follow's own green step must read the new head's CI
SITE="When the builder pushed past ${HEAD_SHA} before any findings or wording nudge went to it, that head has had no review: ${MFOLLOW}"
check "m1's brief follows a push past its start head in the green step" "yes" "$(has "${SITE}" "${mbrief}")"
nxt="$(follow m1 "${PRM}" "${mbrief}" "${SITE}")"
check "the brief's --next from review-m1's pane prints round 1 at the new head, says to follow a worktree that moves again, and m1.head reads it" "yes|yes|yes|0|${M2}" \
  "$(has "Review round 1 of story m1 again: ${PRM}'s head moved from ${HEAD_SHA} to ${M2}" "${nxt}")|$(has "$(round_line 1)" "${nxt}")|$(has "If the worktree moved, write neither: follow the new head as your brief says, with the green step on it, then review-agent --next again." "${nxt}")|$(grep -c "head moved:" <<< "${nxt}" || true)|$(cat "${p}/.swarm/reviews/m1.head")"
check "after the pass of the new head is written, the brief's review --head on it exits 0 and m1 is in review" "verdict pass ${M2}|review" \
  "$(grep '^verdict' "${FLOWLOG}" | tail -1)|$(fm_of m1 status)"
check "site 1: the green step, the dropped-lines check and the PR body check on the new head run, in that order, before the verdict, and nothing records a pass of the first head" \
  "review-file none prev none|ci H2|dropped-lines H2|body H2|verdict pass H2|none|1" "$(flow_after "${M2}")|$(no_pass_on_h1 m1)|$(reviews_of m1)"
# Site 2, the review's end: the agent reviewed the first head, then the worktree moved under it.
PRM=https://github.com/o/svc/pull/16
mbrief="$(m_start m2 "${PRM}")"; MFOLLOW="$(mfollow m2 "${PRM}")"
flow_pane m2 "$(cmd_in "${mbrief}" " --json body ")" > /dev/null || echo "FAIL the brief's PR body read for m2 exited non-zero"
echo moved >> "${FLOWLOG}"; M2="$(push_to m2 "${PRM}")"
SITE="If HEAD moved, the worktree moved under you, so this review is of a head the PR no longer has: drop its findings, wait for the builder as above, and ${MFOLLOW}"
check "m2's brief follows a worktree whose HEAD moved by the review's end" "yes" "$(has "${SITE}" "${mbrief}")"
follow m2 "${PRM}" "${mbrief}" "${SITE}" > /dev/null
check "site 2: the green step, the dropped-lines check and the PR body check on the new head run, in that order, before the verdict, and nothing records a pass of the first head" \
  "review-file none prev none|ci H2|dropped-lines H2|body H2|verdict pass H2|none|1|review" "$(flow_after "${M2}")|$(no_pass_on_h1 m2)|$(reviews_of m2)|$(fm_of m2 status)"
# Site 3, review's refusal: the agent passed the first head and wrote its review file, then a push came
# before its review --head, which refuses it. The brief has it move that pass aside before the follow.
PRM=https://github.com/o/svc/pull/17
mbrief="$(m_start m3 "${PRM}")"; MFOLLOW="$(mfollow m3 "${PRM}")"
flow_pane m3 "$(cmd_in "${mbrief}" " --json body ")" > /dev/null || echo "FAIL the brief's PR body read for m3 exited non-zero"
printf '%s\n' "head: ${HEAD_SHA}" "## Findings" "none" "## Handled by the review agent" "none" > "${p}/.swarm/reviews/m3.md"
echo moved >> "${FLOWLOG}"; M2="$(push_to m3 "${PRM}")"
check "the brief's review --head on the first head refuses once the head moved, leaving m3 ready" "1|ready" \
  "$(set +e; flow_pane m3 "$(cmd_in "${mbrief}" " review m3 --head ${HEAD_SHA} ")" > /dev/null; echo "$?")|$(fm_of m3 status)"
SITE="When review refuses because the PR's head is no longer ${HEAD_SHA} (a push since your review), that head has had no review, and the story is not in review. First move your pass of ${HEAD_SHA} aside, with \`mv ${p}/.swarm/reviews/m3.md ${p}/.swarm/reviews/m3.md.prev\`, so no review file is there while you follow: a wait on you, or a review agent's start, would read it as a finished review. Then write no review file for the new head yet, and ${MFOLLOW}"
check "m3's brief follows review's moved-head refusal" "yes" "$(has "${SITE}" "${mbrief}")"
follow m3 "${PRM}" "${mbrief}" "${SITE}" > /dev/null
check "site 3: the pass of the first head is aside before the green step, then the dropped-lines check and the PR body check on the new head run, in that order, before the verdict, and nothing records a pass of the first head" \
  "review-file none prev head: H1|ci H2|dropped-lines H2|body H2|verdict pass H2|none|1|review|head: ${HEAD_SHA}" \
  "$(flow_after "${M2}")|$(no_pass_on_h1 m3)|$(reviews_of m3)|$(fm_of m3 status)|$(head -1 "${p}/.swarm/reviews/m3.md.prev")"

git -C "${ROOT}/svc" remote set-url origin "${ROOT}/svc.git"

# --- review --head on a head past the reviewed one (internal/review's Heads, base_merges_only): a head that adds only
# git's own clean merges of the base takes the pass, with a base-accepted line review_pass follows; a
# merge with an edit of its own, or a commit of the PR's own, is refused as a moved head, as before.
# The svc clone's origin moves to ${ROOT}/o/svc.git, so its URL ends in o/svc, the PR's repo; W pushes
# main there and each case's head to refs/pull/15/head, the ref base_merges_only fetches.
"${GIT[@]}" clone -q --bare "${ROOT}/svc.git" "${ROOT}/o/svc.git"
"${GIT[@]}" -C "${ROOT}/svc" remote set-url origin "${ROOT}/o/svc.git"
W="${ROOT}/w3"; "${GIT[@]}" clone -q "${ROOT}/o/svc.git" "${W}"
PRC=https://github.com/o/svc/pull/15
# wc3 <file> <text> — a commit on W's branch writing <file>; prints it.
wc3() { echo "$2" > "${W}/$1"; "${GIT[@]}" -C "${W}" add -A; "${GIT[@]}" -C "${W}" commit -qm "$1"; "${GIT[@]}" -C "${W}" rev-parse HEAD; }
# merge_main <branch> [<file> <text>] — on <branch>, git's own merge of main, or with <file> then written
# as <text> in the merge (an edit of its own, so its remerge-diff is not empty); prints the merge.
merge_main() {
  "${GIT[@]}" -C "${W}" checkout -q "$1"; "${GIT[@]}" -C "${W}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
  [[ $# -lt 2 ]] || echo "$3" > "${W}/$2"
  "${GIT[@]}" -C "${W}" add -A; "${GIT[@]}" -C "${W}" commit -q --no-edit; "${GIT[@]}" -C "${W}" rev-parse HEAD
}
# The PR's one workflow, ci.yml, runs on every pull_request, so ci_gate head, given the PR's base, number
# and file count as wait-pr gives them, waits for a pull_request run of it on the head.
echo '[{"name":"ci.yml","path":".github/workflows/ci.yml","type":"file"}]' > "${FXH}/workflows"
printf 'name: ci\non:\n  pull_request:\n' > "${FXH}/wf.ci.yml"
# h3_at <head> [<status> <conclusion>] — PR 15's head is <head> (gh and refs/pull/15/head), its one check
# run test is <status> <conclusion> (completed success, green, by default), and so is the one
# pull_request run of ci.yml on it; h3 is ready with no prs:, and its review file is a pass on REV, the
# head the review read.
h3_at() {
  "${GIT[@]}" -C "${W}" push -q -f "${ROOT}/o/svc.git" "$1:refs/pull/15/head"; echo "$1" > "${FXH}/head"
  local c=null; [[ "${3-success}" == null ]] || c="\"${3-success}\""
  printf '{"total_count":1,"check_runs":[{"name":"test","status":"%s","conclusion":%s,"html_url":"https://github.com/o/svc/runs/1","path":".github/workflows/test.yml","head_sha":"%s"}]}\n' \
    "${2:-completed}" "${c}" "$1" > "${FXH}/$1.checks"
  echo '{"total_count":0,"statuses":[]}' > "${FXH}/$1.status"
  printf '{"total_count":1,"workflow_runs":[{"id":1,"name":"ci","path":".github/workflows/ci.yml","event":"pull_request","status":"%s","conclusion":%s,"html_url":"https://github.com/o/svc/actions/runs/1","head_sha":"%s"}]}\n' \
    "${2:-completed}" "${c}" "$1" > "${FXH}/$1.runs"
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" "repo: svc" "touches: [bin/h3.sh:fn_h3]" --- "" "# h3" > "${b}/stories/h3.md"
  rm -f "${p}/.swarm/state/h3"*; mkdir -p "${p}/.swarm/reviews"
  printf '%s\n' "head: ${REV}" "## Findings" "none" > "${p}/.swarm/reviews/h3.md"
}
# review_h3 — review h3 --head REV PRC, as a review agent runs it: output, then rc:<exit>.
review_h3() { (cd "${ROOT}/svc" && env -u SWARM_PROJECT SWARM_PROJECT="${p}" PATH="${MGH}:${STUB_BIN}:${PATH}" bash "${SWARM}" review h3 --head "${REV}" "${PRC}" 2>&1; echo "rc:$?"); }
# h3_pass <sha> — whether review_pass counts <sha> as reviewed for h3, as the lead's unmerged: line reads it:
# through swarm.sh _lead-reads review-pass, whose frame the binary's base reads that review_pass runs need.
h3_pass() {
  local out
  out="$(cd "${ROOT}/svc" && env -u SWARM_PROJECT SWARM_PROJECT="${p}" PATH="${MGH}:${STUB_BIN}:${PATH}" bash "${SWARM}" _lead-reads review-pass h3 "$1" 2>&1)"
  if [[ "${out}" == "review-pass"$'\t'"h3"$'\t'"$1"$'\t'"0" ]]; then echo pass; else echo none; fi
}
accepted_lines() { awk -F'\t' '$2 == "base-accepted" && $3 == "h3" { sub(/ ~~ .*/, "", $5); print $5 }' "${p}/.swarm/events.tsv"; }
"${GIT[@]}" -C "${W}" checkout -q -b story/h3; REV="$(wc3 h3.txt one)"
"${GIT[@]}" -C "${W}" checkout -q main; wc3 g.txt g1 > /dev/null; "${GIT[@]}" -C "${W}" push -q origin main
"${GIT[@]}" -C "${W}" checkout -q -b own "${REV}"; OWN="$(wc3 h3.txt two)"
"${GIT[@]}" -C "${W}" checkout -q -b edit "${REV}"; EDIT="$(merge_main edit extra.txt mine)"
CLEAN="$(merge_main story/h3)"
moved="the head of ${PRC} is"
for c in "a commit of the PR's own:${OWN}:${OWN:0:7}, after ${REV:0:7}, is a commit of its own, not a merge of main" \
         "a merge of the base with an edit of its own:${EDIT}:merge ${EDIT:0:7} is not git's own merge of its parents"; do
  name="${c%%:*}"; rest="${c#*:}"; sha="${rest%%:*}"; why="${rest#*:}"
  h3_at "${sha}"; o="$(review_h3)"
  check "review --head on ${name} refuses as a moved head, saying why, and leaves h3 ready with no pass on it" "rc:1|yes|yes|ready||none" \
    "$(tail -1 <<< "${o}")|$(has "review: ${moved} ${sha:0:7}, not ${REV:0:7}, the head that passed review; h3 is unchanged: the new head needs a review of its own" "${o}")|$(has "review: ${PRC}'s head ${sha:0:7} is not ${REV:0:7} plus clean merges of main: ${why}" "${o}")|$(fm_of h3 status)|$(accepted_lines)|$(h3_pass "${sha}")"
done
# A clean merge whose CI has not finished: the review waited for green on REV only, so the head is not taken.
h3_at "${CLEAN}" in_progress null; o="$(review_h3)"
check "review --head on a clean merge of the base whose CI has not finished refuses as a moved head, naming wait-pr, and leaves h3 ready with no pass on it" "rc:1|yes|yes|yes|ready||none" \
  "$(tail -1 <<< "${o}")|$(has "review: ${moved} ${CLEAN:0:7}, not ${REV:0:7}, the head that passed review; h3 is unchanged" "${o}")|$(has "review: ${PRC}'s head ${CLEAN:0:7} adds only clean merges of main (${CLEAN:0:7}) to ${REV:0:7}, but CI on it is not finished: " "${o}")|$(has "; once swarm.sh wait-pr --head ${CLEAN} ${PRC} exits 0, review --head ${REV} takes it" "${o}")|$(fm_of h3 status)|$(accepted_lines)|$(h3_pass "${CLEAN}")"
# A clean merge whose one check is green while ci.yml, which runs on every pull_request, has not started
# on it: CI there is not finished, as wait-pr reads it, so the head is not taken.
h3_at "${CLEAN}"; echo '{"total_count":0,"workflow_runs":[]}' > "${FXH}/${CLEAN}.runs"; o="$(review_h3)"
check "review --head on a clean merge of the base with its one check green and ci.yml not started on it refuses as a moved head, naming ci.yml with no run on the head, and leaves h3 ready with no pass on it" "rc:1|yes|yes|ready||none" \
  "$(tail -1 <<< "${o}")|$(has "review: ${moved} ${CLEAN:0:7}, not ${REV:0:7}, the head that passed review; h3 is unchanged" "${o}")|$(has "review: ${PRC}'s head ${CLEAN:0:7} adds only clean merges of main (${CLEAN:0:7}) to ${REV:0:7}, but CI on it is not finished: .github/workflows/ci.yml (no run on ${CLEAN:0:7}); once swarm.sh wait-pr --head ${CLEAN} ${PRC} exits 0" "${o}")|$(fm_of h3 status)|$(accepted_lines)|$(h3_pass "${CLEAN}")"
h3_at "${CLEAN}"
check "before review --head, the clean merge ${CLEAN:0:7} has no pass of its own" "none" "$(h3_pass "${CLEAN}")"
o="$(review_h3)"
check "review --head on the reviewed head plus one clean merge of the base, its check and ci.yml's pull_request run green, puts h3 in review, says so naming both heads, and records the pass on the new head" \
  "rc:0|yes|review|${PRC}|${CLEAN} from ${REV}|pass" \
  "$(tail -1 <<< "${o}")|$(has "accepted: ${PRC}'s head ${CLEAN:0:7} adds only clean merges of main (${CLEAN:0:7}) to ${REV:0:7}, the reviewed head; its pass counts for ${CLEAN:0:7}" "${o}")|$(fm_of h3 status)|$(fm_of h3 prs)|$(accepted_lines)|$(h3_pass "${CLEAN}")"
check "the clone keeps no ref of review --head's fetch" "" "$(git -C "${ROOT}/svc" for-each-ref refs/swarm)"
# A merge of the base git cannot make on its own: main renames d1, the PR's folder, to d2, and the merge
# keeps the PR's d1/h3 where it was. Its remerge-diff is not empty, but the PR's own diff is the same, so
# the review carries (base_merges_only's carried).
"${GIT[@]}" -C "${W}" checkout -q main; mkdir -p "${W}/d1"; wc3 d1/a a > /dev/null
"${GIT[@]}" -C "${W}" checkout -q -b carry; REV="$(wc3 d1/h3 one)"
"${GIT[@]}" -C "${W}" checkout -q main; "${GIT[@]}" -C "${W}" mv d1 d2; "${GIT[@]}" -C "${W}" commit -qm "d1 to d2"; "${GIT[@]}" -C "${W}" push -q origin main
"${GIT[@]}" -C "${W}" checkout -q carry; "${GIT[@]}" -C "${W}" merge -q --no-ff --no-commit main > /dev/null 2>&1 || true
mkdir -p "${W}/d1"; echo one > "${W}/d1/h3"; rm -f "${W}/d2/h3"
"${GIT[@]}" -C "${W}" add -A; "${GIT[@]}" -C "${W}" commit -q --no-edit; CARRY="$("${GIT[@]}" -C "${W}" rev-parse HEAD)"
h3_at "${CARRY}"; o="$(review_h3)"
check "review --head on the reviewed head plus a merge of the base that leaves the PR's own diff as it was puts h3 in review, says the review carried, and records the pass on the new head" \
  "rc:0|yes|review|${CARRY} from ${REV}|pass" \
  "$(tail -1 <<< "${o}")|$(has "review carried: ${REV:0:7} -> ${CARRY:0:7} (base merged only)" "${o}")|$(fm_of h3 status)|$(accepted_lines | tail -1)|$(h3_pass "${CARRY}")"

# --- A fast-forward: GitHub merged the base into ff1's PR mid-review, and merge could not check that
# head (base merge unchecked:). The merge is on origin's story/ff1 only (the origin the review --head
# checks above left svc on), so the worktree lacks it and sits one merge commit behind. Clean, it is
# fast-forwarded and the review starts, saying so; with an
# uncommitted change it is refused as before and left where it was. If AtHead stops
# fast-forwarding, the clean start is refused, and this goes red; if it fast-forwards over uncommitted
# work, the first check goes red.
sed "s/s4/ff1/g" "${b}/stories/s4.md" > "${b}/stories/ff1.md"
"${GIT[@]}" -C "${ROOT}/svc" fetch -q origin
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/ff1 "${ROOT}/svc-wt/ff1" origin/main
FFWT="${ROOT}/svc-wt/ff1"; FFAT="$(git -C "${FFWT}" rev-parse HEAD)"; FFTREE="$(git -C "${FFWT}" rev-parse "HEAD^{tree}")"
FFO="$(git -C "${FFWT}" remote get-url origin)"
FFBASE="$("${GIT[@]}" -C "${FFO}" commit-tree "${FFTREE}" -p "${FFAT}" -m "on main since")"
FFM="$("${GIT[@]}" -C "${FFO}" commit-tree "${FFTREE}" -p "${FFAT}" -p "${FFBASE}" -m "Merge branch main into story/ff1")"
git -C "${FFO}" update-ref refs/heads/story/ff1 "${FFM}"
echo "${FFM}" > "${ROOT}/head"; echo "${GREEN}" > "${ROOT}/checks"; echo mark >> "${ROOT}/herdr.log"
# ff_starts — the agents herdr started since the last mark line in its log (a start opens a pane too).
ff_starts() { awk '/^mark$/ { n = 0; next } /^agent start/ { n++ } END { print n + 0 }' "${ROOT}/herdr.log"; }
echo wip > "${FFWT}/wip.txt"
check "a worktree one merge commit behind the PR's head with an uncommitted change is refused, naming the uncommitted change, left where it was, with nothing started" "1|yes|${FFAT}|0" \
  "$(set +e; o="$(run review-agent ff1 "${PR}")"; echo "$?|$(has "ff1's worktree is at ${FFAT}, not the PR's head ${FFM}, and has uncommitted changes, so it was not fast-forwarded; nothing was started: wait for its builder to commit and push" "${o}")")|$(git -C "${FFWT}" rev-parse HEAD)|$(started)"
rm "${FFWT}/wip.txt"
check "a clean worktree one merge commit behind the PR's head is fast-forwarded to it, says so, and the review agent starts" "0|yes|${FFM}|1" \
  "$(set +e; o="$(run review-agent ff1 "${PR}")"; echo "$?|$(has "review-agent: fast-forwarded ${FFWT} from ${FFAT} to the PR's head ${FFM}, which adds only merges to it" "${o}")")|$(git -C "${FFWT}" rev-parse HEAD)|$(ff_starts)"
done_agent review-ff1

# --- The base merge unchecked: follow from the review agent's own pane, as its brief now has it run
# first: review-ff2 reviewed H, then GitHub merged the base into ff2's PR on origin only, and no builder
# ff2 is open. review-agent --next fast-forwards the clean worktree to that merge and prints the round
# again on it, with no tell to anyone; with an uncommitted change it refuses, naming that change, and
# moves nothing. If AtHead's fast-forward stops fast-forwarding, the clean --next is refused and this goes red.
sed "s/s4/ff2/g" "${b}/stories/s4.md" > "${b}/stories/ff2.md"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/ff2 "${ROOT}/svc-wt/ff2" origin/main
F2WT="${ROOT}/svc-wt/ff2"; F2AT="$(git -C "${F2WT}" rev-parse HEAD)"; F2TREE="$(git -C "${F2WT}" rev-parse "HEAD^{tree}")"
echo "${F2AT}" > "${ROOT}/head"
printf '%s\t%s\t%s\t%s\t%s\n' 2026-10-16T12:00:00Z story ff2 - ok >> "${p}/.swarm/events.tsv"
F2RC="$(set +e; run review-agent ff2 "${PR}" >/dev/null; echo "$?")"
F2P="$(awk '$1 == "review-ff2" { p = $2 } END { print p }' "${ROOT}/agents")"
echo "head: ${F2AT}" > "${p}/.swarm/reviews/ff2.md"; mv "${p}/.swarm/reviews/ff2.md" "${p}/.swarm/reviews/ff2.md.prev"
F2BASE="$("${GIT[@]}" -C "${FFO}" commit-tree "${F2TREE}" -p "${F2AT}" -m "on main since ff2")"
F2M="$("${GIT[@]}" -C "${FFO}" commit-tree "${F2TREE}" -p "${F2AT}" -p "${F2BASE}" -m "Merge branch main into story/ff2")"
git -C "${FFO}" update-ref refs/heads/story/ff2 "${F2M}"; echo "${F2M}" > "${ROOT}/head"
echo mark >> "${ROOT}/herdr.log"; was="$(reviews_now)"
# ff2_quiet — no agent started and no brief or tell sent since the last mark, no builder ff2 listed,
# and no tell to ff2 in events.tsv.
ff2_quiet() {
  awk '/^mark$/ { n = 0; next } /^(agent (start|prompt)|tab create|pane split)/ { n++ } END { print n + 0 }' "${ROOT}/herdr.log"
  awk '$1 == "ff2"' "${ROOT}/agents"; awk -F'\t' '$3 == "ff2" && $2 ~ /^tell/' "${p}/.swarm/events.tsv"
}
echo wip > "${F2WT}/wip.txt"
check "--next with the worktree one merge commit behind the PR's head and an uncommitted change refuses, naming the change, and moves nothing" "1|yes|${F2AT}|yes|0" \
  "$(set +e; o="$(HERDR_PANE_ID="${F2P}" run review-agent --next ff2 "${PR}")"; echo "$?|$(has "review-agent --next: ff2's worktree is at ${F2AT}, not the PR's head ${F2M}, and has uncommitted changes, so it was not fast-forwarded; no round was started" "${o}")")|$(git -C "${F2WT}" rev-parse HEAD)|$([[ "$(reviews_now)" == "${was}" ]] && echo yes || echo no)|$(ff2_quiet)"
rm "${F2WT}/wip.txt"
check "--next with no builder open and a clean worktree behind GitHub's base merge fast-forwards it, prints the round again on the new head, and tells no one" "0|0|yes|yes|${F2M}|${F2M}|0" \
  "${F2RC}|$(set +e; o="$(HERDR_PANE_ID="${F2P}" run review-agent --next ff2 "${PR}")"; echo "$?|$(has "review-agent --next: fast-forwarded ${F2WT} from ${F2AT} to the PR's head ${F2M}, which adds only merges to it" "${o}")|$(has "Review round 1 of story ff2 again: ${PR}'s head moved from ${F2AT} to ${F2M}" "${o}")")|$(git -C "${F2WT}" rev-parse HEAD)|$(cat "${p}/.swarm/reviews/ff2.head")|$(ff2_quiet)"
done_agent review-ff2

check "policy review prints claude opus high" "claude opus high" "$(run policy review)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
