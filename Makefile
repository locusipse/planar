.DEFAULT_GOAL := help

.PHONY: help ledger-test plugin-test install uninstall install-codex uninstall-codex install-claude uninstall-claude

# Capture the command-line and environment value without evaluating Make syntax.
override HOST := $(value HOST)
PLANAR_REPO_ROOT := $(CURDIR)
export PLANAR_REPO_ROOT HOST

help:
	@printf '%s\n' 'Planar developer commands:' '  zig-lint / sql-lint / sqlx-test  Check first-party Zig, SQL and migration interoperability' '  check-zig-latest  Compare compiler pin with upstream stable (online)' '  native / native-test  Build and verify the standalone Zig ledger' '  go-build / go-test  Build and verify the Go program' '  go-matrix     Cross-compile the Go program for darwin and linux, arm64 and amd64' '  ledger-test   Test the standalone work ledger and its Git integration' '  plugin-test   Build the native CLI and run the planar plugin'"'"'s model-free tests' '  install / uninstall HOST=codex|claude  Install/remove the planar plugin in one host' '  install-codex / uninstall-codex  Install/remove the local plugin in Codex' '  install-claude / uninstall-claude Install/remove the local plugin in Claude Code'

ledger-test:
	python3 -m unittest discover -s ledger

# The planar plugin's model-free tests.
plugin-test: native
	PLANAR_BIN="$(CURDIR)/$(NATIVE_OUT)/planar" python3 -m unittest discover -s evals/ledger -t .

install uninstall:
	@case "$$HOST" in codex|claude) $(MAKE) "$@-$$HOST" ;; *) printf '%s\n' 'HOST must be codex or claude' >&2; exit 2 ;; esac

install-codex:
	codex plugin marketplace add "$$PLANAR_REPO_ROOT"
	codex plugin add planar@planar
uninstall-codex:
	codex plugin remove planar@planar
install-claude:
	claude plugin marketplace add "$$PLANAR_REPO_ROOT"
	claude plugin install planar@planar
uninstall-claude:
	claude plugin uninstall planar@planar --keep-data

# Native ledger. Set TARGET to a Zig target triple for a cross build.
ZIG ?= zig
ZLINT ?= zlint
SQLFLUFF ?= sqlfluff
ZIG_VERSION := $(shell cat .zig-version)
TARGET ?= native
NATIVE_OUT = zig-out/$(TARGET)
# build.zig builds the executable from the inputs generated below; etcli comes
# from the extern/etcli-zig submodule (git submodule update --init).
ZIG_BUILD = $(ZIG) build -Dtarget=$(TARGET) -Doptimize=ReleaseSafe -Dgenerated=$(NATIVE_OUT)
.PHONY: native native-test check-zig
check-zig:
	@test "$$($(ZIG) version)" = "$(ZIG_VERSION)" || { echo 'Planar requires Zig $(ZIG_VERSION)' >&2; exit 1; }
native: check-zig $(NATIVE_OUT)/planar
$(NATIVE_OUT)/sqlite3.c: native/vendor/sqlite3.c.gz
	@mkdir -p $(@D)
	gzip -dc $< > $@.tmp && mv $@.tmp $@
$(NATIVE_OUT)/migration_catalog.zig: ledger/migrations.py ledger/sqlx.sql ledger/fixtures/workspace_v1.sql migrations/ $(wildcard migrations/*.sql migrations/legacy/*.sql)
	@mkdir -p $(@D)
	python3 ledger/migrations.py > $@.tmp && mv $@.tmp $@
# Zig's own cache decides what to rebuild, so this always runs zig build.
.PHONY: $(NATIVE_OUT)/planar
$(NATIVE_OUT)/planar: $(NATIVE_OUT)/migration_catalog.zig $(NATIVE_OUT)/sqlite3.c | check-zig
	$(ZIG_BUILD) --prefix $(NATIVE_OUT) --prefix-exe-dir .
.PHONY: zig-lint sql-lint check-zig-latest
zig-lint: check-zig
	$(ZIG) fmt --check native build.zig build.zig.zon
	$(ZLINT) --deny-warnings native
# Each lint runs inside its directory, beside its .sqlfluff: SQLFluff takes the templater only from the current
# directory's config.
sql-lint:
	cd migrations && $(SQLFLUFF) lint .
	cd ledger && $(SQLFLUFF) lint sqlx.sql
	cd native && $(SQLFLUFF) lint export.sql packet.sql facts.sql record_commits.sql
	cd native && cat rows.sql orient.sql | $(SQLFLUFF) lint --stdin-filename orientation.sql -
check-zig-latest: check-zig
	python3 native/check_zig_release.py
native-test: native zig-lint sql-lint
	$(ZIG_BUILD) test
	python3 native/test_cli.py $(NATIVE_OUT)/planar

.PHONY: sqlx-test
sqlx-test: native
	sh native/test_sqlx.sh $(NATIVE_OUT)/planar

# The Go program. Output goes to go-out/, which Git ignores.
GO ?= go
GO_BUILD = CGO_ENABLED=0 $(GO) build -trimpath
GO_PLATFORMS = darwin-arm64 darwin-amd64 linux-arm64 linux-amd64
.PHONY: go-build go-test go-matrix
go-build:
	$(GO_BUILD) -o go-out/planar ./cmd/planar
go-test: go-build
	@unformatted=$$(gofmt -l cmd internal migrations) && test -z "$$unformatted" || { echo "gofmt: $$unformatted" >&2; exit 1; }
	CGO_ENABLED=0 $(GO) vet ./...
	CGO_ENABLED=0 $(GO) test ./...
	python3 native/test_cli.py go-out/planar
go-matrix: $(GO_PLATFORMS:%=go-matrix-%)
# The stem is <os>-<arch>.
go-matrix-%:
	GOOS=$(word 1,$(subst -, ,$*)) GOARCH=$(word 2,$(subst -, ,$*)) $(GO_BUILD) -o go-out/$*/planar ./cmd/planar
