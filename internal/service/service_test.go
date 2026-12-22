package service

import (
	"strings"
	"testing"
	"time"
)

func TestRenderPlist(t *testing.T) {
	got := renderPlist("/usr/local/bin/spoticow", Options{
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
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plist missing %q:\n%s", want, got)
		}
	}
}
