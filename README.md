# Evoplayer

Inspired by Bjarne's terminal music player, I made a local player with just the features I want and use. I used Soundcloud for years and ignored my mp3 collection. This is so I enjoy my local library again.

The daily-driver panel is Quickshell with a Go backend. The Blood rewrite lives beside it and is not on PATH yet.

Related tracks are pulled from Soundcloud and can be added to the local library.

Genres, Artists, Albums, Labels and Years are all linked into their own pages.

Playlists are generated automatically from tags and likes. You can tag artists and albums as well as individual tracks.



![Now Playing](preview.png)

## Layout

```
cmd/evoplayer/     thin main (serve, CLI)
server/            daemon, playback, library, ipc, cli
plugin/            quickshell panel
scripts/           install (binary, desktop entry, plugin link)
blood/             Blood rewrite, beside the Go daemon
```

## Architecture

The panel and the CLI share one daemon. Requests are newline-delimited JSON on `$XDG_RUNTIME_DIR/evoplayer.sock`. The daemon pushes `state`, `viz`, `job`, and `warm` events back on the same connection. The Blood daemon uses the same protocol on `$XDG_RUNTIME_DIR/evoplayer-blood.sock`.

The Blood port lives in `blood/` and listens on `$XDG_RUNTIME_DIR/evoplayer-blood.sock`. PATH `evoplayer` stays the Go daemon until IPC, playback, library, and jobs match. Blood playback decodes with `ffmpeg` to PCM, keeps a live sample ring for viz, and plays through `pacat`. Cache, import, download, discover preview/keep, YouTube preview, SoundCloud likes sync, and art maintain jobs run in the Blood `_job` worker. During the parallel run, Blood shares the live music tree, `music.toml`, likes, stars, incoming, and `~/.cache/evoplayer/library.sqlite3` with Go. Do not point PATH at Blood until those surfaces match.

```mermaid
flowchart TB
  cli["CLI"]
  panel["Quickshell panel"]
  bloodpanel["Blood panel"]

  subgraph daemon ["Daemon"]
    ipc["Unix socket"]
    play["Playback"]
    lib["Library"]
    jobs["Workers"]
    side["Scrobble and art"]
  end

  cli --> ipc
  panel --> ipc
  bloodpanel --> ipc
  ipc --> play
  ipc --> lib
  ipc --> jobs
  ipc --> side

  play --> audio["ffmpeg decode, oto or Pulse"]
  play --> mpris["MPRIS"]
  lib --> folders["Music folders"]
  lib --> db[("library.sqlite3")]
  jobs --> fetch["yt-dlp"]
  fetch --> sc["SoundCloud"]
  fetch --> yt["YouTube"]
  side --> lfm["Last.fm"]
```

Playback keeps the queue, EQ, and spectrum in-process and publishes MPRIS on the session bus. Library browse, tags, and playlists read the music tree and the SQLite cache under `~/.cache/evoplayer`. Downloads, likes import, and cache rebuilds run as worker processes. Secrets come from `pass` at daemon startup.

## Install

```bash
bash scripts/install
```

Puts `evoplayer` on `PATH` (`~/.local/bin/evoplayer` → `.build/evoplayer`).

Blood port, beside Go:

```bash
cd blood
blood test
blood build player.main -o .build/evoplayer-blood
BLOOD_CC=$HOME/.local/libexec/blood-cc blood build panel.main -o .build/evoplayer-blood-panel
clang -O2 $(pkg-config --cflags dbus-1) -o .build/evoplayer-blood-mpris mpris/bridge.c $(pkg-config --libs dbus-1)
.build/evoplayer-blood serve
.build/evoplayer-blood status [--json]
.build/evoplayer-blood-panel
```

The Blood workspace members are `ipc`, `paths`, `config`, `proc`, `playback`, `library`, `jobs`, `remote`, `daemon`, `player`, and `panel`. Run `blood test` without `BLOOD_CC`. The panel native link needs `BLOOD_CC=$HOME/.local/libexec/blood-cc`, which strips Clang's rejected `-fno-gnu-inline-asm` flag.

The Blood daemon uses `$XDG_RUNTIME_DIR/evoplayer-blood.sock`. Override with `EVOPLAYER_BLOOD_SOCKET`. Jobs run the Blood binary (`EVOPLAYER_BLOOD_BIN`). The daemon starts `.build/evoplayer-blood-mpris` and publishes `org.mpris.MediaPlayer2.evoplayer-blood`. Persist files during the parallel run are `{state}/player-blood.json` and `{state}/current-blood.m3u`. If those are missing, restore falls back to Go `player.json` and `playlists/current.m3u`. The native panel is `.build/evoplayer-blood-panel`: cover, waveform click-seek, CAVA-style viz bars, paged cover grids, keyboard selection, queue move, playlist reorder, related tracks with More, Similar, remote YouTube and SoundCloud play/like, link search, the tag editor, genre and tag suggestion chips, album and field tag edits, multi-select picks, Play page, Add page, entity page stack, art path/URL apply, EQ, incoming folders with a no-genre badge, library rebuild, likes sync, and the library job log. `/` focuses search, `l` likes the selection, and `q` closes the panel.

The native Blood panel needs Clang 19+, `wgpu-native` v29 in `/usr/local` (`include/webgpu/webgpu.h`, `include/webgpu/wgpu.h`, `lib/libwgpu_native.so`), and a Vulkan driver. Blood's UI compile only accepts those system headers. The rebuilt panel binary uses `RUNPATH /usr/local/lib`. Start MPRIS with `.build/evoplayer-blood-mpris`; the Blood daemon also launches that helper.

Blood CLI, beside the Go names:

```bash
.build/evoplayer-blood
.build/evoplayer-blood serve
.build/evoplayer-blood start|restart
.build/evoplayer-blood daemon stop
.build/evoplayer-blood version
.build/evoplayer-blood status [--json]
.build/evoplayer-blood toggle|next|prev|stop
.build/evoplayer-blood playback <toggle|next|prev|stop|seek|volume|shuffle|repeat>
.build/evoplayer-blood seek [<seconds>]
.build/evoplayer-blood shuffle|repeat [on|off|toggle]
.build/evoplayer-blood volume <delta|set> [value]
.build/evoplayer-blood load <path> [--folder] [--json]
.build/evoplayer-blood like <path> [--json]
.build/evoplayer-blood queue append|play|extend|up-next [--limit N] [--json]
.build/evoplayer-blood current [load|save|clear|path]
.build/evoplayer-blood library meta <path> [--json]
.build/evoplayer-blood library meta|search|index|tags|genres|tracks|browse|stats|incoming review|incoming apply|import|cache|download
.build/evoplayer-blood library search <query> [--artist|--genre|--year|--album|--label <value>] [--json]
.build/evoplayer-blood library cache [--force] [<genre>] [--prune-art] [--json]
.build/evoplayer-blood find <query> [--artist|--genre|--year|--album|--label <value>] [--json]
.build/evoplayer-blood meta <path> [--json]
.build/evoplayer-blood cache [--force] [<genre>] [--prune-art] [--json]
.build/evoplayer-blood playlist [name] [--json] [--offset N] [--limit N]
.build/evoplayer-blood playlist create|rename|delete|star toggle [--json]
.build/evoplayer-blood download [<url>] [--no-import] [--import]
.build/evoplayer-blood likes sync [--import]
.build/evoplayer-blood _job like-link <source> <id> <url> <artist> <title> [genre]
.build/evoplayer-blood job status|cancel
.build/evoplayer-blood discover [path]|preview|keep|dismiss <id>
.build/evoplayer-blood tags read|standardize <path>
.build/evoplayer-blood tags sanitize|slugify <string>
.build/evoplayer-blood art set|apply <track> <image-or-url> [--album] [--with <path>] [--json]
.build/evoplayer-blood art clear <track> [--json]
.build/evoplayer-blood art maintain|notify-cache
.build/evoplayer-blood sort <folder> [--json]
.build/evoplayer-blood vinyl by-label [root] [--execute]
.build/evoplayer-blood warm <path> [--json]
.build/evoplayer-blood warm --all [<folder>] [--json]
.build/evoplayer-blood warm --batch <paths...> [--json]
.build/evoplayer-blood placement log|undo-plan
.build/evoplayer-blood scrobble auth|token|now-playing|submit [--started N]|recent|touch
.build/evoplayer-blood lastfm recording-mbid <artist> <title> [album]
.build/evoplayer-blood history report [--json] [--week N] [--limit N]
.build/evoplayer-blood jsonlog scrobble-recent|queue-up-next
.build/evoplayer-blood config get [section.key] [--json]
.build/evoplayer-blood config set <section.key> <value> [--json]
.build/evoplayer-blood config toml-get|toml-set|toml-json|toml-prune-derived|read-root|skip-dirs|pick
.build/evoplayer-blood viz apply|stream [--fps N]|get
.build/evoplayer-blood eq [reset|preset load|preset save]
.build/evoplayer-blood soundcloud search [--json] <query>
.build/evoplayer-blood soundcloud refresh-art [--limit N]
.build/evoplayer-blood-panel
```

Blood still accepts the Go aliases `stop`, `close`, `open`, `find`, `meta`, `browse`, `genres`, `tracks`, `cache`, `stats`, `favorite`, `scrobble nowplaying`, and `job stop`.

## Usage

With no arguments, `evoplayer` opens the Quickshell panel and starts `serve` if the socket is missing. The panel is the `vendor/evoplayer` plugin in hyprdots. Toggle it with `evo ipc shell toggle evo.panels.player`.

### Player and daemon

```bash
evoplayer                    # open the panel (default)
evoplayer serve              # daemon only (playback, IPC, MPRIS, jobs)
evoplayer start              # start daemon if needed
evoplayer restart
evoplayer daemon stop        # stop the daemon
evoplayer playback stop      # stop playback
evoplayer version
```

### Transport

```bash
evoplayer toggle
evoplayer next
evoplayer prev
evoplayer seek <seconds>
evoplayer shuffle [on|off|toggle]
evoplayer repeat [on|off|toggle]
evoplayer volume <delta|set> [value]
evoplayer load <path> [--folder] [--json]
evoplayer status [--json]
evoplayer current path [--json]
evoplayer playback <toggle|next|prev|stop|seek|volume|shuffle|repeat> …
```

### Queue

```bash
evoplayer queue append <path> [...]
evoplayer queue play <start-path> <path> [...]
evoplayer queue extend [--json]
evoplayer queue up-next [--limit N] [--json]
```

### Library

```bash
evoplayer library browse <path> [--json] [--offset N] [--limit N]
evoplayer library meta <path> [--json]
evoplayer library genres [--json]
evoplayer library tracks <genre> [--json]
evoplayer library search <query> [--artist|--genre|--year|--album|--label <value>] [--json]
evoplayer library cache [--force] [<genre>] [--prune-art] [--json]
evoplayer library stats [--json]
evoplayer library browse|meta|search|import|incoming|cache|download …
```

### Downloads and jobs

```bash
evoplayer likes sync [--import]                  # SoundCloud likes sync
evoplayer download <url> [--no-import]           # YouTube or SoundCloud URL
evoplayer discover [--json]                      # similar SoundCloud tracks for the current song
evoplayer discover keep|dismiss <id>
evoplayer job status|cancel [--json]
```

### Playlists and likes

```bash
evoplayer playlist [name] [--json] [--offset N] [--limit N]
evoplayer playlist create|rename|delete|star <name> …
evoplayer like <path>
evoplayer current [load|save|clear|path] [--json]
```

### Tags, art, and library tools

```bash
evoplayer tags read|standardize <path>
evoplayer tags sanitize|slugify <string>
evoplayer art set|apply|clear|maintain|notify-cache …
evoplayer sort <folder> [--json]
evoplayer vinyl by-label [root] [--execute]
evoplayer warm <path> [--json]
evoplayer warm --all [<folder>] [--json]
evoplayer warm --batch <paths...>
evoplayer placement log|undo-plan [--json] [--undoable] [--limit N]
```

### Scrobbling and history

```bash
evoplayer scrobble auth|token|now-playing|submit|recent|touch …
evoplayer lastfm recording-mbid …
evoplayer history report [--json] [--week N] [--limit N]
evoplayer jsonlog scrobble-recent|queue-up-next …
```

### Config and viz

```bash
evoplayer config get|set|toml-get|toml-set|toml-json|toml-prune-derived|read-root|skip-dirs|pick …
evoplayer viz apply|stream [--fps N]|get
```

### Examples

```bash
evoplayer likes sync
evoplayer download https://soundcloud.com/artist/track
evoplayer library cache --force drum&bass
evoplayer viz stream --fps 30
```

Old CLI aliases still accepted: `stop`, `close`, `open`, `find`, `meta`, `browse`, `genres`, `tracks`, `cache`, `stats`, `favorite`, `scrobble nowplaying`, `job stop`. `stop` still stops playback.

## IPC

Requests are newline-delimited JSON on `$XDG_RUNTIME_DIR/evoplayer.sock`: `{id, method, params}`. Responses are `{id, ok, code, error, data}`. The daemon pushes `state`, `viz`, `job`, and `warm` events on the same connection. The Blood daemon uses the same method names on `$XDG_RUNTIME_DIR/evoplayer-blood.sock`.

### state

- `state.get`
- `state.subscribe`

### playback

- `playback.toggle`
- `playback.next`
- `playback.prev`
- `playback.stop`
- `playback.seek`
- `playback.volume.set`
- `playback.volume.delta`
- `playback.shuffle.set`
- `playback.repeat.set`
- `playback.follow.set`

### queue

- `queue.replace`
- `queue.play`
- `queue.append`
- `queue.move`
- `queue.up_next`

### eq, config, viz

- `eq.get`
- `eq.set`
- `eq.reset`
- `eq.preset.load`
- `eq.preset.save`
- `config.set`
- `viz.get`
- `viz.subscribe`
- `viz.unsubscribe`
- `viz.config.apply`

### library

- `library.track.get`
- `library.track.search`
- `library.track.delete`
- `library.track.tags.get`
- `library.track.tags.set`
- `library.track.tags.set_many`
- `library.track.tags.shared`
- `library.track.tags.set_album`
- `library.track.tags.paths`
- `library.track.tags.set_field`
- `library.track.art.set`
- `library.track.art.clear`
- `library.incoming.list`
- `library.incoming.set_folder`
- `library.entity`
- `library.index`
- `library.artist.star`
- `library.album.star`
- `library.label.star`
- `library.playlist.list`
- `library.playlist.tracks`
- `library.playlist.tracks.order`
- `library.playlist.filter`
- `library.like.toggle`
- `library.warm`
- `library.warm.waveform`
- `library.link.resolve`
- `library.link.like`
- `library.link.play`

### job

- `job.status`
- `job.cancel`
- `job.import`
- `job.cache`
- `job.likes_sync`
- `job.download`
- `job.art_maintain`

### discover and scrobble

- `discover.list`
- `discover.preview`
- `discover.keep`
- `discover.dismiss`
- `scrobble.now_playing`
- `scrobble.submit`

## CLI

### Player and daemon

```bash
evoplayer                    # open the panel (default)
evoplayer serve              # daemon only (playback, IPC, MPRIS, jobs)
evoplayer start              # start daemon if needed
evoplayer restart
evoplayer daemon stop        # stop the daemon
evoplayer playback stop      # stop playback
evoplayer version
```

### Transport

```bash
evoplayer toggle
evoplayer next
evoplayer prev
evoplayer seek <seconds>
evoplayer shuffle [on|off|toggle]
evoplayer repeat [on|off|toggle]
evoplayer volume <delta|set> [value]
evoplayer load <path> [--folder] [--json]
evoplayer status [--json]
evoplayer current path [--json]
evoplayer playback <toggle|next|prev|stop|seek|volume|shuffle|repeat> …
```

### Queue

```bash
evoplayer queue append <path> [...]
evoplayer queue play <start-path> <path> [...]
evoplayer queue extend [--json]
evoplayer queue up-next [--limit N] [--json]
```

### Library

```bash
evoplayer library browse <path> [--json] [--offset N] [--limit N]
evoplayer library meta <path> [--json]
evoplayer library genres [--json]
evoplayer library tracks <genre> [--json]
evoplayer library search <query> [--artist|--genre|--year|--album|--label <value>] [--json]
evoplayer library stats [--json]
evoplayer library import
evoplayer library incoming <review|apply> [--dry-run]
evoplayer library cache [--force] [<genre>] [--prune-art] [--json]
evoplayer library download <url> [--no-import]
```

### Likes, download, jobs, discover

```bash
evoplayer like <path> [--json]
evoplayer likes sync [--import]
evoplayer download <url> [--no-import]
evoplayer job status|cancel [--json]
evoplayer discover [--json]
evoplayer discover keep|dismiss <id>
evoplayer soundcloud search [--json] <query>
evoplayer soundcloud refresh-art [--limit N]
```

### Playlists

```bash
evoplayer playlist [name] [--json] [--offset N] [--limit N]
evoplayer playlist create|rename|delete|star <name> …
evoplayer like <path>
evoplayer current [load|save|clear|path] [--json]
```

### Tags, art, and library tools

```bash
evoplayer tags read|standardize <path>
evoplayer tags sanitize|slugify <string>
evoplayer art set|apply|clear|maintain|notify-cache …
evoplayer sort <folder> [--json]
evoplayer vinyl by-label [root] [--execute]
evoplayer warm <path> [--json]
evoplayer warm --all [<folder>] [--json]
evoplayer warm --batch <paths...>
evoplayer placement log|undo-plan [--json] [--undoable] [--limit N]
```

### Scrobbling and history

```bash
evoplayer scrobble auth|token|now-playing|submit|recent|touch …
evoplayer lastfm recording-mbid <artist> <title> [album]
evoplayer history report [--json] [--week N] [--limit N]
evoplayer jsonlog scrobble-recent|queue-up-next …
```

### Config and viz

```bash
evoplayer config get|set|toml-get|toml-set|toml-json|toml-prune-derived|read-root|skip-dirs|pick …
evoplayer viz apply|stream [--fps N]|get
```

## Library folders

The music library is a tree of folders. Set the root with `evoplayer config set paths.root /path/to/music` (stored as `[paths] root` in `~/.config/evoplayer/music.toml`). Genre tag aliases for import live in the same file under `[genre_aliases]` (canonical keys like `drumandbass`) and `[genres]` (folder names like `drum&bass`). If unset or that folder is missing, evoplayer uses `~/music` or `~/Music`.

A genre tag is only a hint for which of those folders to use. Untagged downloads stay in `.incoming` until you pick a folder; import then moves the file into that folder (`youtube/` or `mixes/` plus year for long mixes).

## Credentials

The daemon loads secrets from `pass` once at startup, under `evoshell/` (override with `EVOPLAYER_PASS_PREFIX`), unless the environment variable is already set:

| Variable                                                    | pass entry                                                  | Used for                                                                                         |
| ----------------------------------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `LASTFM_API_KEY`, `LASTFM_API_SECRET`, `LASTFM_SESSION_KEY` | `lastfm/api-key`, `lastfm/api-secret`, `lastfm/session-key` | Scrobbling (the daemon is the only scrobbler; failed submits retry from `scrobble-pending.json`) |

The SoundCloud token comes from Brave/Chromium cookies or pass. Daemon startup output goes to `daemon.log` in the state directory.