# shellcheck shell=bash
# upgrade_fixture.sh — sourced by upgrade_test.sh, upgrade_detached_test.sh, upgrade_backlog_test.sh,
# upgrade_mixed_test.sh and cmd/swarm's upgrade Go tests, so that no one of them runs long: a project whose
# path holds a space, with epic e, its conductor and builders b1 and b2, the stubs, and the helpers
# their cases use. A file that sources it first sets REPO, SWARM and H (its own mktemp root), and exports CLAUDE_CONFIG_DIR under it (sleep_scale_test
# reads each test file for that). claude agents --json is a stub printing ${H}/claude.json; with
# ${H}/flip ("<n> <sed expression>"), its calls after the n-th print it through the expression, and then
# through ${H}/flip2's, the same way; its call numbered in ${H}/claudehang hangs for 40 seconds, then
# logs "claude <n> woke", unless killed first. gh is a stub on PATH (see it below). herdr is a stub on PATH: agent list reads ${H}/agents ("<name>
# <pane> <session>" lines), agent wait says idle at once, process-info shows ${H}/argv-<pane> (in folder
# "${H}/wt <pane>", its shell_pid ${H}/shell-<pane>'s, else ${H}/shell-idle's, else none) until one
# send-keys sends ctrl+c twice (then a shell), agent start reads a line of
# its stdin, brings claude back, runs ${H}/onstart-<name> if there is one (an agent whose session is -
# has none; process-info fails while ${H}/pifail exists, and claude ignores ctrl+c while ${H}/noexit
# does), pane run keeps the launch file it runs as ${H}/launch-<pane>, pane wait-output fails while
# ${H}/envfail exists, and an agent prompt asking for a handover writes its file (not while
# ${H}/nohandover exists) and runs ${H}/onhandover if there is one; agent start hangs while
# ${H}/slowstart exists, and while ${H}/hangstart does, for 2 minutes at most, ignoring a TERM, as a
# prompt telling a conductor the upgrade stopped before it moved it does while ${H}/hangprompt exists;
# agent list gives each agent the status in ${H}/status (idle when there is none); agent read hangs for
# 40 seconds while ${H}/readhang exists, then logs "agent read woke", unless killed first;
# agent list fails three times once ${H}/listfail exists, and always while ${H}/listdown does, and once
# while ${H}/listfail1 does; agent list hangs for 40 seconds once while ${H}/listhang exists, then
# logs "agent list woke", unless killed first; agent list sleeps the seconds ${H}/listslow holds before it prints,
# while it exists; agent list runs ${H}/onlist once, after printing, once the claude stub's
# call numbered in ${H}/arm has made ${H}/armed (each claude call logs "claude <n>"); a prompt telling
# an agent it was restarted fails while ${H}/promptfail exists, and one telling it upgrade could not
# restart it while ${H}/sayfail does. Every call is logged. Only the case's own run meets agent list's
# failures and ${H}/onlist, and only its claude calls are counted: upgrade() numbers each run
# (UPGRADE_TEST_RUN, kept in ${H}/run while it runs, else 0; the count is kept in ${H}/runs, so a run
# from a subshell still gets a number of its own; a swarm.sh call outside upgrade() carries none, so it
# meets neither, even while ${H}/run is being rewritten). A note to a busy conductor leaves a wake check
# behind (the binary's _note-wake) that reads both stubs a minute later, in a later case; it gets the plain list
# and JSON, uncounted, so it cannot use up a failure or a count set for that case's run (a stray read
# once took listfail1, and the conductor it should leave was moved).
# tests/diff_fixtures_upgrade.sh's fixtures source it too, for their scene and stubs.
# Every stub writes each log line in one write, as moved_reports_upgrade_test.go's window needs: it ends at the
# first line that begins "agent list", and a line split by a shim's "proc" line beside it would not.
# shellcheck disable=SC2034,SC2153,SC2154 # the files that source it set H and the rest, and use these variables
P="${H}/my proj"; LOG="${H}/herdr.log"
NEW="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${REPO}/.claude-plugin/plugin.json")"
mkdir -p "${P}/docs/epics" "${P}/docs/stories" "${P}/.swarm/state" "${P}/.swarm/versions" "${H}/bin" "${H}/old/0.21.0/bin"
# An older version's root, and a shared folder that holds a swarm.sh link among other tools. A second
# older root is laid out as the plugin cache holds one now: under swarm-dev-pre, with its binary beside bin/.
PRE="${H}/cache/swarm-dev-pre/swarm-dev/0.22.0"
mkdir -p "${H}/old/0.21.0/.claude-plugin" "${PRE}/bin" "${PRE}/.claude-plugin" "${H}/shared"; echo '{"version":"0.21.0"}' > "${H}/old/0.21.0/.claude-plugin/plugin.json"
echo '{"version":"0.22.0"}' > "${PRE}/.claude-plugin/plugin.json"
for d in "${H}/old/0.21.0/bin" "${H}/shared"; do printf '#!/bin/sh\n' > "${d}/swarm.sh"; chmod +x "${d}/swarm.sh"; done
printf '#!/bin/sh\n' | tee "${PRE}/bin/swarm.sh" > "${PRE}/swarm"; chmod +x "${PRE}/bin/swarm.sh" "${PRE}/swarm"
GIT=(git -c user.name=t -c user.email=t@t)
git -C "${P}" init -q
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
for s in b1 b2; do printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# %s\n' "${s}" > "${P}/docs/stories/${s}.md"; done
printf -- '---\nkind: code\nstatus: ready\nepic: other\n---\n\n# x1\n' > "${P}/docs/stories/x1.md"
"${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init
# Untracked, as a project's config is: every restarted agent gets PROVIDER_KEY (agent_env).
mkdir -p "${P}/.claude/swarm"; echo "agent_env = PROVIDER_KEY" > "${P}/.claude/swarm/config"

# b1's worktree, with a commit, an uncommitted change and an untracked file.
WT="${P}-wt/b1"
"${GIT[@]}" -C "${P}" worktree add -q -b story/b1 "${WT}"
echo work > "${WT}/f"; "${GIT[@]}" -C "${WT}" add f && "${GIT[@]}" -C "${WT}" commit -qm b1
echo dirty >> "${WT}/f"; echo new > "${WT}/untracked"
tree_state() { git -C "${WT}" rev-parse HEAD; git -C "${WT}" status --porcelain; cat "${WT}/f" "${WT}/untracked"; }
BEFORE="$(tree_state)"

# A project whose path holds a space. A conductor and two builders of epic e (b1 recorded under s0,
# its session before a /clear; herdr has s1 in its pane now), and x1's builder of another epic.
printf 'w:c conductor\nw:b1 b1\nw:b2 b2\nw:x1 x1\nw:r review-b1\n' > "${P}/.swarm/state/e"   # a conductor's record reads conductor, as the conduct entry's start writes it
printf '%s\n' $'2026-10-20\tconduct\tconduct-e\tclaude\topus\thigh\tsc' $'2026-10-20\tcode\tb1\tclaude\tsonnet\thigh\ts0' \
  $'2026-10-20\tcode\tb2\tclaude\tsonnet\thigh\ts2' $'2026-10-20\tcode\tx1\tclaude\tsonnet\thigh\tsx' \
  $'2026-10-20\treview\treview-b1\tclaude\tsonnet\thigh\tsr' $'2026-10-21\treview\treview-b1\tcodex\tdefault\thigh\t-' > "${P}/.swarm/agents.tsv"   # review-b1 is codex now
printf 'conduct-e w:c sc\nb1 w:b1 s1\nb2 w:b2 s2\nx1 w:x1 sx\nreview-b1 w:r -\n' > "${H}/agents"
for n in conduct-e b1 b2 x1; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
argv() { printf '%s\n' "${CMD[@]}" --model "$2" --effort high "${@:3}" --permission-mode auto --disallowedTools 'Bash(gh pr merge:*)' --settings "{\"env\":{\"SWARM_AGENT\":\"$1\"}}"; }
CMD=(claude)
argv conduct-e opus --session-id sc > "${H}/argv-w:c"
argv b1 sonnet --session-id s1 > "${H}/argv-w:b1"
CMD=(node /usr/local/lib/node_modules/@anthropic-ai/claude-code/cli.js)   # an npm install's claude
argv b2 sonnet --resume s2 > "${H}/argv-w:b2"   # brought back by herdr once already
CMD=(claude)
argv x1 sonnet --session-id sx > "${H}/argv-w:x1"

printf '#!/bin/sh\nH="%s"\n' "${H}" > "${H}/bin/herdr"
cat >> "${H}/bin/herdr" <<'STUB'
[ "$1" = --version ] && { echo "herdr 0.9.5"; exit 0; }
ln=""; for a in "$@"; do ln="$ln$a "; done; printf '%s\n' "$ln" >> "$H/herdr.log"   # one write, so a line another process appends beside it cannot split this one
case "$1 $2" in
  "agent list") if [ -n "${UPGRADE_TEST_RUN:-}" ] && [ "${UPGRADE_TEST_RUN}" = "$(cat "$H/run" 2>/dev/null)" ]; then mine=1; else mine=""; fi   # the case's own run
                [ -z "$mine" ] || [ ! -e "$H/listdown" ] || exit 1
                [ -z "$mine" ] || [ ! -e "$H/listfail1" ] || { rm -f "$H/listfail1"; exit 1; }
                [ -z "$mine" ] || [ ! -e "$H/listhang" ] || { rm -f "$H/listhang"; sleep 40; echo "agent list woke" >> "$H/herdr.log"; }
                [ ! -e "$H/listslow" ] || sleep "$(cat "$H/listslow")"
                if [ -n "$mine" ] && [ -e "$H/listfail" ]; then   # fails three times, then is gone
                  n=$(($(cat "$H/listfail.count" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/listfail.count"
                  [ "$n" -lt 3 ] || rm -f "$H/listfail" "$H/listfail.count"; exit 1; fi
                st="$(cat "$H/status" 2>/dev/null)" || st=idle
                awk -v st="${st:-idle}" 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"%s}", (NR > 1 ? "," : ""), $1, $2, st, ($3 == "-" ? "" : ",\"agent_session\":{\"value\":\"" $3 "\"}") }
                     END { print "]}}" }' "$H/agents"
                [ -z "$mine" ] || [ ! -e "$H/armed" ] || [ ! -x "$H/onlist" ] || { rm -f "$H/armed"; "$H/onlist"; } ;;   # after the list it printed
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent read") [ ! -e "$H/readhang" ] || { sleep 40; echo "agent read woke" >> "$H/herdr.log"; } ;;
  "pane process-info") p="$4"; [ -e "$H/pifail" ] && exit 1
                if [ -e "$H/exited-$p" ]; then echo '{"result":{"process_info":{"foreground_processes":[{"argv":["zsh"]}]}}}'
                else s="$(cat "$H/shell-$p" 2>/dev/null || cat "$H/shell-idle" 2>/dev/null)" || s=""
                     python3 -c 'import json, sys; i = {"foreground_processes": [{"argv": open(sys.argv[1]).read().splitlines(), "cwd": sys.argv[2]}]}
if sys.argv[3]: i["shell_pid"] = int(sys.argv[3])
print(json.dumps({"result": {"process_info": i}}))' "$H/argv-$p" "$H/wt $p" "$s"; fi ;;
  "pane send-keys") p="$3"; n=0; shift 3; for k in "$@"; do [ "$k" = ctrl+c ] && n=$((n + 1)); done
                    [ "$n" -lt 2 ] || [ -e "$H/noexit" ] || touch "$H/exited-$p" ;;   # claude exits on a second ctrl+c at once
  "pane wait-output") [ -e "$H/envfail" ] && exit 1 ;;
  "pane run") p="$3"; eval "set -- $4"; for f; do :; done; cp "$f" "$H/launch-$p" ;;   # the launch file, its last word
  "agent start") read -r -t 1 _ 2>/dev/null || true   # takes a line of its stdin, as a real command may
                 i=0; while [ -e "$H/slowstart" ] && [ "$i" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done
                 [ ! -e "$H/hangstart" ] || { trap '' TERM; i=0; while [ -e "$H/hangstart" ] && [ "$i" -lt 1200 ]; do sleep 0.1; i=$((i + 1)); done; }
                 n="$3"; shift 2; while [ "$1" != --pane ]; do shift; done; rm -f "$H/exited-$2"
                 [ ! -x "$H/onstart-$n" ] || "$H/onstart-$n" ;;
  "agent prompt") case "$4" in *"restarted you on"*) [ -e "$H/promptfail" ] && exit 1 ;; *"could not restart you"*) [ -e "$H/sayfail" ] && exit 1 ;; esac
                  case "$4" in *"before it moved you"*) [ ! -e "$H/hangprompt" ] || { trap '' TERM; i=0; while [ -e "$H/hangprompt" ] && [ "$i" -lt 1200 ]; do sleep 0.1; i=$((i + 1)); done; } ;; esac
                  f="$(printf '%s' "$4" | grep -o '/[^:]*/\.swarm/handover-[^ :]*\.md' | head -1)"
                  case "$4" in *"Write a handover"*) [ -e "$H/nohandover" ] || [ -z "$f" ] || echo "PRs and rounds" > "$f"
                                                     [ ! -x "$H/onhandover" ] || "$H/onhandover" ;; esac
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
esac
exit 0
STUB
chmod +x "${H}/bin/herdr"
printf '#!/bin/sh\nH="%s"\n' "${H}" > "${H}/bin/claude"
cat >> "${H}/bin/claude" <<'STUB'
[ "$*" = "agents --json" ] || { echo "claude stub: unexpected call: $*" >&2; exit 1; }
{ [ -n "${UPGRADE_TEST_RUN:-}" ] && [ "${UPGRADE_TEST_RUN}" = "$(cat "$H/run" 2>/dev/null)" ]; } || { cat "$H/claude.json"; exit 0; }   # not the case's own run: uncounted
n=$(($(cat "$H/claude.count" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/claude.count"
echo "claude $n" >> "$H/herdr.log"
[ "$n" != "$(cat "$H/arm" 2>/dev/null)" ] || touch "$H/armed"
[ "$n" != "$(cat "$H/claudehang" 2>/dev/null)" ] || { sleep 40; echo "claude $n woke" >> "$H/herdr.log"; }
j="$(cat "$H/claude.json")"
[ ! -e "$H/flip" ] || [ "$n" -le "$(cut -d' ' -f1 "$H/flip")" ] || j="$(printf '%s' "$j" | sed "$(cut -d' ' -f2- "$H/flip")")"
[ ! -e "$H/flip2" ] || [ "$n" -le "$(cut -d' ' -f1 "$H/flip2")" ] || j="$(printf '%s' "$j" | sed "$(cut -d' ' -f2- "$H/flip2")")"
printf '%s\n' "$j"
STUB
chmod +x "${H}/bin/claude"
# gh is a stub too, so no upgrade reads the real GitHub for what changed: gh api repos/<o>/<r>/tags
# prints ${H}/gh/tags, and gh api repos/<o>/<r>/commits/<sha>/pulls prints ${H}/gh/pulls-<sha>; with
# no such file, or any other call, it fails as gh off the network does. Each call is logged in ${H}/gh.log.
mkdir -p "${H}/gh"
printf '#!/bin/sh\nH="%s"\n' "${H}" > "${H}/bin/gh"
cat >> "${H}/bin/gh" <<'STUB'
echo "gh $*" >> "$H/gh.log"
for a in "$@"; do
  case "$a" in
    repos/*/tags\?*) f="$H/gh/tags" ;;
    repos/*/commits/*/pulls) f="${a%/pulls}"; f="$H/gh/pulls-${f##*/}" ;;
  esac
done
[ -n "${f:-}" ] && [ -f "$f" ] || { echo "gh stub: no answer for: $*" >&2; exit 1; }
cat "$f"
STUB
chmod +x "${H}/bin/gh"
claude_list() { printf '[{"sessionId":"sc","status":"%s"},{"sessionId":"s1","status":"%s"},{"sessionId":"s2","status":"%s"},{"sessionId":"s0","status":"idle"}]\n' "$@" > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"; }
claude_list idle idle idle

mkdir -p "${H}/tmp"
ENVV=(TMPDIR="${H}/tmp" SWARM_PROJECT="${P}" PROVIDER_KEY=provider-key HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_SLEEP_SCALE=0.01 PATH="${H}/bin:${H}/old/0.21.0/bin:${PRE}/bin:${H}/shared:${PATH}")
echo 0 > "${H}/run"; echo 0 > "${H}/runs"   # run: 0 between runs, so no call is the case's own; runs: the last number given
upgrade() { # [epic] — run upgrade --foreground from the project, its output in ${H}/out and exit code in rc.
  # WAIT_MS, GRACE_MS and STOP_MS set the run's limit, conductor grace and stop (STOP_MS 10 minutes by default,
  # so the run's end never cuts a case's first round short), SCALE the sleeps' scale.
  : > "${LOG}"; rc=0; rm -f "${H}/claude.count" "${P}/.swarm/inbox/conduct-e.md"
  RUN=$(($(cat "${H}/runs") + 1)); echo "${RUN}" > "${H}/runs"; echo "${RUN}" > "${H}/run"   # a file, so a call in a subshell numbers its run too
  (cd "${P}" && env "${ENVV[@]}" UPGRADE_TEST_RUN="${RUN}" SWARM_UPGRADE_GRACE_MS="${GRACE_MS:-200}" SWARM_UPGRADE_WAIT_MS="${WAIT_MS:-60000}" \
    SWARM_UPGRADE_STOP_MS="${STOP_MS:-600000}" SWARM_SLEEP_SCALE="${SCALE:-0.01}" \
    bash "${SWARM}" upgrade "$@" --foreground > "${H}/out" 2>&1) || rc=$?
  echo 0 > "${H}/run"
}

# fresh_stubs — the stubs a no-session builder's fresh start (swarm.sh restart <slug>) needs, in
# ${H}/fresh-bin (FB), to go first on PATH: restart reads the PRs on story/<slug> (gh pr list, []),
# Claude Code's version and opens a pane, and every other call goes to the stubs above. herdr's pane
# close logs and drops the pane from ${H}/agents; tab create and pane split give pane w:f1; an agent
# start of b1 lists the fresh builder in w:f1, with no session; its brief's prompt fails while
# ${H}/freshpromptfail exists.
fresh_stubs() {
  FB="${H}/fresh-bin"; mkdir -p "${FB}"
  printf '#!/bin/sh\nH="%s"\n' "${H}" | tee "${FB}/herdr" "${FB}/claude" > "${FB}/gh"
  cat >> "${FB}/herdr" <<'STUB'
case "$1 $2" in
  "pane close") echo "pane close $3" >> "$H/herdr.log"; grep -v " $3 " "$H/agents" > "$H/agents.new"; mv "$H/agents.new" "$H/agents" ;;
  "tab create"|"pane split") echo "$*" >> "$H/herdr.log"; echo '{"result":{"root_pane":{"pane_id":"w:f1"},"pane":{"pane_id":"w:f1"}}}' ;;
  "agent start") "$H/bin/herdr" "$@"; [ "$3" != b1 ] || echo "b1 w:f1 -" >> "$H/agents" ;;   # herdr lists the fresh builder
  "agent prompt") [ ! -e "$H/freshpromptfail" ] || [ "$3" != w:f1 ] || exit 1; exec "$H/bin/herdr" "$@" ;;   # the fresh builder's brief
  *) exec "$H/bin/herdr" "$@" ;;
esac
STUB
  cat >> "${FB}/claude" <<'STUB'
[ "$1" != --version ] || { echo "2.1.300 (Claude Code)"; exit 0; }
exec "$H/bin/claude" "$@"
STUB
  cat >> "${FB}/gh" <<'STUB'
case "$1 $2" in "pr list") echo '[]' ;; *) exec "$H/bin/gh" "$@" ;; esac
STUB
  chmod +x "${FB}/herdr" "${FB}/claude" "${FB}/gh"
}

fails=0
check() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
calls() { grep -E "^$1 " "${LOG}" || true; }
order() { awk '/^agent prompt/ { print "prompt " $3 } /^pane send-keys/ { print "keys " $3 } /^agent start/ { print "start " $3 }' "${LOG}" | paste -sd'|' -; }

