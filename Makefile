# The targets are the steps of .github/workflows/ci.yml, so a local run equals CI.

IMAGE ?= knockin:dev

# The version of the image: `git describe` against the release tags.
VERSION  ?= $(shell git describe --tags --match 'v[0-9]*' --always --dirty)
REVISION ?= $(shell git rev-parse HEAD)
CREATED  ?= $(shell TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ)

# Renovate updates these pins (renovate.json).
GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93
GITLEAKS_IMAGE := zricethezav/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f
ACTIONLINT_IMAGE := rhysd/actionlint:1.7.12@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667
ZIZMOR_IMAGE := ghcr.io/zizmorcore/zizmor:1.33.1@sha256:ecd3ffe6158de1322e05a044ed43749bee12b1dccb7e1a7859bc6ac4b2a1c516
TRIVY_IMAGE := aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0

DOCKER_RUN := docker run --rm -v "$(CURDIR):/src:ro" -w /src

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help.
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

.PHONY: build
build: ## Build knockin into dist/.
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o dist/knockin ./cmd/knockin

.PHONY: test
test: ## Run the tests with the race detector.
	go test -race -cover ./...

.PHONY: bench
bench: ## Run the benchmark of /check.
	go test -run '^$$' -bench . ./internal/check

.PHONY: lint
lint: ## Run go vet and golangci-lint.
	go vet ./...
	$(DOCKER_RUN) $(GOLANGCI_LINT_IMAGE) golangci-lint run ./...

.PHONY: mod-check
mod-check: ## Fail if go.mod or go.sum is not tidy.
	go mod tidy -diff

.PHONY: vulncheck
vulncheck: ## Fail on a known vulnerability that the code can reach.
	go run $(GOVULNCHECK) ./...

.PHONY: secret-scan
secret-scan: ## Scan the history and the working tree for secrets.
	$(DOCKER_RUN) $(GITLEAKS_IMAGE) git --redact --no-banner -v .
	$(DOCKER_RUN) $(GITLEAKS_IMAGE) dir --redact --no-banner -v .

# Without GH_TOKEN, zizmor skips the audits that need the GitHub API.
.PHONY: pipeline-lint
pipeline-lint: ## Lint the workflows and the shell scripts.
	$(DOCKER_RUN) $(ACTIONLINT_IMAGE) -color
	$(DOCKER_RUN) --entrypoint shellcheck $(ACTIONLINT_IMAGE) $(wildcard scripts/*.sh)
	$(DOCKER_RUN) -e GH_TOKEN $(ZIZMOR_IMAGE) $(if $(GH_TOKEN),,--no-online-audits) .github

.PHONY: image
image: ## Build the image for the local platform.
	docker build --build-arg VERSION=$(VERSION) --build-arg REVISION=$(REVISION) \
		--build-arg CREATED=$(CREATED) -t $(IMAGE) .

.PHONY: smoke-test
smoke-test: ## Test the running image.
	scripts/smoke-test.sh $(IMAGE)

.PHONY: image-scan
image-scan: ## Fail on a fixable HIGH or CRITICAL vulnerability in the image.
	TRIVY_IMAGE=$(TRIVY_IMAGE) scripts/scan-image.sh $(IMAGE) $(PLATFORM)
