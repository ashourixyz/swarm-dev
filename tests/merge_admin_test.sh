#!/usr/bin/env bash
# merge_admin_test.sh — merge_test.sh's cases on merge_admin = on: --admin on the pinned merge, only once
# every check has passed, and branch protection read for it. On merge_fixture.sh, as merge_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# origin's default branch is main, tagged v1.2.0, with the retro file a 1.3.0 release needs (as
# merge_rules_test.sh sets it up for --release).
release_origin

# --- merge_admin = on: --admin on the pinned merge, only once every check has passed.
fresh "merge_admin = on"; merge "${URL}"
is "merge_admin = on: exits 0" 0 "${rc}"
check "merge_admin = on: pr merge passes --admin" grep -qxF "pr merge 7 --repo o/r --squash --match-head-commit ${H1} --admin" "${ROOT}/gh.log"
fresh "merge_admin = off"; merge "${URL}"
check "merge_admin = off: pr merge without --admin" grep -qxF "pr merge 7 --repo o/r --squash --match-head-commit ${H1}" "${ROOT}/gh.log"
fresh "merge_admin = on"; checks "${FX}/${H1}.checks" "$(run test completed failure)"
merge "${URL}"; refused "merge_admin = on, a red head" "test (failure)"
fresh "merge = agent" "merge_admin = on"; item s "status: review" "prs: ${URL}" "costs: money"
merge HERDR_ENV=1 HERDR_PANE_ID=w:c --head "${H1}" "${URL}"; refused "merge_admin = on, costs: money" "held: s costs money"
fresh "merge_admin = on"; echo "${H2}" > "${FX}/head"
merge --head "${H1}" "${URL}"; refused "merge_admin = on, a moved head" "is 2222222, not 1111111"
# --admin skips every rule on the base, so merge checks each required check is on the head, the head
# is up to date where the base says strict, and the base has no other rule --admin would skip.
# protected <context>... — main's classic branch protection requires these checks, from any app.
protected() {
  local c list=""; for c in "$@"; do list+="${list:+,}\"${c}\""; done
  echo "{\"required_status_checks\":{\"strict\":false,\"contexts\":[${list}],\"checks\":[]}}" > "${FX}/branch"
}
fresh "merge_admin = on"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"
protected test; merge "${URL}"
is "merge_admin = on, required checks present: exits 0" 0 "${rc}"
fresh "merge_admin = on"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"},{"context":"build"}]}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, a ruleset's required check absent from the head" "build (required, absent)"
fresh "merge_admin = on"; protected
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test","integration_id":99}]}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, a required check whose app never reported it" "test (required, absent)"
fresh "merge_admin = on"; protected
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test","integration_id":99}]}}]' > "${FX}/rules"
checks "${FX}/${H1}.checks" '{"name":"test","status":"completed","conclusion":"success","app":{"id":99}}'; merge "${URL}"
is "merge_admin = on, a required check its app reported: exits 0" 0 "${rc}"
fresh "merge_admin = on"; protected test lint
merge "${URL}"; refused "merge_admin = on, branch protection's required check absent from the head" "lint (required, absent)"
fresh "merge_admin = on"
echo '{"required_status_checks":{"strict":false,"contexts":["test"],"checks":[{"context":"test","app_id":99}]}}' > "${FX}/branch"
merge "${URL}"; refused "merge_admin = on, branch protection's check bound to an app that never reported it" "test (required, absent)"
fresh "merge_admin = on"; echo release/1.x > "${FX}/base"; merge "${URL}"
check "merge_admin = on, base release/1.x: the rules path encodes the branch" grep -q -- "repos/o/r/rules/branches/release%2F1.x?" "${ROOT}/gh.log"
check "merge_admin = on, base release/1.x: so does branch protection's" grep -q -- "repos/o/r/branches/release%2F1.x/protection" "${ROOT}/gh.log"
fresh "merge_admin = on"; touch "${FX}/branch.fail"
merge "${URL}"; refused "merge_admin = on, branch protection unreadable" "HTTP 502"
fresh; echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"build"}]}}]' > "${FX}/rules"
merge "${URL}"; is "merge_admin off: the required checks are GitHub's, not read" 0 "${rc}"
# Strict (up to date required), from a ruleset or classic protection: a head behind the base is refused.
strict_rule='[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"test"}]}}]'
fresh "merge_admin = on"; echo "${strict_rule}" > "${FX}/rules"; echo '{"behind_by":2}' > "${FX}/compare"
merge "${URL}"; refused "merge_admin = on, a strict ruleset and a head behind main" "it is 2 commit(s) behind main"
check "merge_admin = on, strict: compares main with the head" grep -q -- "repos/o/r/compare/main...${H1}" "${ROOT}/gh.log"
fresh "merge_admin = on"; echo "${strict_rule}" > "${FX}/rules"; echo '{"behind_by":0}' > "${FX}/compare"; merge "${URL}"
is "merge_admin = on, a strict ruleset and a head up to date: exits 0" 0 "${rc}"
fresh "merge_admin = on"; echo '{"required_status_checks":{"strict":true,"contexts":[],"checks":[]}}' > "${FX}/branch"
echo '{"behind_by":1}' > "${FX}/compare"
merge "${URL}"; refused "merge_admin = on, strict branch protection and a head behind main" "it is 1 commit(s) behind main"
fresh "merge_admin = on"; touch "${FX}/compare.fail"; echo "${strict_rule}" > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, strict and the compare unreadable" "HTTP 502"
fresh "merge_admin = on"; echo '{"behind_by":3}' > "${FX}/compare"; merge "${URL}"
is "merge_admin = on, not strict: a head behind main merges" 0 "${rc}"
# Any rule --admin would skip besides the review: refused, naming it. Push-only rules are not.
fresh "merge_admin = on"; echo '[{"type":"pull_request","parameters":{}},{"type":"merge_queue","parameters":{}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, a ruleset's merge_queue rule" "ruleset rule merge_queue, which --admin would skip"
fresh "merge_admin = on"; echo '[{"type":"workflows","parameters":{}}]' > "${FX}/rules"
merge "${URL}"; refused "merge_admin = on, a ruleset's workflows rule" "ruleset rule workflows"
fresh "merge_admin = on"; echo '{"required_signatures":{"enabled":true},"required_linear_history":{"enabled":false}}' > "${FX}/branch"
merge "${URL}"; refused "merge_admin = on, branch protection's required signatures" "branch protection required_signatures, which --admin would skip"
check "merge_admin = on, required signatures: not linear history, which is off" bash -c "! grep -q required_linear_history '${ROOT}/out'"
fresh "merge_admin = on"; echo '{"restrictions":{"users":[],"teams":[],"apps":[]}}' > "${FX}/branch"
merge "${URL}"; refused "merge_admin = on, branch protection's push restrictions" "branch protection restrictions"
fresh "merge_admin = on"
echo '[{"type":"pull_request","parameters":{}},{"type":"deletion"},{"type":"non_fast_forward"},{"type":"creation"}]' > "${FX}/rules"
echo '{"required_pull_request_reviews":{"required_approving_review_count":1},"allow_deletions":{"enabled":false},"enforce_admins":{"enabled":false}}' > "${FX}/branch"
merge "${URL}"; is "merge_admin = on, only the review and push rules: exits 0" 0 "${rc}"
check "merge_admin = on, only the review and push rules: --admin" grep -q -- "^pr merge 7 .*--admin" "${ROOT}/gh.log"


finish merge-admin
