package workspace

import (
	"strings"
	"unicode/utf8"
)

const (
	SnapshotPaneLimit = 64
	SnapshotLineLimit = 30
	SnapshotTextLimit = 8 * 1024
)

func snapshotText(frame paneFrame) string {
	lines := strings.Split(frame.Screen, "\n")
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	if frame.CursorY+1 > end && frame.CursorY < len(lines) {
		end = frame.CursorY + 1
	}
	start := 0
	if end > SnapshotLineLimit {
		start = end - SnapshotLineLimit
	}
	text := strings.Join(lines[start:end], "\n")
	if len(text) > SnapshotTextLimit {
		text = text[len(text)-SnapshotTextLimit:]
		for len(text) > 0 && !utf8.RuneStart(text[0]) {
			text = text[1:]
		}
	}
	return text
}
