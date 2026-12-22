package lyrics

import (
	"bufio"
	"io"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Result struct {
	Generation uint64
	Lines      []Line
	Plain      []string
	Notice     string
}

type Line struct {
	At   time.Duration
	Text string
}

const maxLyricsBytes = 1 << 20

var lrcTime = regexp.MustCompile(`^([0-9]{1,6}):([0-5][0-9])(?:\.([0-9]{1,3}))?$`)

func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
}

func ActiveLine(lines []Line, pos time.Duration) int {
	return sort.Search(len(lines), func(i int) bool { return lines[i].At > pos }) - 1
}

func parseLyrics(r io.Reader, duration time.Duration) []Line {
	limited := &io.LimitedReader{R: r, N: maxLyricsBytes + 1}
	scanner := bufio.NewScanner(limited)
	var lines []Line
	var offset time.Duration
	for scanner.Scan() {
		if !utf8.Valid(scanner.Bytes()) {
			return nil
		}
		row := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if value, found := strings.CutPrefix(row, "[length:"); found {
			value, closed := strings.CutSuffix(value, "]")
			at, ok := parseLRCTime(strings.TrimSpace(value))
			if !closed || !ok || at == 0 || (at-duration).Abs() > 2*time.Second {
				return nil
			}
			continue
		}
		if value, found := strings.CutPrefix(row, "[offset:"); found {
			value, closed := strings.CutSuffix(value, "]")
			ms, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32)
			if !closed || err != nil {
				return nil
			}
			offset = time.Duration(ms) * time.Millisecond
			continue
		}
		start := len(lines)
		for strings.HasPrefix(row, "[") {
			tag, rest, closed := strings.Cut(row[1:], "]")
			at, ok := parseLRCTime(tag)
			if !closed || !ok {
				break
			}
			lines = append(lines, Line{At: at})
			row = strings.TrimLeftFunc(rest, unicode.IsSpace)
		}
		if len(lines) > start {
			text := strings.TrimSpace(Clean(row))
			for i := start; i < len(lines); i++ {
				lines[i].Text = text
			}
		}
	}
	if scanner.Err() != nil || limited.N == 0 {
		return nil
	}
	// A positive LRC offset displays the words earlier, even if tagged last.
	hasText := false
	for i := range lines {
		lines[i].At -= offset
		if lines[i].At <= duration && lines[i].Text != "" {
			hasText = true
		}
	}
	if !hasText {
		return nil
	}
	lines = slices.DeleteFunc(lines, func(l Line) bool { return l.At > duration })
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At < lines[j].At })
	return lines
}

func parseLRCTime(s string) (time.Duration, bool) {
	parts := lrcTime.FindStringSubmatch(s)
	if parts == nil {
		return 0, false
	}
	minutes, _ := strconv.Atoi(parts[1])
	seconds, _ := strconv.Atoi(parts[2])
	ms, _ := strconv.Atoi((parts[3] + "000")[:3])
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(ms)*time.Millisecond, true
}
