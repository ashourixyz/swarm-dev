#!/usr/bin/env bash
# epic_codex_test.sh — every codex run goes through codex-review, and every log-finding line and
# --declined the docs and finding_rule give names its reviewer and reason. Reads the source and the docs,
# and finding_rule's text from a review agent's brief (swarm.sh _review-brief), never its body in bin/.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
fails=0

# A project with story s1, whose review agent's brief carries finding_rule's text, one line of spaces.
p="${iso}/proj"; mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"; : > "${p}/.claude/swarm/config"
git -c init.defaultBranch=main init -q "${p}"
printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]" --- "" "# s1" "" "**Done when:**" "- it holds" > "${p}/docs/stories/s1.md"
RB="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY -u SWARM_PR -u SWARM_AGENT bash "${SWARM}" _review-brief s1 \
  https://github.com/o/r/pull/7 main "${p}/.swarm/reviews/s1.md" 0123456789abcdef0123456789abcdef01234567 1 2>&1 | tr -s '[:space:]' ' ')"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

# --- Every codex run goes through codex-review, which the binary runs (cmd/swarm/codex_review.go, where
# internal/layers' codex-exec check holds the Go): no file in bin/ runs codex exec review, and no command
# tells anyone to.
REPO="$(dirname "${SWARM}")/.."
check "nothing in bin/ runs codex exec review, and no command tells anyone to" "0|" \
  "$(grep -rl 'codex exec review' "${REPO}/bin" | wc -l | tr -d ' ')|$(grep -l 'codex exec review' "${REPO}"/commands/*.md || true)"
# notreviewed <file>... — how many of the files' log-finding lines lack --reviewer, or none when they have none.
notreviewed() { if ! grep -q 'log-finding' "$@"; then echo none; else grep -h 'log-finding' "$@" | grep -vc -- '--reviewer' || true; fi; }
check "every log-finding line of method.md names --reviewer" "none" "$(notreviewed "${REPO}/docs/method.md")"
check "every log-finding line of docs/reference*.md names --reviewer" "0" "$(notreviewed "${REPO}"/docs/reference*.md)"
# bare_declined — each --declined in the review agent's brief (finding_rule's text) or the outer-loop section (from its heading to
# the next ## or the end of whichever docs/reference*.md holds it) that is not followed by a reason
# (out-of-scope, nit, wrong, deferred or the <reason> placeholder), or none.
bare_declined() {
  { echo "${RB}"
    awk 'FNR == 1 { on = 0 } /^## / { on = ($0 == "## The outer loop") } on' "${REPO}"/docs/reference*.md; } \
    | grep -oE -- '--declined( +[^ `]+)?' | grep -vE -- '--declined +(out-of-scope|nit|wrong|deferred|<reason>)$' || echo none
}
check "every --declined in the review brief and the outer-loop paragraph is followed by a reason" "none" "$(bare_declined)"
check "the review brief's finding rule names out-of-scope, nit, wrong, deferred and --reviewer escaped" "yes|yes|yes|yes|yes" \
  "$(for w in '<reason> is out-of-scope when' 'nit when it is real' 'wrong when it is mistaken' 'deferred when the round cap held' '--reviewer escaped'; do has "${w}" "${RB}"; done | paste -sd'|' -)"
check "the review brief logs a deferred finding proved real as escaped, its line copied exactly from the deferred row" "yes|yes" \
  "$(for w in 'A finding declined as deferred that a later round or a fix finds real' "copied exactly from the deferred row's text"; do has "${w}" "${RB}"; done | paste -sd'|' -)"
check "the reviewer mapping is written once in the review brief" "1" "$(grep -oF "<who> is the reviewer that first raised it, whoever passed it on" <<< "${RB}" | wc -l | tr -d ' ')"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
