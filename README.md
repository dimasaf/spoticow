# Spoticow

Spoticow displays Spotify playback and synced lyrics from [LRCLIB](https://lrclib.net) in your terminal (TUI) and in [SketchyBar](https://felixkratz.github.io/SketchyBar/) on macOS.

Both **TUI** and **SketchyBar** modes can run **simultaneously** in both Spotify Web and Spotify Desktop modes.

![Spoticow TUI and SketchyBar preview](preview.png)

## Features

- **Terminal TUI** (`spoticow`): compact-terminal-friendly synced lyrics sung by an animated **classic cowsay** or **chibi cow** mascot (`moomoo~`), a bottom block-graph equalizer, playback controls, `NO_COLOR` support, and plain-lyrics fallback — works in any terminal without Kitty graphics.
- **SketchyBar daemon** (`spoticow --sketchybar`): streams the active lyric line to your macOS menu bar, with `SIGUSR1` click toggle between **Lyrics** (static, zero animation overhead) and **`Title · Artist` + animated equalizer** (`▂▆▃▅`).
- **Simultaneous TUI + SketchyBar**: the browser native-messaging relay multiplexes local clients over private `~/.spoticow/player.sock` (`0600`) with read-only poll coalescing.
- **Sleep-aware & low idle overhead**: automatically pauses on macOS system sleep, display sleep, and screen lock; reacts to Spotify Desktop notifications and `~/.spoticow` socket events instead of busy-polling.
- **User-configurable background service**: enable/disable the macOS LaunchAgent via CLI (`spoticow service enable|disable|status`) or `nix-darwin` (`services.spoticow.enable`).
- **Online lyrics via LRCLIB**: automatic lookup with bounded local caching in `~/Library/Caches/spoticow` and short-lived negative caching for missing tracks.

## Quick start

### Run with Nix

```sh
nix run github:dimasaf/spoticow -- --help
```

### Build with Go

```sh
go build -o spoticow .
```

### Spotify Desktop

```sh
spoticow --desktop
```

Open Spotify Desktop and play a track. Grant Automation permission if macOS prompts.

### Spotify Web

Run the one-command setup (auto-detects installed Chromium browsers, registers the Native Messaging host using a stable path on Nix, extracts the extension to `~/.spoticow/extension`, and reveals it in Finder):

```sh
spoticow setup
# or target a specific browser:
spoticow setup chrome   # chrome, brave, arc, edge, chromium
```

Then in your browser:
1. Open `chrome://extensions` (or your browser's Extensions page) and enable **Developer mode**.
2. Drag and drop the revealed `extension` folder into the page (or click **Load unpacked**).
3. Open `open.spotify.com` and click the **Spoticow** extension icon once.

While the tab stays open, you can run `spoticow` (TUI) and `spoticow --sketchybar` at the same time.

## SketchyBar setup (macOS)

Add the `spoticow` item to your `sketchybarrc` (using a monospace Nerd Font so the equalizer stays aligned):

```sh
sketchybar --add item spoticow right \
  --set spoticow \
    drawing=off \
    icon="󰎈" \
    label.max_chars=80 \
    click_script="/usr/bin/pkill -USR1 -u $(id -u) -f '[s]poticow --sketchybar'"
```

Clicking the item toggles between **Lyrics** and **`Title · Artist` + animated equalizer**. Pass `--bar-item NAME` for a custom item name (`[A-Za-z0-9._-]+`, not starting with `-`) or `--offset DURATION` (default `-750ms`) to adjust lyric timing.

## Background service (macOS)

### Option A: CLI commands

```sh
spoticow service enable
spoticow service status
spoticow service disable
```

Optional flags for `enable`: `--desktop` (Spotify Desktop instead of Spotify Web), `--bar-item NAME`, and `--offset DURATION` (e.g. `--offset -800ms`; default `-750ms`). On Nix, `service enable` resolves a stable profile path automatically and writes LaunchAgent logs to private `~/Library/Logs/spoticow/`.

### Option B: `nix-darwin` module

Add `spoticow` to your flake inputs:

```nix
inputs.spoticow.url = "github:dimasaf/spoticow";
```

Import `inputs.spoticow.darwinModules.default` and configure:

```nix
services.spoticow = {
  enable = true; # set to false to disable background running
  offset = "-750ms";
  barItem = "spoticow";
  desktop = false;
  # logDir = "/Users/you/Library/Logs/spoticow"; # optional private per-user log dir
};
```

## Controls (TUI)

| Key | Action |
| :--- | :--- |
| `Space` | Play / pause |
| `←` / `→` | Seek ±5s |
| `p` / `n` | Previous / next track |
| `0` | Restart track |
| `a` | Cycle art (cowsay / chibi / off) |
| `r` | Refresh lyrics (bypass cache) |
| `↑` / `↓` | Scroll plain (unsynced) lyrics |
| `?` / `Esc` | Toggle / close help |
| `q` | Quit |

## Development

```sh
nix develop        # Go toolchain (go, gopls, gotools)
go vet ./...
go test -race ./...
nix fmt
nix build --no-link
```

## License

[MIT](LICENSE)
