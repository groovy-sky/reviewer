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
  a count/planning mode plus a two-phase classification-output/cache,
  Laya-confidence review, and summary/render flow.
- `cmd/generate-monthly-rss/`: monthly RSS collector and renderer following the
  same `--count`, Laya classification-cache, Nemotron state-review, and
  summarization flow as `generate-weekly-rss`, reading from an `rsscollector`
  `rss/*` branch for a calendar month and outputting state-sorted lists of
  summarized announcements with URLs.
- `cmd/build-site-content/`: site-content assembler for merging generated
  `content/updates/` files and writing the shared taxonomy data.
- `cmd/test-model/`: published model smoke-test utility.
- `internal/cli/`: reviewer CLI orchestration and command flags.
- `internal/config/`: review model and MCP configuration.
- `internal/update/`: input parsing, Microsoft URL validation, and identifier
  extraction.
- `internal/mcp/`: Streamable HTTP MCP client and schema/tool allowlisting.
- `internal/research/`: bounded multi-server evidence gathering.
- `internal/llm/`: llama.cpp OpenAI-compatible request handling.
- `internal/review/`: review prompt, rendering, and manifest generation.
- `internal/classify/`: ordered state and area registry plus the
  Laya subprocess adapter.
- `internal/weeklyrss/`: archive reader, Laya classification, temporary cache
  encoding, state-specific summary prompts, URL-keyed Hugo update persistence,
  title cleanup, grouping, and Markdown report rendering.
- `internal/sitecontent/`: deterministic merge of per-feed Hugo updates and
  generation of Hugo site data.
- `internal/modeltest/`: model image validation helpers.
- `laya-cli/`: standalone nested Go module and Docker image source for the
  llama.cpp `/v1/systemone` client. Its own `go.mod`, `Dockerfile`, README,
  tests, and image label belong to reviewer.
- `configs/mcp.example.json`: MCP server and tool configuration template.
- `scripts/model-config.sh`: authoritative review, LFM2.5, and Laya artifact
  repository, immutable revision, checksum, filename, image-tag, and alias
  metadata.
- `scripts/download-model.sh`: model download helper.
- `scripts/assemble-site.sh`: fetches reviewer `rss/*` branches and assembles
  the generated Hugo content.
- `scripts/sync-monthly-branches.sh`: lists `rss/*` branches from a source
  repository and updates the `branch` choice options in
  `.github/workflows/monthly-rss-review.yml`.
- `scripts/install-hugo.sh`: pinned, checksum-verified Hugo installer.
- `Dockerfile.model`: packaged review-model image.
- `compose.yaml`: local review-model and optional Laya services.
- `site/`: minimal Hugo site, templates, CSS, and vanilla JavaScript. Generated
  update content, taxonomy JSON, and public output are ignored.
- `testdata/site/`: strict source fixtures used by `site-test` to validate all
  state groups and the Hugo templates without RSS network access.
- `.github/workflows/weekly-rss-summaries.yml`: three Monday feed batches with
  model-free planning plus parallel per-feed classification, summarization,
  and publication.
- `.github/workflows/monthly-rss-review.yml`: manual monthly review workflow
  following the weekly two-phase planning, Laya classification, and Nemotron
  state-review/summarization pipeline against a selected `rss/*` branch from
  `groovy-sky/rsscollector` (or a specified source repository), emitting only
  state headings and summarized announcement lists with URLs.
- `.github/workflows/sync-monthly-review-branches.yml`: discovers `rss/*`
  branches from `groovy-sky/rsscollector` (or a specified source repository),
  prints them, and syncs the `branch` choice list in
  `.github/workflows/monthly-rss-review.yml` (requires `WORKFLOW_SYNC_TOKEN`
  with `workflows: write` to push workflow file changes).
- `.github/workflows/laya-image.yml`: reviewer-owned Laya image publication as
  `ghcr.io/<owner>/reviewer-laya`.
- `.github/workflows/publish-models.yml`: Nemotron/LFM2.5 model images.
- `.github/workflows/ci.yml`: both the main module and nested Laya module checks.
- `.github/workflows/site.yml`: daily, post-summary, and manual Hugo build and
  GitHub Pages deployment.

## Weekly RSS ownership and data flow

1. In the planner job, clone `groovy-sky/rsscollector`, fetch all `rss/*`
   branches, and deterministically assign them to three batches by sorted branch
   order. Each schedule selects a fixed batch. Manual dispatches rotate batches
   using the workflow run number unless a specific batch is selected, so a
   single dispatch never expands to every branch. Pin the selected commit SHAs
   and use `generate-weekly-rss --count` to count revisions for the requested
   ISO week. Emit a dynamic matrix containing the selected branches, SHAs, and
   counts.
2. Start one matrix job per feed with `fail-fast: false`. Fetch and check out
   that feed at the planner's pinned source SHA.
3. Read the compact revision plus matching enrichment; ignore legacy `state`,
   `area`, and `classification.json` data in the archive.
4. A zero-count feed skips GHCR, Laya, and Nemotron and writes an empty
   classification cache. A non-empty feed uses `laya-cli` to classify title,
   summary, and selected full text and saves the state, winning probability,
   and area in a schema-version-2 cache outside the source archive.
5. For a non-empty feed, start pulling the Nemotron image immediately after
   GHCR login so download overlaps remaining setup and Laya classification.
   Require an explicit successful status and local image inspection before
   stopping Laya and starting Nemotron so pull failures cannot be mistaken for
   completion and the two large models are never resident at the same time.
6. After Laya stops, Nemotron uses chat completions and a schema-constrained
   JSON reply to review state decisions whose Laya probability is below the
   default 0.50 threshold. The review input is the normalized title (at most
   300 runes) and at most 1,200 summary characters. Invalid replies fail the
   feed job.
7. Summarize with the prompt kind selected by the reviewed state registry
   value.
8. Deduplicate normalized source URLs and persist one Hugo update document per
   URL as `content/updates/<source-url-sha256>.md`. Front matter records the
   publication date, summary, normalized status, classified area, source branch,
   and source URL.
9. Reload and validate the persisted update documents, then generate the
   introduction and group bullets in state-registry order. Remove redundant
   lifecycle prefixes.
10. Publish the update documents and `weekly/<YYYY-Www>.md` together from only
   the matrix job that owns the matching reviewer `rss/*` branch. Stage
   `content/updates` explicitly even for an empty week so stale-file deletions
   are committed.
11. The site workflow fetches every reviewer `rss/*` branch, merges one update
    per source URL in deterministic branch order, writes taxonomy JSON from
    `internal/classify/taxonomy.go`, and builds one Hugo home page.

Model-derived classification belongs in reviewer-generated content, where the
`status` and tag fields are part of the public update schema. It must never be
committed to rsscollector archive branches.

Scheduled publication runs Monday after rsscollector has completed the Sunday
archive window and targets the preceding completed ISO week. Manual runs
without inputs target the current week. The matrix isolates each archive branch
and its push. A failed branch job does not cancel other feeds, but any failed
matrix job fails the workflow.

## Classification invariants

- `internal/classify/taxonomy.go` is the only source of truth for state names,
  slugs, headings, descriptions, summary-prompt routing, display order,
  website fill colors, and area descriptions.
- Laya output is an allowlisted label; reject unsupported values explicitly.
- Laya state output is JSON containing an allowlisted choice and its
  probability; the area output remains raw. Reject zero, missing, non-finite,
  or out-of-range confidence explicitly.
- Classify the same semantic fields formerly used by rsscollector: title,
  summary, and full source content, with the stable 4,096-byte input limit.
- Low-confidence state review is an independent Nemotron chat-completions
  request. The text endpoint is not a `/v1/systemone` decision model; keep its
  JSON schema and Go validation strict.
- A failure must stop report generation rather than manufacture a state or area.

## Site invariants

- `content/updates/<url-hash>.md` files on feed branches remain the source
  records. `site/content/updates/` and `site/data/taxonomy.json` are generated
  at build time and must stay ignored.
- Merge update files by URL filename. Keep the alphabetically first branch's
  scalar fields on conflict, warn about every differing field, and union the
  feed tags deterministically.
- The home page is the only rendered page. Generated update pages and the
  updates section use Hugo `build` options to remain listable without
  rendering their own HTML.
- State headings, slugs, order, and fill colors must come from the generated
  taxonomy data; do not duplicate them in templates, CSS, or JavaScript.
  `home.html` emits the light and dark fill of every state as CSS custom
  properties keyed by `data-status`.
- An update is one sticker: the title is the only visible text, the whole
  sticker links to `source_url`, and the summary popover appears on hover or
  keyboard focus. The popover must work without JavaScript; the script only
  keeps it inside the viewport. On touch screens the detail is shown inline.
- Status must never be conveyed by color alone: keep the text in the status
  group heading, the legend for tag and month grouping, and the popover.
- The script reads tags from each sticker's `data-tags` JSON attribute.
- The week lock selects one ISO week computed in UTC from `data-date`, the
  same `YYYY-Www` identity the weekly reports use. It is bounded by the first
  and last week that have updates, defaults to the latest week, and stores a
  non-default selection in the `week` URL parameter. Without JavaScript every
  week stays visible.
- Keep filtering and grouping in vanilla JavaScript and preserve the
  server-rendered status groups for no-JavaScript readers.

## Prompts and output

Keep the summary, introduction, and state-review system prompts in
`internal/weeklyrss/generator.go`. Prompt text, state routing, review
threshold behavior, title cleanup, Hugo front matter, URL hashing, and section
order are behavior and require tests. State routing, review state names and
descriptions, and section order must come from
`internal/classify/taxonomy.go`; do not duplicate the state or area list.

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
bash -n \
  scripts/download-model.sh \
  scripts/model-config.sh \
  scripts/install-hugo.sh \
  scripts/assemble-site.sh
make site-test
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
commit generated `laya`/review binaries, downloaded model files, generated
site content, taxonomy JSON, or Hugo output.
