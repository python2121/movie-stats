# Movie Stats Server

A small web viewer for the movie library that runs in Docker on the NAS. It
scans the library itself (ffprobe + TMDB + IMDb ratings), keeps its own
SQLite database, and serves a phone-first web app you reach over Tailscale.
It never writes to the library — the mount is read-only. See `PLAN.md` for
the design and the API contract.

## Deploy (Synology)

Docker builds the image straight from GitHub, so the NAS only needs two files:
`compose.yaml` and `.env`. Keep them in a folder on the data volume — the
`docker` shared folder is the DSM convention and is what Container Manager
expects. Synology has no conventional home directory, so every path below is
absolute.

**Until the `feat/server` branch is merged, the server only exists on that
branch**: fetch the files from it and keep `GIT_REF=feat/server` in `.env`
(the example already says so). After the merge, switch both to `main`.

Over SSH, as a user in the `administrators` group:

```sh
REF=feat/server               # main once merged
DIR=/volume1/docker/moviestats
sudo mkdir -p $DIR && sudo chown $(id -u):$(id -g) $DIR && cd $DIR
curl -fsSLO https://raw.githubusercontent.com/python2121/movie-stats/$REF/server/deploy/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/python2121/movie-stats/$REF/server/deploy/.env.example
vi .env                       # TMDB_API_KEY, LIBRARY_PATH, PUID/PGID — see below
sudo docker compose up -d --build
sudo docker compose logs -f   # first scan: walk, TMDB lookups, then ffprobe
```

Filling in `.env` on Synology:

- `LIBRARY_PATH` is the library's path **on the NAS**, not the Mac's mount.
  Shared folders live under `/volume<N>/<share>`; the Mac mounts the share
  `Media` and the movies sit in `movies` inside it, so on a single-volume
  unit that is `/volume1/Media/movies`. Confirm with `ls /volume1/Media/movies`
  (or `/volume2/...` if the share lives on a second volume — Control Panel →
  Shared Folder shows which).
- `PUID` / `PGID`: run `id <your user>` over SSH. DSM's first user is usually
  `1026:100`, not `1000:1000`. The user needs read access to the `Media` share.
- `TMDB_API_KEY`: the same key the Mac app has in Settings.

The folder you chose is also what Container Manager's **Project** feature
takes (Project → Create → set the path to `/volume1/docker/moviestats`; it
reads `compose.yaml` and `.env` from there), if you'd rather manage it from
the DSM UI than SSH. Either way, `.env` is the only place the TMDB key is
stored; it is never committed (`.env` is gitignored).

Open `http://<nas>:8080`. The first scan probes every file with ffprobe
(`PROBE_CONCURRENCY` at a time) and can take a while on a large library; the
UI is usable immediately and fills in as it goes (Settings shows progress).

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
build command below. `GIT_REF` is ignored with a local context.

## Update

```sh
docker compose build --pull --no-cache && docker compose up -d
```

`GIT_REF` in `.env` picks the branch, tag or commit to build (`feat/server`
until the branch is merged, then `main`). The database survives updates (it
lives in the `moviestats-data` volume).

## Configuration

All set in `.env` (see `deploy/.env.example`):

| Variable            | Default   | Meaning |
|---------------------|-----------|---------|
| `TMDB_API_KEY`      | required  | TMDB v3 key or v4 read-access token. Without it only `{tmdb-N}`-tagged files are matched, and nothing gets metadata. |
| `LIBRARY_PATH`      | required  | Host path of the library, mounted read-only at `/library`. |
| `PORT`              | `8080`    | Host port. |
| `PUID` / `PGID`     | `1000`    | User/group the container runs as; `id <user>` on the NAS (Synology: usually `1026:100`). |
| `SCAN_INTERVAL`     | `1h`      | Rescan period (≥ 1m). "Rescan now" in Settings triggers one immediately. |
| `PROBE_CONCURRENCY` | `2`       | Parallel ffprobe processes. |
| `IMDB_REFRESH`      | `168h`    | IMDb ratings refresh period (≥ 1h). |
| `LOG_LEVEL`         | `info`    | `debug`, `info`, `warn`, `error`. |
| `TZ`                | `UTC`     | Log time zone. |
| `GIT_REF`           | `main`    | Branch, tag or commit to build. `feat/server` until merged. |

Inside the container `DATA_PATH` (`/data`), `FFPROBE_PATH` and
`LIBRARY_PATH` (`/library`) are preset; override them only when running the
binary outside Docker.

## PUID / PGID

The container user must be able to **read** every file and folder under
`LIBRARY_PATH`. Find the right ids with `id <user>` over SSH (on Synology the
first admin is usually `1026:100`; on Unraid `99:100`). If files show up as
unreadable or the first scan reports a permission error in the logs, the ids
are wrong. Hidden files, symlinks, `@eaDir`, `#recycle` and `#snapshot` are
skipped.

A scan that suddenly finds no videos at all (the share isn't mounted) is
refused rather than emptying the library; Settings shows the error.

## Data

Everything the server knows is in `/data/moviestats.sqlite` inside the
`moviestats-data` volume: the file inventory, ffprobe results, TMDB metadata,
the IMDb ratings the library uses, and your watched / star ratings (which are
independent of the Mac app's). Back it up with:

```sh
docker compose stop && docker compose cp moviestats:/data/moviestats.sqlite . && docker compose start
```

Deleting the volume just means a full rescan — except for watched state and
ratings, which are lost.

## Tailscale

Install Tailscale on the NAS, then expose the server on your tailnet with
HTTPS (needed for "Add to Home Screen" to behave like an app):

```sh
tailscale serve --bg 8080
```

It's then at `https://<nas-name>.<tailnet>.ts.net`. Nothing is published to
the internet. `tailscale serve` proxies to the host port, so keep the
`ports:` mapping; to keep it off the LAN, set `PORT=127.0.0.1:8080` in `.env`.

## Playback

The detail page's Play button hands an `smb://` URL to VLC or Infuse on the
phone. Set the SMB base URL (e.g. `smb://nas/Media/movies`, matching the share
that `LIBRARY_PATH` points into), user and password in Settings; they stay in
the browser's local storage. The password travels inside the URL given to
the player, and VLC keeps stream URLs in its history.

## Development

```sh
cd server
go test ./...
LIBRARY_PATH=/path/to/test/library DATA_PATH=/tmp/moviestats \
  FFPROBE_PATH=../Resources/ffprobe TMDB_API_KEY=… go run ./cmd/moviestats
node --test web/test/        # frontend playback tests
```

Never point a dev run at the real library's database. The frontend has its
own fixture server under `web/dev/`.
