# MVP Plan: Per-Update Tags & Comments + Weekly Newsletter

## Scope

1. **Per-update tags & comment (Option A):** Generate topic tags and a short comment alongside each update's summary in the existing Nemotron call, stored in `content/updates/<sha256>.md` on each `rss/*` branch.
2. **Multi-source weekly newsletter generator:** A deterministic Go CLI (`cmd/generate-newsletter`) that reads a week's updates from configured `rss/*` branches, deduplicates by URL (merging tags), and renders a Markdown newsletter. No LLM required.
3. **Dedicated newsletter workflow (Approach 2):** `.github/workflows/weekly-newsletter.yml` runs on Mondays at `06:00` UTC (after the 3 `weekly-rss-summaries.yml` batches) and on `workflow_dispatch`, publishing `<id>/<YYYY-Www>.md` to an orphan `newsletters` branch.

---

## Implementation (Phase 1 → 2 → 3)

### Phase 1: Per-Update Tags & Comment (`internal/weeklyrss`, `internal/sitecontent`)

- **`internal/weeklyrss/updates.go`**
  - Add `Comment string` (`yaml:"comment,omitempty"`) to `UpdateDocument`.
  - Relax `validateUpdateDocument` from `len(Tags) == 2` to `len(Tags) >= 2`: keep `Tags[0]` (Laya area) and `Tags[1]` (`rss/<feed-id>`), allow up to 5 lowercase kebab-case deduplicated topic tags in `Tags[2:]`. Keep `Comment` optional so existing archived files remain valid.
  - Replace the summarizer callback return value with `UpdateAnnotation{Summary, Comment, Tags}` in `PersistUpdateDocuments` / `newUpdateDocument`.
- **`internal/weeklyrss/generator.go` & `cmd/generate-weekly-rss/main.go`**
  - Update the single Nemotron call per announcement to return JSON `{"summary": "...", "comment": "...", "tags": ["..."]}` (normalize/cap tags; retry on malformed JSON).
- **`internal/sitecontent/assemble.go`**
  - Keep Hugo site assembly working with `Comment` and `Tags[2:]` without extra conflict warnings (keep Hugo's site `tags` as `[area, ...feedIDs]` for MVP).

### Phase 2: Multi-Source Newsletter Generator (`configs/`, `internal/newsletter/`, `cmd/generate-newsletter/`)

- **`configs/newsletters.json`** (strict JSON):
  ```json
  {
    "newsletters": [
      {
        "id": "azure-weekly",
        "title": "Azure Weekly Digest",
        "sources": ["*"]
      }
    ]
  }
  ```
  (`sources` accepts explicit `rss/*` branch names or `"*"` for all.)
- **`internal/newsletter/`**
  - Load config (`DisallowUnknownFields`).
  - Load the target week's `UpdateDocument`s from each selected branch via `weeklyrss.LoadUpdateDocuments`.
  - Deduplicate across feeds by `SourceURL`: merge `Tags` (deduplicated) and pick the first branch alphabetically for canonical `Summary`/`Comment`.
  - Group by area (`Tags[0]`), sort by date/title, and render Markdown with each item's linked `Title`, `Status`, `Tags`, `Summary`, and `Comment`.
- **`cmd/generate-newsletter/main.go`**
  - Flags: `--config`, `--week` (`YYYY-Www`), `--output-dir`, repeatable `--source branch=path` (same pattern as `cmd/build-site-content`), optional `--newsletter <id>`.
  - Writes `<output-dir>/<id>/<week>.md`.

### Phase 3: Newsletter Workflow (`.github/workflows/weekly-newsletter.yml`)

- **Triggers:** `schedule: "0 6 * * 1"` + `workflow_dispatch` (`week_number`, `iso_year`, `newsletter`).
- **Concurrency:** `group: weekly-newsletter`, `cancel-in-progress: false`; `permissions: contents: write`.
- **Steps:**
  1. Resolve ISO week (same bash logic as `weekly-rss-summaries.yml`).
  2. Fetch `+refs/heads/rss/*:refs/remotes/origin/rss/*` and attach temporary detached worktrees (same pattern as `scripts/assemble-site.sh`, cleaned up via `trap`).
  3. Build and run `./cmd/generate-newsletter` targeting a publish worktree checked out to `newsletters` (or `git switch --orphan newsletters` on first run).
  4. Commit and push to `origin/newsletters` only when `git diff --cached --quiet` reports changes.

---


## Verification

- Unit tests:
  - `internal/weeklyrss`: legacy 2-tag/no-comment decoding, new `comment` + `tags[2:]` round-trip/validation, JSON response parsing.
  - `internal/sitecontent`: `Assemble` compatibility with `comment` and extra `tags`.
  - `internal/newsletter`: multi-branch load, URL deduplication + tag merge, deterministic Markdown output, empty week.
- Commands (from `reviewer` root):
  ```sh
  go mod tidy && git diff --exit-code -- go.mod go.sum
  go vet ./...
  go test -race ./...
  ```
- End-to-end check: run `weekly-newsletter.yml` via `workflow_dispatch` and verify `<id>/<YYYY-Www>.md` on the `newsletters` branch.
