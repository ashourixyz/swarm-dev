#!/usr/bin/env bash
# record.sh — records what bin/lib/build.sh's builder brief rules print, under each setting they read,
# one <case>.out file per case beside this script, for internal/brief's rules_test.go to compare its Go
# with. Run it from anywhere in a checkout from before brief-go, which moved these rules to Go and
# deleted their bash: bash internal/brief/testdata/rules/record.sh
# Its cases and settings match rules_test.go's rulesCases, name for name.
# codex_rule's security pass asks security_story, which runs the binary; here it is a stand-in that
# picks the story named secure. The Go picks with SecurityStory, which items_test.go checks against
# bash, over stories the test writes so that SecurityStory picks secure and not plain.
# shellcheck disable=SC2034,SC2016 # the CFG_ settings are read by the sourced rules; the forms are shown, not run
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT
# shellcheck source=/dev/null
source "${root}/bin/lib/build.sh"
security_story() { [[ "$1" == */secure.md ]]; }

export SWARM_HOME=/plugins/swarm-dev/0.48.2 PROJECT_DIR="/work/my project" BOARD="${scratch}/board"
mkdir -p "${BOARD}/stories" "${scratch}/runner/scripts" "${scratch}/plain" "${scratch}/dir/scripts/select-tests.sh"
: > "${BOARD}/stories/secure.md"
: > "${BOARD}/stories/plain.md"
: > "${scratch}/runner/scripts/select-tests.sh"
CFG_codex_minutes=7 CFG_stall_minutes=90

rec() { local name="$1"; shift; "$@" > "${here}/${name}.out"; }
codex() { CFG_codex="$1" CFG_builder_codex="$2"; shift 2; "$@"; }

rec guard_rule guard_rule '`swarm.sh watch --epic e1`'
CFG_sign_commits=true; rec sign_rule_true sign_rule
CFG_sign_commits=false; rec sign_rule_false sign_rule
CFG_merge=human; rec merge_rule_human merge_rule
CFG_merge=agent; rec merge_rule_agent merge_rule
rec wait_pr_rule wait_pr_rule "on exit 1 fix the red check." "say so in your reply" '"$(git rev-parse HEAD)"'
rec base_merge_rule base_merge_rule main
rec codex_review_cmd codex_review_cmd main
rec codex_review_cmd_slug codex_review_cmd main "it's-a-slug"
rec codex_rule_secure codex on on codex_rule main secure
rec codex_rule_plain codex on "" codex_rule main plain
rec codex_rule_missing codex on on codex_rule main missing
rec codex_rule_codex_off codex off on codex_rule main secure
rec codex_rule_builder_off codex on off codex_rule main secure
rec mutation_rule mutation_rule
rec load_rule load_rule builder-rules-go
rec load_rule_empty load_rule ""
for runner in runner plain dir; do
  rec "review_tests_rule_${runner}" codex on on review_tests_rule "${scratch}/${runner}"
  rec "review_tests_rule_${runner}_codex_off" codex off on review_tests_rule "${scratch}/${runner}"
  rec "review_tests_rule_${runner}_builder_off" codex on off review_tests_rule "${scratch}/${runner}"
  rec "stop_run_rule_${runner}" stop_run_rule "${scratch}/${runner}"
done
rec reply_sentence reply_sentence
