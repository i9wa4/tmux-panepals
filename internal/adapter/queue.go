package adapter

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
)

const QueueLimit = 32

// Keep the first page in filename order, independent of backlog size.
func (s slackBridge) queuePage(ctx context.Context, dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var names []string
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries, err := f.ReadDir(QueueLimit)
		for _, e := range entries {
			name := e.Name()
			if !e.Type().IsRegular() {
				continue
			}
			if s.mentionTime(name) == "" {
				continue
			}
			at, _ := slices.BinarySearch(names, name)
			if at == QueueLimit {
				continue
			}
			if len(names) < QueueLimit {
				names = append(names, "")
			}
			copy(names[at+1:], names[at:])
			names[at] = name
		}
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
