# The versions of the gate's tools. `make tools` installs the Go ones. ShellCheck
# and Node, whose packages the lockfile under .github/ pins, are installed by
# hand. templ is a tool directive in go.mod, so `go tool templ` is already the
# version this module builds with.
GOLANGCI_LINT_VERSION := 2.15.0
ACTIONLINT_VERSION := v1.7.12
SHELLCHECK_VERSION := 0.11.0
GOVULNCHECK_VERSION := v1.9.0
DEADCODE_VERSION := v0.52.0

COVER_PROFILE ?= /tmp/yomihon-coverage.out
COVER_SUMMARY ?= /tmp/yomihon-coverage.txt

# Root-module Go code lives in three owned trees. Listing those roots directly
# prevents an ignored frontend dependency with a stray Go package from entering
# the build graph before an exclusion can run.
#
# $(1) is any extra `go list` flags; the owned result lands in $$list.
define owned-go-list
set -eu; \
list=$$(go list $(1) ./assets ./cmd/... ./internal/...); \
[ -n "$$list" ] || { echo 'owned Go package list is empty' >&2; exit 1; }
endef

define require-go-tool
set -eu; \
path=$$(command -v $(1)) || { \
	bin=$$(GOTOOLCHAIN=local go env GOBIN); \
	if [ -z "$$bin" ]; then \
		workspace=$$(GOTOOLCHAIN=local go env GOPATH); \
		bin="$${workspace%%:*}/bin"; \
	fi; \
	echo "$(1) is required at $(3); go install places it at $$bin/$(1). Add $$bin to PATH, or run: make tools" >&2; \
	exit 1; \
}; \
info=$$(go version -m "$$path") || { echo "cannot read the build metadata of $$path; run: make tools" >&2; exit 1; }; \
built=$$(printf '%s\n' "$$info" | awk 'NR == 1 { print $$NF }'); \
printf '%s\n' "$$info" | awk '$$1 == "mod" && $$2 == "$(2)" && $$3 == "$(3)" { found = 1 } END { exit !found }' || { \
	echo "$$path was built with $$built and must be built from $(2) $(3); run: make tools" >&2; \
	exit 1; \
}; \
needed=$$(awk '$$1 == "go" { split($$2, v, "."); printf "%s.%s.%s\n", v[1], v[2], (v[3] == "" ? "0" : v[3]); exit }' go.mod); \
[ "$$(printf '%s\n%s\n' "go$$needed" "$$built" | sed -E 's/^(go[0-9]+\.[0-9]+)(beta|rc)/\1.0~\2/' | sort -V | head -n 1)" = "go$$needed" ] || { \
	echo "$$path was built with $$built and cannot read go$$needed source. The pinned version is right; the toolchain that built it is not, which is why the failure reads as a broken tool rather than a stale install. Run: make tools" >&2; \
	exit 1; \
}
endef

.PHONY: build build-check run gen test test-real-vault coverage-report lint fmt fmt-check templ-fmt-check templ-gen-check vuln tools workflow-check mod-check deadcode-check tracked-paths-check check-fixtures frontend-deps frontend-check stylelint-check screenshots e2e-http-check fuzz-smoke browser-check verify verify-ci clean

build: gen
	go build -o bin/yomihon ./cmd/yomihon

build-check:
	go build ./assets ./cmd/... ./internal/...

# Serve a fresh private example copy, so marks made while reading it stay out of
# the checkout.
# Edits to examples/vault reach this copy only after restarting make run.
run: gen
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-example.XXXXXX"); \
	server=; \
	cleanup() { rm -rf "$$tmp"; }; \
	stop() { \
		if [ -n "$$server" ]; then \
			kill "-$$1" "$$server" 2>/dev/null || :; \
			wait "$$server" || :; \
		fi; \
		exit "$$2"; \
	}; \
	trap cleanup 0; \
	trap 'stop HUP 129' HUP; \
	trap 'stop INT 130' INT; \
	trap 'stop TERM 143' TERM; \
	cp -R examples/vault "$$tmp/vault"; \
	go build -o "$$tmp/yomihon" ./cmd/yomihon; \
	"$$tmp/yomihon" serve "$$tmp/vault" & \
	server=$$!; \
	if wait "$$server"; then status=0; else status=$$?; fi; \
	server=; \
	exit "$$status"

# internal/archlock reads the source and runs none of it. The type checker it
# reads with races with itself, so that one package runs without the detector.
test:
	@$(call owned-go-list); go test -race -count=1 -shuffle=on $$(printf '%s\n' "$$list" | grep -v '/internal/archlock$$'); \
	go test -count=1 ./internal/archlock

test-real-vault:
	@test -n "$${YOMIHON_ROOT:-}" || { echo 'YOMIHON_ROOT is required for test-real-vault' >&2; exit 2; }
	@$(call owned-go-list,-tags=realvault); go test -race -count=1 -tags=realvault $$list

coverage-report:
	@$(call owned-go-list); \
	coverpkg=$$(printf '%s\n' "$$list" | paste -sd, -); \
	testlog=$$(mktemp "$${TMPDIR:-/tmp}/yomihon-coverage-test.XXXXXX"); \
	trap 'rm -f "$$testlog"' EXIT HUP INT TERM; \
	if ! go test -count=1 -covermode=atomic -coverpkg="$$coverpkg" -coverprofile="$(COVER_PROFILE)" $$list >"$$testlog" 2>&1; then \
		cat "$$testlog"; \
		exit 1; \
	fi; \
	go tool cover -func="$(COVER_PROFILE)" >"$(COVER_SUMMARY)"; \
	tail -n 1 "$(COVER_SUMMARY)"

lint:
	@version=$$(golangci-lint version); case "$$version" in *"version $(GOLANGCI_LINT_VERSION) "*) ;; *) echo 'golangci-lint $(GOLANGCI_LINT_VERSION) is required' >&2; exit 1;; esac
	golangci-lint config verify
	golangci-lint run ./assets ./cmd/... ./internal/...

fmt:
	@version=$$(golangci-lint version); case "$$version" in *"version $(GOLANGCI_LINT_VERSION) "*) ;; *) echo 'golangci-lint $(GOLANGCI_LINT_VERSION) is required' >&2; exit 1;; esac
	go tool templ fmt internal/ui
	go tool templ generate -path internal/ui
	golangci-lint fmt ./assets ./cmd ./internal

fmt-check: templ-fmt-check templ-gen-check
	@version=$$(golangci-lint version); case "$$version" in *"version $(GOLANGCI_LINT_VERSION) "*) ;; *) echo 'golangci-lint $(GOLANGCI_LINT_VERSION) is required' >&2; exit 1;; esac
	golangci-lint fmt --diff ./assets ./cmd ./internal

# templ's -fail mode formats in place before it returns 1, which makes it a
# poor verification primitive in a dirty checkout. Compare each formatter
# projection through a temporary file so this target is strictly read-only.
templ-fmt-check:
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-templ-fmt.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	find internal/ui -type f -name '*.templ' -print | LC_ALL=C sort > "$$tmp/files"; \
	[ -s "$$tmp/files" ] || { echo 'templ source list is empty' >&2; exit 1; }; \
	while IFS= read -r file; do \
		go tool templ fmt -stdout "$$file" > "$$tmp/formatted"; \
		if ! cmp -s "$$file" "$$tmp/formatted"; then \
			diff -u "$$file" "$$tmp/formatted"; \
			exit 1; \
		fi; \
	done < "$$tmp/files"

# Generated templ Go is committed source for downstream Go tools. Keep this
# check read-only so verify cannot repair a stale projection before reviewing
# it, and bind generation to the only directory this repository owns.
templ-gen-check:
	go tool templ generate -check -path internal/ui

vuln:
	@$(call require-go-tool,govulncheck,golang.org/x/vuln,$(GOVULNCHECK_VERSION))
	@$(call owned-go-list); govulncheck $$list

# Versioned go install can choose the tool's minimum Go instead of this module's.
# Override that choice only for an older local Go; an equal or newer local Go
# keeps its selection and can install from its cache without a forced download.
tools:
	@set -eu; \
	needed=$$(awk '$$1 == "go" { split($$2, v, "."); printf "%s.%s.%s\n", v[1], v[2], (v[3] == "" ? "0" : v[3]); exit }' go.mod); \
	local=$$(GOTOOLCHAIN=local go env GOVERSION); \
	if [ "$$(printf '%s\n%s\n' "go$$needed" "$$local" | sed -E 's/^(go[0-9]+\.[0-9]+)(beta|rc)/\1.0~\2/' | sort -V | head -n 1)" != "go$$needed" ]; then \
		export GOTOOLCHAIN="go$$needed"; \
	fi; \
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION); \
	go install github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION); \
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION); \
	go install golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION)

workflow-check:
	@$(call require-go-tool,actionlint,github.com/rhysd/actionlint,$(ACTIONLINT_VERSION))
	@shellcheck --version | awk '$$1 == "version:" && $$2 == "$(SHELLCHECK_VERSION)" { found = 1 } END { exit !found }' || { \
		echo 'ShellCheck $(SHELLCHECK_VERSION) is required' >&2; \
		exit 1; \
	}
	actionlint -pyflakes=
	shellcheck .github/e2e/*.sh tools/*.sh

# A credential, a private key or a generated database must never be tracked.
tracked-paths-check:
	sh tools/check-tracked-paths.sh

# The findings `yomihon check` reports on the two fixture vaults, so that a
# change to either contract, or to the check, is seen.
check-fixtures:
	sh tools/check-fixtures.sh

gen:
	go tool templ generate -path internal/ui

mod-check:
	go mod tidy -diff
	go mod verify

# The frontend tools are pinned in .github/package-lock.json.
frontend-deps:
	npm ci --prefix .github --ignore-scripts --no-audit --fund=false

frontend-check: frontend-deps
	npm exec --prefix .github -- biome lint --error-on-warnings assets/js/*.js .github/e2e/*.mjs .github/e2e/support/*.mjs .github/*.mjs
	@$(MAKE) --no-print-directory stylelint-check

# Retakes the README's pictures from the example vault, one in each interface
# language over a note written in that language.
screenshots:
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-shot.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	go build -o "$$tmp/yomihon" ./cmd/yomihon; \
	YOMIHON_FIXTURE=examples/vault bash .github/e2e/serve.sh "$$tmp/yomihon" 0 -- sh -c '\
	  LANG_CHOICE=en PAGE_PATH="/notes/Lessons/L02%20Add%20a%20rules%20file.md" \
	    OUT=.github/media/reading-en.png node .github/screenshot.mjs && \
	  LANG_CHOICE=zh-Hant PAGE_PATH="/notes/Lessons/japanese/J01%20找到書的位置.md" \
	    OUT=.github/media/reading-zh-TW.png node .github/screenshot.mjs'

e2e-http-check:
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-e2e-http.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	go build -o "$$tmp/yomihon" ./cmd/yomihon; \
	bash .github/e2e/serve.sh "$$tmp/yomihon" 0 -- bash .github/e2e/smoke.sh

# Each target gets a fixed number of runs and one worker: under a wall-clock
# budget Go can fail a healthy target on a busy host at the deadline.
fuzz-smoke:
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-fuzz.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	fuzz_cache="$$tmp/go-cache"; \
	mkdir -p "$$fuzz_cache"; \
	manifest="$$tmp/targets"; \
	$(call owned-go-list); \
	for pkg in $$list; do \
		go test "$$pkg" -run='^$$' -list='^Fuzz' | awk -v pkg="$$pkg" '/^Fuzz/ { print pkg "\t" $$1 }' >> "$$manifest"; \
	done; \
	[ -s "$$manifest" ] || { echo 'the owned module names no fuzz targets' >&2; exit 1; }; \
	cat "$$manifest"; \
	while IFS="$$(printf '\t')" read -r pkg target; do \
		out=$$(GOCACHE="$$fuzz_cache" go test "$$pkg" -run='^$$' -fuzz="^$${target}$$" -fuzztime=10000x -parallel=1 2>&1) || { printf '%s\n' "$$out"; exit 1; }; \
		printf '%s\n' "$$out"; \
		case "$$out" in *'no fuzz tests to fuzz'*) echo "$$pkg $$target explored no inputs" >&2; exit 1;; esac; \
	done < "$$manifest"

# 0 lets the system choose a free loopback port for each run, so two worktrees
# can run browser-check at once.
BROWSER_CHECK_PORT ?= 0

browser-check: frontend-deps
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-browser.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	go build -o "$$tmp/yomihon" ./cmd/yomihon; \
	bash .github/e2e/serve.sh "$$tmp/yomihon" $(BROWSER_CHECK_PORT) -- bash .github/e2e/probes.sh

# Every stylesheet but reset.css, the vendored reset, which is kept as upstream
# wrote it.
stylelint-check:
	@set -eu; \
	tmp=$$(mktemp -d "$${TMPDIR:-/tmp}/yomihon-stylelint.XXXXXX"); \
	trap 'rm -rf "$$tmp"' 0 HUP INT TERM; \
	find assets/css -type f -name '*.css' ! -path 'assets/css/reset.css' -print > "$$tmp/unsorted"; \
	LC_ALL=C sort "$$tmp/unsorted" > "$$tmp/files"; \
	[ -s "$$tmp/files" ] || { echo 'stylesheet source list is empty' >&2; exit 1; }; \
	set --; \
	while IFS= read -r file; do set -- "$$@" "$$file"; done < "$$tmp/files"; \
	npm exec --prefix .github -- stylelint --config .stylelintrc.json --config-basedir .github "$$@"

# deadcode-check reports functions nothing reaches, counting every test as a
# caller, so a function only tests reach is not reported here and is dead all
# the same.
deadcode-check:
	@$(call require-go-tool,deadcode,golang.org/x/tools,$(DEADCODE_VERSION))
	@set -eu; \
	$(call owned-go-list); \
	found=$$(deadcode -test $$list); \
	[ -z "$$found" ] || { printf '%s\n' "$$found" >&2; echo 'nothing reaches the functions above; delete them or say in the code why they stay' >&2; exit 1; }

# What CI runs in one job; the stages after it in verify have jobs of their own.
CORE_STAGES := mod-check fmt-check lint test deadcode-check workflow-check tracked-paths-check check-fixtures

verify-ci: $(CORE_STAGES)

# vuln is last because an advisory published overnight fails it, and make stops
# at the first failure.
verify: $(CORE_STAGES) frontend-check e2e-http-check fuzz-smoke browser-check vuln
.NOTPARALLEL: verify verify-ci

clean:
	rm -rf bin tmp
