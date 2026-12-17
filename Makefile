GO              ?= go
LINTER          ?= golangci-lint
ALIGNER         ?= betteralign
RUMDL           ?= rumdl
VULNCHECK       ?= govulncheck
VULNCHECK_SOFT  ?= 0
BENCHSTAT       ?= benchstat
BENCH_COUNT     ?= 6
BENCH_REF       ?= bench_baseline.txt
FUZZ_TIME       ?= 20s

BINARY           ?= schemadoc
CMD_PKG          ?= ./cmd/schemadoc
OUTPUT_DIR       ?= build
CGO_ENABLED      ?= 0
GOFLAGS          ?= -buildvcs=auto -trimpath
LDFLAGS          ?= -s -w
GOWORK           ?= off

MODULE_PATH      ?= $(shell GOWORK=off $(GO) list -m -f '{{.Path}}')
RELEASE_MATRIX   ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
NATIVE_GOOS      := $(shell GOWORK=$(GOWORK) $(GO) env GOOS)
NATIVE_GOARCH    := $(shell GOWORK=$(GOWORK) $(GO) env GOARCH)
NATIVE_EXTENSION := $(if $(filter $(NATIVE_GOOS),windows),.exe,)
VERSION          := $(shell git describe --tags --dirty 2>/dev/null || echo v0.0.0)
COMMIT           := $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
DATE             := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
URL              ?= https://$(MODULE_PATH)
LDFLAGS_X        := -X 'main.Version=$(VERSION)' -X 'main.Commit=$(COMMIT)' -X 'main._buildTime=$(DATE)' -X 'main.URL=$(URL)'
CLI_DOCS         ?= $(CMD_PKG)/doc

RACE ?= 0
ifeq ($(RACE),1)
	EXTRA_BUILD_FLAGS := -race
endif

.NOTPARALLEL:

.PHONY: clean build release

clean:
	rm -rf $(OUTPUT_DIR)

build: clean
	@mkdir -p $(OUTPUT_DIR)
	@echo ">> building native: $(BINARY)$(NATIVE_EXTENSION)"
	GOOS=$(NATIVE_GOOS) GOARCH=$(NATIVE_GOARCH) \
	GOWORK=$(GOWORK) CGO_ENABLED=$(CGO_ENABLED) \
	$(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS) $(LDFLAGS_X)" $(EXTRA_BUILD_FLAGS) \
	-o $(OUTPUT_DIR)/$(BINARY)$(NATIVE_EXTENSION) $(CMD_PKG)

release: clean
	@mkdir -p $(OUTPUT_DIR)
	@for target in $(RELEASE_MATRIX); do \
		goos=$${target%%/*}; \
		goarch=$${target##*/}; \
		ext=$$( [ $$goos = "windows" ] && echo ".exe" || echo "" ); \
		out="$(OUTPUT_DIR)/$(BINARY)-$${goos}-$${goarch}$$ext"; \
		echo ">> building $$out"; \
		GOOS=$$goos GOARCH=$$goarch \
		GOWORK=$(GOWORK) CGO_ENABLED=$(CGO_ENABLED) \
		$(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS) $(LDFLAGS_X)" \
		-o $$out $(CMD_PKG); \
	done

.PHONY: check-fast check ci ci-debian

check-fast: docs-generate markdown-lint verify tidy vet align-fix lint-fix test
check: check-fast test-386 test-race test-compat vulncheck fuzz release-notes
ci: download tools-ci docs-check verify tidy-check vulncheck vet align lint test-all

ci-debian:
	MSYS_NO_PATHCONV=1 docker run --rm -v "$(CURDIR):/ci" -w /ci docker.io/golang:1-trixie \
		sh -c 'make ci'

.PHONY: test-all test test-386 test-race test-compat

test-all: test test-386 test-race test-compat

test:
	$(GO) test ./...

test-386:
	GOARCH=386 $(GO) test -count=1 ./...

test-race:
	$(GO) test -race ./...

test-compat:
	@set -e; for target in $(RELEASE_MATRIX); do \
		echo ">> checking $$target"; \
		GOOS=$${target%%/*} GOARCH=$${target##*/} \
		GOWORK=$(GOWORK) CGO_ENABLED=$(CGO_ENABLED) \
		$(GO) build $(GOFLAGS) ./...; \
	done

.PHONY: fuzz
fuzz:
	$(GO) test -run='^$$' -fuzz='^FuzzFormatDescriptionMarkdown$$' -fuzztime=$(FUZZ_TIME) .
	$(GO) test -run='^$$' -fuzz='^FuzzLocalSchemaResolver$$' -fuzztime=$(FUZZ_TIME) .

.PHONY: bench bench-fast bench-reset

bench:
	@tmp=$$(mktemp); \
	$(GO) test ./... -run=^$$ -bench 'Benchmark' -benchmem -count=$(BENCH_COUNT) | tee "$$tmp"; \
	if [ -f "$(BENCH_REF)" ]; then \
		$(BENCHSTAT) "$(BENCH_REF)" "$$tmp"; \
	else \
		cp "$$tmp" "$(BENCH_REF)" && echo "Baseline saved to $(BENCH_REF)"; \
	fi; \
	rm -f "$$tmp"

bench-fast:
	$(GO) test ./... -run=^$$ -bench 'Benchmark' -benchmem

bench-reset:
	rm -f "$(BENCH_REF)"

.PHONY: download verify vet tidy tidy-check fmt fmt-check vulncheck lint lint-fix lint-names align align-fix

download:
	$(GO) mod download

verify:
	$(GO) mod verify

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

tidy-check:
	$(GO) mod tidy -diff

fmt:
	$(LINTER) fmt ./...

fmt-check:
	$(LINTER) fmt --diff ./...

vulncheck:
	$(VULNCHECK) ./... $(if $(filter 1,$(VULNCHECK_SOFT)),|| test $$? -eq 3)

lint: lint-names
	$(LINTER) run ./...

lint-fix: fmt lint-names
	$(LINTER) run --fix --disable=goheader ./...
	@git grep --untracked --exclude-standard -nE '^//.*(\^20\[|\^\()' -- '*.go'; test $$? -eq 1
	$(LINTER) run --enable-only=goheader ./...

lint-names:
	@if out=$$(git grep -nP '^(?!.*//\s*nolint:fname\b)\s*func\s+\w{65,}\(' -- '*.go'); then \
		printf '%s\n' 'Function names exceed 64 characters. Shorten them:' "$$out"; \
		exit 1; \
	else test $$? -eq 1; fi

align:
	$(ALIGNER) ./...

align-fix:
	$(ALIGNER) -apply ./... || { test $$? -eq 3 && $(ALIGNER) ./...; }

.PHONY: tools tools-ci tool-golangci-lint tool-betteralign tool-benchstat

tools: tools-ci tool-benchstat
tools-ci: tool-golangci-lint tool-govulncheck tool-betteralign

tool-golangci-lint:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

tool-betteralign:
	$(GO) install github.com/dkorunic/betteralign/cmd/betteralign@latest

tool-govulncheck:
	$(GO) install golang.org/x/vuln/cmd/govulncheck@latest

tool-benchstat:
	$(GO) install golang.org/x/perf/cmd/benchstat@latest

.PHONY: docs-generate docs-check docs-schema docs-cli

docs-generate: docs-schema docs-cli

docs-check:
	GOWORK=$(GOWORK) $(GO) run $(GOFLAGS) -ldflags="$(LDFLAGS)" ./cmd/$(BINARY) \
		build --check $(SCHEMADOC_CONFIG)
	@git diff --stat --exit-code -- $(CLI_DOCS) || ( \
	 echo "$(CLI_DOCS) are out of date; run 'make docs-schema docs-cli' and commit changes"; \
	 exit 1; \
	)

docs-schema:
		GOWORK=$(GOWORK) $(GO) run $(GOFLAGS) -ldflags="$(LDFLAGS)" ./cmd/$(BINARY) \
			build $(SCHEMADOC_CONFIG)
	GOWORK=$(GOWORK) $(GO) run $(GOFLAGS) -ldflags="$(LDFLAGS)" ./cmd/$(BINARY) \
		config --editor-schema "$(CLI_DOCS)/config.editor.schema.json"

docs-cli:
	GOWORK=$(GOWORK) $(GO) run $(GOFLAGS) -ldflags="$(LDFLAGS)" ./cmd/$(BINARY) \
		docs md --program-name "$(BINARY)" --style posix --shell=bash --template=table \
		--toc --toc-nested --dash-lists --trim-descriptions "$(CLI_DOCS)/CLI.md"

.PHONY: markdown-lint markdown-fix

define run-rumdl
	@if command -v $(RUMDL) >/dev/null 2>&1; then \
		$(RUMDL) $(1); \
	else \
		echo "WARN: $(RUMDL) not found; skipping markdown lint."; \
		echo 'WARN: Install it https://github.com/rvben/rumdl'; \
	fi
endef

markdown-lint:
	$(call run-rumdl,check --exclude '**/testdata/**')

markdown-fix:
	$(call run-rumdl,check --fix --exclude '**/testdata/**')

.PHONY: release-notes

release-notes:
	@awk '\
	/^<!--/,/^-->/ { next } \
	/^## \[[0-9]+\.[0-9]+\.[0-9]+\]/ { if (found) exit; found=1; next } \
	found { \
		if (/^## \[/) { exit } \
		if (/^$$/) { flush(); print; next } \
		if (/^\* / || /^- /) { flush(); buf=$$0; next } \
		if (/^###/ || /^\[/) { flush(); print; next } \
		sub(/^[ \t]+/, ""); sub(/[ \t]+$$/, ""); \
		if (buf != "") { buf = buf " " $$0 } else { buf = $$0 } \
		next \
	} \
	function flush() { if (buf != "") { print buf; buf = "" } } \
	END { flush() } \
	' CHANGELOG.md
