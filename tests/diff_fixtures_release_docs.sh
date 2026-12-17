# shellcheck shell=bash
# diff_fixtures_release_docs.sh — tests/diff_run.sh's fixtures for merge --release's docs gate
# (release_docs, bin/lib/merge.sh, which runs the binary's _reader release-docs) and its Docs: none line:
# code changed with no doc in a foreign repo, a change to the commands' own text alone, a board path that
# is no doc, a plugin.json that names no repository, a minor whose tag is read only once no Docs: none
# line passes, and the lines the gate takes and refuses. Each but the body (at the end) is the same
# swarm.sh merge --release <url> on both trees, a minor (1.2.0 to 1.3.0, with its retro) under merge =
# agent, so the grant does not run, on diff_fixtures_release_gates.sh's
# project (diff_gate_release_project, diff_gate_main, diff_gate_release), which this file edits none of.
# A refusal stops there; a gate that passes stops at the head's one red check, which merge reads next,
# as fx_gate_release_go_docs does. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# diff_docs_minor <file>... — a commit on main since the tag that writes each <file>, then the minor
# release PR in the own repo, its head's one check red and its body empty.
diff_docs_minor() {
  diff_gate_release_project; diff_gate_main "change" "$@" > /dev/null
  diff_gate_release minor; checks "${FX}/${H1}.checks" "$(run test completed failure)"
}
# diff_docs_foreign — the release PR is o/r's, a repo other than the plugin's own.
diff_docs_foreign() {
  echo '{"nameWithOwner":"o/r"}' > "${FX}/origin"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" merge --release https://github.com/o/r/pull/7)
}
# diff_docs_body <text> — the PR's body, as gh pr view's JSON gives it.
diff_docs_body() { python3 -c 'import json, sys; print(json.dumps(sys.argv[1]))' "$1" > "${FX}/body"; }
# diff_docs_line <body> — diff_docs_minor on bin/x, with <body> as the PR's body.
diff_docs_line() { diff_docs_minor bin/x; diff_docs_body "$1"; }

# --- release_docs

# bin/x and cmd/x/main.go changed in a foreign repo, with no doc and no Docs: none line: refused, naming
# bin/x alone, as the Go tree is code only in the plugin's own repo.
fx_release_docs_foreign() { diff_docs_minor bin/x cmd/x/main.go; diff_docs_foreign; }
# Only commands/x.md changed: the commands' own text answers for itself, so the gate passes.
fx_release_docs_commands() { diff_docs_minor commands/x.md; }
# Only commands/sub/x.md changed: it passes too, as the rule's .* crosses a /.
fx_release_docs_commands_sub() { diff_docs_minor commands/sub/x.md; }
# bin/x changed beside docs/stories/z.md and docs/epics/e.md, the board's own paths (board_paths) in
# docs/: no doc changed, so it is refused.
fx_release_docs_board() { diff_docs_minor bin/x docs/stories/z.md docs/epics/e.md; }
# bin/x changed beside docs/guide.md, a doc: it passes.
fx_release_docs_doc() { diff_docs_minor bin/x docs/guide.md; }
# The plugin's plugin.json names no repository, so plugin_repo cannot answer: only cmd/x/main.go
# changed, in a foreign repo, and the Go tree counts as code anyway, the refusal saying why. It runs
# from a copy of the tree's bin/ beside that plugin.json, on the tree's own binary, as
# diff_fixtures_plugin.sh's reader_plugin_merge does.
fx_release_docs_no_repo() {
  local home="${ROOT}/plugin"
  diff_docs_minor cmd/x/main.go; diff_docs_foreign
  mkdir -p "${home}/.claude-plugin"; cp -R "${TREE}/bin" "${home}/"
  # bin/lib/agents.sh reads the agents' environment lists from beside bin/; an older tree keeps them in agents.sh.
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || { mkdir -p "${home}/internal/agentenv"; cp "${TREE}/internal/agentenv/lists.txt" "${home}/internal/agentenv/"; }
  echo '{"name":"x","version":"1.0.0"}' > "${home}/.claude-plugin/plugin.json"
  FX_ENV+=("SWARMDEV_BIN=$(reader_plugin_bin)")
  FX_CMD=(bash "${home}/bin/swarm.sh" merge --release https://github.com/o/r/pull/7)
}
# A minor, whose retro gate reads no tag, with origin's v1.2.0 gone and no Docs: none line: release_docs
# reads the tag itself, and its refusal carries the Docs: none hint.
fx_release_docs_no_tag() { diff_docs_minor bin/x; git -C "${ROOT}/origin.git" tag -d v1.2.0 > /dev/null; }
# The same with a Docs: none line: the line passes first, so no tag is read and the gate passes.
fx_release_docs_no_tag_line() {
  fx_release_docs_no_tag; diff_docs_body 'Docs: none — only the scripts changed'
}

# --- The Docs: none line: each on bin/x, which a line the gate takes lets through and any other leaves refused.

fx_release_docs_line_plain() { diff_docs_line $'Summary\n\nDocs: none — only the scripts changed'; }
fx_release_docs_line_dash() { diff_docs_line '- Docs: none - only the scripts changed'; }
fx_release_docs_line_star() { diff_docs_line '* Docs: none -- only the scripts changed'; }
fx_release_docs_line_crlf() { diff_docs_line $'Summary\r\nDocs: none — only the scripts changed\r\n'; }
# é is one letter in two bytes. The binary counts bytes, as macOS's awk did, so it takes the line; the
# diff-run job's gawk counted characters in its UTF-8 locale and refused it (scripts/allow/stage-3/release-docs-switch.md).
fx_release_docs_line_e_acute() { diff_docs_line 'Docs: none — é'; }
fx_release_docs_line_fence() { diff_docs_line $'```\nDocs: none — only the scripts changed\n```'; }
fx_release_docs_line_quote() { diff_docs_line '> Docs: none — only the scripts changed'; }
fx_release_docs_line_placeholder() { diff_docs_line 'Docs: none — <why no doc changes>'; }
fx_release_docs_line_one_letter() { diff_docs_line 'Docs: none — x'; }

# --- The body: the docs gate's and the tag read's _reader forms on the tree's binary alone.

# The body: _reader release-tag and _reader release-docs on the tree's binary, with the SWARMDEV_ frame
# set here (the board's paths among it) and never through swarm.sh, whose frame starts awk. On the
# release project, a commit on main since v1.2.0 changes bin/x and docs/stories/z.md, a board path. So
# release-tag prints the tag's commit, and for v9.9.9, which origin lacks, its failed: line with the
# hint; release-docs, with no tag given, reads the tag and refuses, naming bin/x alone, as no doc
# changed; with a Docs: none line it passes and prints nothing. The command checks each answer itself
# and prints nothing, so the trees match; a wrong answer exits 1, which differs. A tree with no
# cmd/swarm/reader_release_docs.go runs true.
fx_reader_release_docs_body() {
  local p own sha tag
  diff_gate_release_project
  sha="$(diff_gate_main "change" bin/x docs/stories/z.md)"
  FX_GH=""; FX_CALLS=(); FX_ENV=()
  if [[ ! -f "${TREE}/cmd/swarm/reader_release_docs.go" ]]; then FX_CMD=(true); return 0; fi
  own="$(diff_gate_own)"; tag="$(git -C "${P}" rev-parse 'v1.2.0^{commit}')"
  p="$(cd "${P}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1
    "SWARMDEV_BOARD_PATHS=$(printf '%s\n' docs/stories/ docs/epics/ docs/hld/ docs/Board.base docs/.obsidian/ 'docs/retros/*.md')")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" own="$2" sha="$3" tag="$4" untagged="$5" refused="$6" ex=":(exclude)docs/"
    out="$("${x}" _reader release-tag "" - 30 main 1.2.0 "" "${sha}" -- "${ex}" 2> /dev/null)" && [[ "${out}" == "${tag}" ]] || exit 1
    out="$("${x}" _reader release-tag "" - 30 main 9.9.9 ", or not" "${sha}" -- "${ex}" 2> /dev/null)"; rc=$?
    [[ ${rc} -eq 1 && "${out}" == "${untagged}" ]] || exit 1
    out="$("${x}" _reader release-docs "" - 30 "${own}" main 1.2.0 "" "${sha}" -- "${ex}" < /dev/null 2> /dev/null)"; rc=$?
    [[ ${rc} -eq 1 && "${out}" == "${refused}"* ]] || exit 1
    out="$("${x}" _reader release-docs "" - 30 "${own}" main 1.2.0 "${tag}" "${sha}" -- "${ex}" 2> /dev/null <<< "Docs: none — only the scripts changed")" &&
      [[ -z "${out}" ]]' \
    _ "$(reader_plugin_bin)" "${own}" "${sha}" "${tag}" \
    "failed: no v9.9.9 tag on origin to compare against: tag main's last release v9.9.9, or not" \
    "failed: bin/x changed since v1.2.0 but README.md, AGENTS.md and docs/ did not: land a docs PR first, or give the PR body a line ")
}
