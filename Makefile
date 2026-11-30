.PHONY: build build-laya model build-model model-laya up up-laya down doctor test verify \
	site-hugo site-content site site-serve site-test

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
-include .env

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
MODEL ?= $(if $(REVIEWER_MODEL),$(REVIEWER_MODEL),nemotron)
HUGO_BIN ?= .reviewer/hugo/hugo

export REVIEWER_MODEL REVIEWER_MODEL_IMAGE REVIEWER_LLM_URL REVIEWER_LLM_MODEL
export REVIEWER_LLM_API_KEY REVIEWER_LAYA_IMAGE LLAMA_CPP_IMAGE
export LLAMA_HOST_PORT LLAMA_CTX_SIZE LAYA_CTX_SIZE LAYA_THREADS
export LAYA_MODEL_PATH
export MODEL_IMAGE

ifneq ($(filter $(MODEL),nemotron lfm25),$(MODEL))
$(error MODEL must be nemotron or lfm25)
endif

build:
	go build -trimpath -ldflags "-X github.com/groovy-sky/reviewer/internal/cli.Version=$(VERSION)" -o bin/reviewer ./cmd/reviewer

build-laya:
	cd laya-cli && CGO_ENABLED=0 go build -trimpath -o laya ./cmd/laya

model:
	REVIEWER_MODEL=$(MODEL) ./scripts/download-model.sh

model-laya:
	REVIEWER_MODEL=laya ./scripts/download-model.sh

build-model: model
	@source ./scripts/model-config.sh; \
	load_reviewer_model_config "$(MODEL)"; \
	local_image="$${MODEL_IMAGE:-reviewer-model:$${MODEL_CONFIG_TAG}}"; \
	docker build -f Dockerfile.model \
		--build-arg "LLAMA_CPP_IMAGE=$${MODEL_CONFIG_LLAMA_CPP_IMAGE}" \
		--build-arg "MODEL_FILENAME=$${MODEL_CONFIG_FILENAME}" \
		--build-arg "MODEL_REVISION=$${MODEL_CONFIG_REVISION}" \
		--build-arg "MODEL_SHA256=$${MODEL_CONFIG_SHA256}" \
		-t "$${local_image}" .

up:
	@source ./scripts/model-config.sh; \
	load_reviewer_model_config "$(MODEL)"; \
	image="$${MODEL_IMAGE:-$${REVIEWER_MODEL_IMAGE:-ghcr.io/groovy-sky/reviewer:$${MODEL_CONFIG_TAG}}}"; \
	if [[ -z "$${MODEL_IMAGE:-}" && -z "$${REVIEWER_MODEL_IMAGE:-}" ]]; then \
		REVIEWER_MODEL_IMAGE="$${image}" docker compose pull model; \
	fi; \
	REVIEWER_MODEL_IMAGE="$${image}" \
	REVIEWER_MODEL_FILENAME="$${MODEL_CONFIG_FILENAME}" \
	REVIEWER_MODEL_NAME="$${MODEL_CONFIG_NAME}" \
	REVIEWER_LLM_MODEL="$${REVIEWER_LLM_MODEL:-$${MODEL_CONFIG_NAME}}" \
		docker compose up -d --wait model

up-laya: model-laya
	@if [[ -z "$${REVIEWER_LAYA_IMAGE:-}" ]]; then \
		docker compose --profile laya pull laya; \
	fi; \
	docker compose --profile laya up -d --wait laya

down:
	docker compose --profile laya down

site-hugo:
	bash scripts/install-hugo.sh .reviewer/hugo >/dev/null

site-content:
	bash scripts/assemble-site.sh

site: site-hugo site-content
	$(HUGO_BIN) --source site --cleanDestinationDir --gc --minify

site-serve: site-hugo site-content
	$(HUGO_BIN) server --source site --disableFastRender

site-test: site-hugo
	@set -euo pipefail; \
		trap 'rm -rf site/content/updates site/data/taxonomy.json site/public site/resources site/.hugo_build.lock' EXIT; \
		go run ./cmd/build-site-content \
			--site-root site \
			--source "rss/fixture=$(CURDIR)/testdata/site/rss/fixture"; \
		$(HUGO_BIN) --source site --cleanDestinationDir --gc --minify; \
		test "$$(find site/public -name '*.html' | wc -l)" -eq 1; \
		grep -q 'Regional deployment' site/public/index.html; \
		grep -q 'Legacy API retirement' site/public/index.html; \
		grep -q 'Platform overview' site/public/index.html; \
		grep -q -- '--state-light:#' site/public/index.html; \
		grep -q '/rssreviewer/css/' site/public/index.html; \
		grep -q '/rssreviewer/js/' site/public/index.html

doctor: build
	@source ./scripts/model-config.sh; \
	load_reviewer_model_config "$(MODEL)"; \
	REVIEWER_LLM_MODEL="$${REVIEWER_LLM_MODEL:-$${MODEL_CONFIG_NAME}}" \
		./bin/reviewer doctor

test:
	go test -race ./...
	cd laya-cli && go test -race ./...

verify: test site-test
	go mod tidy
	git diff --exit-code -- go.mod go.sum
	go vet ./...
	cd laya-cli; \
		go mod tidy; \
		git diff --exit-code -- go.mod go.sum; \
		go vet ./...
	docker compose config --quiet
	docker compose --profile laya config --quiet
	bash -n scripts/download-model.sh scripts/model-config.sh
	./scripts/model-config.sh nemotron >/dev/null
	./scripts/model-config.sh lfm25 >/dev/null
	./scripts/model-config.sh laya >/dev/null
	bash -n scripts/install-hugo.sh scripts/assemble-site.sh
