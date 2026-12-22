package lyrics

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLyricsTimeline(t *testing.T) {
	raw := "\ufeff[length:01:02]\r\n[ar:Test]\r\n" +
		"[00:05.125][00:01.5]Morning\a\r\n[00:03.20] \n[00:04]A\n[00:04]B\n[offset:+100]"
	got := parseLyrics(strings.NewReader(raw), time.Minute)
	want := []Line{
		{1400 * time.Millisecond, "Morning"},
		{3100 * time.Millisecond, ""},
		{3900 * time.Millisecond, "A"},
		{3900 * time.Millisecond, "B"},
		{5025 * time.Millisecond, "Morning"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %#v, want %#v", got, want)
	}
	for _, tc := range []struct{ ms, want int }{
		{1399, -1}, {1400, 0}, {3100, 1}, {3900, 3}, {5900, 4}, {1500, 0},
	} {
		if i := ActiveLine(got, time.Duration(tc.ms)*time.Millisecond); i != tc.want {
			t.Errorf("at %dms: got %d, want %d", tc.ms, i, tc.want)
		}
	}
}

func TestLyricsInvalid(t *testing.T) {
	const valid = "[length:01:00]\n[00:02]A\n"
	for name, content := range map[string]string{
		"wrong length":  "[length:01:03]\n[00:02]A",
		"bad seconds":   "[length:00:60]\n[00:02]A",
		"plain text":    "[length:01:00]\nA",
		"only blanks":   "[length:01:00]\n[00:02]\n[00:03]  ",
		"bad time":      "[length:01:00]\n[00:0x]A",
		"past end":      "[length:01:00]\n[01:10]A",
		"overflow":      valid + "[offset:99999999999999999999]",
		"invalid UTF-8": valid + "[00:03]\xff",
		"oversize":      valid + strings.Repeat("\n", maxLyricsBytes),
	} {
		if parseLyrics(strings.NewReader(content), time.Minute) != nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestLyricsClean(t *testing.T) {
	if got := Clean("音\x1b\u009b\r\n\a\t\x7f\u202e\u2028e\u0301"); got != "音e\u0301" {
		t.Errorf("unsafe or damaged title: %q", got)
	}
}
