# Spoticow

Spoticow displays Spotify playback and synced lyrics from [LRCLIB](https://lrclib.net) in your terminal (TUI) and in [SketchyBar](https://felixkratz.github.io/SketchyBar/) on macOS.

Both **TUI** and **SketchyBar** modes can run **simultaneously** in both Spotify Web and Spotify Desktop modes.

## Features

- **Terminal TUI** (`spoticow`): synced lyrics sung by a Unicode block-graphics cow mascot (`moomoo~`), block-graph equalizer, playback controls, and plain-lyrics fallback — works in any terminal without Kitty graphics.
- **SketchyBar daemon** (`spoticow --sketchybar`): streams the active lyric line to your macOS menu bar, with `SIGUSR1` toggle between lyrics and `Title · Artist`.
- **Simultaneous TUI + SketchyBar**: the browser native-messaging relay multiplexes multiple local clients over `~/.spoticow/player.sock`.
- **User-configurable background service**: enable/disable the macOS LaunchAgent via CLI (`spoticow service enable|disable|status`) or `nix-darwin` (`services.spoticow.enable`).
- **Online lyrics via LRCLIB**: automatic lookup with local caching in `~/Library/Caches/spoticow`.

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

Register a stable executable once:

```sh
spoticow --install-host chrome   # chrome, brave, arc, edge, chromium
```

In your browser, open `chrome://extensions`, enable **Developer mode**, click **Load unpacked**, and select the [extension/](extension/) folder. Open `open.spotify.com` and click the **Spoticow** extension icon once. Re-register if the executable moves.

While the tab stays open, you can run `spoticow` (TUI) and `spoticow --sketchybar` at the same time.

## Background service (macOS)

### Option A: CLI commands

```sh
spoticow service enable --offset -800ms
spoticow service status
spoticow service disable
```

Add `--desktop` to use Spotify Desktop instead of Spotify Web, or `--bar-item NAME` for a custom SketchyBar item name.

### Option B: `nix-darwin` module

Add `spoticow` to your flake inputs:

```nix
inputs.spoticow.url = "github:dimasaf/spoticow";
```

Import `inputs.spoticow.darwinModules.default` and configure:

```nix
services.spoticow = {
  enable = true; # set to false to disable background running
  offset = "-800ms";
  barItem = "spoticow";
  desktop = false;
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
| `?` | Toggle help |
| `q` | Quit |

## Development

```sh
nix develop        # Go toolchain (go, gopls, gotools)
go vet ./...
go test ./...
nix fmt
nix build --no-link
```

See [docs/nix-packaging.md](docs/nix-packaging.md) for notes on how the Nix flake is structured.

## License

[MIT](LICENSE)
