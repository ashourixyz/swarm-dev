#!/usr/bin/env bash
# guard_forms_test.sh — guard_rule (bin/lib/build.sh), read out of each brief that holds it: the
# builder's (through merge_rule, under both merge settings, from swarm.sh _brief), the review agent's
# (swarm.sh review-agent) and both conductors' (swarm.sh conduct), each as the command writes it.
# Its backticked forms in each are exactly the ones listed here for that brief, with swarm.sh as the
# brief writes it; each Bash form it says passes, fed to hooks/merge-guard.sh as an agent's Bash call,
# is allowed, and the one it says never to write is refused. The Write tool and quoted-heredoc guidance
# is no Bash call, so it is checked as text, as is the no-prompt delete. The backlog conductor's brief also
# names its own inbox, whose name's hash is cksum's of the project's path.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"; HOOK="${REPO}/hooks/merge-guard.sh"
# Under /tmp, as merge_guard_test.sh's: no path in a call may say merge, or the guard parses every call.
tmp="$(mktemp -d /tmp/guard-forms.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
case "${ROOT}" in *[Mm][Ee][Rr][Gg][Ee]*) echo "the test dir ${ROOT} says merge" >&2; rm -rf "${ROOT}"; exit 1 ;; esac
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo no; fi; }
flat() { tr -s '[:space:]' ' ' <<< "$1"; }

# A project whose board holds the epic f and its story s1.
P="${ROOT}/proj"; B="${P}/docs"
mkdir -p "${P}/.claude/swarm" "${B}/stories" "${B}/epics" "${P}/sub"
printf -- '---\nstatus: active\n---\n\n# f\n' > "${B}/epics/f.md"
printf -- '---\nstatus: ready\nkind: code\nepic: f\ntouches: [x.sh]\n---\n\n# s1\n\n**Done when:**\n- it holds\n' > "${B}/stories/s1.md"
git -C "${P}" init -q
git -C "${P}" add . && git -C "${P}" -c user.name=t -c user.email=t@t commit -qm init

# builder <merge> — the brief swarm.sh gives s1's builder under merge = <merge>.
builder() { echo "merge = $1" > "${P}/.claude/swarm/config"; (cd "${P}" && env -u SWARM_PROJECT bash "${SWARM}" _brief s1 2>&1); }
# The review agent's and the conductors' briefs come from swarm.sh review-agent and conduct, run from
# the project under merge = agent and goal = off, with stubs first on PATH: claude, herdr that answers
# its version and an empty agent list and fails every other call (so each command stops at its pane,
# after it has written its brief), and gh that gives s1's PR's head as s1's worktree's. The user's
# settings allow swarm.sh merge, so a conductor starts under merge = agent (merge_rule_stop).
STUBS="${ROOT}/stubs"; WT="${ROOT}/proj-wt/s1"
mkdir -p "${STUBS}" "${CLAUDE_CONFIG_DIR}"
echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${CLAUDE_CONFIG_DIR}/settings.json"
cp "${REPO}/tests/claude_stub.sh" "${STUBS}/claude"
# shellcheck disable=SC2016 # the stubs' own $1 and $2
printf '%s\n' '#!/bin/sh' 'case "$1 $2" in' '  "--version ") echo "herdr 0.9.5" ;;' \
  '  "agent list") echo '"'"'{"result":{"agents":[]}}'"'"' ;;' '  *) exit 1 ;;' 'esac' > "${STUBS}/herdr"
printf '%s\n' '#!/bin/sh' "case \"\$1 \$2\" in \"pr view\") git -C '${WT}' rev-parse HEAD ;; *) exit 1 ;; esac" > "${STUBS}/gh"
chmod +x "${STUBS}/claude" "${STUBS}/herdr" "${STUBS}/gh"
# brief_of <brief file> <command>... — swarm.sh <command> run as above (its own exit and output
# ignored), then the brief it wrote to .swarm/briefs/<brief file>, which must be new.
brief_of() {
  local f="${P}/.swarm/briefs/$1"; shift
  rm -f "${f}"
  printf 'merge = agent\ngoal = off\n' > "${P}/.claude/swarm/config"
  (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUBS}:${PATH}" bash "${SWARM}" "$@" > /dev/null 2>&1) || true
  cat "${f}" 2>/dev/null || true
}
# rule_of <brief> — guard_rule as the brief holds it, whitespace flattened; empty when it is not there.
rule_of() { flat "$1" | sed -n "s/.*\(The plugin's guard hook checks each Bash call.*stopped one on a prompt\.\).*/\1/p"; }
# spans <rule> — each backticked form, as written, a tab, then with swarm.sh (and a SWARM_PROJECT=
# before it) as the bare word, so one list fits every brief.
spans() {
  # shellcheck disable=SC2016 # python's code, with backticks to match
  python3 -c 'import re, sys
for f in re.findall(r"`([^`]*)`", sys.argv[1]):
    print(f + "\t" + re.sub(r"^(SWARM_PROJECT=\S+ )?\S*swarm\.sh\b", "swarm.sh", f))' "$1"
}

# Every form guard_rule shows, in order, and what this test does with it: allow (fed to the guard,
# which must pass it), refuse (fed, must be refused) or none (not a guard matter: the variable delete
# that stopped a builder on a permission prompt). The waits are each brief's own; a conductor never
# waits on CI, so it is shown its own watch and no wait-pr. Today the rm -rf and swarm.sh wait and watch
# rows never say merge, git, cd or a kill, so the guard's shell fast path passes them before its Python
# rules run: their allow checks go red only if a later guard rule refuses them. Whether auto mode
# prompts on a delete is Claude Code's, not the guard's, so the no-prompt delete is pinned as text only.
FORMS_HEAD="cd <dir> || exit 1 && <command>	allow
cd <dir>; <command>	refuse
--body \"\$(cat <<'EOF' ... EOF)\"	allow"
FORMS_TAIL="rm -rf <absolute path>	allow
rm -rf \"\$SP/\$m\"	none"
# Each brief's own waits. The rule shows no merge command: each brief gives its own, or none.
OWN_BUILDER="swarm.sh wait-pr --head <sha> <PR URL>	allow"
OWN_REVIEW="swarm.sh wait --stall <slug>	allow
swarm.sh wait --stall --past <sha> <slug>	allow
swarm.sh wait-pr <PR URL>	allow
swarm.sh wait-pr --head <sha> <PR URL>	allow"
OWN_EPIC="swarm.sh watch --epic f	allow
swarm.sh wait <slug>	allow"
OWN_BACKLOG="swarm.sh watch --backlog	allow
swarm.sh wait <slug>	allow"

# call <command> — the guard's exit code on <command> as a swarm agent's Bash call from the project.
call() {
  local json rc=0
  json="$(python3 -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": "Bash",
    "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "${P}" "$1")"
  (cd "${P}" && printf '%s' "${json}" | SWARM_AGENT=s1 CLAUDE_PLUGIN_ROOT="${REPO}" bash "${HOOK}" >/dev/null 2>&1) || rc=$?
  echo "${rc}"
}
# filled <form> — the form as an agent would run it: placeholders filled, the heredoc's ... a body line
# that mentions a merge, inside a gh pr create.
filled() {
  python3 - "$1" "${P}" <<'PY'
import sys
form, p = sys.argv[1], sys.argv[2]
for k, v in (("<dir>", p + "/sub"), ("<command>", "make check"), ("<PR URL>", "https://github.com/o/r/pull/7"),
             ("<slug>", "s1"), ("<sha>", "abc1234"), ("<absolute path>", p + "/scratch")):
    form = form.replace(k, v)
if form.startswith("--body"):
    form = "gh pr create --title t " + form.replace(" ... ", "\nit names gh pr merge\n").replace("EOF)", "EOF\n)")
print(form)
PY
}

# brief_forms <name> <brief> <own> — the brief holds guard_rule with exactly the listed forms and
# <own>, its wait forms, in their place; the guard passes or refuses each Bash form as the list says,
# and the text-only guidance is there.
brief_forms() {
  local rule want raw mode
  rule="$(rule_of "$2")"
  want="$(printf '%s\n%s\n%s\n' "${FORMS_HEAD}" "$3" "${FORMS_TAIL}")"
  check "the $1 brief holds guard_rule, with exactly its listed forms" "$(cut -f1 <<< "${want}")" "$(spans "${rule}" | cut -f2)"
  [[ -n "${rule}" ]] || return 0
  while IFS=$'\t' read -r raw mode; do
    case "${mode}" in
      allow) check "the $1 brief's ${raw}: the guard allows it" 0 "$(call "$(filled "${raw}")")" ;;
      refuse) check "the $1 brief's ${raw}: the guard refuses it" 2 "$(call "$(filled "${raw}")")" ;;
    esac
  done < <(paste <(spans "${rule}" | cut -f1) <(cut -f2 <<< "${want}"))
  check "the $1 brief states the Write tool and quoted-heredoc guidance" "yes|yes" \
    "$(has 'Text that mentions a merge (a PR body, a comment) goes in a file through the Write tool, passed with --body-file, or into a gh pr create, edit or comment as a quoted heredoc' "${rule}")|$(has 'A gh api call that carries it is refused as a raw merge, and so is Bash that writes it to a file, through a redirect or tee' "${rule}")"
  check "the $1 brief says the merge command its brief gives runs alone" yes \
    "$(has 'The agent that merges runs the merge command its brief gives alone in its Bash call, joined to nothing' "${rule}")"
  # shellcheck disable=SC2016 # backticks to match, not run
  check "the $1 brief's no-prompt delete is the path spelled out in full" yes \
    "$(has 'Delete a scratch path you made with the path spelled out in full, `rm -rf <absolute path>`: auto mode ran that for a builder with no permission prompt' "${rule}")"
}

for m in human agent; do brief_forms "builder (merge = ${m})" "$(builder "${m}")" "${OWN_BUILDER}"; done
# review-agent reviews s1 in its worktree, on the base origin's default branch names (a local bare repo's main).
git init -q --bare "${ROOT}/origin.git" && git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" remote add origin "${ROOT}/origin.git" && git -C "${P}" push -q origin HEAD:main
git -C "${P}" worktree add -q -b story/s1 "${WT}"
review="$(brief_of review-s1.md review-agent s1 https://github.com/o/r/pull/7)"
brief_forms review "${review}" "${OWN_REVIEW}"
# The review brief's own waits for a fix (wait --stall --past), each as the brief writes it, with the
# head filled in as a full sha: if the guard came to refuse one, the review agent could not wait for a push.
rbrief="$(flat "${review}")"
past_waits="$(grep -o "\`[^\`]* wait --stall --past <[^>]*> s1\`" <<< "${rbrief}" | tr -d '\`' | sort -u || true)"
check "the review brief has three wait --stall --past commands, each naming the project" "3|3" \
  "$(grep -c . <<< "${past_waits}")|$(grep -c "^SWARM_PROJECT=${P} ${SWARM} wait --stall --past <" <<< "${past_waits}")"
while IFS= read -r w; do
  check "the review brief's ${w#* * } passes the guard, its head filled in" 0 \
    "$(call "${w/<*>/0123456789abcdef0123456789abcdef01234567}")"
done <<< "${past_waits}"
brief_forms conductor "$(brief_of conduct-f.md conduct f)" "${OWN_EPIC}"
bl_brief="$(brief_of conduct-backlog.md conduct --backlog)"
brief_forms "backlog conductor" "${bl_brief}" "${OWN_BACKLOG}"
# The backlog conductor's inbox is named for it, and its name ends in cksum's hash of the project's path,
# which the binary's _path-hash works out.
crc="$(printf '%s' "${P}" | cksum)"; bl_inbox="${P}/.swarm/inbox/conduct-backlog-proj-$(printf '%06x' $((${crc%% *} % 16777216)))"
check "the backlog conductor's brief names its own inbox, with cksum's hash of the project's path" yes \
  "$(has "notes while you work, in ${bl_inbox}.md. After each" "$(flat "${bl_brief}")")"
# The merge sentence, which names no command: a lone swarm.sh merge passes, one joined by && is refused.
check "the guard passes a lone swarm.sh merge and refuses one joined to another command" "0|2" \
  "$(call "${SWARM} merge --head abc1234 https://github.com/o/r/pull/7")|$(call "cd ${P}/sub || exit 1 && ${SWARM} merge --head abc1234 https://github.com/o/r/pull/7")"
# What the rule says is refused, beside the forms that pass: merge text in a gh api call (a comment
# reply), and merge text a Bash redirect writes to a file.
check "the guard refuses merge text in a gh api comment, and written to a file by Bash" "2|2" \
  "$(call "$(printf '%s\n' "gh api repos/o/r/pulls/7/comments/1/replies -f body=\"\$(cat <<'EOF'" 'it names gh pr merge' EOF ')"')")|$(call "$(printf '%s\n' "cat > ${P}/body.md <<'EOF'" 'it names gh pr merge' EOF)")"

echo "${fails} failed"
[[ ${fails} -eq 0 ]]
