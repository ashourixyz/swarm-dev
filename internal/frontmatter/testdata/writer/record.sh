#!/usr/bin/env bash
# record.sh <board.sh> <cases> — run bin/lib/board.sh's state_set (set_fm where a case has an fm file)
# over each case folder under <cases>, and write what it left there: want.state (the state file after,
# none when it left none), want.err (its stderr, the temp project's path as ROOT) and want.rc (its exit
# status). It is how writer_test.go's testdata was recorded: run it from the checkout as
#   bash internal/frontmatter/testdata/writer/record.sh bin/lib/board.sh internal/frontmatter/testdata/writer
# A case folder holds item.md, the item; where, its folder under the board (stories, epics or hld);
# pairs, one `<key><tab><value>` line per pair; state, when there is one, the state file before; and
# readonly, when the state file's folder is to be made and set to 0555 first.
# Each case runs in a temp project of its own, BOARD its board/ folder, in a bash of its own. die is
# bin/swarm.sh's first line of it. state_lock and state_unlock are stand-ins, a mkdir and an rmdir of
# the lock: the lock is the binary's _board-lock, which writer_test.go fakes, so it is not recorded.
set -euo pipefail
lib="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
cases="$(cd "$2" && pwd)"
for c in "${cases}"/*/; do
  c="${c%/}"; name="${c##*/}"
  root="$(mktemp -d)"
  where="$(cat "${c}/where")"
  mkdir -p "${root}/board/${where}"
  cp "${c}/item.md" "${root}/board/${where}/${name}.md"
  state="${root}/.swarm/board-state/${where}/${name}"
  if [[ -f "${c}/state" ]]; then mkdir -p "${state%/*}"; cp "${c}/state" "${state}"; fi
  if [[ -f "${c}/readonly" ]]; then mkdir -p "${state%/*}"; chmod 555 "${state%/*}"; fi
  call=state_set
  [[ ! -f "${c}/fm" ]] || call=set_fm
  args=()
  while IFS=$'\t' read -r k v; do args+=("${k}" "${v}"); done < "${c}/pairs"
  rc=0
  PROJECT_DIR="${root}" bash -c 'set -euo pipefail
    die() { echo "swarm: $*" >&2; exit 1; }
    source "$1"
    BOARD="${PROJECT_DIR}/board"
    state_lock() { mkdir "$1"; }
    state_unlock() { rmdir "$1"; }
    shift; "$@"' _ "${lib}" "${call}" "${root}/board/${where}/${name}.md" "${args[@]}" \
    < /dev/null > /dev/null 2> "${c}/want.err" || rc=$?
  echo "${rc}" > "${c}/want.rc"
  ROOT="${root}" perl -pi -e 's/\Q$ENV{ROOT}\E/ROOT/g' "${c}/want.err"
  rm -f "${c}/want.state"
  [[ ! -f "${state}" ]] || cp "${state}" "${c}/want.state"
  [[ ! -d "${state%/*}" ]] || chmod 755 "${state%/*}"
  rm -rf "${root}"
  echo "${name}: rc ${rc}"
done
