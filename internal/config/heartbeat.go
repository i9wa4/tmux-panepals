package config

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	HeartbeatFilename    = "HEARTBEAT.md"
	MaxHeartbeatBody     = 32 * 1024
	MaxHeartbeatFile     = MaxHeartbeatBody + 4096
	maxHeartbeatCommands = 8
)

// Heartbeat is a single parsed local snapshot. Body omits the frontmatter and
// retains the original bytes after the closing delimiter.
type Heartbeat struct {
	Interval time.Duration
	Commands []string
	Body     string
}

var heartbeatCommand = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func ParseHeartbeat(raw []byte) (Heartbeat, error) {
	var result Heartbeat
	if len(raw) > MaxHeartbeatFile || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return result, errors.New("invalid or oversized heartbeat file")
	}
	lines := strings.Split(string(raw), "\n")
	first, end, found, err := frontmatterBounds(lines)
	if err != nil {
		return result, err
	}
	if !found {
		return result, errors.New("heartbeat frontmatter is required")
	}
	firstBody := end + 1
	// One empty line separates frontmatter from the prompt. Any remaining
	// blank lines belong to the prompt and are preserved.
	if firstBody < len(lines) && (lines[firstBody] == "" || lines[firstBody] == "\r") {
		firstBody++
	}
	result.Body = strings.Join(lines[firstBody:], "\n")
	if len(result.Body) == 0 || len(result.Body) > MaxHeartbeatBody {
		return Heartbeat{}, errors.New("heartbeat prompt must contain 1..32768 bytes")
	}
	dec := yaml.NewDecoder(strings.NewReader(strings.Join(lines[first+1:end], "\n")))
	var doc yaml.Node
	if dec.Decode(&doc) != nil || dec.Decode(new(yaml.Node)) != io.EOF ||
		len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return Heartbeat{}, errors.New("heartbeat frontmatter must contain one mapping")
	}
	fields := doc.Content[0].Content
	seen := make(map[string]bool)
	for i := 0; i < len(fields); i += 2 {
		key, value := fields[i], fields[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
			return Heartbeat{}, errors.New("invalid or duplicate heartbeat field")
		}
		seen[key.Value] = true
		switch key.Value {
		case "interval":
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				return Heartbeat{}, errors.New("heartbeat interval must be a positive Go duration")
			}
			result.Interval, err = time.ParseDuration(value.Value)
			if err != nil || result.Interval <= 0 {
				return Heartbeat{}, errors.New("heartbeat interval must be a positive Go duration")
			}
		case "commands":
			if value.Kind != yaml.SequenceNode || len(value.Content) > maxHeartbeatCommands {
				return Heartbeat{}, errors.New("heartbeat commands must be a list of up to eight executable names")
			}
			for _, item := range value.Content {
				if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || !heartbeatCommand.MatchString(item.Value) {
					return Heartbeat{}, errors.New("invalid heartbeat executable name")
				}
				result.Commands = append(result.Commands, item.Value)
			}
		default:
			return Heartbeat{}, errors.New("unknown heartbeat field")
		}
	}
	if result.Interval <= 0 {
		return Heartbeat{}, errors.New("heartbeat interval is required")
	}
	return result, nil
}
