# shellcheck shell=bash
# diff_fixtures_sign.sh — the signer the probe (internal/signing) asks before `swarm.sh wait --stall` calls a
# builder stalled, for incidents_test.sh and wait_locks_mixed_test.sh, which source it after
# diff_fixtures_stall_scene.sh. sg_scene builds stall_scene's builder s-sign, 46 minutes quiet: past
# stall_minutes, so the wait asks the probe, and under 3 x stall_minutes, so the wait heeds it.
# The signer is isolated as tests/test_helpers.sh's isolate_signer isolates it: FX_ENV sets HOME,
# GIT_CONFIG_GLOBAL, GIT_CONFIG_NOSYSTEM=1, GNUPGHOME and SSH_AUTH_SOCK under ROOT, and puts stub gpg,
# gpg-connect-agent, ssh-add and ssh-keygen first on PATH. No real key: the keys are text.

# SG_NAME: the builder, and its story.
SG_NAME=s-sign
# SG_PRIMARY and SG_SUB: the keygrips of the stub key's primary, which only certifies, and of its
# signing subkey.
SG_PRIMARY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
SG_SUB=BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB

# sg_stubs — under ${SG}: stub gpg, gpg-connect-agent, ssh-add and ssh-keygen in bin/, written as
# tests/test_helpers.sh's signer_stubs writes them. Each appends its arguments to log/<name>, sleeps
# stub/<name>.sleep seconds when that file is there, prints stub/<name>.out and exits with stub/<name>.rc
# (0 with none).
sg_stubs() {
  local n
  mkdir -p "${SG}/bin" "${SG}/log" "${SG}/stub" "${SG}/home"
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

# sg_git <args> — git in the scene's build, with the isolated HOME and global config and no system
# config, so the build never reads the caller's own.
sg_git() {
  env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS HOME="${SG}/home" GIT_CONFIG_GLOBAL="${SG}/home/.gitconfig" \
    GIT_CONFIG_NOSYSTEM=1 git "$@"
}

# sg_scene — stall_scene's builder s-sign under ${ROOT}/scene, 46 minutes quiet with
# work.txt uncommitted in its worktree, whose own git config turns gpgsign on; the
# isolated signer under ${SG} (${ROOT}/sign), its global config naming the committer Builder
# <builder@example.test>; and FX_ENV, the NAME=value words a wait or a step-up on the scene takes, its wait
# begun 2 hours ago.
sg_scene() {
  SG="${ROOT}/sign"
  sg_stubs
  printf '[user]\n\tname = Builder\n\temail = builder@example.test\n' > "${SG}/home/.gitconfig"
  stall_scene "${ROOT}/scene" "${SG_NAME}" 46
  sg_git -C "${SCENE_WT}" config commit.gpgsign true
  # shellcheck disable=SC2034 # the caller reads it
  FX_ENV=("${SCENE_ENV[@]}" "SWARM_WAIT_STARTED=$(($(date +%s) - 7200))" "PATH=${SG}/bin:${SCENE_BIN}:${PATH}"
    "HOME=${SG}/home" "GIT_CONFIG_GLOBAL=${SG}/home/.gitconfig" GIT_CONFIG_NOSYSTEM=1
    "GNUPGHOME=${SG}/home/.gnupg" "SSH_AUTH_SOCK=${SG}/no-agent.sock")
}

# sg_gpg <dir> <cached> <protection> — in ${SG}/<dir> (stub, where the stubs read): the stub gpg's
# secret key listing, a primary that only certifies with one signing subkey, and the stub
# gpg-connect-agent's KEYINFO lines for the two, the primary cached and the subkey as given (1 or -, then P
# for a passphrase or C for none).
sg_gpg() {
  printf '%s\n' "sec:u:255:22:1111111111111111:1700000000:::u:::cSC:::+::ed25519:::0:" \
    "fpr:::::::::0000000000000000000000001111111111111111:" "grp:::::::::${SG_PRIMARY}:" \
    "uid:u::::1700000000::0::Builder <builder@example.test>::::::::::0:" \
    "ssb:u:255:22:2222222222222222:1700000100::::::s:::+::ed25519::" \
    "fpr:::::::::0000000000000000000000002222222222222222:" "grp:::::::::${SG_SUB}:" > "${SG}/$1/gpg.out"
  printf '%s\n' "S KEYINFO ${SG_PRIMARY} D - - 1 P - - -" "S KEYINFO ${SG_SUB} D - - $2 $3 - - -" OK \
    > "${SG}/$1/gpg-connect-agent.out"
}
