# Movie Stats Server — build plan

A self-contained, read-mostly web viewer of the movie library that runs in a
container on the NAS, scans the library itself (no dependency on the Mac or
its database), and is reached from a phone over Tailscale. This document is
the contract between the people/agents building it. Read it fully before
touching code.

## 1. Goals and non-goals

Goals
- Runs on the NAS next to the library, reads `/library` read-only, keeps its
  own small SQLite database in `/data`.
- Derives everything from disk + TMDB + IMDb: file inventory, ffprobe tech
  metadata, classification (4K Remux / 1080p Encode / …), TMDB metadata,
  IMDb rating, sidecar subtitles, extras.
- Mobile-first web UI with the same information the iPhone app shows:
  library list with search/sort, detail with tech chips, poster wall,
  insights. No playback (removed 2026-12-15).
- Own personal-rating state (write endpoint). It is independent of the
  Mac's; no sync in v1. No watched state.
- As light as possible: one static Go binary, vanilla HTML/CSS/JS with no
  build step, Alpine runtime image with a static ffprobe. Target final image
  < 90 MB, idle RSS < 50 MB.
- Deployable with one `docker compose up -d --build` that pulls the code
  from GitHub.

Non-goals (v1)
- Renaming, deleting, importing, cleanup — the Mac app owns writes to disk.
- Manual TMDB match picking in the UI. Unmatched files are shown as such.
- iPad/desktop layouts beyond "it also works". Phone first.
- Reading the Mac's snapshot or database.

## 2. Language and stack decision

- **Backend: Go 1.23**, `CGO_ENABLED=0`. SQLite via `modernc.org/sqlite`
  (pure Go, no cgo, static binary, trivially cross-compiles for amd64 and
  arm64 NAS boxes). Standard library `net/http` (Go 1.22+ pattern routing),
  `encoding/json`, `embed` for the web assets. No web framework, no ORM.
  Allowed third-party deps: `modernc.org/sqlite` only. Ask before adding
  anything else.
- **Frontend: vanilla ES modules + one CSS file**, served from `embed.FS`.
  No framework, no bundler, no npm at runtime. Hash routing. Charts are
  inline SVG/CSS bars, no chart library. System font stack.
- **Media probing: ffprobe** copied from the `mwader/static-ffmpeg` image
  into the runtime stage. Not installed via apk (pulls the whole ffmpeg
  dependency tree).
- **Why not Swift on Linux** (the shared-core option): the runtime image
  would be 3–5× larger and the build stage ~2 GB; the pure logic being
  ported is ~1k lines and is pinned by the existing Swift tests, which we
  port alongside. Fidelity to the Swift logic is a hard requirement — see §5.

## 3. Repository layout

```
server/
  PLAN.md                     this file
  README.md                   deploy + operate (compose, Settings, Tailscale)
  go.mod  go.sum              module github.com/python2121/movie-stats/server
  cmd/moviestats/main.go      flag/env parsing, wiring, graceful shutdown
  internal/
    config/                   env → Config struct, defaults, validation (all optional)
    settings/                 user-editable settings in the db (TMDB key, scan tunables)
    scan/                     walk + change detection + probe scheduling + rescan loop
    probe/                    ffprobe exec + JSON parse → MediaInfo (port of MediaProbe.swift)
    media/                    pure logic ports (no I/O):
      classifier.go           MovieClassifier + MovieType + Resolution
      labels.go               MediaLabels (codec/lang/channel/bitrate/runtime strings)
      titleparser.go          TitleParser (filename → title, year)
      subtitles.go            SubtitleClassifier.parse + extensions + folder aliases
      filename.go             tmdb id / {edition-X} / [qualityTag] / part number extraction
      similarity.go           TitleSimilarity (normalize, &/and folding, Levenshtein ≥0.80)
      scanner_rules.go        movieExtensions, extrasFolderNames, sample rule
    store/                    SQLite open/migrate + all queries (schema §4)
    tmdb/                     client: details(+release_dates), search, preferredReleaseDate
    imdb/                     ratings tsv.gz streaming loader
    rows/                     MovieRow grouping + sort modes (port of MovieRow.swift)
    api/                      HTTP handlers, JSON types (§7), static file serving
  web/                        embedded frontend (§8)
    index.html  app.css  manifest.webmanifest
    js/  app.js router.js api.js views/*.js format.js
    icons/ icon-192.png icon-512.png apple-touch-icon.png
  deploy/
    Dockerfile
    compose.yaml
```

## 4. Database (SQLite, `/data/moviestats.sqlite`, WAL)

Keep column names aligned with the Mac schema where the concept is the same
so queries/people can move between the two. `rel_path` is the file path
relative to the library root — the UI only ever sees relative paths.

```
files        rel_path TEXT PK, filename, size INT, mtime REAL, first_seen_at REAL,
             last_seen_at REAL, parsed_title, parsed_year INT,
             tmdb_id INT, match_source TEXT ('path'|'search'|NULL),
             edition TEXT, quality_tag TEXT, part_number INT,
             -- ffprobe (NULL until probed):
             width, height, duration REAL, bitrate INT, video_codec, container,
             pix_fmt, is_10bit INT, hdr_format, has_dolby_vision INT,
             video_tracks, audio_tracks, subtitle_tracks INT,
             audio_codecs, audio_channels, audio_languages,
             subtitle_codecs, subtitle_languages TEXT (comma-joined),
             movie_type TEXT, probed_at REAL, probe_error TEXT
tmdb_movies  tmdb_id INT PK, title, original_title, release_date (preferred, §6),
             year INT, runtime INT, overview, tagline, poster_path, backdrop_path,
             vote_average REAL, vote_count INT, imdb_id TEXT, genres_json,
             companies_json, countries_json, languages_json, collection_json,
             fetched_at REAL
imdb_ratings imdb_id TEXT PK, rating REAL, votes INT
imdb_meta    id INT PK CHECK(id=1), last_downloaded_at REAL, entry_count INT
subtitle_files rel_path TEXT PK, movie_rel_path TEXT NULL, language, descriptor,
             is_sdh INT, is_forced INT, format TEXT
extras       rel_path TEXT PK, parent_movie_rel_path TEXT NULL, parent_tmdb_id INT,
             category TEXT, filename, size INT, added_at REAL
user_state   tmdb_id INT PK, watched_at REAL, personal_rating INT   -- keyed by movie, not file;
             watched_at is legacy (kept for additive-only migrations, never read or written)
meta         key TEXT PK, value TEXT      -- last_scan_at, schema_version, …
settings     key TEXT PK, value TEXT NOT NULL  -- tmdb_api_key, scan_interval,
             probe_concurrency, imdb_refresh (user-editable, §7.1)
```

Migrations: additive only, same rule as the Mac (`ALTER TABLE ADD COLUMN`
from a list). Never drop.

Implemented additions (Builder A): `files.search_attempted_at REAL` — a file
whose title search found no confident match isn't searched again for 7 days
(network failures don't count as an attempt). All `files` columns live in the
additive migration list in `internal/store/store.go`.

## 5. Logic ports — fidelity rules

Each `internal/media` file is a port of a named Swift file in
`Sources/MovieStatsCore/Services/` or `Models/`. Rules:

- Read the Swift source **and** its test file in `Tests/MovieStatsTests/`
  first. Port every test case into the Go `_test.go` file for that package.
  The Go tests must pass with the same expected outputs.
- Specific items that are easy to get wrong (see CLAUDE.md §6):
  - `MovieClassifier`: long-side resolution thresholds 3000/1700/1100, remux
    codec set, 15 GiB / 30 GiB remux floors.
  - `SubtitleClassifier.parse`: multi-token `hearing impaired` scan before
    the per-token loop; `hi` is **not** SDH (Hindi); `.idx/.sub` are
    subtitles; folder aliases set.
  - `TitleParser`: best-effort; port as-is including its quirks, don't
    "improve" it.
  - `TMDBService.tmdbID(fromPath:)`: `{tmdb-N}` lookup walks the file name
    and ancestor directories up to (not including) the library root.
  - `TMDBMovieDetail.preferredReleaseDate`: earliest of release types 1/2/3
    across all countries; year derives from it.
  - `MatcherModel.Row.isConfidentMatch` (in `Sources/MovieStats/MatcherModel.swift`):
    exact title+year (case-insensitive, `&`/`and` folded) OR Levenshtein
    similarity ≥ 0.80 with identical year; **year required on both sides**;
    any filename containing `sample` never matches.
  - `DirectoryScanner.extrasFolderNames` includes `sample`/`samples`;
    videos under an extras folder are extras, not movies.
  - `MovieRow.build` grouping and the nine sort modes; `bestMovieType`,
    `qualityVariantCount`, `isMultiPart`.
  - `MediaLabels`: exact strings (chips must read the same as on the Mac).
- `probe` is a port of `Sources/MovieStats/Services/MediaProbe.swift`:
  same ffprobe arguments, same stream/side-data interpretation for 10-bit,
  HDR10/HLG, Dolby Vision, channel counts, language tags.

## 6. Scan pipeline

1. **Walk** `/library` (follow no symlinks). Classify each entry:
   movie video (movie extension, not under an extras folder, not `sample`),
   extra (video under an extras folder), subtitle (subtitle extension),
   other (ignored). Skip hidden entries.
2. **Reconcile** into `files` / `extras` / `subtitle_files`: upsert by
   `rel_path`; a row whose file is gone is deleted. `first_seen_at` is set
   once. A file whose `size` or `mtime` changed gets `probed_at = NULL`.
   Subtitle and extras attribution mirrors the Mac: walk up to the first
   directory directly containing a movie video, basename-prefix match →
   sole video → NULL.
3. **Identify**: `tmdb_id` from `{tmdb-N}` in the path (`match_source =
   'path'`). Otherwise parse title/year; if both present, one TMDB search
   and accept only a confident match (`'search'`). Otherwise leave NULL.
   Also extract edition / quality tag / part number from the filename.
4. **Fetch TMDB details** for any `tmdb_id` missing from `tmdb_movies` (or
   older than 30 days). Serialise requests; respect 429 with backoff.
5. **Probe** rows with `probed_at IS NULL`, probe-concurrency setting workers
   (default 2 — NAS CPUs are small). Store `probe_error` on failure and
   still stamp `probed_at` so a broken file isn't retried every pass.
   Classify after probing.
6. **IMDb**: if `imdb_meta.last_downloaded_at` is older than the IMDb-refresh
   setting (default 720h) or there are referenced `imdb_id`s with no rating row and
   the last download is > 24h old, stream `title.ratings.tsv.gz` and keep
   **only rows whose id is referenced by `tmdb_movies`**. Keeps the db at a
   few MB instead of 60.
7. Record `last_scan_at`. Expose progress (`scanning`, `probed/total`)
   via `/api/status`.

Triggers: at startup, every scan-interval setting (default 24h; §7.1), and `POST
/api/scan`. Requests coalesce: a scan requested while one runs sets a
"run again" flag; never two walks at once. A walk that finds **zero** video
files when the previous scan found some aborts with an error instead of
reconciling the library away (unmounted share protection, same as the Mac).

Implemented details (Builder A):
- A video whose filename contains `sample` (outside an extras folder) is
  tracked as an extra with category `Sample`, mirroring the matcher's sample
  guard. Videos under an extras folder get the folder name as category
  (`ExtrasScanner.category`).
- The walk also skips NAS housekeeping folders (`@eaDir`, `#recycle`,
  `#snapshot`, `lost+found`) and non-regular files (symlinks).
- An extra the attribution rule leaves unattributed (a wrapper holding
  several quality variants) takes `parent_tmdb_id` from the `{tmdb-N}` in its
  path, so its Featurettes/ etc. still show on the movie.
- An ffprobe that can't be run at all (missing binary) aborts the probe pass
  without stamping `probe_error`, so files aren't marked broken; the error
  shows as `lastError`.
- `{tmdb-N}` is looked up in the filename, then each ancestor folder (§5);
  the Swift original checks the basename only. Search matching uses the
  first search result and the search-endpoint year, like `SmartImportScanner`.

Implemented details (final pass):
- **Removals are verified, not blind** (the Mac's
  `replaceAll(_:verifyingRemovalsUnder:)`, CLAUDE.md §6.18). The walk logs and
  skips a subfolder it can't read; without this, every row beneath it was
  deleted and came back on the next pass with a fresh `first_seen_at` and a
  re-probe. Now each of the three reconciles (`files`, `extras`,
  `subtitle_files`) asks `scan.stillOnDisk` before deleting a row the walk
  didn't report: the file is `lstat`ed, and the row survives if it is a
  regular file that `classify` would still catalogue as the same kind. A
  permission error counts as "still there" — a `chmod 000` folder fails stat
  on everything beneath it, which is exactly the case being guarded. Only a
  definite not-exist (ENOENT / ENOTDIR) deletes. A spared row keeps its old
  `last_seen_at`. `subtitle_files` is therefore an upsert-plus-sweep like
  `extras`, not the Mac's wholesale rebuild. `TestUnreadableSubfolderKeepsRows`
  pins it (skipped as root, which ignores directory modes).

## 7. HTTP API (JSON, all under `/api`)

Relative paths everywhere; sizes in bytes; times as RFC 3339 UTC strings or
null; ids: a movie row id is `"t<tmdbId>"` for matched movies or
`"f<base64url(rel_path)>"` for unmatched files.

```
GET  /api/status
     { libraryRoot: "/library", movieCount, fileCount, unmatchedCount,
       lastScanAt, scanning: bool, probe: {done, total},
       imdbUpdatedAt, tmdbConfigured: bool, version }

GET  /api/movies?sort=<mode>&q=<text>&type=<MovieType>
     sort modes (exact strings): size, title, rating, myRating, bitrate,
       runtime, year, added     (default: size)
     → [ MovieSummary ]
     MovieSummary { id, tmdbId|null, title, year|null, posterPath|null,
       imdbRating|null, imdbVotes|null, tmdbRating|null, runtime|null,
       genres: [string], bestType|null, movieTypes: [string],
       hdrFormats: [string], dolbyVision: bool, is10Bit: bool,
       resolution|null ("2160p"…), videoCodec|null (label),
       totalSize, fileCount, qualityVariantCount, isMultiPart,
       addedAt, personalRating|null, bitrate|null }

GET  /api/movies/{id}
     → MovieDetail = MovieSummary + { overview, tagline, originalTitle,
       releaseDate, backdropPath, companies: [string], countries: [string],
       collection: {id, name, posterPath}|null, imdbId|null,
       files: [ FileInfo ], subtitles: [ SubtitleInfo ], extras: [ ExtraInfo ] }
     FileInfo { relPath, filename, size, movieType, resolution, width, height,
       durationLabel, bitrateLabel, videoCodec, container, pixFmt, is10Bit,
       hdrFormat, dolbyVision, audioSummary, subtitleSummary,
       audioTracks: [{codec, channels, language}], subtitleTracks: [{codec, language}],
       edition, qualityTag, partNumber, probedAt, probeError }
     SubtitleInfo { relPath, filename, language, descriptor, sdh, forced, format }
     ExtraInfo { relPath, filename, category, size }

POST /api/movies/{id}/rating    body {rating: 0..5}    → MovieSummary (0 clears)
POST /api/scan                  → 202 {scanning: true}
GET  /api/insights
     { decades: [{label, count}], genres: [{label, count}],
       types: [{label, count}], imdbHistogram: [{label, count}],
       totalSize, hdrCount, dolbyVisionCount }
GET  /api/unmatched → [ {relPath, filename, parsedTitle, parsedYear, size} ]
```

Errors: `{error: "message"}` with 4xx/5xx. CORS not needed (same origin).
Everything else (`/`, `/js/…`, `/app.css`, …) is served from the embedded
`web/` with sensible cache headers (`no-cache` for `index.html`,
`max-age=31536000` for assets referenced with `?v=<version>`).

### 7.1 Amendments (implemented; these are part of the contract)

- **Row ids.** `t<tmdbId>` for a matched movie's standard edition; a
  non-empty edition gets its own row (rows group by tmdb id + edition), id
  `t<tmdbId>.<base64url(lowercased, trimmed edition)>`. Unmatched:
  `f<base64url(rel_path)>`. base64url is **unpadded** (RawURLEncoding) when
  emitted; padded and unpadded are both accepted on input.
- **`/api/movies` includes unmatched files** as rows with `tmdbId: null`
  (title = parsed title, else filename; year = parsed year).
- **MovieSummary additions:** `edition` (string|null), `partCount` (distinct
  part numbers), `firstRelPath` (rel path of the first file in the row's
  quality-major order, i.e. the best file / part 1).
- **MovieSummary `searchText`:** everything `q` matches — TMDB title,
  original title, and every file's filename and parsed title — lowercased,
  de-duplicated and newline-joined. The server's `q` filter is a substring
  match over it, and the web UI filters its cached list with it (§8).
- **`/api/status` addition:** `lastError` (string|null) — the last scan's
  error, e.g. the empty-walk refusal when the share isn't mounted.
  `probe` is `{done: files probed (incl. failures), total: files}`.
- **`/api/unmatched`** rows carry `id` (the `f…` row id).
- **Rating on an unmatched row → 409** `{error}`: user state is keyed by
  TMDB id. 400 on a missing/invalid body.
- **No watched state.** Removed from the API and UI: no `watched` endpoint,
  sort mode, query param, `watchedAt`, or `insights.watched`.
- **FileInfo tracks:** `codec` and `channels` are display labels
  (`TrueHD`, `7.1`; `channels` omitted for subtitles), `language` is the raw
  code ffprobe reports (`eng`, `und`). `audioSummary` / `subtitleSummary`
  are the Mac `MediaLabels` strings (null until probed or on probe error).
  SubtitleInfo `language` is the ISO 639-1 code from `SubtitleClassifier`.
- **Insights:** `imdbHistogram` labels are exactly `<5`, `5–6`, `6–7`,
  `7–8`, `8–9`, `9+` (en dash), in that order, counted per row. `types` is
  each row's best type (`Unknown` when unprobed), in classifier order.
  `genres` is every genre, count descending. All counts are per row.
- **Filters:** `type=Unknown` selects rows with no probed type; `q`
  matches TMDB title, original title, filename and parsed title
  (case-insensitive substring). Unknown `sort` → 400.
- **Settings (no env vars required).** The TMDB key, scan interval, probe
  concurrency and IMDb refresh live in the `settings` table
  (`internal/settings`), edited from the web UI. Defaults when unset: no
  key, `24h`, `2`, `720h` (were `1h` and `168h` until 2026-12-15;
  databases that already store a value keep it — defaults only fill keys
  the table has never held). The env vars `TMDB_API_KEY`, `SCAN_INTERVAL`,
  `PROBE_CONCURRENCY`, `IMDB_REFRESH` are optional one-time seeds, copied
  in only for a key the table has never held; a key cleared in the UI is
  stored as `""` so it isn't re-seeded. Invalid seeds are logged and
  skipped — nothing is fatal at startup. The scanner reads the values at
  the start of every pass; the TMDB client reads the key per request.
  ```
  GET  /api/settings
       { tmdbKeySet: bool, tmdbKeyHint: "…ab08"|null (last 4), scanInterval: "24h",
         probeConcurrency: 2, imdbRefresh: "720h" }      -- never the full key
  PUT  /api/settings   body: any subset of
       { tmdbApiKey, scanInterval, probeConcurrency, imdbRefresh }
       tmdbApiKey "" clears it; scanInterval ≥ 1m, imdbRefresh ≥ 1h (Go
       durations, echoed as "30m"/"3h"), probeConcurrency 1–8.
       → the GET shape; 400 {error} on bad input (nothing is written).
       Side effects: a changed interval re-arms the timer (from the end of
       the last pass); saving a key when none was set triggers a scan.
  POST /api/settings/tmdb/test   body {tmdbApiKey} or empty (= stored key)
       → { ok: bool, error: string|null }  -- GET /3/configuration, v3 query
       param or v4 bearer by the usual length heuristic; always 200.
  ```
  `/api/status` keeps `tmdbConfigured` (true when a key is stored). TMDB
  transport errors have the key redacted (`*url.Error` quotes the request
  URL, which carries a v3 key).
- **index.html:** every `__VERSION__` is replaced with the version string
  `/api/status` reports. Builds without a stamped version report
  `dev-<hash of the embedded web assets>`, so the `?v=` cache-buster changes
  whenever the assets do. `index.html` and `manifest.webmanifest` are
  `no-cache`; any asset requested with `?v=` is
  `public, max-age=31536000, immutable`; everything else `no-cache` with an
  ETag.

## 8. Frontend

Single page, hash routes: `#/library` (default), `#/movie/<id>`,
`#/posters`, `#/insights`, `#/settings`, `#/unmatched`. Bottom tab bar
(Library, Posters, Insights, Settings): full-width at ≤ 640 px; wider, a
centered floating bar (max 480 px, rounded, inset above the safe area).
Content column max 960 px, centered. Respect `prefers-color-scheme`
with explicit light/dark tokens on `:root`; 16 px gutters; no horizontal
scroll; safe-area insets. Installable: `manifest.webmanifest`
(`display: standalone`), apple-touch-icon, theme-color. Icons derive from
`Resources/AppIcon.png` (use `sips` to resize).

Screens
- **Library**: search field, sort picker (the eight modes), type filter
  chips — all applied in the browser (`js/library-cache.js`): the full list
  is fetched once (`?sort=size`) and shared with Posters, search is every
  whitespace-separated term as a substring of `searchText`, at most once
  per frame, and the other sorts stable-sort the size order with the
  `internal/rows` comparators (title/added ties use `firstRelPath` for the
  server's group order). Refetched when `/api/status` shows a different
  `lastScanAt` (checked on view show, at most every 30 s, or right after
  Settings sees a scan finish); a rating POST patches its row in place.
  Row: poster thumb (TMDB `w92`), title, year, chips (best type, resolution,
  HDR/DV, IMDb rating), size. Virtualise nothing — one DOM node per movie,
  kept by id and reused across filters; new nodes are built in
  `requestAnimationFrame` chunks.
- **Detail**: backdrop/poster, title/year/runtime/genres, overview,
  IMDb + TMDB ratings, 1–5 stars (POST), per-file tech
  cards (every FileInfo field that is non-null, as chips/labels), subtitles
  list, extras list, collection line.
- **Posters**: adaptive grid of `w342` posters, tap → detail, same sort/filter
  state as Library.
- **Insights**: decades, genres, types, IMDb histogram as horizontal bar
  lists (inline SVG or CSS width), totals.
- **Settings**: TMDB key (test/save/remove), scan interval (1h–7d),
  ffprobe workers and IMDb refresh (daily–90 days) — all server-side (§7.1);
  Rescan now button with status, IMDb/last-scan info, version, unmatched
  count → `#/unmatched`.
- Images come straight from `https://image.tmdb.org/t/p/<size><posterPath>`;
  `loading="lazy"`; a neutral placeholder when `posterPath` is null.
  Displayed images load without CORS. Only the detail page's ambient
  sampler uses CORS, at `w300`/`w154`, sizes nothing else displays: iOS
  Safari fails a CORS load served from a no-CORS cache entry.
- Page transitions (added 2026-12-15): moving between depths (list or
  poster wall ↔ detail, settings ↔ unmatched) runs a same-document view
  transition. Phones (≤640px) get an iOS-style push/pop, wider screens a
  short fade, and the poster flies between the row and the detail hero.
  Tab switches stay instant. Skipped under Reduce Motion, in browsers
  without `startViewTransition`, and when the browser already animated a
  back swipe (`PopStateEvent.hasUAVisualTransition`). The detail hero
  renders at once from the cached list summary so the poster has a target.
  `history.scrollRestoration` is manual because the router restores scroll
  itself.

Code rules: ES modules, no globals beyond `app.js`, `fetch` wrapper in
`api.js` with error toast, `format.js` for bytes/duration/date. Keep each
view in its own module. No inline event handlers.

## 9. Playback hand-off

Playback hand-off was removed on 2026-12-15.

## 10. Container and deploy

`deploy/Dockerfile` (multi-stage):
```
FROM golang:1.23-alpine AS build
  WORKDIR /src ; COPY go.mod go.sum ./ ; RUN go mod download
  COPY . . ; RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(git describe --always 2>/dev/null || echo dev)" -o /out/moviestats ./cmd/moviestats
FROM mwader/static-ffmpeg:7.1 AS ffmpeg
FROM alpine:3.20
  RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 1000 app
  COPY --from=ffmpeg /ffprobe /usr/local/bin/ffprobe
  COPY --from=build /out/moviestats /usr/local/bin/moviestats
  USER app ; VOLUME /data ; EXPOSE 8080
  HEALTHCHECK CMD wget -qO- http://127.0.0.1:8080/api/status || exit 1
  ENTRYPOINT ["moviestats"]
```
Note the build context is the `server/` directory, so the Dockerfile lives
in `deploy/` but is referenced with `dockerfile: deploy/Dockerfile`.
Multi-arch: nothing to do — `docker compose build` on the NAS builds for the
NAS's own architecture; Go and the alpine/ffmpeg images are both amd64+arm64.

`deploy/compose.yaml` has no `environment:` block and no `${VAR}`
substitutions — the install is one file with three editable literals, each
commented: the library bind mount (`/volume1/Media/movies:/library:ro`),
`user: "1026:100"`, `ports: ["47311:8080"]`, plus the build context
`https://github.com/python2121/movie-stats.git#feat/server:server` (switch to
`main` after the merge). The TMDB key and scan settings are entered in the
UI (§7.1). There is no `.env`.

Config env vars (all read in `internal/config`, all optional): `LIBRARY_PATH`
(default `/library`), `DATA_PATH` (`/data`), `PORT` (8080), `FFPROBE_PATH`
(`ffprobe` on PATH), `LOG_LEVEL`; the image presets the first four. The
seeds `TMDB_API_KEY`, `SCAN_INTERVAL`, `PROBE_CONCURRENCY`, `IMDB_REFRESH`
are described in §7.1.

Implemented deviations (Builder A): the build stage takes `ARG VERSION`
(default `dev`) instead of `git describe` — the golang image has no git and a
subdirectory build context has no `.git`, so `git describe` would always have
produced `dev`; unstamped builds fall back to `dev-<asset hash>` (§7.1). The
runtime stage creates `/data` world-writable so the named volume works for any
compose `user:`, sets `LIBRARY_PATH`/`DATA_PATH`/`PORT`/`FFPROBE_PATH`
defaults, and gives the healthcheck an interval/start period. `go.mod` says `go 1.23.0` (what `go mod tidy` writes);
`modernc.org/sqlite` is pinned at v1.38.2, the newest that still builds with
Go 1.23 (later releases need 1.24–1.26).

## 11. Testing and quality gates

- `go vet ./... && go test ./...` must pass. Every `internal/media` package
  has ported tests (§5). `store` tests use a temp db. `scan` has a test that
  builds a temp library tree (movie folders with `{tmdb-N}`, Subs/, an
  Extras/ folder, a sample, a loose root file) and asserts the reconcile
  output, with probe and TMDB stubbed via interfaces.
- `api` has handler tests against a seeded store (status, list sort/filter,
  detail, rating round-trip, id encoding).
- The frontend has no test suite; `node --check` every file under `web/js`.
- `gofmt` clean. No `panic` outside `main`. Context cancellation threaded
  through scan/probe/HTTP so `SIGTERM` stops cleanly.
- Code style follows the repo: terse, comments only for non-obvious *why*.
- Docker cannot be built on the dev Mac (no Docker installed); the
  Dockerfile and compose must be reviewed line-by-line and will be first
  exercised on the NAS.

## 12. Work split

- **Builder A (backend)**: everything in `server/` except `web/`: Go module,
  `internal/*`, `cmd/`, tests, `deploy/`, `README.md`. Serves `web/` via
  `embed.FS` (`//go:embed web` from a package at `server/` root, e.g.
  `server/web.go`, so the embed path is valid even before Builder B lands;
  commit a placeholder `web/index.html` if needed, which B will overwrite).
- **Builder B (frontend)**: everything in `server/web/`, developed against
  §7 with a local fixture (`web/dev/fixtures.json` + a 10-line
  `web/dev/serve.mjs` node static server with `/api` stubs) that is **not**
  embedded (keep `dev/` out of the embed pattern: embed `web/index.html`,
  `web/app.css`, `web/js`, `web/icons`, `web/manifest.webmanifest`).
- **Reviewer (Opus)**: reviews both against this plan and CLAUDE.md,
  runs all gates, fixes defects it confirms, reports anything it left.
- **Final pass (Fable)**: independent verification + fixes, final gate run.

Any deviation from §7 (the API contract) must be written into this file by
whoever makes it, in the same change.
