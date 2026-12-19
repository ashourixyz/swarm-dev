# shellcheck shell=bash
# diff_fixtures_net_read.sh — tests/diff_run.sh's fixtures for the binary's _net-read and _net-error
# entries, which bash's net_read and net_error (bin/lib/merge.sh) run. Each fx_net_read_<case> runs
# `swarm.sh dropped-lines` on diff_fixtures_dropped.sh's project, whose read of PR 7's commits goes
# through merge_gh and so net_read: it fails on the network once and then answers, fails so on every
# try, or takes longer than SWARM_BASE_MOVED_WAIT, so both trees print `did not list ... within 5s`.
# Only that one gets a short bound, and not under 5 s: bash's within takes its deadline from date +%s,
# so its bound is up to a second short, and on a loaded machine a try that ran past a short bound on one
# tree alone would leave bin/gh-shim's line in .swarm/gh-calls.tsv, which it writes once gh ends, on the
# other alone.
# fx_net_read_body runs both entries alone, for tests/nopy_list.txt: the tree's binary, straight, never
# through swarm.sh, whose frame starts awk. Its gh is a stub of the fixture's own, first on PATH, so the
# call never reaches diff_run.sh's shim and both trees make the same calls (none). Both trees print
# NET_READ_BODY_LINE and exit 0: a tree with bin/ported/_net-read and bin/ported/_net-error only when
# _net-error read gh's timeout as one on the network and a 404 as none, and _net-read read again past
# that timeout to gh's answer. The stub's mark of its first call is removed before the body ends, so
# the tree with no entries, which runs nothing, writes no file the other lacks.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# NET_READ_LINE: gh's line for a read that timed out on the network, as on 2026-12-05.
NET_READ_LINE='Get "https://api.github.com/repos/o/r/pulls/7/commits?per_page=100": read tcp 10.0.0.2:50001->140.82.112.6:443: read: operation timed out'
# NET_READ_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
NET_READ_BODY_LINE="net_read_body: answer"

# net_read_project <once|every|slow> — dropped_project with DROPPED_LATE, and a gh of its own in front of dropped_stubs':
# its reads of PR 7's commits fail on the network on the first read (once) or on every read (every), or
# sleep 30 s, past a SWARM_BASE_MOVED_WAIT of 5 s (slow), each read within BASE_MOVED_WAIT's 60 s
# otherwise. Every other call goes to dropped_stubs' gh. The command is dropped-lines on OWN with no
# --story, which reads those commits first.
net_read_project() {
  DROPPED_LATE=1 dropped_project
  {
    printf '#!/usr/bin/env bash\nONCE=%q NEXT=%q MODE=%q NET=%q\n' "${ROOT}/fx/net-once" "${ROOT}/bin/gh" "$1" "${NET_READ_LINE}"
    cat <<'NET_READ_GH'
case "$*" in
  *"/pulls/7/commits?"*)
    case "${MODE}" in
      once) [ -e "${ONCE}" ] || { : > "${ONCE}"; echo "${NET}" >&2; exit 1; } ;;
      every) echo "${NET}" >&2; exit 1 ;;
      slow) exec sleep 30 ;;
    esac ;;
esac
exec "${NEXT}" "$@"
NET_READ_GH
  } > "${ROOT}/net-gh"
  chmod +x "${ROOT}/net-gh"
  FX_GH="${ROOT}/net-gh"
  [[ "$1" != slow ]] || FX_ENV+=(SWARM_BASE_MOVED_WAIT=5)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines o/r 7 "${OWN}" main)
  FX_CALLS=('gh api --paginate repos/o/r/pulls/7/commits\\?per_page=100')
}

# The read fails on the network once, then answers: dropped-lines goes on to the scan, and finds
# main's dropped line.
fx_net_read_once() { net_read_project once; }
# Every read fails on the network: after 3, dropped-lines stops naming the read's last line.
fx_net_read_every_try() { net_read_project every; }
# The read outlasts its 5 s: dropped-lines stops saying gh did not list the commits within 5s.
fx_net_read_slow() { net_read_project slow; }

fx_net_read_body() {
  local bin
  mkdir -p "${ROOT}/net-body"
  cat > "${ROOT}/net-body/gh" <<'NET_BODY_GH'
#!/bin/sh
[ -e "${NET_BODY_ONCE}" ] || { : > "${NET_BODY_ONCE}"; echo "${NET_BODY_LINE}" >&2; exit 1; }
echo answer
NET_BODY_GH
  chmod +x "${ROOT}/net-body/gh"
  FX_CALLS=()
  FX_EXPECT="${NET_READ_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_net-read" || ! -f "${TREE}/bin/ported/_net-error" ]]; then
    FX_CMD=(echo "${NET_READ_BODY_LINE}")
    return 0
  fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c '"$2" _net-error "$4" || exit 1
    ! "$2" _net-error "gh: Not Found (HTTP 404)" || exit 1
    out="$(PATH="$1:${PATH}" NET_BODY_ONCE="$3" NET_BODY_LINE="$4" "$2" _net-read 60 - gh api repos/o/r/x 2> /dev/null)" || exit 1
    rm -f "$3"
    [[ "${out}" == answer ]] || exit 1
    echo "$5"' _ "${ROOT}/net-body" "${bin}" "${ROOT}/net-body/once" "${NET_READ_LINE}" "${NET_READ_BODY_LINE}")
}
