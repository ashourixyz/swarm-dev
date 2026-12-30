# shellcheck shell=bash
# diff_fixtures_sign.sh — tests/speed_run.sh's fixtures for the signer probe (internal/signing) that
# `swarm.sh wait --stall` asks, through internal/stall's SignHeld, before it calls a builder stalled. A base
# tree runs panes.py's sign_blocked in an inline Python program; a head tree with the binary's
# _sign-blocked entry (its marker under bin/ported/) runs that. Each fixture builds stall_scene's builder
# s-sign, 46 minutes quiet: past stall_minutes, so the wait asks the probe, and under 3 x stall_minutes,
# so the wait heeds it. A blocked probe holds the builder (no stall) and logs a sign-blocked incident;
# clear and unknown let it stall, clear logging sign-clear after a sign-blocked incident.
# The signer is isolated as tests/test_helpers.sh's isolate_signer isolates it, since speed_run.sh passes
# the caller's HOME on unless FX_ENV sets it: FX_ENV sets HOME, GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM=1,
# GNUPGHOME and SSH_AUTH_SOCK under ROOT, and puts stub gpg, gpg-connect-agent, ssh-add and ssh-keygen
# first on PATH. No real key: the keys are text. Each stub logs its arguments under ROOT, so the files
# stream compares every signer call the probe made, in order. speed_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2119,SC2120 # a helper's optional argument that no fixture passes now
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# SG_NAME: the builder, and its story.
SG_NAME=s-sign
# SG_PRIMARY and SG_SUB: the keygrips of the stub key's primary, which only certifies, and of its
# signing subkey.
SG_PRIMARY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
SG_SUB=BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB
# SG_KEY and SG_OTHER: two ssh public keys, their blobs the base64 of "the builder signing key" and of
# "another key".
SG_KEY="ssh-ed25519 dGhlIGJ1aWxkZXIgc2lnbmluZyBrZXk="
SG_OTHER="ssh-ed25519 YW5vdGhlciBrZXk="
# SG_HANG: how long the hanging gpg-connect-agent sleeps, well past the probe's 5 s bound on each call.
SG_HANG=60

# sg_stubs — under ${SG}: stub gpg, gpg-connect-agent, ssh-add and ssh-keygen in bin/, written as
# tests/test_helpers.sh's signer_stubs writes them. Each appends its arguments to log/<name>, sleeps
# stub/<name>.sleep seconds when that file is there, prints stub/<name>.out and exits with stub/<name>.rc
# (0 with none). This file sources no test helper: tests/speed_run_test.sh runs it on a copy without them.
sg_stubs() {
  local n
  mkdir -p "${SG}/bin" "${SG}/log" "${SG}/stub" "${SG}/next" "${SG}/home"
  for n in gpg gpg-connect-agent ssh-add ssh-keygen; do
    printf '#!/bin/sh\nS="%s/stub/%s" L="%s/log/%s"\n' "${SG}" "${n}" "${SG}" "${n}" > "${SG}/bin/${n}"
    cat >> "${SG}/bin/${n}" <<'STUB'
printf '%s\n' "$*" >> "$L"
[ ! -f "$S.sleep" ] || sleep "$(cat "$S.sleep")"
[ ! -f "$S.out" ] || cat "$S.out"
exit "$(cat "$S.rc" 2>/dev/null || echo 0)"
STUB
    chmod +x "${SG}/bin/${n}"
  done
}

# sg_git <args> — git in the fixture's build, with the isolated HOME and global config and no system
# config, so the build never reads the caller's own.
sg_git() {
  env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS HOME="${SG}/home" GIT_CONFIG_GLOBAL="${SG}/home/.gitconfig" \
    GIT_CONFIG_NOSYSTEM=1 git "$@"
}

# sg_scene [<key> <value>]... — stall_scene's builder s-sign under ${ROOT}/scene, 46 minutes quiet with
# work.txt uncommitted in its worktree, whose own git config is gpgsign and the pairs given; the
# isolated signer under ${SG} (${ROOT}/sign), its global config naming the committer Builder
# <builder@example.test>; and one poll (sg_polls) from the project.
sg_scene() {
  SG="${ROOT}/sign"
  sg_stubs
  printf '[user]\n\tname = Builder\n\temail = builder@example.test\n' > "${SG}/home/.gitconfig"
  stall_scene "${ROOT}/scene" "${SG_NAME}" 46
  sg_git -C "${SCENE_WT}" config commit.gpgsign true
  while [[ $# -gt 1 ]]; do sg_git -C "${SCENE_WT}" config "$1" "$2"; shift 2; done
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${SCENE_PROJ}"
  FX_HERDR="${SCENE_BIN}/herdr"
  FX_ENV=("${SCENE_ENV[@]}" "SWARM_WAIT_STARTED=$(($(date +%s) - 7200))" "PATH=${SG}/bin:${SCENE_BIN}:${PATH}"
    "HOME=${SG}/home" "GIT_CONFIG_GLOBAL=${SG}/home/.gitconfig" GIT_CONFIG_NOSYSTEM=1
    "GNUPGHOME=${SG}/home/.gnupg" "SSH_AUTH_SOCK=${SG}/no-agent.sock")
  FX_CALLS=("herdr agent list")
  sg_polls 1
}

# sg_gpg <dir> <cached> <protection> — in <dir> (stub/, or next/ for a two-poll fixture's second poll):
# the stub gpg's secret key listing, a primary that only certifies with one signing subkey, and the
# stub gpg-connect-agent's KEYINFO lines for the two, the primary cached and the subkey as given (1 or
# -, then P for a passphrase or C for none).
sg_gpg() {
  printf '%s\n' "sec:u:255:22:1111111111111111:1700000000:::u:::cSC:::+::ed25519:::0:" \
    "fpr:::::::::0000000000000000000000001111111111111111:" "grp:::::::::${SG_PRIMARY}:" \
    "uid:u::::1700000000::0::Builder <builder@example.test>::::::::::0:" \
    "ssb:u:255:22:2222222222222222:1700000100::::::s:::+::ed25519::" \
    "fpr:::::::::0000000000000000000000002222222222222222:" "grp:::::::::${SG_SUB}:" > "${SG}/$1/gpg.out"
  printf '%s\n' "S KEYINFO ${SG_PRIMARY} D - - 1 P - - -" "S KEYINFO ${SG_SUB} D - - $2 $3 - - -" OK \
    > "${SG}/$1/gpg-connect-agent.out"
}

# sg_polls <n> — FX_CMD as <n> polls (1 or 2) in one command: `swarm.sh wait --stall s-sign 1`, its wait
# begun 2 hours ago, and for a second poll each file under ${SG}/next/ copied over the one of its name
# under ${SG}/stub/, then the wait again. The 1 ms timeout has run out by the wait's first stall check, so
# each wait asks the probe once, then ends: exit 3 stalled, or 1 busy. Each poll's exit is printed after
# its output, and the command exits 0. Then the epoch second the waits' pane check wrote in
# .swarm/panes/s-sign, which differs between two runs, becomes <epoch>.
sg_polls() {
  cat > "${ROOT}/polls.sh" <<'POLLS'
#!/usr/bin/env bash
# polls.sh <swarm.sh> <name> <signer dir> <n>
for n in $(seq "$4"); do
  [[ "${n}" == 1 ]] || cp "$3"/next/* "$3/stub/"
  rc=0; bash "$1" wait --stall "$2" 1 || rc=$?; echo "poll ${n}: exit ${rc}"
done
perl -pi -e 's/\t\d+(\t?)$/\t<epoch>$1/' ".swarm/panes/$2"
POLLS
  FX_CMD=(bash "${ROOT}/polls.sh" "${TREE}/bin/swarm.sh" "${SG_NAME}" "${SG}" "$1")
}

# A clean tree: work.txt committed (gpgsign off, 46 minutes ago), so the probe is clear before any
# signer call, and the builder stalls.
fx_sign_clean() {
  sg_scene
  sg_gpg stub - P
  sg_git -C "${SCENE_WT}" add work.txt
  GIT_COMMITTER_DATE="@$(($(date +%s) - 46 * 60)) +0000" sg_git -C "${SCENE_WT}" -c commit.gpgsign=false \
    -c core.hooksPath=/dev/null commit -qm clean
}
