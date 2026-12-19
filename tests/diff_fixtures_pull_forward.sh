# shellcheck shell=bash
# diff_fixtures_pull_forward.sh — tests/diff_run.sh's fixture for the binary's _pull-forward entry,
# which bash's pull_forward (bin/lib/merge.sh) runs for its git step. The public-command fixtures
# (diff_fixtures_merge_base.sh's pulled, nudged and tell-fails merges, and merge_pull_forward_test.sh)
# are the parity proof. fx_pull_forward_body runs the entry alone, for tests/nopy_list.txt: the tree's
# binary, straight, with the frame it needs (SWARMDEV_PROJECT, and SWARMDEV_EVENTS_LOG, which it
# reads) set here and never through swarm.sh, whose frame starts awk. It runs on real commits: a
# worktree that already holds the new head (the entry prints nothing) and a clean one at the old head
# (it fetches and fast-forwards it, printing its pulled: line), which the command then resets to the
# old head, so the files stream is as the build left it. Both trees print PULL_FORWARD_BODY_LINE and exit 0: a tree with bin/ported/_pull-forward
# only when the entry did both. A tree with no marker runs nothing.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PULL_FORWARD_BODY_LINE: what the body prints on both trees, and nopy_test.sh's FX_EXPECT.
PULL_FORWARD_BODY_LINE="pull_forward_body: held, pulled"

# PULL_FORWARD_BODY: the command on a tree with the entry, given the binary, the worktree that holds
# the new head, the one at the old head, the two heads, events.tsv, the line to print and the project.
# shellcheck disable=SC2016 # the inner bash expands its own variables
PULL_FORWARD_BODY='bin="$1" held="$2" wt="$3" old="$4" new="$5" ev="$6" proj="$8"
run() { env -i PATH="${PATH}" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 SWARMDEV_PROJECT="${proj}" SWARMDEV_EVENTS_LOG="${ev}" \
  "${bin}" _pull-forward s "$1" "${old}" "${new}" story/s main 60 2> /dev/null; }
h="$(run "${held}")" || exit 1
p="$(run "${wt}")" || exit 1
[[ -z "${h}" && "${p}" == "pulled: s'"'"'s worktree ${wt} is now at ${new:0:7}, "* ]] || { echo "pull forward: ${h} / ${p}" >&2; exit 1; }
git -C "${wt}" reset -q --hard "${old}" || exit 1
echo "$7"'

fx_pull_forward_body() {
  local g=(git -c user.name=t -c user.email=t@t -c commit.gpgSign=false) pf="${ROOT}/pf" old new
  mkdir -p "${pf}/src"
  (
    export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
    "${g[@]}" init -q --bare -b main "${pf}/origin.git"
    "${g[@]}" -C "${pf}/src" init -q -b main
    "${g[@]}" -C "${pf}/src" remote add origin "${pf}/origin.git"
    "${g[@]}" -C "${pf}/src" commit -q --allow-empty -m base
    "${g[@]}" -C "${pf}/src" push -q origin HEAD:refs/heads/main
    "${g[@]}" -C "${pf}/src" worktree add -q -b story/s "${pf}/src-wt/s"
    echo pr > "${pf}/src-wt/s/pr.txt"; "${g[@]}" -C "${pf}/src-wt/s" add pr.txt; "${g[@]}" -C "${pf}/src-wt/s" commit -q -m pr
    "${g[@]}" -C "${pf}/src-wt/s" push -q origin story/s
    "${g[@]}" clone -q --branch main "${pf}/origin.git" "${pf}/github"
    echo x > "${pf}/github/x.txt"; "${g[@]}" -C "${pf}/github" add x.txt; "${g[@]}" -C "${pf}/github" commit -q -m main
    "${g[@]}" -C "${pf}/github" checkout -q story/s
    "${g[@]}" -C "${pf}/github" merge -q --no-edit main
    "${g[@]}" -C "${pf}/github" push -q origin main story/s
    "${g[@]}" -C "${pf}/src" fetch -q origin story/s
    "${g[@]}" -C "${pf}/src" worktree add -q --detach "${pf}/src-wt/held" FETCH_HEAD
  )
  old="$(git -C "${pf}/src-wt/s" rev-parse HEAD)"; new="$(git -C "${pf}/github" rev-parse HEAD)"
  FX_CWD="${pf}/src"
  FX_CALLS=()
  FX_EXPECT="${PULL_FORWARD_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_pull-forward" ]]; then
    FX_CMD=(echo "${PULL_FORWARD_BODY_LINE}")
    return 0
  fi
  FX_CMD=(bash -c "${PULL_FORWARD_BODY}" _ "$(config_bin)" "${pf}/src-wt/held" "${pf}/src-wt/s" "${old}" "${new}" \
    "${pf}/events.tsv" "${PULL_FORWARD_BODY_LINE}" "${pf}/src")
}
