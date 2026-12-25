package config

import (
	"regexp"
	"strings"
)

type markdownFence struct {
	character byte
	length    int
}

// skip recognizes complete fence delimiters, including an outer four-backtick
// fence containing a literal three-backtick line.
func (f *markdownFence) skip(line string) bool {
	if len(line)-len(strings.TrimLeft(line, " ")) > 3 || strings.HasPrefix(line, "\t") {
		return f.length != 0
	}
	line = strings.TrimSpace(line)
	count := 0
	if len(line) > 0 && (line[0] == '`' || line[0] == '~') {
		for count < len(line) && line[count] == line[0] {
			count++
		}
	}
	if f.length != 0 {
		if count >= f.length && line[0] == f.character && strings.TrimSpace(line[count:]) == "" {
			f.length = 0
		}
		return true
	}
	if count >= 3 {
		f.character, f.length = line[0], count
		return true
	}
	return false
}

var (
	generatedHeading = regexp.MustCompile(`^( {0,3})(#{1,6})([ \t]+.*|$)`)
	chapterNumber    = regexp.MustCompile(`^([ \t]+)([0-9]+\.)+[ \t]+`)
)

// MarkdownSectionContent keeps authored H3+ subsections under a generated H2.
func MarkdownSectionContent(value string) string {
	return sectionContent(value, 2)
}

// MarkdownSubsectionContent nests a configured footer under its H3 label.
func MarkdownSubsectionContent(value string) string {
	return sectionContent(value, 3)
}

func sectionContent(value string, parent int) string {
	var lines []string
	var fence markdownFence
	for _, line := range strings.Split(strings.TrimSpace(value), "\n") {
		if !fence.skip(line) {
			if match := generatedHeading.FindStringSubmatch(line); match != nil {
				level := min(max(len(match[2]), 3)+parent-2, 6)
				line = match[1] + strings.Repeat("#", level) + chapterNumber.ReplaceAllString(match[3], "$1")
			}
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
