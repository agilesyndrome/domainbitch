# domainbitch — everything runs locally. No CI server anywhere:
# make is the pipeline, goreleaser does the release, gh provides auth.

GO         ?= go
GORELEASER ?= goreleaser
# goreleaser uploads the GitHub release using your gh login.
GITHUB_TOKEN ?= $(shell gh auth token 2>/dev/null)

.PHONY: help build test vet lint check snapshot verify release clean __next-tag

help: ## show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

build: ## build ./dist/domainbitch
	$(GO) build -o dist/domainbitch .

test: ## run the offline unit suite
	$(GO) test ./...

vet: ## go vet ./...
	$(GO) vet ./...

lint: ## golangci-lint run
	golangci-lint run

check: vet test lint ## everything a change needs, locally

snapshot: ## local release build without publishing
	$(GORELEASER) build --snapshot --clean

verify: ## validate the goreleaser config
	$(GORELEASER) check

# release = version bump + annotated tag + push + goreleaser publish.
# VERSION=v1.2.3, or VERSION=patch|minor|major to auto-bump the last tag.
# Requires: git push rights, gh auth login, goreleaser on PATH.
release: ## publish a release: make release VERSION=v1.2.3|patch|minor|major
ifndef VERSION
	$(error usage: make release VERSION=v1.2.3  (or VERSION=patch|minor|major))
endif
	$(eval TAG := $(shell $(MAKE) --no-print-directory __next-tag VERSION=$(VERSION)))
	@echo "==> releasing $(TAG)"
	git tag -a $(TAG) -m "domainbitch $(TAG)"
	git push origin $(TAG)
	GITHUB_TOKEN="$(GITHUB_TOKEN)" $(GORELEASER) release --clean

__next-tag: ## internal: print the next tag for VERSION
	@current=$$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'); \
	[ -n "$$current" ] || current=0.0.0; \
	case "$(VERSION)" in \
	  v[0-9]*) echo "$(VERSION)" ;; \
	  patch) echo "$$current" | awk -F. '{printf "v%d.%d.%d", $$1, $$2, $$3 + 1}' ;; \
	  minor) echo "$$current" | awk -F. '{printf "v%d.%d.0", $$1, $$2 + 1}' ;; \
	  major) echo "$$current" | awk -F. '{printf "v%d.0.0", $$1 + 1}' ;; \
	  *) echo "bad VERSION: $(VERSION)" >&2; exit 1 ;; \
	esac

clean: ## remove build artifacts
	rm -rf dist
