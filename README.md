
# Reviewer

`reviewer` is a Go CLI that writes evidence-grounded Markdown reviews of Microsoft
updates. It combines:

- a local NVIDIA Nemotron 3 Nano 4B or LiquidAI LFM2.5 2.6B model served by
  llama.cpp;
- Microsoft's remote Streamable HTTP MCP servers for Learn documentation and
  Release Communications;
- a bounded source-gathering workflow that feeds evidence to the selected model without
  exposing model tool calls or fetched pages as instructions.

The CLI accepts a Microsoft update URL, a KB or release identifier, pasted
update text, a file, or stdin.

## Requirements

- Docker with Docker Compose v2
- GNU Make and Bash
- Go 1.26 or newer
- `curl` and an available SHA-256 utility
- enough Docker storage for a model image
- internet access to GHCR and the configured Microsoft MCP endpoints

The selected model's usage terms apply. The model-backed images are published to
GHCR by the `Publish model images` workflow. They contain one of:

| Model | GHCR tag |
| --- | --- |
| NVIDIA Nemotron 3 Nano 4B, Q4_K_M | `ghcr.io/groovy-sky/reviewer:nemotron-3-nano-4b` |
| LiquidAI LFM2.5 2.6B, Q8_0 | `ghcr.io/groovy-sky/reviewer:lfm25-2-6b` |

Model repositories, immutable revisions, SHA-256 checksums, image tags, and
aliases are defined once in `scripts/model-config.sh`. Local downloads and
published images must match that metadata. The model image workflow builds and
smoke-tests an image locally before pushing the immutable source-SHA tag and
the model tag.

State and area classification uses the separate
[`laya-cli`](laya-cli/README.md) nested Go module and
`ghcr.io/groovy-sky/reviewer-laya:latest`. The `Publish Laya image` workflow
builds and smoke-tests that runtime image before publishing it whenever
`laya-cli/` changes.

## Quick start

```bash
make build
make up
```

`make up` pulls the published Nemotron image and waits for it to be ready. Use
LFM2.5 instead with:

```bash
make up MODEL=lfm25
```

The published images currently target Linux `amd64`. The OpenAI-compatible
endpoint is bound only to `127.0.0.1:8080`.

Copy `.env.example` to `.env` to override Compose or Make defaults. `.env` is
loaded by Make and Docker Compose; when invoking the compiled CLI directly,
export the required `REVIEWER_*` variables in the shell.

Check the model and both MCP connections:

```bash
./bin/reviewer doctor
```

Pass the matching `REVIEWER_LLM_MODEL` value when invoking the CLI manually. The
Make targets select it automatically.

Write a review:

```bash
./bin/reviewer review --output review.md "KB5035853"
./bin/reviewer review "https://azure.microsoft.com/en-us/updates/..."
cat update.txt | ./bin/reviewer review -
./bin/reviewer review --file update.md --output review.md
```

The report goes to stdout unless `--output` is supplied. Stop the model with:

```bash
make down
```

To build a model image locally, download the selected model and build it:

```bash
make build-model MODEL=nemotron
make build-model MODEL=lfm25
```

Build the state and area classifier client locally with:

```bash
make build-laya
```

Download the pinned, checksum-verified Laya model and start its persistent local
daemon with:

```bash
make up-laya
```

The Laya CLI defaults to `127.0.0.1:18080`; the persistent daemon avoids
starting one llama.cpp process per classification. The `laya` Compose profile
is stopped by `make down` together with the review model.

## What the review contains

The generated report includes:

- an evidence-backed adoption recommendation;
- confirmed changes;
- operational and compatibility impact;
- rollout considerations and concrete actions;
- unknowns or missing details;
- a manifest of the MCP tools and source links used.

The model is instructed to distinguish facts from recommendations, cite source
labels, and say "unknown" rather than invent missing identifiers, dates, CVEs,
versions, or prerequisites.

## Microsoft MCPs

The compiled defaults use these public Microsoft endpoints:

| Server | Endpoint | Tools used |
| --- | --- | --- |
| Microsoft Learn | `https://learn.microsoft.com/api/mcp` | `microsoft_docs_search`, `microsoft_docs_fetch`, `microsoft_code_sample_search` |
| Microsoft Release Communications | `https://www.microsoft.com/releasecommunications/mcp` | Azure Update and Microsoft 365 Roadmap list/detail tools |

The client discovers each server's current tool schemas at runtime, allowlists
the configured tool names, and calls only the review-relevant search and detail
operations. It supports JSON and SSE responses from Streamable HTTP MCP.

Each enabled server gets its own call budget. To fill the `--max-evidence`
slots in the prompt, the reviewer takes one result per server per pass.
Servers that returned direct ID lookup results go first; ties use
configuration order.

By default, one unavailable MCP server produces a warning and the review
continues if another server returns usable evidence. Use `--strict-mcp` to fail
on any configured server or tool error.

To add or replace servers, copy `configs/mcp.example.json` and pass
`--mcp-config`:

```bash
cp configs/mcp.example.json mcp.json
./bin/reviewer doctor --mcp-config mcp.json
```

Custom configuration supports custom headers and environment references:

```json
{
  "servers": [{
    "name": "private-microsoft-mcp",
    "url": "https://mcp.example.microsoft.com/",
    "headers": {
      "Authorization": "Bearer ${MICROSOFT_MCP_TOKEN}"
    },
    "tools": ["search_updates"]
  }]
}
```

Remote MCP and update URLs must use HTTPS. Plain HTTP is accepted only for
loopback endpoints so tests and local MCP proxies can run safely. Direct update
URL fetching is restricted to Microsoft-owned domains and validates redirects.

For URL inputs, an explicit update ID in the final URL's path or query
parameters takes precedence over one in the originally supplied URL. The
reviewer only falls back to the page text if neither URL identifies the update.

## Configuration

| Flag / variable | Default | Purpose |
| --- | --- | --- |
| `--llm-url` / `REVIEWER_LLM_URL` | `http://127.0.0.1:8080` | llama.cpp base URL |
| `--model` / `REVIEWER_LLM_MODEL` | `nemotron-3-nano-4b` | llama-server model alias |
| `--mcp-config` / `REVIEWER_MCP_CONFIG` | built-in Microsoft servers | MCP JSON path |
| `--timeout` / `REVIEWER_TIMEOUT` | `5m` | overall timeout |
| `--max-tokens` / `REVIEWER_MAX_TOKENS` | `2048` | generated-token limit |
| `--temperature` / `REVIEWER_TEMPERATURE` | `0.15` | sampling temperature |
| `--max-evidence` | `6` | maximum evidence blocks in the prompt |
| `REVIEWER_LLM_API_KEY` | unset | optional Bearer token |

The main preset is selected by `REVIEWER_MODEL` (`nemotron` or `lfm25`) in
`.env` or by `make MODEL=...`. Model names and artifact metadata come from
`scripts/model-config.sh`; avoid duplicating them in local overrides.

## Verification

```bash
make verify
```

This runs race-enabled tests and vet checks for both Go modules, checks that
`go mod tidy` is clean, validates Compose (including the Laya profile), and
checks the model scripts and presets. Tests use in-process fake MCP and
llama.cpp servers. The `Publish model images` workflow downloads and packages
the large models separately after verifying their pinned revisions and
checksums. Verification also builds the Hugo fixture site with a pinned,
checksum-verified Hugo binary.

## Weekly RSS summaries

The `Weekly RSS summaries` workflow runs at 00:00, 02:00, and 04:00 UTC every
Monday, after the Sunday `rsscollector` archive run. Each scheduled invocation
processes a disjoint third of the `rss*` archive branches, determined by their
sorted branch order. Manual dispatches also process one third: consecutive runs
rotate automatically, and the `batch` input can select a specific third for a
retry. A scheduled invocation selects the preceding completed ISO week, even if
GitHub delays the job. A manual invocation without explicit inputs selects the
current UTC ISO week. The workflow checks selected `rss*` archive branches in
`groovy-sky/rsscollector`, and selects only entries whose current revision has
a numeric `published_at` epoch timestamp in that week. Matching provider
enrichments take precedence over source-truncated feed text.

Before loading a model, a lightweight planning job builds the generator, checks
out the source branches selected for that invocation, and runs
`generate-weekly-rss --count` for the selected week. The planner emits a dynamic
matrix containing the branch, pinned source commit SHA, and announcement
count. Each row then runs on a separate GitHub Actions runner, so feeds query
the model concurrently. A feed with no updates skips GHCR login, model
downloads, Laya, and Nemotron; it only creates the empty-week report and
synchronizes any stale update files.

Each selected announcement is summarized independently by the published
Nemotron model using only its announcement content. Before summarization, the
Go `generate-weekly-rss` command runs the repository's Laya CLI over every
selected announcement to determine state and area. The state call retains
Laya's winning probability and the area call returns its raw label. The
generator then asks Nemotron to review any state below 0.50 confidence,
using a schema-constrained JSON chat-completions request over up to 300 title
characters and 1,200 summary characters. `--state-review-threshold` changes that
cutoff; 0 disables the second opinion. An invalid Nemotron reply fails the
feed job. The reviewed state selects the preview, retirement, or default
summary prompt. State names, front-matter slugs, display headings, prompt
routing, state descriptions, and section order come from the ordered registry
in
[`internal/classify/taxonomy.go`](internal/classify/taxonomy.go).
Summary requests still receive the per-announcement content without
truncation; only the state-review input is bounded.

The normalized source URL is the update identity. Repeated URLs are
deduplicated before model calls, and each unique update is stored as
`content/updates/<source-url-sha256>.md`. A document is ready for Hugo and uses
this front matter:

```yaml
---
title: Regional deployment
date: "2026-11-30T12:00:00Z"
status: ga
tags:
  - Networking
  - rss/microsoft-azure-updates
summary: Deploy closer to customers to reduce latency.
source_url: https://example.com/regional-deployment
---
```

The `status` slug is defined by the state registry. The first tag is the
classified area and the second is the source branch. The filename is
the full lowercase SHA-256 of the normalized `source_url`; fragments are not
part of the identity, while the path and query string are preserved. The same
URL therefore has the same filename on every run and can be merged without
title-based naming conflicts.

After the update documents are written, the generator reloads and validates
those files before creating the weekly report. A second model pass uses all
completed titles and summaries to write a neutral introduction. The aggregate
introduction input is compacted as needed so every selected update remains
represented within the configured source limit. The report groups updates in
registry order and removes matching lifecycle prefixes from link titles. State
and area labels are written only to
reviewer-owned generated update content, never back to the rsscollector source
archive. The ordered area definitions and their classifier descriptions are in
[`internal/classify/taxonomy.go`](internal/classify/taxonomy.go).

Each non-empty feed job stores its state, confidence, and area classifications
in a temporary schema-version-2 cache. It starts pulling the published
Nemotron image before setting up Laya, so the download overlaps model
preparation and classification. Laya is stopped before Nemotron starts,
keeping both large models from being resident at the same time. Nemotron then
reviews low-confidence states before any summary is generated. The Laya model
comes from the same pinned artifact configuration and is checksum-checked
before use. The matrix uses
`fail-fast: false`, so one feed failure does not cancel the others; the
workflow still fails if any feed job fails. Each job publishes only its own
branch, so feed jobs cannot race while pushing.

The separate `Publish model images` workflow only packages and smoke-tests the
Nemotron and LFM2.5 model runtime images; it does not generate or publish
weekly update content. Weekly files are produced by `Weekly RSS summaries`,
which builds the current Go generator from the checked-out `main` commit.
The workflow writes the URL-keyed update documents and one
`weekly/<YYYY-Www>.md` report to the `reviewer` branch with the same name as the
corresponding source archive branch. Existing updates and reports from other
weeks are preserved; rerunning a week synchronizes that week's update set.
The workflow can also be started manually with an optional `week_number` from
1 to 53 and `iso_year`; omitted values default to the current UTC ISO week and
year for manual runs.

Both automation utilities are native Go commands and can be run locally. For a
complete two-phase weekly run:

```bash
go run ./cmd/generate-weekly-rss \
  --count \
  --source-directory /path/to/checked-out/rss-branch \
  --week 2026-W47

go run ./cmd/generate-weekly-rss \
  --source-directory /path/to/checked-out/rss-branch \
  --week 2026-W47 \
  --laya ./laya-cli/laya \
  --classification-output ./tmp/classifications.json

go run ./cmd/generate-weekly-rss \
  --week 2026-W47 \
  --classification-input ./tmp/classifications.json \
  --state-review-threshold 0.50 \
  --content-directory ./content \
  --branch rss/microsoft-azure-updates \
  --output ./weekly/2026-W47.md

go run ./cmd/test-model
```

## Monthly RSS review

The `Monthly RSS review` workflow (`.github/workflows/monthly-rss-review.yml`)
follows the same two-phase pipeline as `Weekly RSS summaries` (model-free
planning with `--count`, Laya classification into a cache, then Nemotron state
review and summarization), reading directly from a selected `rss/*` archive
branch in `groovy-sky/rsscollector` (or a specified source repository URL or
`owner/repo`). It accepts:

- `branch`: a `choice` dropdown populated with the source repository's `rss/*`
  branches;
- `source_repository`: optional `owner/repo` or `https://github.com/owner/repo`
  URL (defaults to `groovy-sky/rsscollector`);
- `month` (1-12) and `year` (YYYY): optional calendar month selection
  (defaulting to the previous completed UTC month when both are omitted);
- `state`: optional state filter (`all`, `ga`, `preview`, `retirement`,
  `tutorial`, or `other`).

The output contains only the state heading(s) in registry order and the
bulleted list of summarized announcements with source URLs, printed to the job
log, written to the workflow step summary, and uploaded as a Markdown artifact.

Because GitHub Actions requires static `choice` options in workflow YAML, the
companion `Sync monthly review branches` workflow
(`.github/workflows/sync-monthly-review-branches.yml`) queries
`groovy-sky/rsscollector` (or a specified `owner/repo`) for its `rss/*`
branches, displays them in the run log and summary, and updates the `branch`
options in `.github/workflows/monthly-rss-review.yml`. Pushing edits to a
workflow file requires a repository secret `WORKFLOW_SYNC_TOKEN` with
`contents: write` and `workflows: write` permissions.

To generate a monthly review locally:

```bash
go run ./cmd/generate-monthly-rss \
  --count \
  --source-directory /path/to/checked-out/rsscollector-rss-branch \
  --month 2026-11

go run ./cmd/generate-monthly-rss \
  --source-directory /path/to/checked-out/rsscollector-rss-branch \
  --month 2026-11 \
  --laya ./laya-cli/laya \
  --classification-output ./tmp/monthly-classifications.json

go run ./cmd/generate-monthly-rss \
  --month 2026-11 \
  --branch rss/microsoft-azure-updates \
  --state all \
  --classification-input ./tmp/monthly-classifications.json \
  --output ./monthly-2026-11.md
```

## Updates website

The [Hugo site](site/) reads generated
`content/updates/<source-url-sha256>.md` files from every reviewer `rss/*`
branch. The build assembler deduplicates shared URLs, unions source-feed tags,
and emits the state and area registry as `site/data/taxonomy.json`. Generated
content and `site/public/` are ignored; only the templates, styles, scripts,
and configuration are committed.

The site has one page with:

- a dense board of sticker-like notes, one per update, showing only the title
  and filled with the color of its status;
- the summary, status, area, date, and source feeds in a popover when a note
  is pointed at or reached with the keyboard (shown inline on touch screens);
- a click anywhere on a note opening the original update;
- a combination-lock control with a year wheel and a week wheel; the board
  shows the updates published in the dialed ISO week (UTC), starting at the
  latest week. Turn a wheel with the arrow keys, the mouse wheel, a click on
  its upper or lower half, or a drag. The wheels stop at the first and last
  week that have updates;
- a one-row toolbar with a tag menu (any-match semantics, synchronized
  removable chips) and grouping by status, tag, or publication month;
- bookmarkable `week` (`YYYY-Www`), `tags`, and `group` URL parameters; a URL
  without `week` always opens the latest week;
- ☀ and ⏾ theme buttons persisted in local storage; the page follows the
  system theme until one is chosen, and again when the chosen theme matches
  the system;
- a complete server-rendered status view of every week when JavaScript is
  unavailable.

Status fill colors are the `Color` and `DarkColor` fields of each state in
[`internal/classify/taxonomy.go`](internal/classify/taxonomy.go). Status is
also always written out: in the group heading, in a legend when grouping by
tag or month, and in every popover.

Build the real site from the fetched reviewer `rss/*` branches:

```bash
make site
```

Use a local development server:

```bash
make site-serve
```

To run the deterministic Hugo fixture check (the pinned Hugo binary is
downloaded if needed):

```bash
make site-test
```

Hugo `v0.171.0` is downloaded by
[`scripts/install-hugo.sh`](scripts/install-hugo.sh) and checked against the
pinned SHA-256 before use. [Publish updates website](.github/workflows/site.yml)
runs daily, after `Weekly RSS summaries`, on relevant `main` pushes, and on
manual dispatch. It publishes an artifact to GitHub Pages. Repository owners
must select **GitHub Actions** under **Settings → Pages → Source** once before
the first deployment.
