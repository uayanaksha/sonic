# sonic

A self-hosted music **radio**. Point it at a volume of music organized into
top-level folders ("categories") and it serves:

- `/` — an HTML index of every category.
- `/{category}` — a player page for that category, with a live **now-playing** title.
- `/stream/{category}` — a continuous, shuffled, **shared** audio stream: everyone
  listening to a category hears the same song at the same moment, like an FM station.
- `/now/{category}` — JSON `{"title": "..."}` of the current track (from Icecast
  metadata); the player page polls this every few seconds.

## How it works

A single container runs three processes under `supervisord`:

```
listener ──HTTP──▶ sonic (Go, :8080)  ──reverse-proxy──▶ Icecast (127.0.0.1:8000)
                     /                                          ▲
                     /{category}                                │
                     /stream/{category}                Liquidsoap (one source +
                                                        output per category, reads
                                                        /music/<category>, random,
                                                        decodes any format → MP3)
```

Icecast is bound to localhost and reached only through the Go proxy, so audio is
single-port and same-origin. The Go server listens on **8080**. Public TLS is
handled by a bundled **Caddy** reverse proxy (see Compose below), which serves
HTTP on `:80` and automatic HTTPS on `:443`. If you already run your own reverse
proxy, you can instead expose `:8080` directly and point your proxy at it.

Categories are discovered from the **top-level** directories of the music volume.
A category is any top-level folder containing at least one audio file (searched
recursively; `.mp3 .flac .m4a .aac .ogg .opus .wav .wma`). Example:

```
/music/Rock/...          -> station "Rock"      (/rock)
/music/Lo-Fi Beats/a/b/  -> station "Lo-Fi Beats" (/lo-fi-beats)
/music/empty/            -> ignored (no audio)
```

## Run

### Docker Compose (recommended)

Brings up **sonic + Caddy**. Caddy is the public entry point and terminates TLS;
sonic is internal-only.

```sh
cp .env.example .env            # set passwords, SONIC_DOMAIN, ACME_EMAIL
SONIC_MUSIC_PATH=/srv/music docker compose up -d --build
```

- `SONIC_DOMAIN` — your public domain (DNS A/AAAA → this host) for automatic
  HTTPS; `localhost` for local testing; `:80` for plain HTTP on a bare IP.
- `ACME_EMAIL` — Let's Encrypt contact (used only with a real domain).
- `SONIC_MUSIC_PATH` — host music directory (defaults to `./music`). To use an
  existing **named Docker volume** instead, see the commented block in
  `docker-compose.yml`.

Then browse to `https://<your-domain>` (HTTP on `:80` redirects to HTTPS).

### docker run (no Caddy)

```sh
docker build -t sonic -f deploy/Dockerfile .

docker run -d --name sonic \
  -v /srv/music:/music:ro \
  -e ICECAST_SOURCE_PASSWORD='a-strong-secret' \
  -e ICECAST_ADMIN_PASSWORD='another-secret' \
  -p 8080:8080 \
  sonic
```

Open `http://<host>:8080/`.

### Behind your reverse proxy

Route your domain to `http://<host>:8080`. For the `/stream/` endpoints, disable
response buffering and use long read timeouts, e.g. nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_buffering off;
    proxy_read_timeout 3600s;
}
```

Otherwise the proxy buffers the endless stream and playback stalls.

## Configuration

| Variable                  | Default     | Purpose                                  |
|---------------------------|-------------|------------------------------------------|
| `ICECAST_SOURCE_PASSWORD` | _(required)_| Liquidsoap → Icecast source auth         |
| `ICECAST_ADMIN_PASSWORD`  | _(required)_| Icecast admin auth                       |
| `ICECAST_RELAY_PASSWORD`  | = source    | Icecast relay auth                       |
| `SONIC_MUSIC_DIR`         | `/music`    | Music volume mount path (in-container)   |
| `SONIC_BITRATE`           | `128`       | MP3 stream bitrate (kbps)                |
| `SONIC_DOMAIN`            | `localhost` | Caddy site address (domain / `:80`)      |
| `ACME_EMAIL`              | _(set it)_  | Let's Encrypt contact email              |
| `SONIC_MUSIC_PATH`        | `./music`   | Host music dir bind-mounted by Compose   |

## Updating the library

- **Adding songs to an existing category** is picked up automatically.
- **Adding a new top-level category** needs the Liquidsoap config regenerated and
  reloaded — simplest is to restart the container, or:
  ```sh
  docker exec sonic sh -c \
    'sonic gen-config --out=/etc/liquidsoap/radio.liq && supervisorctl restart liquidsoap'
  ```
  The new category appears on `/` within ~15s, but its stream returns 502 until the
  regeneration above runs.

## Development

```sh
go test ./...
go run ./cmd/sonic gen-config --music=/path/to/music --out=/tmp/radio.liq
SONIC_MUSIC_DIR=/path/to/music go run ./cmd/sonic serve   # index/pages work without Icecast
```
