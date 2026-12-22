#!/usr/bin/env bash
# record.sh <checkout> <cases> <binary> — run <checkout>'s bin/lib/board.sh protected_record over each case
# folder under <cases>, and write what it left there: want.state (the state file after, none when it left
# none), want.err (its stderr, the temp project's path as ROOT) and want.rc (its exit status). It is how
# protected_test.go's testdata was recorded: build the binary its state_lock, state_unlock and state_write
# run, then run it from the checkout as
#   go build -o /tmp/swarm-record ./cmd/swarm
#   bash internal/frontmatter/testdata/protected/record.sh . internal/frontmatter/testdata/protected /tmp/swarm-record
# A case folder holds item.md, the item; where, its folder under the board (stories, epics or hld); args,
# one line `<pr-url><tab><head><tab><what>`, what empty for a drop; state, when there is one, the state
# file before; and readonly, when the state file's folder is to be made and set to 0555 first.
# Each case runs in a temp project of its own, BOARD its board/ folder, in a bash of its own, with what
# binary_run reads as swarm.sh sets it (tests/state_lock_test.sh's bs). die is bin/swarm.sh's first line
# of it, and date prints RECORD_NOW, the time protected_test.go hands Protected.
set -euo pipefail
repo="$(cd "$1" && pwd)"
cases="$(cd "$2" && pwd)"
bin="$(cd "$(dirname "$3")" && pwd)/$(basename "$3")"
RECORD_NOW=1767000000
for c in "${cases}"/*/; do
  c="${c%/}"; name="${c##*/}"
  root="$(mktemp -d)"
  where="$(cat "${c}/where")"
  mkdir -p "${root}/board/${where}"
  cp "${c}/item.md" "${root}/board/${where}/${name}.md"
  state="${root}/.swarm/board-state/${where}/${name}"
  if [[ -f "${c}/state" ]]; then mkdir -p "${state%/*}"; cp "${c}/state" "${state}"; fi
  if [[ -f "${c}/readonly" ]]; then mkdir -p "${state%/*}"; chmod 555 "${state%/*}"; fi
  url="$(cut -f1 "${c}/args")"; head="$(cut -f2 "${c}/args")"; what="$(cut -f3 "${c}/args")"
  rc=0
  PROJECT_DIR="${root}" SWARMDEV_BIN="${bin}" SWARM_HOME="${repo}" RECORD_NOW="${RECORD_NOW}" bash -c 'set -euo pipefail
    die() { echo "swarm: $*" >&2; exit 1; }
    date() { echo "${RECORD_NOW}"; }
    board_rel() { :; }
    CONFIG_KEYS=""; BOARD_IN_REPO=0; DIE_FILE=""; DIE_LEVEL=-1
    . "${SWARM_HOME}/bin/lib/binary.sh"; . "${SWARM_HOME}/bin/lib/board.sh"
    BOARD="${PROJECT_DIR}/board"
    protected_record "$@"' _ "${root}/board/${where}/${name}.md" "${url}" "${head}" "${what}" \
    < /dev/null > /dev/null 2> "${c}/want.err" || rc=$?
  echo "${rc}" > "${c}/want.rc"
  ROOT="${root}" perl -pi -e 's/\Q$ENV{ROOT}\E/ROOT/g' "${c}/want.err"
  rm -f "${c}/want.state"
  [[ ! -f "${state}" ]] || cp "${state}" "${c}/want.state"
  [[ ! -d "${state%/*}" ]] || chmod 755 "${state%/*}"
  rm -rf "${root}"
  echo "${name}: rc ${rc}"
done
