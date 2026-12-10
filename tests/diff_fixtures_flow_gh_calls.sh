# shellcheck shell=bash
# diff_fixtures_flow_gh_calls.sh — tests/diff_run.sh's fixtures for flow's gh_calls section, which
# counts bin/gh-shim's log by local hour, budget, role and subcommand. Both run over one project:
# fx_flow_gh_calls through swarm.sh flow, and fx_flow_gh_calls_body through diff_fixtures_flow_body.sh's
# flow_body, which runs the section with no flow runner around it. On a tree with the marker
# bin/sections/flow/gh_calls the section is Go, and on one without it the .py, so the run checks the two
# print the same.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow_gh_calls_project — the empty project, with an agents.tsv and a gh-calls.tsv that cover the
# section's rules, read under TZ America/New_York, whose clocks go back an hour on 2026-11-01:
#   - agents.tsv names b1 twice (the last line's role counts), has a short line, a CRLF line, a lone
#     CR and a bad UTF-8 byte;
#   - the log, walked from its end, has torn lines (too few or too many fields, an unreadable time),
#     lines on each side of the window and of the local day, an aware time on each reading of the
#     repeated hour and a naive one in it, a fraction and an offset, each budget (none and 304 with no
#     share), many and via, a bad UTF-8 byte in an agent, an agent named (all), and a line before the
#     stop day that ends the walk, with an in-window line written before it that is never counted;
#     between that line and one on the stop day is an in-window line the walk counts.
flow_gh_calls_project() {
  diff_empty_project
  local S="${ROOT}/proj/.swarm" i
  printf 'x\tcode\tb1\nx\tconduct\tc1\r\nx\tdocs\td1\rx\tcode\tb1\nx\tchore\nx\tconduct\tb\377\n' > "${S}/agents.tsv"
  printf 'x\tconduct\tb1\n' >> "${S}/agents.tsv"
  {
    printf '2026-11-01T12:00:00Z\tb1\t-\tpr list\tgraphql\t-\t0\n'   # before the stop line: never read
    printf '2026-10-28T23:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n'   # its first 10 characters sort before the stop day
    printf '2026-11-01T13:00:00Z\tc1\t-\trun list\trest\t-\t0\n'     # counted: the walk reaches it
    printf '2026-10-29T00:00:00\tb1\t-\tpr view\tgraphql\t-\t0\n'    # on the stop day: read, and before the window
    printf '2026-10-31T03:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n'   # 2026-10-30 locally: before the window
    printf '2026-10-31T04:00:00Z\tc1\t-\tpr checks\tgraphql\twatch\t0\n'
    for i in 1 2 3 4 5 6; do printf '2026-11-01T05:%02d:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n' "${i}"; done
    for i in 1 2 3; do printf '2026-11-01T06:%02d:00+00:00\tb1\tswarm.sh wait-pr\tapi graphql\tgraphql\t-\t0\n' "${i}"; done
    printf '2026-11-01T01:30:00\td1\t-\tpr view\tgraphql\t-\t0\n'    # naive, in the repeated hour
    printf '2026-11-01T01:45:00\t-\tswarm.sh merge\tapi repos/o/r/pulls/:id/files\trest\tpaginate\t0\n'
    printf '2026-11-01T10:00:00.5-05:00\tb\377\t-\trun list\trest\t-\t0\n'
    printf '2026-11-01T10:10:00Z\t(all)\t-\trun view\trest\t-\t0\n'
    printf '2026-11-01T10:20:00Z\tb1\t-\tconfig get\tnone\t-\t0\n'
    printf '2026-11-01T10:30:00Z\tb1\tswarm.sh wait-pr\tapi repos/o/r/commits/:id/check-runs\t304\t-\t0\n'
    printf -- '-\tb1\t-\tpr view\tgraphql\t-\t0\n'                  # an unreadable time: skipped, never the stop
    printf '2026-10-01T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\n'      # six fields: skipped, never the stop
    printf '2026-10-01T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\tx\n'   # eight fields: skipped
    printf 'garbage\n'
    for i in 1 2 3 4; do printf '2026-11-02T14:%02d:00.123456+05:30\tc1\t-\tpr view\tgraphql\t-\t1\r\n' "${i}"; done
    printf '2026-11-03T03:00:00Z\tc1\t-\tpr view\tgraphql\t-\t0\n'   # 2026-11-02 locally: in the window
    printf '2026-11-03T05:00:00Z\tc1\t-\tpr view\tgraphql\t-\t0\n'   # 2026-11-03 locally: after it
  } > "${S}/gh-calls.tsv"
}

# swarm.sh flow with only gh_calls, over a window wholly in the past, so flow's own gh calls (outcomes'
# pr list, unanswered here) log a line dated today that falls outside it.
fx_flow_gh_calls() {
  flow_gh_calls_project
  FX_ENV=(SWARM_FLOW_SECTIONS=gh_calls TZ=America/New_York)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-10-31 --until 2026-11-02)
}

# The section alone, through flow_body, over the same project and window.
fx_flow_gh_calls_body() {
  flow_gh_calls_project
  FX_ENV=(TZ=America/New_York)
  flow_body gh_calls 2026-10-31 2026-11-02
}
