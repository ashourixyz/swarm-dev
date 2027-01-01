---
kind: chore
status: blocked
epic: store-driver
depends_on: [sqlite-adapter]
needs: "sqlite-adapter (go.mod's require block, and internal/layers/modules.txt)"
touches: [".github/dependabot.yml:gomod", ".github/dependabot.yml:the comment on the actions", ".github/workflows/go.yml:STATICCHECK_VERSION", "internal/layers/driver_bump_test.go", "docs/reference-building.md:the driver's bumps"]
estimate_lines: 75
easy: true
---

# Dependabot bumps the driver with its libc once a month, and the docs say so

Needs from sqlite-adapter: go.mod's require block, which Dependabot reads, and internal/layers/modules.txt, which the docs name.
.github/dependabot.yml gains a gomod entry, monthly, with one group for modernc.org/*. Monthly because each merged bump names a patch release, which restarts every agent, and the driver is released far more often than that.
The comments that say Dependabot covers only the actions change: dependabot.yml's own, and the one above STATICCHECK_VERSION in go.yml.
docs/reference-building.md gains a short section. Dependabot opens the PR each month. It is reviewed and merged as an actions bump is, and ships as a patch (link docs/reference-merging.md's rule). A bump that links a new module fails TestLinkedModules until the user agrees to that module.
The same section says CI does not cache the modules: each job that builds downloads about 45 MB, go.sum checks it, and an outage of Go's module proxy turns required checks red until a rerun. TestGateSteps and release.yml both want `cache: false`.

**Done when:**

1. A test fails when go.mod's libc is not the version that sqlite's own go.mod names, shown on a changed copy. The PR quotes the gomod entry of .github/dependabot.yml, whose one group holds modernc.org/*.
2. docs/reference-building.md says who bumps the driver, how often, that the two move in one PR and that CI caches no module. `grep -n 'only github-actions\|only dependencies here' .github -r` prints nothing.
