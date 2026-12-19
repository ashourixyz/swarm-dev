# shellcheck shell=bash
# diff_fixtures_story_readers.sh — tests/diff_run.sh's fixtures for the binary's _story-items and
# _security-story entries, which bash's story_items (bin/swarm.sh) and security_story (bin/lib/build.sh)
# run. The codex prompt's fixtures (diff_fixtures_codex.sh's, and fx_story_readers_codex here, whose
# story the security pass picks) are the parity proof. Each body fixture runs one entry alone, for
# tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here and never through
# swarm.sh, whose frame starts awk. No fixture makes a gh or herdr call, so FX_CALLS names none. Both
# trees print a body fixture's line and exit 0: a tree with the entry's marker under bin/ported/ only
# when the entry gave the answer the fixture checks for, and a tree without it straight away, so the
# two trees match.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# STORY_ITEMS_BODY_LINE and SECURITY_STORY_BODY_LINE: what each body prints on both trees, and
# nopy_test.sh's FX_EXPECT.
STORY_ITEMS_BODY_LINE="story_items_body: the items read"
SECURITY_STORY_BODY_LINE="security_story_body: one story picked, one not"

# story_readers_project — a project under ${ROOT}/body with stories picked.md (a scope word, text on its
# **Done when:** line, a blank line among its items, and a word after its first bold line) and plain.md
# (author in its scope, the words only after its first bold line), and FX_CWD there.
story_readers_project() {
  mkdir -p "${ROOT}/body/docs/stories"
  printf '%s\n' '---' 'kind: code' 'touches: [a.go]' '---' '' '# Picked' '' 'It reads the secret store.' '' \
    '**Done when:** the first item' '- (1) one' '' '- (2) two' '## Next' '- not an item' > "${ROOT}/body/docs/stories/picked.md"
  printf '%s\n' '---' 'kind: code' 'touches: [a.go]' '---' '' '# Plain' '' 'The author field.' '' \
    '**Done when:**' '- the token check holds' > "${ROOT}/body/docs/stories/plain.md"
  FX_CWD="$(cd "${ROOT}/body" && pwd -P)"
  FX_CALLS=()
}

# fx_story_items_body — _story-items picked.md 'Done when': the line prints only when the entry printed
# the heading line's text and both items, with the blank line between them skipped.
fx_story_items_body() {
  local bin
  story_readers_project
  FX_EXPECT="${STORY_ITEMS_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_story-items" ]]; then FX_CMD=(echo "${STORY_ITEMS_BODY_LINE}"); return 0; fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3" SWARMDEV_BOARD="$3/docs"
    out="$("$1" _story-items "$3/docs/stories/picked.md" "Done when" 2> /dev/null)" || exit 1
    [[ "${out}" == "$5" ]] || exit 1
    echo "$4"' _ "${bin}" "${TREE}" "${FX_CWD}" "${STORY_ITEMS_BODY_LINE}" $'the first item\n- (1) one\n- (2) two')
}

# fx_security_story_body — _security-story on picked.md, whose scope names a secret (exit 0), and on
# plain.md, whose scope says only author (exit 1): the line prints only when both answer so.
fx_security_story_body() {
  local bin
  story_readers_project
  FX_EXPECT="${SECURITY_STORY_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_security-story" ]]; then FX_CMD=(echo "${SECURITY_STORY_BODY_LINE}"); return 0; fi
  bin="$(config_bin)"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $4
  FX_CMD=(bash -c 'export SWARMDEV_HOME="$2" SWARMDEV_PROJECT="$3" SWARMDEV_BOARD="$3/docs"
    "$1" _security-story "$3/docs/stories/picked.md" 2> /dev/null || exit 1
    rc=0; "$1" _security-story "$3/docs/stories/plain.md" 2> /dev/null || rc=$?
    [[ "${rc}" == 1 ]] || exit 1
    echo "$4"' _ "${bin}" "${TREE}" "${FX_CWD}" "${SECURITY_STORY_BODY_LINE}")
}

# fx_story_readers_codex — codex-review main's story prompt (diff_fixtures_codex.sh's codex_project) for
# a story the security pass picks by a word in its scope, with text on its **Done when:** line, a blank
# line among its items and a **From review** list: the prompt carries both lists and SECURITY_CHECKLIST.
fx_story_readers_codex() {
  codex_project -
  printf '%s\n' '---' 'kind: code' 'touches: [bin/a.sh:fn_one]' '---' '' '# S1' '' 'It rotates the secret.' '' \
    '**Done when:** the heading item' '- (1) one' '' '- (2) two' '' '**From review:**' '- a review item' '## Notes' \
    '- not an item' > "${ROOT}/proj/docs/stories/s1.md"
}
