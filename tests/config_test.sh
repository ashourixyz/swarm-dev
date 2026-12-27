#!/usr/bin/env bash
# config_test.sh — the project config: finding the project, parsing .claude/swarm/config, a board
# outside the project, repos_dir, the base branch, unblock and finish, and the minimum Claude Code.
# Fixture remotes are local bare repos; herdr and claude (tests/claude_stub.sh) are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
# No trust file here, so require_trusted lets the fixture agents start whatever ~/.claude.json says.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# The claude stub goes first on PATH, so no run here reaches the real claude.
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
export PATH="${STUB_BIN}:${PATH}"
fails=0
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
first() { printf '%s' "${1%%$'\n'*}"; }
# fails_with <pattern> <command>... — "yes" when the command fails with <pattern> in its output.
fails_with() {
  local pat="$1" out; shift
  if out="$("$@")"; then echo "it succeeded: ${out}"; elif grep -q -- "${pat}" <<< "${out}"; then echo yes; else echo "${out}"; fi
}

# remote <dir> <head> <branch>... — a bare repo with one commit per branch, each on top of the last,
# so every branch has its own sha. <head> is origin's default branch.
remote() {
  local bare="$1" head="$2" w b; shift 2
  "${GIT[@]}" init -q --bare "${bare}"
  w="$(mktemp -d)"; "${GIT[@]}" -C "${w}" init -q
  for b in "$@"; do
    "${GIT[@]}" -C "${w}" checkout -q -B "${b}"
    "${GIT[@]}" -C "${w}" commit -q --allow-empty -m "${b}"
    "${GIT[@]}" -C "${w}" push -q "${bare}" "${b}"
  done
  git -C "${bare}" symbolic-ref HEAD "refs/heads/${head}"
  rm -rf "${w}"
}

# project <dir> <config line>... — a non-git project dir with those config lines.
project() {
  local dir="$1"; shift
  mkdir -p "${dir}/.claude/swarm"
  printf '%s\n' "$@" > "${dir}/.claude/swarm/config"
}

# item <board> <path> <front-matter line>... — a board file.
item() {
  local path="$1/$2" title; shift 2
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

run() { (cd "$1" && shift && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" "$@" 2>&1); }

# --- The config file: parsed, never sourced; a typo stops the script with its line number.
p="${ROOT}/parse"
project "${p}" "# a comment" "boardd = x"
check "unknown key names its line" "yes" "$(fails_with 'config:2: unknown key' run "${p}" config)"
project "${p}" "merge = maybe"
check "bad value names its line" "yes" "$(fails_with 'config:1: merge must be' run "${p}" config)"
# Why: an org that requires every commit and merge GPG-signed sets sign_commits = true.
# Boards outside swarm-dev and infrafactory set this key, so checking those two configs is not
# enough to remove it.
check "sign_commits is false by default" "false" "$(project "${p}"; run "${p}" config sign_commits)"
project "${p}" "sign_commits = true"
check "sign_commits = true is read" "true" "$(run "${p}" config sign_commits)"
project "${p}" "sign_commits = yes"
check "sign_commits refuses anything but true or false" "yes" \
  "$(fails_with "config:1: sign_commits must be true or false, not 'yes'" run "${p}" config)"
# lessons_file went with lessons: an old config that sets it still loads, with no error or output.
project "${p}" "lessons_file = AGENTS.md" "stall_minutes = 45"
check "a config with lessons_file loads silently" "45" "$(run "${p}" config stall_minutes)"
# shellcheck disable=SC2016 # a literal $ in the file, never expanded
project "${p}" 'lessons_file = $HOME/AGENTS.md' "stall_minutes = 45"
check "a lessons_file whose value has a \$ loads silently too" "45" "$(run "${p}" config stall_minutes)"
check "lessons points to outcomes' recurring block and exits 0, with or without --all" \
  "swarm.sh lessons is now outcomes' recurring block: swarm.sh outcomes [--since YYYY-MM-DD]|0|0" \
  "$(out="$(run "${p}" lessons)" && echo "${out}|0" || echo "${out}|$?")|$(run "${p}" lessons --all >/dev/null && echo 0 || echo $?)"
check "lessons refuses any other argument" "yes" "$(fails_with 'usage: swarm.sh lessons \[--all\]' run "${p}" lessons --bogus)"
project "${p}" "board_dir = \$(touch ${p}/pwned)"
check "a \$(...) value is refused" "yes" "$(fails_with 'config:1: board_dir: \$ and backticks' run "${p}" config)"
check "a \$(...) value never runs" "no" "$([[ -e "${p}/pwned" ]] && echo yes || echo no)"
project "${p}" "stall_minutes = 0"
check "stall_minutes must be a positive whole number" "yes" "$(fails_with 'config:1: stall_minutes must be' run "${p}" config)"
project "${p}" "stall_minutes = 45"
check "stall_minutes is read" "45" "$(run "${p}" config stall_minutes)"
# watch_poll: if its file is dropped, its check loosened, or its value no longer read, one of these goes red.
check "watch_poll ships at 60" "60" "$(project "${p}"; run "${p}" config watch_poll)"
project "${p}" "watch_poll = 180"
check "watch_poll is read" "180" "$(run "${p}" config watch_poll)"
for v in 0 -1 abc 2.5; do
  project "${p}" "watch_poll = ${v}"
  check "watch_poll = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: watch_poll must be a positive whole number" run "${p}" config)"
done
check "codex_minutes ships on, at 10" "10" "$(project "${p}"; run "${p}" config codex_minutes)"
for v in 0 abc; do
  project "${p}" "codex_minutes = ${v}"
  check "codex_minutes = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: codex_minutes must be a positive whole number" run "${p}" config)"
done
for v in -1 x 2.5 04; do
  project "${p}" "sonnet_share = ${v}"
  check "sonnet_share = ${v} is refused, naming the key" "yes" "$(fails_with 'config:1: sonnet_share must be a non-negative whole number' run "${p}" config)"
done
project "${p}" "sonnet_share = 4"
check "sonnet_share is read" "4" "$(run "${p}" config sonnet_share)"
check "sonnet_share ships off" "0" "$(project "${p}"; run "${p}" config sonnet_share)"
for v in -1 1.5 two; do
  project "${p}" "escalate_after = ${v}"
  check "escalate_after = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: escalate_after must be a non-negative whole number" run "${p}" config)"
done
check "escalate_after ships on, at 2" "2" "$(project "${p}"; run "${p}" config escalate_after)"
check "step_up_findings ships at 3" "3" "$(project "${p}"; run "${p}" config step_up_findings)"
check "top_rung_rounds ships at 2" "2" "$(project "${p}"; run "${p}" config top_rung_rounds)"
for v in 0 -1 x 2.5; do
  project "${p}" "step_up_findings = ${v}"
  check "step_up_findings = ${v} is refused, naming the key" "yes" "$(fails_with "config:1: step_up_findings must be a positive whole number" run "${p}" config)"
done
for v in 1 0 -1 x 2.5; do
  project "${p}" "top_rung_rounds = ${v}"
  check "top_rung_rounds = ${v} is refused, saying why" "yes" \
    "$(fails_with "config:1: top_rung_rounds must be a whole number of 2 or more, not '${v}': at 1, every findings round after the lead lifts" run "${p}" config)"
done
project "${p}" "top_rung_rounds = 3"
check "top_rung_rounds is read" "3" "$(run "${p}" config top_rung_rounds)"
project "${p}" "step_up_findings = 2"
check "step_up_findings is read" "2" "$(run "${p}" config step_up_findings)"
check "escalate_ladder ships empty (off)" "" "$(project "${p}"; run "${p}" config escalate_ladder)"
project "${p}" "escalate_ladder = sonnet,opus,fable"
check "escalate_ladder = sonnet,opus,fable is read" "sonnet,opus,fable" "$(run "${p}" config escalate_ladder)"
project "${p}" "escalate_ladder = sonnet,gpt,fable"
check "an escalate_ladder model no building role runs on is refused, naming file and line" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: escalate_ladder: 'gpt' is not one of the models building roles run on (haiku sonnet opus fable)" run "${p}" config)"
for v in fable,opus sonnet,opus,sonnet opus,opus; do
  project "${p}" "escalate_ladder = ${v}"
  check "escalate_ladder = ${v}, a rung that does not rise, is refused" "yes" \
    "$(fails_with "config:1: escalate_ladder: '.*' comes after a model as high or higher" run "${p}" config)"
done
project "${p}" "escalate_ladder = opus,fable"
check "a ladder that skips a rung but rises is read" "opus,fable" "$(run "${p}" config escalate_ladder)"
project "${p}" "escalate_ladder = sonnet opus"
check "an escalate_ladder that is not a comma list is refused" "yes" \
  "$(fails_with "config:1: escalate_ladder must be models separated by commas" run "${p}" config)"
check "goal ships off" "off" "$(project "${p}"; run "${p}" config goal)"
project "${p}" "goal = 10"
check "goal = 10 is read" "10" "$(run "${p}" config goal)"
for v in 0 -1 1.5 two on; do
  project "${p}" "goal = ${v}"
  check "goal = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: goal must be off or a positive whole number" run "${p}" config)"
done
check "lead ships off" "off" "$(project "${p}"; run "${p}" config lead)"
project "${p}" "lead = session"
check "lead = session is read" "session" "$(run "${p}" config lead)"
project "${p}" "lead = on"
check "lead = on is refused, naming file and line" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: lead must be off or session, not 'on'" run "${p}" config)"
check "merge_admin ships off" "off" "$(project "${p}"; run "${p}" config merge_admin)"
project "${p}" "merge_admin = on"
check "merge_admin = on is read" "on" "$(run "${p}" config merge_admin)"
project "${p}" "merge_admin = yes"
check "merge_admin = yes is refused, naming file and line" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: merge_admin must be off or on, not 'yes'" run "${p}" config)"
check "review_verify ships ci" "ci" "$(project "${p}"; run "${p}" config review_verify)"
project "${p}" "review_verify = full"
check "review_verify = full is read" "full" "$(run "${p}" config review_verify)"
project "${p}" "review_verify = maybe"
check "review_verify = maybe is refused, naming file, line, key and value" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: review_verify must be ci or full, not 'maybe'" run "${p}" config)"
check "lead_epics ships off" "off" "$(project "${p}"; run "${p}" config lead_epics)"
project "${p}" "lead_epics = on"
check "lead_epics = on is read" "on" "$(run "${p}" config lead_epics)"
project "${p}" "lead_epics = yes"
check "lead_epics = yes is refused, naming file and line" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: lead_epics must be off or on, not 'yes'" run "${p}" config)"
# risky_effort: the effort policy's code-risky role builds at. It ships xhigh, so nothing changes until set.
check "risky_effort ships xhigh" "xhigh" "$(project "${p}"; run "${p}" config risky_effort)"
check "with no risky_effort, policy code-risky is opus xhigh" "claude opus xhigh" "$(run "${p}" policy code-risky)"
project "${p}" "risky_effort = high"
check "risky_effort = high: policy code-risky is opus high" "claude opus high" "$(run "${p}" policy code-risky)"
check "risky_effort = high leaves policy code at opus high" "claude opus high" "$(run "${p}" policy code)"
check "risky_effort = high leaves policy escalate at fable xhigh" "claude fable xhigh" "$(run "${p}" policy escalate)"
project "${p}" "risky_effort = xhigh"
check "risky_effort = xhigh is read" "xhigh" "$(run "${p}" config risky_effort)"
check "risky_effort = xhigh: policy code-risky is opus xhigh" "claude opus xhigh" "$(run "${p}" policy code-risky)"
check "risky_effort = xhigh leaves policy code at opus high" "claude opus high" "$(run "${p}" policy code)"
for v in medium low max ""; do
  project "${p}" "risky_effort = ${v}"
  check "risky_effort = '${v}' is refused, naming file, line, key and value" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: risky_effort must be xhigh or high, not '${v}'" run "${p}" config)"
done
# min_model: the lowest model policy gives a Claude role. It ships sonnet, so a chore builds on Sonnet;
# haiku keeps it on Haiku, and opus raises every role below Opus, each at its own effort.
check "min_model ships sonnet" "sonnet" "$(project "${p}"; run "${p}" config min_model)"
check "with no min_model, policy chore is sonnet at its own effort" "claude sonnet medium" "$(run "${p}" policy chore)"
check "with no min_model, policy survey stays sonnet and code stays opus" "claude sonnet high|claude opus high" \
  "$(run "${p}" policy survey)|$(run "${p}" policy code)"
project "${p}" "min_model = haiku"
check "min_model = haiku: policy chore is haiku, as before the floor" "claude haiku medium" "$(run "${p}" policy chore)"
project "${p}" "min_model = opus"
check "min_model = opus: chore, docs and code-sonnet run on opus at their own efforts, and fable roles stay fable" \
  "claude opus medium|claude opus medium|claude opus high|claude fable xhigh" \
  "$(run "${p}" policy chore)|$(run "${p}" policy docs)|$(run "${p}" policy code-sonnet)|$(run "${p}" policy escalate)"
# Every role, as policy's own refusal names them: each Claude role on opus or fable, codex unchanged.
all_roles="$(run "${p}" policy no-such-role || true)"; all_roles="${all_roles##*(}"; all_roles="${all_roles%)*}"
below=""
for r in ${all_roles}; do
  line="$(run "${p}" policy "${r}")"
  case "${line}" in "claude opus "*|"claude fable "*|"codex default high") ;; *) below+="${below:+, }${r}: ${line}" ;; esac
done
check "min_model = opus: every role policy knows (more than a few) prints opus or higher" "yes|" \
  "$([[ $(wc -w <<< "${all_roles}") -gt 10 ]] && echo yes || echo "no roles read: '${all_roles}'")|${below}"
for v in gpt Sonnet ""; do
  project "${p}" "min_model = ${v}"
  check "min_model = '${v}' is refused at load, naming file, line, key and value" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: min_model must be haiku, sonnet, opus or fable, not '${v}'" run "${p}" config)"
done
# demote_kinds: finding kinds, each as log-finding takes it (kebab-case, 32 characters at most). Ships empty (off).
check "demote_kinds ships empty (off)" "" "$(project "${p}"; run "${p}" config demote_kinds)"
for v in duplicate-code,efficiency efficiency "$(printf 'a%.0s' {1..32})"; do
  project "${p}" "demote_kinds = ${v}"
  check "demote_kinds = ${v} is read back" "${v}" "$(run "${p}" config demote_kinds)"
done
long="$(printf 'a%.0s' {1..33})"
for v in "Duplicate Code" -efficiency duplicate--code "${long}" duplicate-code,-efficiency "duplicate-code,${long}" "duplicate-code," ,efficiency; do
  project "${p}" "demote_kinds = ${v}"
  check "demote_kinds = '${v}' is refused, naming file, line and key" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: demote_kinds: '.*' is not a finding kind; .*, not '${v}'" run "${p}" config)"
done
project "${p}" 'builder_subagent_model = haiku"}'
check "builder_subagent_model that is not a model name is refused, naming the key" "yes" \
  "$(fails_with 'config:1: builder_subagent_model must be a model name' run "${p}" config)"
project "${p}" "builder_subagent_model = claude-haiku-5-5"
check "builder_subagent_model is read" "claude-haiku-5-5" "$(run "${p}" config builder_subagent_model)"
check "fallback_reviewer ships empty" "" "$(project "${p}"; run "${p}" config fallback_reviewer)"
project "${p}" "fallback_reviewer = sonnet"
check "fallback_reviewer is read" "sonnet" "$(run "${p}" config fallback_reviewer)"
project "${p}" "fallback_reviewer = son net"
check "fallback_reviewer that is not a model name is refused, naming the key" "yes" \
  "$(fails_with "config:1: fallback_reviewer must be a model name such as haiku, not 'son net'" run "${p}" config)"
# usage_warn_percent: a whole number from 1 to 100; ships empty, so wait --lead prints no usage: line.
check "usage_warn_percent ships empty (off)" "" "$(project "${p}"; run "${p}" config usage_warn_percent)"
for v in 1 100; do
  project "${p}" "usage_warn_percent = ${v}"
  check "usage_warn_percent = ${v} is read" "${v}" "$(run "${p}" config usage_warn_percent)"
done
for v in 0 101 1000 07 half 5%; do
  project "${p}" "# usage" "usage_warn_percent = ${v}"
  check "usage_warn_percent = ${v} is refused, naming the line" "yes" \
    "$(fails_with "config:2: usage_warn_percent must be a whole number from 1 to 100, or empty for off, not '${v}'" run "${p}" config)"
done
project "${p}" "" "repos_dir = ~/code   # trailing comment"
check "~ expands to HOME" "${HOME}/code" "$(run "${p}" config repos_dir)"

check "commit_trailers ships empty" "" "$(project "${p}"; run "${p}" config commit_trailers)"
project "${p}" "commit_trailers = Co-Authored-By: Ann <a@x.io> ; Signed-off-by: Bo <b@x.io>"
check "commit_trailers is read" "Co-Authored-By: Ann <a@x.io> ; Signed-off-by: Bo <b@x.io>" "$(run "${p}" config commit_trailers)"
check "swarm.sh config shows commit_trailers and its line" "yes" \
  "$(grep -qxF "commit_trailers = Co-Authored-By: Ann <a@x.io> ; Signed-off-by: Bo <b@x.io>    (${p}/.claude/swarm/config:1)" <<< "$(run "${p}" config)" && echo yes || echo no)"
for v in "Ann <a@x.io>" "Co-Authored-By: Ann <a@x.io> ;"; do
  project "${p}" "commit_trailers = ${v}"
  check "commit_trailers = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: commit_trailers must be trailers" run "${p}" config)"
done

for v in 'my"board' 'my\board'; do
  project "${p}" "board_dir = ${v}"
  check "board_dir = ${v} is refused, since init quotes it" "yes" "$(fails_with 'config:1: board_dir: " and \\ are refused' run "${p}" config)"
done
project "${p}" "commit_trailers = Refs: #123"
check "a commit_trailers cut short by a # says a # starts a comment" "yes" \
  "$(fails_with "commit_trailers must be trailers .*(a # starts a comment, so no trailer can hold one)" run "${p}" config)"

# --- One set of keys, from bin/settings/, one file per key. `swarm.sh config` and `config --table`
# print each file's default and row, in the files' name order, byte for byte. A row's Default is its
# file's default in backticks, or words for an empty one. Every `check: code` key has an arm in
# load_config's case, and every arm is a code key's. A key missing from any of them is named.
REPO="$(dirname "${SWARM}")/.."
SETTINGS="${REPO}/bin/settings"
# setting <file> <field> — the field's value in a setting file, as load_settings reads it.
setting() { sed -n "s/^$2: \{0,1\}//p" "$1" | tail -1; }
p="${ROOT}/keys"; project "${p}"
want_config="project = ${p}" want_table=$'| Key | Default | What it does |\n|---|---|---|' file_keys="" code_keys="" bad_default=""
for f in "${SETTINGS}"/[0-9][0-9][0-9]-*; do
  [[ -f "${f}" ]] || continue   # no files: the glob is left as it is, and the read check below fails
  k="${f##*/}"; k="${k#*-}"; d="$(setting "${f}" default)"; row="$(setting "${f}" row)"
  file_keys+="${k}"$'\n'
  [[ "$(setting "${f}" check)" != code ]] || code_keys+="${k}"$'\n'
  case "${k}" in board_dir) shown="${p}/${d}" ;; repos_dir) shown="${ROOT}" ;; *) shown="${d}" ;; esac
  want_config+=$'\n'"${k} = ${shown}    (default)"; want_table+=$'\n'"${row}"
  col="${row#"| \`${k}\` | "}"; col="${col%% | *}"
  if [[ -n "${d}" && "${col}" != "\`${d}\`" ]] || [[ -z "${d}" && "${col}" == '`'* ]]; then bad_default+="${k} "; fi
done
check "swarm.sh config prints each setting file's default, in the files' order" "${want_config}" "$(run "${p}" config)"
check "swarm.sh config --table prints the header and each setting file's row, in the files' order" "${want_table}" "$(run "${p}" config --table)"
check "each row's Default is its file's default" "" "${bad_default% }"
# The arms of load_config's case for code keys, from its first line to its esac.
arm_keys="$(sed -n '/^load_config() {/,/^}/p' "${REPO}/bin/lib/config.sh" | sed -n '/ != code ]] || case /,/^    esac$/p' | sed -n 's/^      \([a-z_|]*\)).*/\1/p' | tr '|' '\n' | sort)"
check "the setting files were read" "yes" "$([[ $(wc -l <<< "${file_keys}") -gt 20 && -n "${code_keys}" ]] && echo yes || echo no)"
check "load_config's case arms are the check: code keys" "$(sort <<< "${code_keys%$'\n'}")" "${arm_keys}"

# --- A setting added as a file of its own, in a copy of the plugin: swarm.sh lists it where its
# number puts it, two files with one number go in their keys' order, and its check: is applied. The
# files take 999, the last number there is, so a setting added later still comes before them.
H="${ROOT}/home"; mkdir -p "${H}"; cp -R "${REPO}/bin" "${H}/bin"; copy_lists "${REPO}" "${H}"
# shellcheck disable=SC2016 # the backticks are the row's
printf '%s\n' 'default: b' 'check: one of a b' 'row: | `zz_new` | `b` | a new setting |' > "${H}/bin/settings/999-zz_new"
# shellcheck disable=SC2016 # the backticks are the row's
printf '%s\n' 'default:' 'check: positive' 'row: | `aa_new` | empty | another |' > "${H}/bin/settings/999-aa_new"
hrun() { (cd "$1" && shift && env -u HERDR_ENV -u SWARM_PROJECT bash "${H}/bin/swarm.sh" "$@" 2>&1); }
check "a new setting file is listed where its number puts it, its key's order within it" \
  $'aa_new =     (default)\nzz_new = b    (default)' "$(hrun "${p}" config | tail -2)"
# shellcheck disable=SC2016 # the backticks are the row's
printf '%s\n' 'default: x' 'check: code' 'row: | `first_new` | `x` | first |' > "${H}/bin/settings/000-first_new"
check "a setting file numbered 000 comes before every other" "first_new = x    (default)" "$(hrun "${p}" config | sed -n 2p)"
rm -f "${H}/bin/settings/000-first_new"
check "a new setting file's row ends the table" "| \`zz_new\` | \`b\` | a new setting |" "$(hrun "${p}" config --table | tail -1)"
project "${p}" "zz_new = a"
check "a new setting's value is read" "a" "$(hrun "${p}" config zz_new)"
project "${p}" "zz_new = c"
check "a new setting's one of check refuses another value" "yes" "$(fails_with "config:1: zz_new must be a or b, not 'c'" hrun "${p}" config)"
project "${p}" "aa_new = 0"
check "a new setting's positive check refuses 0" "yes" "$(fails_with "config:1: aa_new must be a positive whole number, not '0'" hrun "${p}" config)"
# shellcheck disable=SC2016 # the backticks are the row's
printf '%s\n' 'default: x' 'check: maybe' 'row: | `zz_new` | `x` | x |' > "${H}/bin/settings/999-zz_new"
check "a setting file with an unknown check stops swarm.sh, naming the file" "yes" \
  "$(fails_with "999-zz_new: check must be positive, non-negative, one of <words> or code, not 'maybe'" hrun "${p}" config)"
# shellcheck disable=SC2016 # the backticks are the row's
printf '%s\n' 'default: x' 'check: code' 'row: | `other` | `x` | x |' > "${H}/bin/settings/999-zz_new"
check "a setting file whose row names another key stops swarm.sh" "yes" "$(fails_with "999-zz_new: its row must be the table's line for zz_new" hrun "${p}" config)"
rm -f "${H}/bin/settings/999-zz_new"; cp "${H}/bin/settings/010-board_dir" "${H}/bin/settings/316-board_dir"
check "two files for one key stop swarm.sh" "yes" "$(fails_with "316-board_dir: board_dir has another file" hrun "${p}" config)"

# --- A non-git project whose board is outside it, and repos in repos_dir.
remote "${ROOT}/svc.git" main main dev
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/repos/svc"
p="${ROOT}/kanban"; b="${ROOT}/elsewhere/board"
project "${p}" "board_dir = ../elsewhere/board" "repos_dir = ../repos"
item "${b}" stories/a.md "status: ready" "kind: code" "repo: svc"
item "${b}" stories/no-repo.md "status: later" "kind: code"
item "${b}" stories/c.md "status: blocked" "kind: code" "repo: svc" "depends_on: [gone]"
check "next reads a board outside the project" "story a" "$(first "$(run "${p}" next)")"
check "unblock reads a board outside the project" "ready: c" "$(run "${p}" unblock)"

# story, with a stub herdr that accepts every call.
mkdir -p "${ROOT}/bin"
cat > "${ROOT}/bin/herdr" <<'EOF'
#!/bin/sh
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "tab create")   echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split")   echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")   echo '{"result":{"agents":[]}}' ;;
esac
EOF
chmod +x "${ROOT}/bin/herdr"
story() { (cd "$1" && HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" story "$2" 2>&1); }
story "${p}" a >/dev/null || true   # a start that fails shows as the FAIL below, not an abort
check "story starts from origin's default branch" \
  "$(git -C "${ROOT}/repos/svc" rev-parse origin/main)" "$(git -C "${ROOT}/repos/svc-wt/a" rev-parse HEAD 2>&1)"
sed -i.bak 's/^status: later$/status: ready/' "${b}/stories/no-repo.md" && rm -f "${b}/stories/no-repo.md.bak"
check "a story with no repo: in a non-git project stops" "yes" \
  "$(fails_with 'no repo: named, and the project' story "${p}" no-repo)"
item "${b}" stories/untrusted.md "status: ready" "kind: code" "repo: svc"
mkdir -p "${ROOT}/untrusting" && echo '{"projects": {}}' > "${ROOT}/untrusting/.claude.json"
check "a story in a repo Claude Code does not trust stops, before any worktree" "yes|no worktree" \
  "$(CLAUDE_CONFIG_DIR="${ROOT}/untrusting" fails_with "does not trust ${ROOT}/repos/svc yet" story "${p}" untrusted)|$([[ -e "${ROOT}/repos/svc-wt/untrusted" ]] && echo worktree || echo no worktree)"
rm "${b}/stories/untrusted.md"

# --- Finding the project from a subdirectory, a worktree, and $SWARM_PROJECT. The story is only in
# the main checkout's board, so a run that stops at the worktree's own copy sees none.
g="${ROOT}/proj"
"${GIT[@]}" init -q "${g}"
project "${g}" "board_dir = board"
"${GIT[@]}" -C "${g}" add .claude && "${GIT[@]}" -C "${g}" commit -q -m config
"${GIT[@]}" -C "${g}" worktree add -q "${ROOT}/proj-wt/x"
item "${g}/board" stories/a.md "status: ready"
mkdir -p "${g}/sub/dir"
check "project found from a subdirectory" "story a" "$(first "$(run "${g}/sub/dir" next)")"
check "project found from a worktree is the main checkout" "story a" "$(first "$(run "${ROOT}/proj-wt/x" next)")"
check "SWARM_PROJECT wins" "story a" \
  "$(first "$(cd "${ROOT}" && env -u HERDR_ENV SWARM_PROJECT="${g}" bash "${SWARM}" next 2>&1)")"

# --- base_for: origin's default branch, asked of origin; never a guess.
remote "${ROOT}/trunk.git" trunk main trunk
"${GIT[@]}" clone -q "${ROOT}/trunk.git" "${ROOT}/repos/trunk"
project "${ROOT}/cfg"
base() { run "${ROOT}/cfg" _base "${ROOT}/repos/$1"; }
check "picks origin's default" "trunk" "$(base trunk)"
git -C "${ROOT}/trunk.git" symbolic-ref HEAD refs/heads/main
check "a changed default on origin is seen, not the cached one" "main" "$(base trunk)"
remote "${ROOT}/dev-default.git" dev main dev
"${GIT[@]}" clone -q --single-branch --branch dev "${ROOT}/dev-default.git" "${ROOT}/repos/single"
check "a single-branch clone of origin's default, dev, finds dev" "dev" "$(base single)"
# Why: a board whose repos branch from and open PRs into dev where it exists, else main, while their
# GitHub default branch is main (the user's own board, a vault folder for repos under ~/Work).
# Boards outside swarm-dev and infrafactory set this key, so checking those two configs is not
# enough to remove it.
# base_branches = dev main: dev where origin has it, though origin's default is main; else main.
remote "${ROOT}/main-dev.git" main main dev
"${GIT[@]}" clone -q --single-branch --branch main "${ROOT}/main-dev.git" "${ROOT}/repos/main-dev"
project "${ROOT}/cfg" "base_branches = dev main"
check "base_branches = dev main picks dev on a repo whose default is main, even from a main-only clone" "dev" "$(base main-dev)"
check "base_branches = dev main picks main on a repo with no dev" "main" "$(base trunk)"
# origin has dev, but a stale origin/dev/x ref in the clone stops its fetch: base_for stops, never falling back to main.
git -C "${ROOT}/repos/main-dev" update-ref -d refs/remotes/origin/dev
git -C "${ROOT}/repos/main-dev" update-ref refs/remotes/origin/dev/x "$(git -C "${ROOT}/repos/main-dev" rev-parse origin/main)"
check "a listed branch origin has that will not fetch stops, never taking the next" "yes" \
  "$(fails_with 'cannot fetch dev' base main-dev)"
project "${ROOT}/cfg" "base_branches = nope"
check "a repo with none of base_branches stops, naming the list" "yes" \
  "$(fails_with 'origin has none of base_branches (nope)' base trunk)"
project "${ROOT}/cfg" 'base_branches = dev;main'
check "base_branches refuses what is not branch names" "yes" \
  "$(fails_with "config:1: base_branches must be branch names" base trunk)"
project "${ROOT}/cfg"

# --- unblock and finish: a done item counts as finished, and finish deletes the file.
p="${ROOT}/marked"; b="${p}/docs"
project "${p}"
item "${b}" stories/x.md "status: done" "kind: code"
item "${b}" stories/y.md "status: blocked" "kind: code" "depends_on: [x]"
check "a done blocker unblocks" "ready: y" "$(run "${p}" unblock)"
# depends_on is what counts: a legacy blocked_by naming only part of it never unblocks the story early.
item "${b}" stories/gap.md "status: ready" "kind: code"
item "${b}" stories/read-set.md "status: blocked" "kind: code" "blocked_by: [x]" "depends_on: [gap, x]"
check "an open depends_on slug that blocked_by leaves out keeps a story blocked" "" "$(run "${p}" unblock)"
run "${p}" finish gap >/dev/null
check "it unblocks once depends_on is finished, and leaves its blocked_by line as it is" "ready: read-set|blocked_by: [x]" \
  "$(run "${p}" unblock)|$(grep blocked_by "${b}/stories/read-set.md")"
rm "${b}/stories/read-set.md"
# No blocked_by line at all: depends_on [a] waits while a is open, and the waiting list names a.
item "${b}" stories/a.md "status: ready" "kind: code"
item "${b}" stories/wait.md "status: blocked" "kind: code" "depends_on: [a, x]"
check "a story with depends_on [a] and no blocked_by stays blocked while a is open" "" "$(run "${p}" unblock)"
check "status --all names its open depends_on slugs" "yes" \
  "$(grep -qxF '  blocked: wait (by a)' <<< "$(run "${p}" status --all)" && echo yes || echo "no, got: $(run "${p}" status --all)")"
rm "${b}/stories/a.md"
check "and is ready once a's file is gone" "ready: wait" "$(run "${p}" unblock)"
rm "${b}/stories/wait.md"
# depends_on is read from the front matter only: a body line that looks like it is not the list.
item "${b}" stories/body-deps.md "status: blocked" "kind: code"
echo "depends_on: [x]" >> "${b}/stories/body-deps.md"
item "${b}" stories/deps-done.md "status: blocked" "kind: code" "depends_on: [x]"
all="$(run "${p}" status --all)"
check "a blocked story with no depends_on in its front matter says it is held by hand" "yes" \
  "$(grep -qxF '  blocked: body-deps (by hand: no depends_on)' <<< "${all}" && echo yes || echo "no, got: ${all}")"
check "a blocked story whose depends_on is finished says unblock readies it" "yes" \
  "$(grep -qxF '  blocked: deps-done (its depends_on is finished: swarm.sh unblock readies it)' <<< "${all}" && echo yes || echo "no, got: ${all}")"
check "a depends_on line in the body never unblocks a story" "ready: deps-done" "$(run "${p}" unblock)"
rm "${b}/stories/body-deps.md" "${b}/stories/deps-done.md"
# Trailing whitespace, a CR or a # comment after the list is not part of its last slug.
item "${b}" stories/gap3.md "status: ready" "kind: code"
item "${b}" stories/trail.md "status: blocked" "kind: code" "depends_on: [gap3, x] "
item "${b}" stories/trail-cr.md "status: blocked" "kind: code" $'depends_on: [x]\r'
item "${b}" stories/trail-note.md "status: blocked" "kind: code" "depends_on: [x]  # after gap3"
check "a depends_on list with trailing space names its slugs, not 'x]'" "yes" \
  "$(grep -qxF '  blocked: trail (by gap3)' <<< "$(run "${p}" status --all)" && echo yes || echo "no, got: $(run "${p}" status --all)")"
run "${p}" finish gap3 >/dev/null
check "a depends_on list ending in a space, a CR or a # comment unblocks once its slugs finish" $'ready: trail\nready: trail-cr\nready: trail-note' \
  "$(run "${p}" unblock | sort)"
rm "${b}/stories/trail.md" "${b}/stories/trail-cr.md" "${b}/stories/trail-note.md"
# Quoted slugs (YAML allows both kinds).
item "${b}" stories/gap2.md "status: ready" "kind: code"
item "${b}" stories/only-deps.md "status: blocked" "kind: code" "depends_on: [\"gap2\", 'x']"
check "a story blocked only by depends_on waits for it" "" "$(run "${p}" unblock)"
run "${p}" finish gap2 >/dev/null
check "a story blocked only by depends_on, with quoted slugs, unblocks once they finish" "ready: only-deps" "$(run "${p}" unblock)"
rm "${b}/stories/only-deps.md"
rm "${b}/stories/y.md"
check "a done story is neither built nor a gate" "done" "$(first "$(run "${p}" next)")"
item "${b}" stories/z.md "status: ready" "kind: code"
run "${p}" finish z >/dev/null
check "finish deletes the story's file" "gone" "$([[ -e "${b}/stories/z.md" ]] && echo there || echo gone)"

# --- version: a warning, with the one command to update, only when a newer version is published.
have="$(python3 -c "import json; print(json.load(open('$(dirname "${SWARM}")/../.claude-plugin/plugin.json'))['version'])")"
ver() { (cd "${ROOT}" && SWARM_LATEST_URL="$1" bash "${SWARM}" version 2>&1); }
published() { echo "{\"version\": \"$1\"}" > "${ROOT}/latest.json"; echo "file://${ROOT}/latest.json"; }
out="$(ver "$(published 99.0.0)")"
check "a newer version is out: warn, and name the update command" "swarm-dev ${have}|yes|yes" \
  "$(first "${out}")|$(grep -q "WARNING: swarm-dev 99.0.0 is out" <<< "${out}" && echo yes || echo no)|$(grep -qx '  swarm.sh update' <<< "${out}" && echo yes || echo no)"
check "the same version: no warning" "swarm-dev ${have}" "$(ver "$(published "${have}")")"
check "the lookup fails (offline): no warning, no error" "swarm-dev ${have}|0" "$(ver "file://${ROOT}/missing.json")|$?"
# With python3 on PATH a stub that logs each call and fails, version still reads plugin.json.
NOPY="${ROOT}/nopy"; mkdir -p "${NOPY}"
printf '#!/bin/sh\necho "$*" >> "%s/calls"\nexit 1\n' "${NOPY}" > "${NOPY}/python3"; chmod +x "${NOPY}/python3"
check "version reads plugin.json without python3: the stub logs no call" "swarm-dev ${have}|" \
  "$(PATH="${NOPY}:${PATH}" ver "file://${ROOT}/missing.json")|$(cat "${NOPY}/calls" 2>/dev/null)"
# pv <json> — swarm.sh's own plugin_version on <json>, under set -euo pipefail: its stdout, then |, then its exit status.
# The sed program goes in as an argument: bash 3.2 brace-expands {...,...} in a "$(... "...")" even quoted.
PV_SED='/^plugin_version() {$/,/^}$/p'
# shellcheck disable=SC2016 # the inner bash expands $1, $2 and $3
pv() { bash -c 'set -euo pipefail; eval "$(sed -n "$3" "$1")"; rc=0
  out="$(printf "%s" "$2" | plugin_version)" || rc=$?; printf "%s|%s" "${out}" "${rc}"' _ "${SWARM}" "$1" "${PV_SED}"; }
# py_version <json> — python3's json.load value of the top-level version.
py_version() { printf '%s' "$1" | python3 -I -c 'import json, sys; print(json.load(sys.stdin)["version"])'; }
pv_same() { # <name> <json> <want>: python3's value is <want>, and plugin_version prints it and exits 0
  check "plugin_version: $1" "$3|$3|0" "$(py_version "$2")|$(pv "$2")"
}
pv_same "pretty-printed" $'{\n  "name": "x",\n  "version": "1.2.3"\n}\n' 1.2.3
pv_same "minified" '{"name":"x","version":"1.2.3"}' 1.2.3
pv_same "version not the first key" '{"name": "x", "keywords": ["a", "b"], "version": "0.9.1", "license": "MIT"}' 0.9.1
pv_same "a nested object's version before the top-level one is not taken" \
  '{"author": {"name": "a", "version": "9.9.9"}, "version": "1.0.0"}' 1.0.0
pv_same "a nested object's version after the top-level one is not taken" '{"version": "1.0.0", "author": {"version": "9.9.9"}}' 1.0.0
pv_same "a string with braces, a colon and an escaped quote before the version" \
  '{"description": "a {brace} b: c \"q\" } {", "version": "2.0.0"}' 2.0.0
pv_same "two top-level versions: the last, as json.load" '{"version": "1.0.0", "version": "1.0.1"}' 1.0.1
check "plugin_version: only a nested version exits 1, printing nothing" "|1" "$(pv '{"author": {"version": "9.9.9"}}')"
check "plugin_version: a numeric version exits 1, printing nothing" "|1" "$(pv '{"version": 1.2}')"
check "plugin_version: empty input exits 1, printing nothing" "|1" "$(pv '')"
check "plugin_version: a file cut off before its top-level object closes exits 1, printing nothing" "|1" \
  "$(pv '{"name": "x", "version": "1.2.3", "author": {"name": "a"')"  # vacuous-test: ok, cut off on purpose

# --- Folder trust: an agent in a folder Claude Code does not trust stalls on its trust prompt, so
# the start is refused. Trust is keyed on the git root (a worktree's main checkout); outside git,
# on the folder or a trusted ancestor.
t="${ROOT}/trust"
project "${t}/proj"
mkdir -p "${t}/cfg" "${t}/plain/sub"
"${GIT[@]}" init -q "${t}/repo" && "${GIT[@]}" -C "${t}/repo" commit -q --allow-empty -m init
"${GIT[@]}" -C "${t}/repo" worktree add -q "${t}/repo-wt/story" -b story
trust() { python3 -c 'import json,sys; print(json.dumps({"projects": {p: {"hasTrustDialogAccepted": True} for p in sys.argv[1:]}}))' "$@" > "${t}/cfg/.claude.json"; }
trusted() { CLAUDE_CONFIG_DIR="${t}/cfg" run "${t}/proj" _trusted "$1" | tail -1; }
trust "${t}/repo"
check "a worktree is trusted through its main checkout" "trusted" "$(trusted "${t}/repo-wt/story")"
trust "${t}/repo-wt/story"
check "an untrusted main checkout is refused, and named" \
  "swarm: Claude Code does not trust ${t}/repo yet, so the agent would stall on its trust prompt. Run claude in ${t}/repo once, accept the prompt, then try again." \
  "$(trusted "${t}/repo-wt/story")"
trust "${t}"
check "outside git, a trusted ancestor covers a folder" "trusted" "$(trusted "${t}/plain/sub")"
check "a trusted ancestor does not cover a git repo inside it" \
  "swarm: Claude Code does not trust ${t}/repo yet, so the agent would stall on its trust prompt. Run claude in ${t}/repo once, accept the prompt, then try again." \
  "$(trusted "${t}/repo")"
"${GIT[@]}" init -q "${t}/lib" && "${GIT[@]}" -C "${t}/lib" commit -q --allow-empty -m lib
"${GIT[@]}" -C "${t}/repo" -c protocol.file.allow=always submodule add -q "${t}/lib" lib 2>/dev/null
trust "${t}/repo/lib"
check "a submodule is keyed on its own folder" "trusted" "$(trusted "${t}/repo/lib")"
rm "${t}/cfg/.claude.json"
check "no trust file to read: the start goes ahead" "trusted" "$(trusted "${t}/plain")"

# How bin/lib/require_trusted.py reads .claude.json, the cases a port must keep. Each runs on the plain
# folder outside git unless it says otherwise. trust_raw writes the file from raw text, which
# json.dumps cannot (NaN, a duplicate key); trust_deep nests arrays <n> deep under "x", before a
# "projects" that trusts <folder>. A read that fails (OSError, ValueError) goes ahead; one that
# raises anything else exits 1, so the start is refused.
trust_raw() { printf '%s' "$1" > "${t}/cfg/.claude.json"; }
trust_deep() { python3 -c 'import json, sys; n = int(sys.argv[1]); print("{\"x\": " + "[" * n + "]" * n + ", \"projects\": " + json.dumps({sys.argv[2]: {"hasTrustDialogAccepted": True}}) + "}")' "$1" "$2" > "${t}/cfg/.claude.json"; }
refused() { echo "swarm: Claude Code does not trust $1 yet, so the agent would stall on its trust prompt. Run claude in $1 once, accept the prompt, then try again."; }
p="${t}/plain"
yes_p="{\"hasTrustDialogAccepted\": true}"
trust_raw "{\"projects\": {\"${p}\": ${yes_p}"   # vacuous-test: ok, cut off on purpose
check "trust file: text that is not JSON (cut off) goes ahead" "trusted" "$(trusted "${p}")"
# The byte sits outside any string: inside one, a Latin-1 locale reads it as a character and the file
# parses, so the answer would hang on the locale.
trust_raw "{\"projects\": {}}"$'\xff'   # vacuous-test: ok, a bad byte on purpose
check "trust file: a byte that is not UTF-8 goes ahead" "trusted" "$(trusted "${p}")"
rm "${t}/cfg/.claude.json"; mkdir "${t}/cfg/.claude.json"
check "trust file: a directory where the file should be goes ahead" "trusted" "$(trusted "${p}")"
rmdir "${t}/cfg/.claude.json"
trust_raw $'\xef\xbb\xbf'"{\"projects\": {}}"
check "trust file: a UTF-8 BOM before an object that trusts nothing goes ahead" "trusted" "$(trusted "${p}")"
trust_raw '{"other": 1}'
check "trust file: no projects key is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw '[]'
check "trust file: a list at the top level is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw '{"projects": []}'
check "trust file: projects a list is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}\": null}}"
check "trust file: the folder's entry null is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}\": {\"hasTrustDialogAccepted\": 1}}}"
check "trust file: hasTrustDialogAccepted 1 is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}\": {\"hasTrustDialogAccepted\": \"true\"}}}"
check "trust file: hasTrustDialogAccepted \"true\" is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}\": ${yes_p}, \"${p}\": {\"hasTrustDialogAccepted\": false}}}"
check "trust file: a duplicate folder key keeps the last (false)" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}\": {\"hasTrustDialogAccepted\": false}, \"${p}\": ${yes_p}}}"
check "trust file: a duplicate folder key keeps the last (true)" "trusted" "$(trusted "${p}")"
trust_raw "{\"x\": NaN, \"projects\": {}}"
check "trust file: NaN elsewhere in a file that trusts nothing is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"x\": 1e400, \"projects\": {}}"
check "trust file: 1e400 elsewhere in a file that trusts nothing is refused" "$(refused "${p}")" "$(trusted "${p}")"
trust_raw "{\"projects\": {\"${p}/sub\": ${yes_p}, \"${p}\": []}}"
check "trust file: the folder's own entry is read before its parent's, a list" "trusted" "$(trusted "${p}/sub")"
trust_raw "{\"projects\": {\"${p}\": []}}"
check "trust file: with the folder's entry missing, its parent's, a list, is refused" "$(refused "${p}/sub")" "$(trusted "${p}/sub")"
trust_raw "{\"projects\": {\"${t}\": ${yes_p}}}"
check "trust file: inside git, a trusted ancestor of the main checkout does not cover its worktree" \
  "$(refused "${t}/repo")" "$(trusted "${t}/repo-wt/story")"
# python3 3.9.6 reads arrays 994 deep and 3.14.7 116216 deep (the lead's Mac, 2026-11-23); 500 and
# 200000 sit outside both. The RecursionError is not caught, so the deep one exits 1.
trust_deep 500 "${p}"
check "trust file: arrays nested 500 deep elsewhere in a file that trusts the folder: trusted" "trusted" "$(trusted "${p}")"
trust_deep 200000 "${p}"
check "trust file: arrays nested 200000 deep elsewhere in a file that trusts the folder: refused" "$(refused "${p}")" "$(trusted "${p}")"
rm "${t}/cfg/.claude.json"

# The stub. The version is one the real binary never prints, so a real claude on PATH cannot pass.
# run_stub runs claude only when the stub is what `claude` resolves to; otherwise it prints a marker
# that fails the check, so the real binary (which may open a logged-in session) is never run.
run_stub() { if [[ "$(command -v claude || true)" == "${STUB_BIN}/claude" ]]; then "$@"; else echo "claude is not the stub"; fi; }
check "claude on PATH is the stub" "${STUB_BIN}/claude" "$(command -v claude || true)"
export CLAUDE_STUB_VERSION="0.0.1 (Claude Code)"
check "the stub prints CLAUDE_STUB_VERSION" "0.0.1 (Claude Code)" "$(run_stub claude --version)"
AGENTS_FIXTURE="${ROOT}/agents.json"
cat > "${AGENTS_FIXTURE}" <<'JSON'
[
  {
    "pid": 4242,
    "cwd": "/home/user/repo",
    "kind": "interactive",
    "startedAt": 1791256129171,
    "sessionId": "00000000-0000-4000-8000-000000000001",
    "name": "repo-ab",
    "status": "idle"
  }
]
JSON
export CLAUDE_STUB_AGENTS="${AGENTS_FIXTURE}"
check "agents --json prints the fixture it is given" "$(cat "${AGENTS_FIXTURE}")" "$(run_stub claude agents --json)"
check "agents --json prints [] with no fixture" "[]" "$(unset CLAUDE_STUB_AGENTS; run_stub claude agents --json)"
rc=0; run_stub claude foo >/dev/null 2>&1 || rc=$?
check "any other call exits 1" "1" "${rc}"
check "any other call names the call" "claude stub: unexpected call: foo" "$(run_stub claude foo 2>&1 || true)"

# --- require_claude: an old Claude Code, a missing one, or a caller session missing from Claude
# Code's own list is refused before any pane or workspace opens. The caller runs in pane w:0;
# herdr's agent list names its session when $HERDR_CALLER is set. Every herdr call is logged, so a
# pane or workspace opened shows.
rc="${ROOT}/rc"; mkdir -p "${rc}/bin"; echo brief > "${rc}/brief.md"
cat > "${rc}/bin/herdr" <<'EOF'
#!/bin/sh
echo "$*" >> "${HERDR_LOG}"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "tab create")   echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split")   echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")   echo "{\"result\":{\"agents\":[${HERDR_CALLER:-}]}}" ;;
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"ws"},"tab":{"tab_id":"ws:t"}}}' ;;
esac
EOF
chmod +x "${rc}/bin/herdr"
export HERDR_LOG="${rc}/herdr.log" HERDR_CALLER=""
caller_id="00000000-0000-4000-8000-0000000000aa"
caller="{\"name\":\"lead\",\"agent_status\":\"working\",\"pane_id\":\"w:0\",\"agent_session\":{\"value\":\"${caller_id}\"}}"
sed "s/00000000-0000-4000-8000-000000000001/${caller_id}/" "${AGENTS_FIXTURE}" > "${rc}/with-caller.json"
kb="${ROOT}/kanban"
item "${ROOT}/elsewhere/board" stories/old-claude.md "status: ready" "kind: code" "repo: svc"
item "${ROOT}/elsewhere/board" epics/old-claude.md "status: active"
# in_herdr <PATH> <command>... — swarm.sh in the kanban project from pane w:0, with an empty herdr log.
in_herdr() { local path="$1"; shift; : > "${HERDR_LOG}"; (cd "${kb}" && HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:0 PATH="${path}" bash "${SWARM}" "$@" 2>&1); }
start() { in_herdr "${rc}/bin:${PATH}" agent rc rc-agent "${ROOT}/repos/svc" code "${rc}/brief.md"; }
started() { local out; out="$(start)"; [[ "${out##*$'\n'}" == "rc-agent w:"* ]] && echo started || echo "${out}"; }
panes() { grep -cE '^(tab create|pane split|workspace create)' "${HERDR_LOG}" || true; }
need="needs Claude Code 2.1.145 or later"

CLAUDE_STUB_VERSION="2.1.144 (Claude Code)"
check "agent: below the minimum is refused, naming both versions, before any pane" "yes|0" \
  "$(fails_with "${need}, and claude --version says '2.1.144 (Claude Code)'" start)|$(panes)"
check "story: below the minimum is refused before any pane or worktree" "yes|0|no worktree" \
  "$(fails_with "${need}" in_herdr "${rc}/bin:${PATH}" story old-claude)|$(panes)|$([[ -e "${ROOT}/repos/svc-wt/old-claude" ]] && echo worktree || echo no worktree)"
report="${kb}/.swarm/conduct-old-claude.report.md"; mkdir -p "${kb}/.swarm"; echo earlier > "${report}"
check "conduct: below the minimum is refused before any workspace or pane, and the old report stays" "yes|0|report kept" \
  "$(fails_with "${need}" in_herdr "${rc}/bin:${PATH}" conduct old-claude)|$(panes)|$([[ -f "${report}" ]] && echo report kept || echo report gone)"
CLAUDE_STUB_VERSION="2.1.99 (Claude Code)"
check "versions compare as numbers: 2.1.99 is below 2.1.145" "yes" "$(fails_with "${need}" start)"

CLAUDE_STUB_VERSION="2.1.145 (Claude Code)" HERDR_CALLER="${caller}" CLAUDE_STUB_AGENTS="${AGENTS_FIXTURE}"
check "at the minimum, a caller session missing from claude agents --json is refused before any pane" "yes|0" \
  "$(fails_with "this session (${caller_id}) is not in claude agents --json" start)|$(panes)"
CLAUDE_STUB_AGENTS="${rc}/no-such-file"
check "a listing that fails is refused as unreadable, with its error, before any pane" "yes|0" \
  "$(fails_with "could not read claude agents --json (cat: ${rc}/no-such-file: No such file or directory), so this session (${caller_id})" start)|$(panes)"
CLAUDE_STUB_AGENTS="${rc}/empty.json"; : > "${CLAUDE_STUB_AGENTS}"
check "a listing that prints nothing is refused as unreadable" "yes" \
  "$(fails_with "could not read claude agents --json (empty output)" start)"
CLAUDE_STUB_AGENTS="${rc}/with-caller.json"
check "at the minimum, a caller session in the list starts" "started" "$(started)"
HERDR_CALLER="" CLAUDE_STUB_AGENTS="${AGENTS_FIXTURE}"
check "at the minimum, with no caller session, the version alone starts" "started" "$(started)"

# goal = N needs /goal, so story asks for GOAL_MIN_CLAUDE; with goal off the same version builds.
item "${ROOT}/elsewhere/board" stories/goal-claude.md "status: ready" "kind: code" "repo: svc"
printf '\n**Done when:**\n- it holds\n' >> "${ROOT}/elsewhere/board/stories/goal-claude.md"
cfg="$(cat "${kb}/.claude/swarm/config")"
CLAUDE_STUB_VERSION="2.1.268 (Claude Code)"
printf '%s\n' "${cfg}" "goal = 5" > "${kb}/.claude/swarm/config"
check "story with goal = 5: one below the goal minimum is refused, naming that version, before any pane or worktree" "yes|0|no worktree" \
  "$(fails_with "needs Claude Code 2.1.269 or later, and claude --version says '2.1.268 (Claude Code)'" in_herdr "${rc}/bin:${PATH}" story goal-claude)|$(panes)|$([[ -e "${ROOT}/repos/svc-wt/goal-claude" ]] && echo worktree || echo no worktree)"
printf '%s\n' "${cfg}" > "${kb}/.claude/swarm/config"
out="$(in_herdr "${rc}/bin:${PATH}" story goal-claude)" && out=started
check "story with goal off: the same version builds" "started" "${out}"
CLAUDE_STUB_VERSION="2.1.145 (Claude Code)"

no_claude="${rc}/bin"; IFS=: read -r -a dirs <<< "${PATH}"
for d in "${dirs[@]}"; do [[ -x "${d}/claude" ]] || no_claude+=":${d}"; done
check "the PATH without claude has none" "" "$(PATH="${no_claude}"; command -v claude || true)"
check "no claude on PATH is refused before any pane" "yes|0" \
  "$(fails_with "Claude Code (claude) is not on PATH; swarm.sh needs 2.1.145 or later" in_herdr "${no_claude}" agent rc rc-agent "${ROOT}/repos/svc" code "${rc}/brief.md")|$(panes)"

# --- codex: on unless set; off turns codex's review of story code off (codex_off_test.sh). If its
# default goes, a project with no setting loses codex; if its arm goes, a typo loads as on. Both go red.
p="${ROOT}/codex-key"
check "codex ships on" "on" "$(project "${p}"; run "${p}" config codex)"
project "${p}" "codex = off"
check "codex = off is read" "off" "$(run "${p}" config codex)"
project "${p}" "codex = maybe"
check "codex = maybe is refused, naming file, line, key and value" "yes" \
  "$(fails_with "${p}/.claude/swarm/config:1: codex must be off or on, not 'maybe'" run "${p}" config)"

# --- plan_parallel: how many epics the lead plans at once, a whole number from 1, 3 unless set
# (commands/swarm.md reads it). If its default goes, the lead plans at another number; if its arm
# goes, 0 or 2.5 loads and the lead plans none or half a plan at once. Each goes red.
p="${ROOT}/plan-parallel-key"
check "plan_parallel ships at 3" "3" "$(project "${p}"; run "${p}" config plan_parallel)"
project "${p}" "plan_parallel = 5"
check "plan_parallel = 5 is read" "5" "$(run "${p}" config plan_parallel)"
for v in 0 2.5; do
  project "${p}" "plan_parallel = ${v}"
  check "plan_parallel = ${v} is refused, naming file and line" "yes" \
    "$(fails_with "${p}/.claude/swarm/config:1: plan_parallel must be a positive whole number, not '${v}'" run "${p}" config)"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
