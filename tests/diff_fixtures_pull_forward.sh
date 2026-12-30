# shellcheck shell=bash
# diff_fixtures_pull_forward.sh — tests/speed_run.sh's fixture for the binary's _pull-forward entry,
# which bash's pull_forward (bin/lib/merge.sh) runs for its git step. merge_pull_forward_test.sh
# runs it through the public command. The body runs the entry alone: the tree's
# binary, straight, with the frame it needs (SWARMDEV_PROJECT, and SWARMDEV_EVENTS_LOG, which it
# reads) set here and never through swarm.sh, whose frame starts awk. It runs on real commits: a
# worktree that already holds the new head (the entry prints nothing) and a clean one at the old head
# (it fetches and fast-forwards it, printing its pulled: line), which the command then resets to the
# old head, so the files stream is as the build left it. Both trees print PULL_FORWARD_BODY_LINE and exit 0: a tree with bin/ported/_pull-forward
# only when the entry did both. A tree with no marker runs nothing.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
