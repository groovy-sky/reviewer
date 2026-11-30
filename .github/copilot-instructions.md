# reviewer repository instructions

## Maintenance requirement

Keep this file synchronized with the repository. After every code, prompt,
schema, workflow, command-line, directory-structure, or ownership change,
check this document and update every affected section in the same change
before the work is considered complete.

## Purpose and boundaries

`reviewer` owns model-backed review generation and weekly RSS report
generation. It is also the owner of state and area classification and of the
Laya client/runtime.

`groovy-sky/rsscollector` owns feed collection, source snapshots, enrichment,
and archive branch publication. Do not classify or write model-derived
metadata back into rsscollector branches.

## Repository structure

- `cmd/reviewer/`: evidence-backed single-update review CLI.
- `cmd/generate-weekly-rss/`: weekly RSS collector and renderer. It supports
  a two-phase classification-output/cache and summary/render flow.
- `cmd/test-model/`: published model smoke-test utility.
- `internal/cli/`: reviewer CLI orchestration and command flags.
- `internal/config/`: review model and MCP configuration.
- `internal/update/`: input parsing, Microsoft URL validation, and identifier
  extraction.
- `internal/mcp/`: Streamable HTTP MCP client and schema/tool allowlisting.
- `internal/research/`: bounded multi-server evidence gathering.
- `internal/llm/`: llama.cpp OpenAI-compatible request handling.
- `internal/review/`: review prompt, rendering, and manifest generation.
- `internal/classify/`: state and 21-category area taxonomy plus the Laya
  subprocess adapter.
- `internal/weeklyrss/`: archive reader, Laya classification, temporary cache
  encoding, state-specific summary prompts, URL-keyed Hugo update persistence,
  title cleanup, grouping, and Markdown report rendering.
- `internal/modeltest/`: model image validation helpers.
- `laya-cli/`: standalone nested Go module and Docker image source for the
  llama.cpp `/v1/systemone` client. Its own `go.mod`, `Dockerfile`, README,
  tests, and image label belong to reviewer.
- `configs/mcp.example.json`: MCP server and tool configuration template.
- `scripts/model-config.sh`: authoritative review, LFM2.5, and Laya artifact
  repository, immutable revision, checksum, filename, image-tag, and alias
  metadata.
- `scripts/download-model.sh`: model download helper.
- `Dockerfile.model`: packaged review-model image.
- `compose.yaml`: local review-model and optional Laya services.
- `.github/workflows/weekly-rss-summaries.yml`: weekly classification,
  summarization, and publication.
- `.github/workflows/laya-image.yml`: reviewer-owned Laya image publication as
  `ghcr.io/<owner>/reviewer-laya`.
- `.github/workflows/publish-models.yml`: Nemotron/LFM2.5 model images.
- `.github/workflows/ci.yml`: both the main module and nested Laya module checks.

## Weekly RSS ownership and data flow

1. Clone `groovy-sky/rsscollector` and fetch all `rss/*` branches.
2. For each branch, select current entry revisions published in the requested
   ISO week.
3. Read the compact revision plus matching enrichment; ignore legacy `state`,
   `area`, and `classification.json` data in the archive.
4. Use `laya-cli` to classify title, summary, and selected full text.
5. Save state and area to a temporary JSON cache outside the archive.
6. Start pulling the Nemotron image immediately after GHCR login so download
   overlaps the remaining setup and Laya classification. Require an explicit
   successful status and local image inspection before stopping Laya and
   starting Nemotron so pull failures cannot be mistaken for completion and
   the two large models are never resident at the same time.
7. Summarize with the prompt selected by state:
   - `Generally Available`, `Tutorial`, and `Other`: default prompt.
   - `Preview`: preview prompt.
   - `Retirement`: retirement prompt.
8. Deduplicate normalized source URLs and persist one Hugo update document per
   URL as `content/updates/<source-url-sha256>.md`. Front matter records the
   publication date, summary, normalized status, classified area, source branch,
   and source URL.
9. Reload and validate the persisted update documents, then generate the
   introduction and group bullets in `Generally Available`, `Preview`,
   `Retirement`, `Tutorial`, `Other` order. Remove redundant lifecycle prefixes.
10. Publish the update documents and `weekly/<YYYY-Www>.md` together to the
    matching reviewer `rss/*` branch. Stage `content/updates` explicitly even
    for an empty week so stale-file deletions are committed.

Model-derived classification belongs in reviewer-generated content, where the
`status` and tag fields are part of the public update schema. It must never be
committed to rsscollector archive branches.

Scheduled publication runs Monday after rsscollector has completed the Sunday
archive window and targets the preceding completed ISO week. Manual runs
without inputs target the current week. Process each archive branch
independently and report branch errors after all remaining branches have been
handled.

## Classification invariants

- Valid states are `Generally Available`, `Preview`, `Retirement`, `Tutorial`,
  and `Other`.
- Area selection must use the taxonomy defined in `internal/classify/laya.go`.
- Laya output is an allowlisted label; reject unsupported values explicitly.
- Classify the same semantic fields formerly used by rsscollector: title,
  summary, and full source content, with the stable 4,096-byte input limit.
- A failure must stop report generation rather than manufacture a state or area.

## Prompts and output

Keep the summary and introduction system prompts in
`internal/weeklyrss/generator.go`. Prompt text, state routing, title cleanup,
Hugo front matter, URL hashing, and section order are behavior and require
tests.

Do not split every colon from an update title. Only remove a colon-delimited
prefix when the text before the colon is a recognized lifecycle/announcement
label; preserve normal titles such as `Ignite 2026: Building ...`.

## Runtime and release invariants

- Model downloads must use the immutable revision and checksum in
  `scripts/model-config.sh`; do not reintroduce `main` downloads.
- Build and smoke-test model and Laya runtime images before pushing mutable
  tags. Preserve an immutable commit-SHA tag for each tested image.
- Treat Make and Compose as the supported local orchestration. Make loads
  `.env`, while a directly executed CLI only reads exported process variables.
- The review and Laya Go modules target the current supported Go toolchain
  (Go 1.26 in this revision) and must remain tidy under `go mod tidy`.
- GitHub Actions references must stay pinned to full commit SHAs. Dependabot
  owns routine Go, action, and Laya base-image updates.

## Cross-repository contract

Weekly RSS generation consumes rsscollector's one-feed branch contract:

- exactly one `feeds/<feed-id>/feed.json`;
- `weeks/<YYYY-Www>/<entry-key>/index.json`;
- regular revision files selected by `current_revision`;
- numeric `published_at`;
- title, URL, summary, and optional content;
- an optional matching enrichment artifact.

If that contract changes, update `internal/weeklyrss/generator.go` and tests,
then coordinate the corresponding rsscollector documentation and migration.

## Verification

Run from the reviewer root:

```sh
go mod tidy
git diff --exit-code -- go.mod go.sum
go vet ./...
go test -race ./...
docker compose config --quiet
docker compose --profile laya config --quiet
bash -n scripts/download-model.sh scripts/model-config.sh
```

Also verify the nested module:

```sh
cd laya-cli
go mod tidy
git diff --exit-code -- go.mod go.sum
go vet ./...
go test -race ./...
CGO_ENABLED=0 go build -trimpath -o laya ./cmd/laya
```

For CLI or workflow changes, validate the relevant GitHub Actions YAML. Do not
commit generated `laya`/review binaries or downloaded model files.
