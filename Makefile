.PHONY: build-interpreter build-interpreter-debug build-schema build-shipped-schema docs package-release clean test print-ksl-release-files

# Delivery allowlist: the features resource types plus the per-app permission
# files converted from hand-authored .ksl. HBI/RBAC stay in schema/ for full
# build-schema / build-test coverage, but are not shipped to consumers yet —
# those namespaces remain hand-authored downstream. Drop this list (full walk)
# once those services onboard.
SHIPPED_SCHEMA_FILES ?= \
	service/reporters/features/service.star \
	billing_account/reporters/features/billing_account.star \
	workspace/reporters/features/workspace.star \
	advisor.star \
	automation_analytics.star \
	compliance.star \
	config_manager.star \
	content_sources.star \
	lightwell.star \
	malware.star \
	notifications.star \
	patch.star \
	playbook_dispatcher.star \
	remediations.star \
	ros.star \
	subscriptions.star \
	vulnerability.star

# KSIL files included in ksl.tar.gz. Do not ship hbi.json / rbac.json until
# those namespaces migrate off hand-authored .ksl in rbac-config.
#
# The per-app files below replace the same-named .ksl in rbac-config
# configs/<env>/schemas/src/. Deleting those .ksl files is part of promoting
# this tarball — leaving both in place defines each namespace twice.
KSL_RELEASE_FILES ?= \
	features.json \
	advisor.json \
	automation_analytics.json \
	compliance.json \
	config_manager.json \
	content_sources.json \
	lightwell.json \
	malware.json \
	notifications.json \
	patch.json \
	playbook_dispatcher.json \
	remediations.json \
	ros.json \
	subscriptions.json \
	vulnerability.json

JSONSCHEMA_OUTPUT_DIR ?= output/jsonschema
KSL_OUTPUT_DIR ?= output/ksl

# Print the KSIL release manifest on stdout (space-separated), so CI and
# scripts can consume the same list instead of hardcoding it.
print-ksl-release-files:
	@echo $(KSL_RELEASE_FILES)

.PHONY all: test build-schema docs

build-interpreter:
	go build -C ./interpreter/ -o ../bin/interpreter ./cmd/interpreter

build-interpreter-debug:
	go build -C ./interpreter/ -o ../bin/interpreter -gcflags="all=-N -l" ./cmd/interpreter

.PHONY test:
	go test -C ./interpreter/ -count=1 ./...

build-schema: build-interpreter
	dotenv -f .env run ./bin/interpreter


# Build only the artifacts that are delivered to consumers.
build-shipped-schema: build-interpreter
	rm -rf "$(JSONSCHEMA_OUTPUT_DIR)" "$(KSL_OUTPUT_DIR)"
	JSONSCHEMA_OUTPUT_DIR="$(JSONSCHEMA_OUTPUT_DIR)" KSL_OUTPUT_DIR="$(KSL_OUTPUT_DIR)" \
		./bin/interpreter $(SHIPPED_SCHEMA_FILES)

# Regenerate the DSL API reference from docstrings in schema/*.star.
# schema/API.md is committed
docs: build-interpreter
	./bin/interpreter docs -src schema -o schema/API.md

# Package release tarballs in the repo root (gitignored).
package-release: build-shipped-schema
	@for f in $(KSL_RELEASE_FILES); do \
		test -s "$(KSL_OUTPUT_DIR)/$$f" || { \
			echo "error: missing or empty $(KSL_OUTPUT_DIR)/$$f" >&2; \
			exit 1; \
		}; \
	done
	tar czf jsonschema.tar.gz -C "$(JSONSCHEMA_OUTPUT_DIR)" .
	tar czf ksl.tar.gz -C "$(KSL_OUTPUT_DIR)" $(KSL_RELEASE_FILES)

clean:
	rm -rf bin/
	rm -rf output/
	rm -f jsonschema.tar.gz ksl.tar.gz
