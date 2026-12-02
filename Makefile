GO ?= go

# The packages of the port. The module sits at the root of the workspace, which
# also holds the client, the artifacts and the scratch directories; `./...`
# would walk into them.
PORT_PACKAGES ?= ./cmd/... ./internal/... ./tools/...

# The upstream commit the port returns to. The client keeps the packages and
# the locales of this commit, and scripts/check-upstream.sh holds the
# remaining divergence to a budget that only shrinks. The lineage of the
# commit is on the legacy/frontend branch.
UPSTREAM_COMMIT ?= 8802b29c1336a29c39dfcdd98a1045b9bdef36e

FIRST_GOPATH := $(firstword $(subst :, ,$(shell $(GO) env GOPATH)))
GOLANGCI_LINT ?= $(FIRST_GOPATH)/bin/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.14.0

# sqlc is the compiler of the queries of the port. The version is written
# down because a generator that changes under the gate turns "the generator
# changed" into "the tree is broken", and the gate has to name the one
# version it means.
SQLC_VERSION ?= v1.31.1
SQLC ?= $(FIRST_GOPATH)/bin/sqlc

.PHONY: all build vet lint test test-db run clean sqlc sqlc-config sqlc-diff generate

all: build

build:
	$(GO) build $(PORT_PACKAGES)

vet:
	$(GO) vet $(PORT_PACKAGES)

# The tests of the tree. They are few, and they are the ones that hold the
# shape of the tree to the shape of its sources: the table of the parameters
# describes every endpoint of the instance, and every endpoint of the instance
# is described by it.
test:
	$(GO) test $(PORT_PACKAGES)

# The tests that need a database. They carry the build tag `dbtest`, so they
# are out of `make test` and out of the gate, which runs on a machine that
# holds no database.
#
# MIUNO_TEST_DATABASE names a PostgreSQL server rather than a database: every
# test binary creates a database of its own on it, applies the migrations and
# takes the database away when the binary ends. A test package that has none
# skips itself rather than fails.
test-db:
	$(GO) test -tags dbtest $(PORT_PACKAGES)

# The gate of the tree: the linters of .golangci.yml, and the reasons for every
# rule of it are written there.
#
# The version of the linter is written down because a linter that changes under
# the gate turns "the linter changed" into "the tree is broken".
#
# A linter that is not on the machine is a failure rather than a skip: a step
# that a machine skips is a failure that the machine cannot find. The answer
# of the gate is the answer of the tree, and a green light that says nothing
# about the tree is worse than a red one.
lint:
	@if [ ! -x "$(GOLANGCI_LINT)" ]; then \
		echo "golangci-lint is not installed. Install it:"; \
		echo "   $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)"; \
		exit 1; \
	fi
	@installed=$$("$(GOLANGCI_LINT)" version 2>&1 | head -1 | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
	if [ "$$installed" != "$(patsubst v%,%,$(GOLANGCI_LINT_VERSION))" ]; then \
		echo "the gate is written for golangci-lint $(GOLANGCI_LINT_VERSION), and the machine has $${installed:-none}."; \
		echo "   $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)"; \
		exit 1; \
	fi
	$(GOLANGCI_LINT) run $(PORT_PACKAGES)

# The version of the linter of the gate, for the programs that need it.
#
# The workflow of the gate installs the linter of this version, so that the
# version of the gate is named here and nowhere else.
.PHONY: lint-version
lint-version:
	@echo $(GOLANGCI_LINT_VERSION)

# The version of the compiler of the queries.
.PHONY: sqlc-version
sqlc-version:
	@printf '%s\n' "$(SQLC_VERSION)"

# The queries of the port are compiled into Go. The compiler has to be the
# one the gate names: a different one writes different code, and the tree
# would carry code that no gate has seen.
sqlc:
	cd $(CURDIR) && $(GO) run ./tools/chartqueries
	cd $(CURDIR) && $(GO) run ./tools/instancequeries
	@if [ ! -x "$(SQLC)" ]; then \
		echo "sqlc is not installed. Install it:"; \
		echo "   $(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)"; \
		exit 1; \
	fi; \
	installed=$$("$(SQLC)" version 2>&1 | head -1 | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
	if [ "$$installed" != "$(SQLC_VERSION)" ]; then \
		echo "The gate is written for sqlc $(SQLC_VERSION), and the machine has $${installed:-none}."; \
		echo "   $(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)"; \
		exit 1; \
	fi; \
	cd $(CURDIR) && "$(SQLC)" generate

# The configuration of the compiler of the queries is written out of the
# schema of the instance: the map of the columns whose Go name differs from
# the name the compiler would give them is computed by the rule of the
# naming, and the rule is checked against the names the tree had. A map
# written by hand would rot the day a column is added.
#
# The queries are read as well, because the map carries the parameters of
# the queries too: the compiler gives a parameter the name it was given.
sqlc-config:
	cd $(CURDIR) && $(GO) run ./tools/sqlcconfig -schema schema/final.sql -queries sql -out sqlc.yaml

# The check of the generated code: the compiler compares the files it would
# write with the files of the tree, and it writes nothing. A tree whose
# files differ from the ones the compiler writes is a tree whose queries
# are not the queries it runs.
sqlc-diff:
	cd $(CURDIR) && $(GO) run ./tools/chartqueries -check
	cd $(CURDIR) && $(GO) run ./tools/instancequeries -check
	@if [ ! -x "$(SQLC)" ]; then \
		echo "sqlc is not installed. Install it:"; \
		echo "   $(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)"; \
		exit 1; \
	fi; \
	installed=$$("$(SQLC)" version 2>&1 | head -1 | grep -oE 'v[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
	if [ "$$installed" != "$(SQLC_VERSION)" ]; then \
		echo "The gate is written for sqlc $(SQLC_VERSION), and the machine has $${installed:-none}."; \
		echo "   $(GO) install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)"; \
		exit 1; \
	fi; \
	cd $(CURDIR) && "$(SQLC)" diff

run:
	$(GO) run ./cmd/miuno

# Every artifact that can be written without an external input: the queries and
# the configuration of their compiler. The parameter table is Miuno-owned
# source, and the base schema is frozen.
generate: sqlc-config sqlc

clean:
	$(GO) clean $(PORT_PACKAGES)
