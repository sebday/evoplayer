# Evoplayer

Inspired by Bjarne's terminal music player, I made a local player with just the features I want and use. I used Soundcloud for years and ignored my mp3 collection. This is so I enjoy my local library again.

The panel is Quickshell with a Go backend.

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
```

## Architecture

The panel and the CLI share one daemon. Requests are newline-delimited JSON on `$XDG_RUNTIME_DIR/evoplayer.sock`. The daemon pushes `state`, `viz`, `job`, and `warm` events back on the same connection.

```mermaid
flowchart TB
  cli["CLI"]
  panel["Quickshell panel"]

  subgraph daemon ["Daemon"]
    ipc["Unix socket"]
    play["Playback"]
    lib["Library"]
    jobs["Workers"]
    side["Scrobble and art"]
  end

  cli --> ipc
  panel --> ipc
  ipc --> play
  ipc --> lib
  ipc --> jobs
  ipc --> side

  play --> audio["ffmpeg decode, oto output"]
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

## Library folders

The music library is a tree of folders. Set the root with `evoplayer config set paths.root /path/to/music` (stored as `[paths] root` in `~/.config/evoplayer/music.toml`). Genre tag aliases for import live in the same file under `[genre_aliases]` (canonical keys like `drumandbass`) and `[genres]` (folder names like `drum&bass`). If unset or that folder is missing, evoplayer uses `~/music` or `~/Music`.

A genre tag is only a hint for which of those folders to use. Untagged downloads stay in `.incoming` until you pick a folder; import then moves the file into that folder (`youtube/` or `mixes/` plus year for long mixes).

## Credentials

The daemon loads secrets from `pass` once at startup, under `evoshell/` (override with `EVOPLAYER_PASS_PREFIX`), unless the environment variable is already set:

| Variable                                                    | pass entry                                                  | Used for                                                                                         |
| ----------------------------------------------------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `LASTFM_API_KEY`, `LASTFM_API_SECRET`, `LASTFM_SESSION_KEY` | `lastfm/api-key`, `lastfm/api-secret`, `lastfm/session-key` | Scrobbling (the daemon is the only scrobbler; failed submits retry from `scrobble-pending.json`) |

The SoundCloud token comes from Brave/Chromium cookies or pass. Daemon startup output goes to `daemon.log` in the state directory.