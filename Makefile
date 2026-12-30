.PHONY: hooks test check

# Install the gitleaks pre-commit hook into .git/hooks.
hooks:
	cp scripts/pre-commit .git/hooks/pre-commit
	chmod +x .git/hooks/pre-commit
	@echo "Installed .git/hooks/pre-commit"

# Run every package's Go tests, as CI's test and go-checks do between them. It takes many minutes, so it is
# for a person: an agent runs go test over the packages it changed. TESTS= named bash tests, and none is left.
test:
ifneq ($(TESTS),)
	@echo "make test takes no TESTS: run go test ./<package> -run <Test>" >&2; exit 2
else
	go test -timeout 30m ./...
endif

# Fail when gofmt would change a .go file, naming each, then run go vet. CI's go-checks runs both, and the
# test of the shell in bin/ and hooks/ (internal/layers/starter_text_test.go).
check:
	@files="$$(gofmt -l .)" || exit 1; [ -z "$$files" ] || { echo "gofmt -w these files:"; echo "$$files"; exit 1; }
	@go vet ./...
