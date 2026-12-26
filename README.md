# Evoplayer

Inspired by Bjarne's terminal music player, I made a local player with just the features I want and use. I used SoundCloud for years and ignored my local collection — this is so I enjoy my local library again.

Evoplayer is written in [Blood](https://github.com/anomalyco/blood) (`v0.0.22`): a native music daemon, CLI, embedded terminal UI (`pkg/tui` + Kitty/half-block artwork + Braille waveform), DSP/EQ engine, SQLite library, and MPRIS2 bridge. The previous GPU desktop panel (`evoplayer-panel`) is archived on the `evoplayer-gui` branch in [sebday/evoshell](https://github.com/sebday/evoshell), and the previous Go + Quickshell implementation is preserved on the [`quickshell`](https://github.com/sebday/evoplayer/tree/quickshell) branch.

- Related tracks are pulled from SoundCloud and can be added to the local library.
- Genres, Artists, Albums, Labels, and Years are all linked into their own pages.
- Playlists are generated automatically from tags and likes. You can tag artists and albums as well as individual tracks.
- Built-in 10-band EQ, waveform seekbar with overlaid live FFT visualizer, floating tag editor modal, YouTube/SoundCloud downloads, and Last.fm scrobbling.

![Now Playing](preview.png)

## Layout

```
workspace.blood    Blood workspace manifest (11 workspace packages)
player/            Unified CLI, daemon & default TUI entry point (evoplayer)
daemon/            Unix socket server, event push, watcher, FFT viz, job dispatch
playback/          Queue state, ffmpeg -> PCM -> pacat engine, 10-band biquad EQ
library/           Pure-Blood SQLite (bsqlite) + FTS5 index, parallel scan, tags, playlists
ipc/               Newline-delimited JSON RPC & streaming event client
jobs/              Background job runner (scan, import, downloads, likes sync, art)
remote/            SoundCloud, YouTube, Discogs, and Last.fm integrations
config/            music.toml, EQ presets, and visualizer settings
paths/             XDG / runtime / state / socket path resolution
proc/              Bounded subprocess execution
termui/            Native Blood terminal UI (pkg/tui fieldsets, Braille waveform, Kitty art)
mpris/             D-Bus MPRIS2 bridge (org.mpris.MediaPlayer2.evoplayer)
scripts/           install (builds --release --lto thin binaries & symlinks)
share/             evoplayer.desktop entry
```

## Architecture

The panel, CLI, and MPRIS bridge all talk to one single-threaded daemon over `$XDG_RUNTIME_DIR/evoplayer.sock` (override with `EVOPLAYER_SOCKET`) using newline-delimited JSON. The daemon pushes `state`, `viz`, `job`, and `warm` events back on the same connection.

- **Playback & DSP (`playback/`)**: Decodes with `ffmpeg` to 48 kHz PCM, runs an in-process 10-band stereo biquad EQ (verified zero-heap-alloc via `@budget(max_heap_allocs: 0)`), keeps a real-time paced sample ring (`~15 ms` A/V sync) for the 4096-point FFT visualizer, and outputs through low-latency `pacat`.
- **Library (`library/`)**: Pure-Blood `bsqlite` SQLite store under `~/.cache/evoplayer/library.sqlite3` with FTS5 full-text search, automatic WAL checkpointing, and parallel multi-core metadata scanning via `std.tasks.par_map`.
- **Live auto-indexing & logging (`daemon/`)**: Native `inotify` watching on the music library and incoming folder via `pkg/watch` (debounced auto-scan on audio changes), plus structured rotating JSON logs at `<state_dir>/daemon-blood.log` via `pkg/log`.
- **Terminal UI (`termui/`)**: Embedded directly into `evoplayer` (`evoplayer` with no args or `evoplayer tui`), featuring live theme loading, btop-style rounded fieldset borders and notched labels, a 2×4 Braille waveform/spectrum seekbar, Kitty & half-block cover art, and a centered `?` help modal.
- **Jobs & remote (`jobs/`, `remote/`)**: Downloads (`yt-dlp`), SoundCloud likes sync & discovery, Discogs artwork, Last.fm scrobbling (`pass` secrets), and cache rebuilds run via `evoplayer _job`.

```mermaid
flowchart TB
  cli["CLI & TUI (evoplayer)"]
  mpris["MPRIS2 Bridge"]

  subgraph daemon ["Daemon (evoplayer serve)"]
    ipc["Unix socket"]
    play["Playback & 10-band EQ"]
    lib["Library (bsqlite + FTS5)"]
    watch["Watcher (pkg/watch)"]
    jobs["Background jobs"]
    side["Scrobble & art"]
  end

  cli --> ipc
  mpris --> ipc
  ipc --> play
  ipc --> lib
  ipc --> jobs
  ipc --> side
  watch --> lib

  play --> audio["ffmpeg -> PCM -> pacat"]
  lib --> folders["Music folders"]
  lib --> db[("library.sqlite3")]
  jobs --> fetch["yt-dlp / curl"]
  fetch --> sc["SoundCloud"]
  fetch --> yt["YouTube"]
  side --> lfm["Last.fm / Discogs"]
```

## Performance

Measured on Linux (4-monitor RX 7600) comparing the previous Go + Quickshell stack (`quickshell` branch) against Blood `0.0.21` (`--release --lto thin`, panel running from `sebday/evoshell`):

| Metric | Go + Quickshell | Blood `v0.3` |
| --- | --- | --- |
| **CLI latency** (`evoplayer status`) | 181 ms | **5.9 ms** (31× faster) |
| **Daemon memory / threads** | 85 MB / 39 threads | **29 MB / 1 thread** |
| **Daemon CPU (playing / idle)** | 9.4% / 2.2% | **5.7% / 0.0%** |
| **Panel CPU (playing w/ live viz / idle)** | 10.2% / 1.4% *(538 MB RSS, 537 MiB VRAM)* | **4.8% / 0.0%** |
| **10-band stereo EQ** (`blood bench -O3`) | — | **17.1 ns/sample** (0 heap allocs) |
| **4096-pt FFT viz frame** (`blood bench -O3`) | — | **175.5 µs** |
| **Library `inotify` attach** (`pkg/watch`) | — | **0.4 ms** |

## Install

### Requirements

- [Blood](https://github.com/anomalyco/blood) `v0.0.22+` on `PATH`
- Clang 19+, `libdbus-1` (`pkg-config`), `ffmpeg`, `pacat`, `yt-dlp`

### Build & link

```bash
bash scripts/install
```

Builds the unified Blood binary (`evoplayer`, containing the daemon, CLI, and embedded TUI) and MPRIS2 bridge (`evoplayer-mpris`) with `--release --lto thin` into `.build/` and links them to `~/.local/bin/evoplayer`, `~/.local/lib/evoplayer/`, and `~/.local/share/applications/evoplayer.desktop`.

## Testing & Benchmarks

```bash
blood check                                               # typecheck, ownership & capabilities
blood lint                                                # lexicon & style checks
blood test                                                # unit, pkg/verify model checks, PBT, @budget
blood test --engine vm -k "deterministic concurrency"     # deterministic fiber + SimClock test
blood bench -k bench_                                     # -O3 DSP & FFT benchmarks
```

Pure Blood workspace (11 workspace packages with 12 locked dependencies — no `pkg/ui`, `wgpu-native`, or `BLOOD_CC` required).

## TUI Shortcuts (`evoplayer`)

- `Space` — play / pause (or click `▶`)
- `n` / `p` — next / previous track
- `j` / `k` / `↑` / `↓` — move selection (`PgUp`/`PgDn`, `Ctrl+d`/`Ctrl+u`, `g`/`G`, mouse wheel)
- `Enter` / click — play track or open playlist / genre
- Click waveform — seek directly to clicked position
- `1`–`4` / `Tab` — switch view (`Queue`, `Playlists`, `Genres`, `Mixes`)
- `/` — search library (`Enter` apply, `Esc` clear)
- `l` / click `♥` — like / unlike track
- `s` / `r` — toggle shuffle / repeat
- `-` / `+` `=` — volume down / up
- `?` / `Esc` / `q` — toggle help / go back / quit

## CLI

With no arguments (or `evoplayer tui`), `evoplayer` starts the daemon if needed and opens the terminal UI.

### Player and daemon

```bash
evoplayer                    # start daemon if needed and open TUI
evoplayer tui                # explicit TUI launch
evoplayer serve              # daemon only (playback, IPC, MPRIS, watcher, jobs)
evoplayer start              # start daemon in background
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
evoplayer current [load|save|clear|path] [--json]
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
evoplayer library incoming review|apply
evoplayer library import
```

### Downloads and jobs

```bash
evoplayer likes sync [--import]                  # SoundCloud likes sync
evoplayer download <url> [--no-import]           # YouTube or SoundCloud URL
evoplayer discover [--json]                      # similar SoundCloud tracks for current song
evoplayer discover preview|keep|dismiss <id>
evoplayer job status|cancel [--json]
```

### Playlists and likes

```bash
evoplayer playlist [name] [--json] [--offset N] [--limit N]
evoplayer playlist create|rename|delete|star <name> …
evoplayer like <path> [--json]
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
evoplayer warm --batch <paths...> [--json]
evoplayer placement log|undo-plan [--json] [--undoable] [--limit N]
```

### Scrobbling, history, config, EQ, and viz

```bash
evoplayer scrobble auth|token|now-playing|submit [--started N]|recent|touch
evoplayer lastfm recording-mbid <artist> <title> [album]
evoplayer history report [--json] [--week N] [--limit N]
evoplayer jsonlog scrobble-recent|queue-up-next
evoplayer config get|set|toml-get|toml-set|toml-json|toml-prune-derived|read-root|skip-dirs|pick …
evoplayer eq [reset|preset load|preset save]
evoplayer viz apply|stream [--fps N]|get
evoplayer soundcloud search [--json] <query>
evoplayer soundcloud refresh-art [--limit N]
```

Legacy CLI aliases still accepted: `stop`, `close`, `open`, `find`, `meta`, `browse`, `genres`, `tracks`, `cache`, `stats`, `favorite`, `scrobble nowplaying`, and `job stop`.

## IPC

Requests are newline-delimited JSON on `$XDG_RUNTIME_DIR/evoplayer.sock`: `{id, method, params}`. Responses are `{id, ok, code, error, data}`. Subscribed clients receive pushed `state`, `viz`, `job`, and `warm` events on the same socket.

- **state**: `state.get`, `state.subscribe`
- **playback**: `playback.toggle`, `playback.next`, `playback.prev`, `playback.stop`, `playback.seek`, `playback.volume.set`, `playback.volume.delta`, `playback.shuffle.set`, `playback.repeat.set`, `playback.follow.set`
- **queue**: `queue.replace`, `queue.play`, `queue.append`, `queue.move`, `queue.up_next`
- **eq / config / viz**: `eq.get`, `eq.set`, `eq.reset`, `eq.preset.load`, `eq.preset.save`, `config.set`, `viz.get`, `viz.subscribe`, `viz.unsubscribe`, `viz.config.apply`
- **library**: `library.track.get`, `library.track.search`, `library.track.delete`, `library.track.tags.get`, `library.track.tags.set`, `library.track.tags.set_many`, `library.track.tags.shared`, `library.track.tags.set_album`, `library.track.tags.paths`, `library.track.tags.set_field`, `library.track.art.set`, `library.track.art.clear`, `library.incoming.list`, `library.incoming.set_folder`, `library.entity`, `library.index`, `library.artist.star`, `library.album.star`, `library.label.star`, `library.playlist.list`, `library.playlist.tracks`, `library.playlist.tracks.order`, `library.playlist.filter`, `library.like.toggle`, `library.warm`, `library.warm.waveform`, `library.link.resolve`, `library.link.like`, `library.link.play`
- **job**: `job.status`, `job.cancel`, `job.import`, `job.cache`, `job.likes_sync`, `job.download`, `job.art_maintain`
- **discover / scrobble**: `discover.list`, `discover.preview`, `discover.keep`, `discover.dismiss`, `scrobble.now_playing`, `scrobble.submit`

## Companion Repos

- [sebday/evoshell](https://github.com/sebday/evoshell) — Hyprland desktop shell (bar Now Playing popout + `Super+Alt+P` toggle for `evoplayer`; archived GPU panel on `evoplayer-gui`)
- [sebday/evosync](https://github.com/sebday/evosync) — Headless Blood Google Drive sync daemon & CLI
- [sebday/evotop](https://github.com/sebday/evotop) — Native multi-host GPU system monitor
- [sebday/dotfiles](https://github.com/sebday/dotfiles) — Personal Arch/Hyprland dotfiles
