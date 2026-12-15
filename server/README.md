# Movie Stats Server

A small web viewer for the movie library that runs in Docker on the NAS. It
scans the library itself (ffprobe + TMDB + IMDb ratings), keeps its own
SQLite database, and serves a phone-first web app you reach over Tailscale.
It never writes to the library — the mount is read-only. See `PLAN.md` for
the design and the API contract.

## Deploy (Synology)

Docker builds the image straight from GitHub, so the NAS needs exactly one
file, `compose.yaml`, and no `.env` or environment variables. The TMDB key
and scan settings are entered in the web UI afterwards.

Over SSH, as a user in the `administrators` group:

```sh
REF=feat/server               # main once merged
DIR=/volume1/docker/moviestats
sudo mkdir -p $DIR && sudo chown $(id -u):$(id -g) $DIR && cd $DIR
curl -fsSLO https://raw.githubusercontent.com/python2121/movie-stats/$REF/server/deploy/compose.yaml
vi compose.yaml               # only if a literal below differs on your NAS
sudo docker compose up -d --build
```

`compose.yaml` has three literals, each with a comment above it:

- **Library mount** `/volume1/Media/movies:/library:ro` — the left side is
  the library's path **on the NAS**, not the Mac's mount. Shared folders live
  under `/volume<N>/<share>`; check with `ls /volume1/Media/movies` (Control
  Panel → Shared Folder shows which volume a share is on).
- **`user: "1026:100"`** — a uid:gid that can read the library. Run
  `id <your user>` over SSH; DSM's first user is usually `1026:100`.
- **`ports: ["47311:8080"]`** — the host port is deliberately obscure (8080 is taken on the NAS); change the left number for another one.

The build context points at the `feat/server` branch; change it to `main`
once the branch is merged.

Then open `http://<nas>:47311`, go to **Settings**, paste your TMDB key (the
same v3 key or v4 read-access token the Mac app uses; themoviedb.org →
Settings → API), press **Test**, then **Save Key**. Saving the first key
starts a scan. The key is stored in the server's own database inside the
`moviestats-data` volume; the API only ever shows its last four characters.
Until a key is saved, only `{tmdb-N}`-tagged files are matched and nothing
gets metadata, and the Library shows a banner pointing at Settings.

The first scan probes every file with ffprobe and can take a while on a large
library; the UI is usable immediately and fills in as it goes (Settings shows
progress, `sudo docker compose logs -f` shows detail). The same folder works
with Container Manager's **Project** feature (Project → Create, path
`/volume1/docker/moviestats`) if you'd rather use the DSM UI than SSH.

### If the build can't fetch the context

Docker clones a git build context with the **host's** `git`, which Synology
DSM and some other NAS systems don't ship (the error mentions `git` or
`exec: "git"`). The repository being private fails the same way. Either
way, put the source next to `compose.yaml` yourself — no git needed:

```sh
curl -fsSL https://github.com/python2121/movie-stats/archive/refs/heads/$REF.tar.gz | tar xz
```

That unpacks to `movie-stats-<ref with / replaced by ->/` (so
`movie-stats-feat-server/` or `movie-stats-main/`). Then edit `compose.yaml`
to build from it:

```yaml
    build:
      context: ./movie-stats-feat-server/server
      dockerfile: deploy/Dockerfile
```

To update, re-run the `curl | tar` (it overwrites in place) and then the
build command below.

## Update

```sh
sudo docker compose build --pull --no-cache && sudo docker compose up -d
```

The branch in `compose.yaml`'s build context picks what gets built
(`feat/server` until the branch is merged, then `main`). The database —
settings and TMDB key included — survives updates (it lives in the
`moviestats-data` volume).

## Settings

Set in the web UI (Settings) and stored in the database:

| Setting            | Default | Meaning |
|--------------------|---------|---------|
| TMDB API key       | none    | TMDB v3 key or v4 read-access token. Without it only `{tmdb-N}`-tagged files are matched, and nothing gets metadata. |
| Rescan every       | 1 hour  | Rescan period. "Rescan Now" triggers one immediately. A change re-arms the timer. |
| ffprobe workers    | 2       | Parallel ffprobe processes (1–8); applies from the next scan. |
| IMDb ratings       | weekly  | IMDb ratings refresh period. |

**Advanced.** The environment variables `TMDB_API_KEY`, `SCAN_INTERVAL`
(Go duration, ≥ 1m), `PROBE_CONCURRENCY` (1–8) and `IMDB_REFRESH` (≥ 1h)
still work, but only as one-time seeds: each is copied into the database on
startup if the database has no value for it yet, and is ignored from then on
(an invalid seed is logged and skipped). A key removed in Settings stays
removed. `LOG_LEVEL` (`debug`/`info`/`warn`/`error`, default `info`) and
`TZ` are read directly. Inside the container `LIBRARY_PATH` (`/library`),
`DATA_PATH` (`/data`), `PORT` (`8080`) and `FFPROBE_PATH` are preset by the
image; override them only when running the binary outside Docker.

## Library permissions

The container user (compose's `user:`) must be able to **read** every file
and folder under the library mount. Find the right ids with `id <user>` over
SSH (on Synology the first admin is usually `1026:100`; on Unraid `99:100`). If files show up as
unreadable or the first scan reports a permission error in the logs, the ids
are wrong. Hidden files, symlinks, `@eaDir`, `#recycle` and `#snapshot` are
skipped.

A scan that suddenly finds no videos at all (the share isn't mounted) is
refused rather than emptying the library; Settings shows the error.

## Data

Everything the server knows is in `/data/moviestats.sqlite` inside the
`moviestats-data` volume: the file inventory, ffprobe results, TMDB metadata,
the IMDb ratings the library uses, the settings and TMDB key, and your
watched / star ratings (which are independent of the Mac app's). Back it up
with:

```sh
docker compose stop && docker compose cp moviestats:/data/moviestats.sqlite . && docker compose start
```

Deleting the volume means a full rescan and re-entering the TMDB key in
Settings; watched state and ratings are lost.

## Tailscale

Install Tailscale on the NAS, then expose the server on your tailnet with
HTTPS (needed for "Add to Home Screen" to behave like an app):

```sh
tailscale serve --bg 47311
```

It's then at `https://<nas-name>.<tailnet>.ts.net`. Nothing is published to
the internet. `tailscale serve` proxies to the host port, so keep the
`ports:` mapping; to keep it off the LAN, change it to `["127.0.0.1:8080:8080"]`.

## Playback

The detail page's Play button hands an `smb://` URL to VLC or Infuse on the
phone. Set the SMB base URL (e.g. `smb://nas/Media/movies`, matching the share
the library mount points into), user and password in Settings; they stay in
the browser's local storage. The password travels inside the URL given to
the player, and VLC keeps stream URLs in its history.

## Development

```sh
cd server
go test ./...
LIBRARY_PATH=/path/to/test/library DATA_PATH=/tmp/moviestats \
  FFPROBE_PATH=../Resources/ffprobe go run ./cmd/moviestats   # key: Settings
node --test web/test/        # frontend playback tests
```

Never point a dev run at the real library's database. The frontend has its
own fixture server under `web/dev/` (`NOKEY=1` starts it with no TMDB key;
the key `good` passes Test).
