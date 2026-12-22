package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenderPlist(t *testing.T) {
	got := renderPlist("/usr/local/bin/spoticow", "/Users/alice/Library/Logs/spoticow", Options{
		Desktop: true,
		BarItem: "spoticow",
		Offset:  -800 * time.Millisecond,
	})
	for _, want := range []string{
		"<string>" + Label + "</string>",
		"<string>/usr/local/bin/spoticow</string>",
		"<string>--sketchybar</string>",
		"<string>--desktop</string>",
		"<string>--bar-item</string>",
		"<string>spoticow</string>",
		"<string>--offset</string>",
		"<string>-800ms</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
		"<key>LowPriorityBackgroundIO</key>",
		"<string>/Users/alice/Library/Logs/spoticow/sketchybar.out.log</string>",
		"<string>/Users/alice/Library/Logs/spoticow/sketchybar.err.log</string>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plist missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "/tmp/") {
		t.Errorf("plist must not use world-writable /tmp:\n%s", got)
	}
}

func TestEnsureLogDirAndWriteAtomic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir, err := ensureLogDir()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("unexpected log dir mode: %v %v", info.Mode(), err)
	}

	target := filepath.Join(home, "Library/LaunchAgents", Label+".plist")
	if err := writeFileAtomic(target, []byte("plist-data"), 0600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(target)
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("plist mode = %04o, err = %v; want 0600", fi.Mode().Perm(), err)
	}
}
