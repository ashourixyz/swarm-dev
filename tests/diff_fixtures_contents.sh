# shellcheck shell=bash
# diff_fixtures_contents.sh — tests/diff_run.sh's fixture for pr_contents (bin/lib/merge.sh), the
# shell's reader of a file at a PR's ref, which runs the binary's _reader contents in a tree whose
# binary has that form. fx_reader_contents_body runs that form on the tree's binary directly, with the
# frame set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE
# check), so tests/nopy_list.txt can bar python3, awk, sed and perl for it. A tree whose binary has no
# such form runs its own bash pr_contents, which makes the same gh call, so the two trees' calls and
# bytes are compared. The binary, not a file of the tree, says which: tests/diff_run_test.sh's copies
# hold bin/ and no cmd/. The merge --release fixtures in diff_fixtures_merge_readers.sh read
# through pr_contents too: a 404 and a 500 at the base and the head. diff_run.sh sources this file, and
# every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# READER_CONTENTS_ASK: the one read the gh stub answers, docs/a#b.md at ref r/s in o/r, quoted as
# pr_contents quotes them: a # in the path and a / in the ref are read as themselves.
READER_CONTENTS_ASK='repos/o/r/contents/docs/a%23b.md?ref=r%2Fs'
# READER_CONTENTS_CALL: that read as calls:fg logs it (printf %q's backslashes doubled, as diff_run.sh
# hands each name to awk -v, which reads escapes).
READER_CONTENTS_CALL='gh api -H Accept:\\ application/vnd.github.raw repos/o/r/contents/docs/a%23b.md\\?ref=r%2Fs'
# READER_CONTENTS_LISTED: _reader's line of forms, holding contents as a whole name.
READER_CONTENTS_LISTED='form \(([^)]* )?contents[,)]'
# READER_CONTENTS_LINE: a line of the file the stub serves, which the command's stdout must hold.
READER_CONTENTS_LINE='status: active'

# The body: _reader contents o/r r/s docs/a#b.md against a gh stub that serves a file with a CR, a tab
# and two trailing newlines, which a $(...) would drop, and answers any other read with a 404. Its
# stdout is the file's bytes and its exit 0, on both trees. reader_plugin_bin (diff_fixtures_plugin.sh)
# finds the tree's binary.
fx_reader_contents_body() {
  local p bin forms
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  bin="$(reader_plugin_bin)"
  # _reader with no form names its forms on stderr, and exits 2.
  forms="$(SWARMDEV_HOME="${TREE}" SWARMDEV_PROJECT="${p}" SWARMDEV_BOARD="${p}/docs" "${bin}" _reader 2>&1 || true)"
  printf -- '---\n%s\n---\r\n\t\n\n' "${READER_CONTENTS_LINE}" > "${ROOT}/served.md"
  # shellcheck disable=SC2016 # $1, $@, a and last are the stub's, expanded when it runs
  printf '#!/bin/sh\nfor a in "$@"; do last="$a"; done\n[ "$1 $last" = "api %s" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }\nexec cat %q\n' \
    "${READER_CONTENTS_ASK}" "${ROOT}/served.md" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
  FX_EXPECT="${READER_CONTENTS_LINE}"
  FX_CALLS=("${READER_CONTENTS_CALL}")
  if [[ ! "${forms}" =~ ${READER_CONTENTS_LISTED} ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1 and $2
    FX_CMD=(bash -c 'PROJECT_DIR="$2"; . "$1/bin/lib/merge.sh" && pr_contents o/r r/s "docs/a#b.md"' _ "${TREE}" "${p}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=("${bin}" _reader contents o/r r/s 'docs/a#b.md')
}
