.DEFAULT_GOAL := help

.PHONY: help build test sqlx-test sql-lint plugin-test dist install uninstall install-codex uninstall-codex install-claude uninstall-claude

# Capture the command-line and environment value without evaluating Make syntax.
override HOST := $(value HOST)
PLANAR_REPO_ROOT := $(CURDIR)
export PLANAR_REPO_ROOT HOST

# The program needs only Go, no C compiler. Git ignores go-out/ and dist/.
GO ?= go
GO_BUILD = CGO_ENABLED=0 $(GO) build -trimpath
SQLFLUFF ?= sqlfluff
DIST_FILES = planar-aarch64-macos planar-x86_64-macos planar-aarch64-linux-musl planar-x86_64-linux-musl

help:
	@printf '%s\n' 'Planar developer commands:' \
	  '  build         Build go-out/planar' \
	  '  test          Build, then run gofmt, go vet, the Go tests and the command-line tests' \
	  '  sqlx-test     Apply and revert the migrations with sqlx and planar' \
	  '  sql-lint      Lint the SQL with SQLFluff' \
	  '  plugin-test   Build, then run the planar plugin'"'"'s model-free tests' \
	  '  dist          Build the release files for macOS and Linux, arm64 and x86-64, into dist/' \
	  '  install / uninstall HOST=codex|claude  Install/remove the planar plugin in one host' \
	  '  install-codex / uninstall-codex        Install/remove the local plugin in Codex' \
	  '  install-claude / uninstall-claude      Install/remove the local plugin in Claude Code'

build:
	$(GO_BUILD) -o go-out/planar ./cmd/planar

test: build
	@unformatted=$$(gofmt -l cmd internal migrations) && test -z "$$unformatted" || { echo "gofmt: $$unformatted" >&2; exit 1; }
	CGO_ENABLED=0 $(GO) vet ./...
	CGO_ENABLED=0 $(GO) test ./...
	PLANAR_BIN="$(CURDIR)/go-out/planar" python3 -m unittest discover -s tests/cli

sqlx-test: build
	sh tests/sqlx.sh go-out/planar

# Each lint runs inside its directory, beside its .sqlfluff: SQLFluff takes the
# templater only from the current directory's config. rows.sql and orient.sql
# are one statement. workspace_v1.sql is a historical schema and stays as it was.
sql-lint:
	cd migrations && $(SQLFLUFF) lint .
	cd internal/store/sql && $(SQLFLUFF) lint sqlx.sql export.sql packet.sql facts.sql record_commits.sql
	cd internal/store/sql && cat rows.sql orient.sql | $(SQLFLUFF) lint --stdin-filename orientation.sql -

# The planar plugin's model-free tests.
plugin-test: build
	PLANAR_BIN="$(CURDIR)/go-out/planar" python3 -m unittest discover -s evals/ledger -t .

# The release files and their checksums. The Linux files are statically linked.
dist:
	GOOS=darwin GOARCH=arm64 $(GO_BUILD) -o dist/planar-aarch64-macos ./cmd/planar
	GOOS=darwin GOARCH=amd64 $(GO_BUILD) -o dist/planar-x86_64-macos ./cmd/planar
	GOOS=linux GOARCH=arm64 $(GO_BUILD) -o dist/planar-aarch64-linux-musl ./cmd/planar
	GOOS=linux GOARCH=amd64 $(GO_BUILD) -o dist/planar-x86_64-linux-musl ./cmd/planar
	cd dist && shasum -a 256 $(DIST_FILES) > SHA256SUMS
	sh scripts/notices.sh dist/THIRD-PARTY-NOTICES.txt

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
