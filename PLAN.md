# Plan: daily Hugo build of the updates website

Status: implemented in the current worktree. The only remaining manual setup
is selecting **GitHub Actions** under the repository's Pages settings.

## Goal

Publish one web page listing every summarized update, rebuilt every day and
after each weekly summary run. The page follows the MVP: uniform entries
(linked title, summary, tags), tag filtering, grouping by status, tag, or
month, and Light/Dark/System themes. No database, frontend framework, or
third-party theme.

## What exists today

The `Weekly RSS summaries` workflow already writes Hugo-ready files to the
`rss/<feed>` branches of this repository:

```text
content/updates/<sha256-of-source-url>.md
weekly/<YYYY-Www>.md
```

Each update file has exactly `title`, `date` (UTC timestamp), `status`, `tags`
(classified area, then the feed branch), `summary`, and `source_url`.

Measured on the branches on 2026-11-30:

| Fact | Value |
|---|---|
| Feed branches | 18 (15 with update files) |
| Update files | 61, covering 2026-W45 (22 URLs) and 2026-W46 (34 URLs) |
| Unique source URLs | 56 |
| URLs published by two feeds | 5; status, area, and date agree, summary text differs for 3 |
| Statuses in use | `ga` 43, `preview` 11, `tutorial` 5, `retirement` 2, `other` 0 |
| Site tooling | implemented: Hugo site, assembler, fixture tests, and Pages workflow |

Three consequences for the site:

1. The content is spread over 18 branches and must be merged, with one entry
   per URL.
2. Update files change only when the weekly workflow runs (Mondays or manual).
   A daily build republishes the same content on the other six days.
3. 37 of the 43 `ga` files come from blog feeds, including opinion pieces and
   threat research, and `other` is never assigned. Grouped by status, the page
   would list those under "Generally available". See "Known issues".

## Decisions

| Topic | Decision |
|---|---|
| Site source | `site/` on `main`: `hugo.toml`, `layouts/`, `assets/css/site.css`, `assets/js/updates.js` |
| Content | Assembled at build time from the `rss/*` branches into `site/content/updates/`; never committed to `main` |
| Hosting | GitHub Pages deployed from Actions (no `gh-pages` branch), at `https://groovy-sky.github.io/rssreviewer/` |
| Hugo | Pinned release (v0.171.0 is current), standard edition, downloaded with a checksum check |
| Pages rendered | The home page only. Titles link to `source_url`, so updates and tags get no pages of their own |
| Statuses | Groups and display order come from `classify.StateDefinitions()`; no site-local copy |
| Tags | Area plus every feed that published the URL. Feed tags are shown without the `rss/` prefix and listed separately from areas in the dropdown |

Differences from the MVP text: status definitions come from
`internal/classify/taxonomy.go` (currently including `tutorial`), `date` is a
full UTC timestamp, feed names are tags, and there are no per-tag pages. The
presentation also departs from the MVP list: updates are a dense board of
state-colored stickers that show only the title, with the summary in a hover
or focus popover, a one-row toolbar, ☀/⏾ theme buttons, and a
combination-lock control that selects the displayed ISO week and year.

## Design

### 1. Content assembly

A new Go command, `cmd/build-site-content`, merges the feed branches. It reuses
the strict loader in [internal/weeklyrss/updates.go](internal/weeklyrss/updates.go),
so a malformed file fails the build instead of reaching the site.

- Input: one checked-out directory per feed branch.
- Identity: the file name, which is the SHA-256 of the normalized `source_url`.
- Output: one file per URL in `site/content/updates/`. The directory is emptied
  first, so files removed from a branch disappear from the site. Generated
  copies keep the source front-matter fields and add Hugo `build` metadata so
  they are listable but never render their own pages.
- Tags: the area, then every feed branch that carries the URL, sorted.
- Conflicts: when feeds disagree on title, date, status, area, or summary, the
  alphabetically first branch wins and the command prints a warning naming the
  field. The result does not depend on processing order.
- Feeds with no `content/updates/` directory are skipped.
- The command writes the state and area definitions from
  `internal/classify/taxonomy.go` to `site/data/taxonomy.json`; Hugo templates
  and JavaScript consume that generated file rather than keeping another state
  or area list.

### 2. Hugo site

```text
site/
  hugo.toml              taxonomy tag = "tags"
  content/updates/       generated, git-ignored
  data/taxonomy.json     generated from the Go registry, git-ignored
  layouts/home.html      page shell, toolbar, state colors, grouped board
  layouts/_partials/update.html
  assets/css/site.css    theme variables, sticker grid, summary popover
  assets/js/updates.js   filtering, grouping, URL state, popover placement, theme
```

- Hugo renders the full list grouped by status, newest first, with visible
  headings. The page is readable with JavaScript turned off.
- Every entry uses the same partial: a sticker whose only visible text is the
  linked title, a hidden detail block (status, area, date, summary, feeds),
  and `data-status`, `data-date`, `data-month`, and `data-tags` attributes for
  the script.
- Stickers are filled with the state color from the taxonomy registry
  (`Color` and `DarkColor`), emitted by `home.html` as CSS custom properties.
- The tag menu options are generated by the script from the tags in use.
- A short inline script in `<head>` applies the saved theme before first paint.

### 3. Page behaviour (acceptance criteria from the MVP)

- Pointing at a sticker, or focusing it from the keyboard, shows its summary
  popover; clicking it opens the original update. On touch screens the detail
  is shown inline instead.
- A year wheel and a week wheel select one ISO week (UTC); the board shows
  only that week and opens on the latest one. The wheels turn with arrow keys,
  the mouse wheel, a click on the upper or lower half, or a drag, roll over
  year boundaries, and stop at the first and last week that have updates.
- The tag menu checkboxes and the removable chips always show the same
  selection. Stickers carry no tag buttons.
- Several selected tags match updates carrying any of them. "Clear filters"
  resets the selection.
- A result count is shown, and an empty-results message when nothing matches.
- Group by status, tag, or month. Month groups are newest first, and entries
  are newest first inside every group.
- Grouped by tag, an update appears under each of its tags. With filters
  active, only the selected tag groups are shown.
- Grouped by tag or month, a text legend names the status colors, and every
  popover names the status. Status is never conveyed by colour alone.
- The week, filters, and grouping live in the URL
  (`?week=2026-W45&tags=Security,Networking&group=status`).
  Theme lives in local storage and is chosen with ☀ and ⏾ buttons; choosing
  the theme the system already uses returns to following the system.
- All controls work from the keyboard and have visible focus.
- Retirements look like every other entry.

### 4. Workflow `.github/workflows/site.yml`

Triggers:

- `schedule`: daily at 07:47 UTC, after the Monday 06:17 summary run.
- `workflow_run`: when `Weekly RSS summaries` completes, whatever its result,
  because feeds that succeeded have already pushed. This trigger is needed
  because pushes made with `GITHUB_TOKEN` do not start `push` workflows.
- `push` to `main` touching `site/**`, the assembly command,
  `internal/weeklyrss/**`, or the workflow file.
- `workflow_dispatch`.

Jobs:

1. `build` (`contents: read`): check out `main`, fetch `rss/*`, build and run
   the assembly command, install pinned Hugo, run `hugo --gc --minify` with the
   base URL reported by Pages, upload the Pages artifact.
2. `deploy` (`pages: write`, `id-token: write`, `github-pages` environment):
   deploy the artifact.

Rules: actions pinned to full commit SHAs, concurrency group `pages` without
cancelling a running deploy. If assembly or Hugo fails, nothing is deployed and
the previous site stays online. Expected duration is one to two minutes; this
is an estimate.

### 5. CI and local use

- `ci.yml` builds the site from fixture update files and fails on template
  errors, without deploying.
- Makefile targets: `site-content` (assemble from local `origin/rss/*` refs),
  `site` (build), `site-serve` (Hugo dev server).
- `.gitignore`: `site/content/updates/`, `site/data/taxonomy.json`,
  `site/public/`, `site/resources/`.

## Implementation steps

1. [x] Assembly command and merge function, with tests.
2. [x] `site/` skeleton: config, home layout, entry partial, fixture content.
3. [x] `site.css` from the MVP theme variables.
4. [x] `updates.js`: filter, group, URL state, theme.
5. [x] `site.yml`, the CI build step, Makefile targets, `.gitignore`.
6. [x] Docs: a "Website" section in [README.md](README.md) and the structure
   and data-flow sections of
   [.github/copilot-instructions.md](.github/copilot-instructions.md).
7. [ ] One-time repository setting (manual): Settings → Pages → Source →
   "GitHub Actions". The current setting could not be read without credentials.

## Verification

- Go tests for assembly:
  - a URL in two feeds yields one file with both feed tags;
  - conflicting fields resolve to the first branch, with a warning;
  - an invalid file, wrong hash, or unknown status is rejected;
  - output is identical across runs, and stale files are removed.
- Existing checks: `go test -race ./...`, `go vet ./...`, module tidiness,
  workflow YAML and shell syntax.
- Local build against the real branches: 56 entries from the current 61 files.
- The generated taxonomy data has exactly the same names, slugs, and order as
  `classify.StateDefinitions()` and `classify.AreaDefinitions()`.
- Browser check of every item in "Page behaviour", in both themes, with the
  keyboard, and with JavaScript disabled.
- First `site.yml` run: the deployed page loads under the `/rssreviewer/`
  path, and a later `Weekly RSS summaries` run triggers a rebuild.
- Current local result: the real branches assemble 56 entries from 61 files,
  Hugo renders one HTML page, and the fixture browser checks cover filter,
  grouping, URL-state, theme persistence, and the no-JavaScript fallback.

## Known issues and follow-ups (not part of this plan)

- **Blog posts labelled `ga`.** The classifier assigns `Generally Available`
  to almost every blog article and never uses `Other`. Recommended before
  launch: tighten the state description in
  [internal/classify/taxonomy.go](internal/classify/taxonomy.go) so `Generally
  Available` requires an explicit availability announcement, then re-run the
  published weeks.
- **New content is weekly.** For new updates every day, the summary workflow
  needs a daily run of the current week that skips URLs already summarized.
  Today a rerun summarizes every item of the week again.
- **Page size.** At about 28 unique updates a week, the single page reaches
  roughly 1,500 entries in a year. Past that, split the list by year.
