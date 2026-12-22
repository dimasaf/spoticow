package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/charmbracelet/x/term"

	"spoticow/internal/player"
	"spoticow/internal/service"
	"spoticow/internal/sketchybar"
	"spoticow/internal/tui"
)

//go:embed extension/manifest.json extension/worker.js
var embeddedExtension embed.FS

func main() {
	player.WithEvents(runMain)
}

func runMain() {
	if len(os.Args) >= 2 && os.Args[1] == player.ExtensionOrigin {
		if err := player.Relay(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) >= 2 && os.Args[1] == "setup" {
		runSetup(os.Args[2:])
		return
	}

	if len(os.Args) >= 2 && os.Args[1] == "service" {
		runService(os.Args[2:])
		return
	}

	desktop := flag.Bool("desktop", false, "use Spotify Desktop instead of Spotify Web")
	install := flag.String("install-host", "", "register Native Messaging host for a browser (chrome, brave, arc, edge, chromium)")
	bar := flag.Bool("sketchybar", false, "stream active lyrics to SketchyBar in the background")
	barItem := flag.String("bar-item", sketchybar.DefaultItem, "SketchyBar item name")
	barOffset := flag.Duration("offset", sketchybar.DefaultOffset, "shift SketchyBar lyric timing (e.g. -750ms to delay)")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), `Spoticow · Spotify Web & Desktop lyrics for terminal and SketchyBar

  spoticow setup [browser]          Extract extension & register Native Messaging host automatically
  spoticow                          Open terminal TUI (Spotify Web + synced lyrics from LRCLIB)
  spoticow --desktop                Use the Spotify Desktop app
  spoticow --sketchybar             Run the SketchyBar lyrics daemon
  spoticow service enable           Install and start the macOS background LaunchAgent
  spoticow service disable          Stop and remove the macOS background LaunchAgent
  spoticow service status           Show background LaunchAgent status

Web: run "spoticow setup" once, drag the revealed extension folder into chrome://extensions
(Developer mode), then click Spoticow on an open.spotify.com tab. TUI and --sketchybar can
run simultaneously while the tab stays open.

By default, Spoticow sends track title, artist, and duration to lrclib.net when lyrics are
not cached in ~/Library/Caches/spoticow. Press ↑/↓ to scroll plain lyrics, r to refresh.

Space  play/pause    ←/→  ±5s    p/n  previous/next
0  restart           a  art      r  refresh    ?  help    q  quit`)
	}

	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *install != "" {
		if err := player.InstallHost(*install); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *bar {
		if err := sketchybar.Run(*desktop, *barItem, *barOffset); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		fmt.Fprintln(os.Stderr, "Run spoticow in an interactive terminal, such as Ghostty.")
		os.Exit(1)
	}
	if err := tui.Run(*desktop); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runSetup(args []string) {
	if len(args) > 1 {
		fmt.Fprintln(os.Stderr, "Usage: spoticow setup [chrome|brave|arc|edge|chromium]")
		os.Exit(2)
	}
	var browser string
	if len(args) == 1 {
		browser = args[0]
	}
	sub, err := fs.Sub(embeddedExtension, "extension")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := player.Setup(sub, browser, true); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runService(args []string) {
	const usage = "Usage: spoticow service <enable|disable|status> [--desktop] [--bar-item NAME] [--offset DURATION]"
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	var err error
	switch args[0] {
	case "enable":
		fs := flag.NewFlagSet("service enable", flag.ExitOnError)
		desktop := fs.Bool("desktop", false, "use Spotify Desktop")
		barItem := fs.String("bar-item", sketchybar.DefaultItem, "SketchyBar item name")
		barOffset := fs.Duration("offset", sketchybar.DefaultOffset, "shift SketchyBar lyric timing")
		_ = fs.Parse(args[1:])
		if fs.NArg() != 0 {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		err = service.Enable(service.Options{
			Desktop: *desktop,
			BarItem: *barItem,
			Offset:  *barOffset,
		})
	case "disable":
		if len(args) > 1 {
			fmt.Fprintln(os.Stderr, "Usage: spoticow service disable")
			os.Exit(2)
		}
		err = service.Disable()
	case "status":
		if len(args) > 1 {
			fmt.Fprintln(os.Stderr, "Usage: spoticow service status")
			os.Exit(2)
		}
		err = service.Status()
	default:
		fmt.Fprintf(os.Stderr, "Unknown service command %q. Use enable, disable, or status.\n", args[0])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
