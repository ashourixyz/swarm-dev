#!/usr/bin/env bash
# test_helpers_test.sh — tests/test_helpers.sh's stop_named, then its stop_test_group, which the EXIT trap of every test
# that starts a background process runs before its rm -rf. A fixture test, started as the leader of a
# process group of its own as make test starts each file, leaves a sleeping child and a sleeping
# grandchild re-parented to init behind it; once its EXIT trap has run, its group has no process
# left, and the trap has run to its end. Run from a shell that leads no group, it stops
# nothing, and run by hand at the head of a pipe, it spares the pipe's other end, which is the caller's.
# Last, the prelude itself: under any config that turns signing on, a test's git commit and git tag -a
# sign nothing and call no signer, and it sets SWARM_SHARED_CACHE empty, unset or set before.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# Every group a case starts is recorded, so a failed case leaves none running.
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # nothing here reads it; every test sets it under its own root
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# The fixture <dir>: what a test that starts background processes does. It writes its pid, then each
# process's, into <dir>, says whether the grandchild has left it (re-parented), and exits; its EXIT
# trap stops its group and says it ran.
FX="${ROOT}/fixture_test.sh"
cat > "${FX}" <<FIXTURE
set -euo pipefail
source "${REPO}/tests/test_helpers.sh"
d="\$1"; echo "\$\$" > "\${d}/self"
trap 'stop_test_group; echo trap-done' EXIT
sleep 300 > /dev/null 2>&1 & echo "\$!" > "\${d}/child"
( sleep 300 > /dev/null 2>&1 & echo "\$!" > "\${d}/orphan" )
[[ "\$(ps -o ppid= -p "\$(cat "\${d}/orphan")" | tr -d ' ')" != "\$\$" ]] && echo reparented > "\${d}/state"
FIXTURE

# running <pid> — <pid> runs and is no zombie.
running() { local st; st="$(ps -o stat= -p "$1" 2>/dev/null || true)"; st="${st// /}"; [[ -n "${st}" && "${st}" != Z* ]]; }
# alive <file>... — the pid in each file that still runs, or nothing.
alive() { local f p; for f in "$@"; do p="$(cat "${f}" 2>/dev/null)" || continue; ! running "${p}" || echo "${p}"; done; }
# members <pgid> — the processes in group <pgid> that still run, or nothing.
members() { local p; for p in $(pgrep -g "$1" || true); do ! running "${p}" || echo "${p}"; done; }
# reap <pid> — wait for this shell's child <pid> for up to 30 s, so a case that hangs fails, not the file.
reap() {
  local i
  for ((i = 0; i < 300; i++)); do kill -0 "$1" 2>/dev/null || break; sleep 0.1; done
  if kill -0 "$1" 2>/dev/null; then echo "still running after 30 s"; return 0; fi
  { wait "$1"; } 2>/dev/null || true
}

# --- The fixture leads a group of its own, as under make test: once its trap has run, nothing of its
# group is left, the re-parented grandchild among them, and the trap, which spared its own shell, ran on.
A="${ROOT}/a"; mkdir -p "${A}"
(in_new_group bash "${FX}" "${A}" > "${A}/out" 2>&1) &
g=$!; group_record "${g}" "${ROOT}/groups"
check "the fixture ends" "$(reap "${g}")" ""
check "the fixture's grandchild was re-parented before the trap ran" "$(cat "${A}/state" 2>/dev/null)" "reparented"
check "a test leading its own group leaves no process in it after its EXIT trap" "$(members "${g}")" ""
check "and neither its sleeping child nor its re-parented grandchild runs" "$(alive "${A}/child" "${A}/orphan")" ""
check "and the trap ran to its end" "$(cat "${A}/out")" "trap-done"
stop_group "${g}" "${ROOT}/groups" || true

# --- Run from a shell whose group it does not lead, the fixture's group is $$, which has no member:
# it stops nothing, so its own child, the group's leader (the caller) and the caller's sleep run on.
B="${ROOT}/b"; mkdir -p "${B}"
# shellcheck disable=SC2016 # expanded by the inner bash
(in_new_group bash -c 'sleep 300 & s=$!; bash "$1" "$2" > "$2/out" 2>&1; kill -0 "${s}" && echo caller-alive' _ "${FX}" "${B}" > "${B}/caller" 2>&1) &
g=$!; group_record "${g}" "${ROOT}/groups"
check "the caller ends" "$(reap "${g}")" ""
check "a test that leads no group stops nothing: its own sleeping child runs on" "$(alive "${B}/child")" "$(cat "${B}/child" 2>/dev/null)"
check "and neither does its caller, the group's leader, nor the caller's sleep" "$(cat "${B}/caller")" "caller-alive"
stop_group "${g}" "${ROOT}/groups" || true

# --- Run by hand at the head of a pipe (bash tests/x.sh | cat), the cat is in the fixture's group,
# with the fixture's parent as its parent: it is spared, and reads the trap's last line.
C="${ROOT}/c"; mkdir -p "${C}"
# A job of a set -m shell leads a group of its own, the pipe's first process its leader; in the
# background, so it never asks for the terminal.
# shellcheck disable=SC2030,SC2031 # c is the subshell's own
(set -m; bash "${FX}" "${C}" 2>&1 | cat > "${C}/out" & c=$!; r=0; wait "${c}" || r=$?; echo "cat=${r}" > "${C}/rc") &
s=$!
for ((i = 0; i < 100; i++)); do [[ ! -s "${C}/self" ]] || break; sleep 0.05; done
[[ ! -s "${C}/self" ]] || group_record "$(cat "${C}/self")" "${ROOT}/groups" || true
check "the pipe ends" "$(reap "${s}")" ""
check "a test at the head of a pipe spares the pipe's other end, which reads the trap's last line" "$(cat "${C}/out" 2>/dev/null)|$(cat "${C}/rc" 2>/dev/null)" "trap-done|cat=0"
check "and leaves no process of its own" "$(alive "${C}/child" "${C}/orphan")" ""

# --- stop_named stops what names a directory, in a group of its own, which stop_group of another group
# misses (a gh call that merge.sh's within runs, as swarm.sh watch's graphql read, is one): it ends the
# process that names the directory, leaves one that does not, and refuses a directory that is no
# absolute path, as one would match every process.
D="${ROOT}/d"; mkdir -p "${D}"
# shellcheck disable=SC2016 # the inner bash's variable
(in_new_group bash -c 'sleep 300; : "$1"' _ "${D}/stub-gh" > /dev/null 2>&1) &
named=$!; group_record "${named}" "${ROOT}/groups"
sleep 300 > /dev/null 2>&1 & other=$!
for ((i = 0; i < 50; i++)); do [[ -n "$(pgrep -f -- "${D}/stub-gh" || true)" ]] && break; sleep 0.1; done
check "a process that names the directory runs before stop_named" "$([[ -n "$(pgrep -f -- "${D}/stub-gh" || true)" ]] && echo runs)" "runs"
check "stop_named of the directory succeeds" "$(stop_named "${D}" 2>&1; echo "rc=$?")" "rc=0"
check "and no process names the directory after it" "$(pgrep -f -- "${D}/stub-gh" || true)" ""
check "and a process that does not name it runs on" "$(running "${other}" && echo runs)" "runs"
check "stop_named of a relative path refuses and kills nothing" "$(stop_named rel 2>&1; echo "rc=$?")" "stop_named: no absolute directory: 'rel'
rc=2"
check "and so does an empty one" "$(stop_named '' 2>&1; echo "rc=$?")" "stop_named: no absolute directory: ''
rc=2"
kill "${other}" 2>/dev/null || true
stop_group "${named}" "${ROOT}/groups" || true

# --- No test reaches the user's git config or signer. Each case turns commit and tag signing on through
# one place git reads config from (the global config at its default path under HOME, a GIT_CONFIG_GLOBAL
# file, a GIT_CONFIG_SYSTEM file, GIT_CONFIG_COUNT and GIT_CONFIG_PARAMETERS), with gpg.program a stub
# that fails and logs its call. A shell that sources the prelude then runs git commit and git tag -a with
# no -c flags: both succeed unsigned and the signer is never called. The same shell without the prelude
# fails on the signer, so each case's config does turn signing on. GNUPGHOME and SSH_AUTH_SOCK, set to
# real paths outside, name paths that do not exist, and the prelude writes nothing under TMPDIR, which
# tests/diff_run.sh's fixtures that run a test file would see as a difference between their two runs.
S="${ROOT}/sign"; signer_stubs "${S}"; echo 1 > "${S}/stub/gpg.rc"
mkdir -p "${S}/home" "${S}/empty-home" "${S}/real-gnupg"; : > "${S}/real.sock"
printf '[commit]\n\tgpgsign = true\n[tag]\n\tgpgsign = true\n[gpg]\n\tprogram = %s\n' "${S}/bin/gpg" > "${S}/signing.gitconfig"
cp "${S}/signing.gitconfig" "${S}/home/.gitconfig"
# commits <case> prelude|bare <VAR=value>... — in a new repo, from a shell with only the given config and
# a new TMPDIR, sourcing the prelude or not: "commit=<rc> tag=<rc> signed=<gpgsig headers and tag
# signatures> calls=<signer calls>", then for the prelude "global=<GIT_CONFIG_GLOBAL> gnupg=<GNUPGHOME>
# sock=<SSH_AUTH_SOCK> tmp=<entries in TMPDIR>", gnupg and sock with " exists" after a path that does.
commits() {
  local c="${S}/$1-$2"
  mkdir -p "${c}/tmp"; : > "${S}/log/gpg"
  # shellcheck disable=SC2016 # expanded by the inner bash
  env -u GIT_CONFIG_GLOBAL -u GIT_CONFIG_NOSYSTEM -u GIT_CONFIG_SYSTEM -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS \
    -u XDG_CONFIG_HOME HOME="${S}/empty-home" GNUPGHOME="${S}/real-gnupg" SSH_AUTH_SOCK="${S}/real.sock" \
    TMPDIR="${c}/tmp" GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t "${@:3}" \
    bash -c '
      [ "$2" = bare ] || source "$1/tests/test_helpers.sh"
      at() { printf "%s" "$1"; [ ! -e "$1" ] || printf " exists"; } # <path>
      git init -q "$3/repo" 2>/dev/null && cd "$3/repo" || exit 1
      git commit -q --allow-empty -m x > /dev/null 2>&1; c=$?
      git tag -a -m t t1 > /dev/null 2>&1; t=$?
      signed=$(( $(git cat-file commit HEAD 2>/dev/null | grep -c "^gpgsig") + $(git cat-file tag t1 2>/dev/null | grep -c "BEGIN PGP SIGNATURE") ))
      printf "commit=%s tag=%s signed=%s calls=%s" "${c}" "${t}" "${signed}" "$(wc -l < "$4" | tr -d " ")"
      [ "$2" = bare ] || printf " global=%s gnupg=%s sock=%s tmp=%s" "${GIT_CONFIG_GLOBAL}" "$(at "${GNUPGHOME}")" \
        "$(at "${SSH_AUTH_SOCK}")" "$(find "${TMPDIR}" -mindepth 1 | wc -l | tr -d " ")"
    ' _ "${REPO}" "$2" "${c}" "${S}/log/gpg"
}
clean="commit=0 tag=0 signed=0 calls=0 global=/dev/null gnupg=/nonexistent/gnupg sock=/nonexistent/agent.sock tmp=0"
signing_case() { # <case> <VAR=value>... — the prelude's run is clean; the bare run fails on the signer
  check "signing on in $1: under the prelude git commits and tags unsigned, and calls no signer" "$(commits "$1" prelude "${@:2}")" "${clean}"
  check "and without the prelude the same commit fails on the signer" "$(commits "$1" bare "${@:2}" | cut -d' ' -f1)" "commit=128"
}
signing_case "the default global config" HOME="${S}/home"
signing_case GIT_CONFIG_GLOBAL GIT_CONFIG_GLOBAL="${S}/signing.gitconfig"
signing_case GIT_CONFIG_SYSTEM GIT_CONFIG_SYSTEM="${S}/signing.gitconfig"
signing_case GIT_CONFIG_COUNT GIT_CONFIG_COUNT=3 GIT_CONFIG_KEY_0=commit.gpgsign GIT_CONFIG_VALUE_0=true \
  GIT_CONFIG_KEY_1=tag.gpgsign GIT_CONFIG_VALUE_1=true GIT_CONFIG_KEY_2=gpg.program GIT_CONFIG_VALUE_2="${S}/bin/gpg"
signing_case GIT_CONFIG_PARAMETERS "GIT_CONFIG_PARAMETERS='commit.gpgsign'='true' 'tag.gpgsign'='true' 'gpg.program'='${S}/bin/gpg'"

# --- The prelude turns the machine-wide poll cache off: set empty, where unset it would be
# $HOME/.swarm/poll-cache, so no test makes a folder under the real home. A shell that had it unset,
# and one that had it set as a pane might, both see it set and empty after sourcing the prelude.
for before in unset /pane/value; do
  # shellcheck disable=SC2016 # expanded by the inner bash
  check "the prelude sets SWARM_SHARED_CACHE empty, ${before} before" "$(
    if [[ "${before}" == unset ]]; then env -u SWARM_SHARED_CACHE bash -c 'source "$1/tests/test_helpers.sh"; echo "[${SWARM_SHARED_CACHE-unset}]"' _ "${REPO}"
    else SWARM_SHARED_CACHE="${before}" bash -c 'source "$1/tests/test_helpers.sh"; echo "[${SWARM_SHARED_CACHE-unset}]"' _ "${REPO}"; fi)" "[]"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
