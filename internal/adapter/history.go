package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The session worker scans top-level posts serially. Live replies and
// personal links stay independent.
type history struct {
	Oldest, Upper, Latest string
	Next                  int64
	Complete              bool
	Sent                  map[string]bool `json:"recent"`
}

func (s slackBridge) postTime(name string) string {
	ts := s.thread(name)
	if ts != "" && strings.HasSuffix(name, "-"+strings.ReplaceAll(ts, ".", "_")+".md") {
		return ts
	}
	return ""
}

func stamp(us int64) string { return fmt.Sprintf("%d.%06d", us/1e6, us%1e6) }

func loadHistory(queue string, started int64) (history, error) {
	h := history{Sent: make(map[string]bool)}
	file, err := os.Open(filepath.Join(queue, ".history.json"))
	if errors.Is(err, os.ErrNotExist) {
		if started > 0 {
			h.Oldest = stamp(started - time.Hour.Microseconds())
		}
		return h, nil
	}
	if err != nil {
		return h, err
	}
	defer func() { _ = file.Close() }()
	if err = json.NewDecoder(file).Decode(&h); err != nil || !slackTime.MatchString(h.Oldest) || h.Sent == nil {
		return h, errors.New("invalid Slack history checkpoint")
	}
	if len(h.Sent) > 256 {
		h.Sent = make(map[string]bool)
	}
	return h, nil
}

func (h *history) remember(ts string) {
	if len(h.Sent) >= 256 {
		clear(h.Sent)
	}
	h.Sent[ts] = true
}

func (h history) save(queue string) error {
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	tmp := filepath.Join(queue, ".history.tmp")
	if err = os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(queue, ".history.json"))
}

// Slack returns newest first. Stage pages on disk until the oldest page
// arrives, then publish them to the same sorted queue as Socket Mode.
func (s slackBridge) catchUp(ctx context.Context, queue string, h *history) error {
	if s.bot == "" || h.Complete || s.started < h.Next {
		return nil
	}
	stage := filepath.Join(queue, ".backfill")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	if h.Upper == "" {
		// Both Slack time bounds are exclusive. Leave a short indexing delay
		// and include the upper microsecond in the next scan.
		end := s.started - (5 * time.Second).Microseconds()
		h.Latest = stamp(end)
		h.Upper = stamp(end - 1)
		if h.Latest <= h.Oldest {
			return nil
		}
	}
	q := url.Values{"channel": {s.channel}, "oldest": {h.Oldest}, "latest": {h.Latest}, "limit": {"32"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://slack.com/api/conversations.history?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.bot)
	h.Next = s.started + time.Minute.Microseconds()
	if err = h.save(queue); err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return errors.New("could not request Slack history")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			h.Next = max(h.Next, time.Now().Add(time.Duration(seconds)*time.Second).UnixMicro())
		}
		return h.save(queue)
	}
	var page struct {
		OK       bool
		More     bool `json:"has_more"`
		Messages []slackMessage
		Metadata struct {
			Cursor string `json:"next_cursor"`
		} `json:"response_metadata"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&page) != nil || !page.OK || page.Messages == nil {
		return errors.New("calling Slack conversations.history failed")
	}
	oldest := h.Latest
	s.started = 0
	for _, m := range page.Messages {
		if !slackTime.MatchString(m.TS) || m.TS <= h.Oldest || m.TS >= h.Latest {
			return errors.New("invalid Slack history timestamp")
		}
		oldest = min(oldest, m.TS)
		if m.Edited != nil || (m.Thread != "" && m.Thread != m.TS) || h.Sent[m.TS] {
			continue
		}
		m.Channel = s.channel
		var env slackEnvelope
		env.Type = "events_api"
		env.Payload.Team, env.Payload.Event = s.team, m
		if err = s.receive(stage, env); err != nil {
			return err
		}
	}
	if page.More || page.Metadata.Cursor != "" {
		if oldest == h.Latest {
			return errors.New("no progress paging Slack history")
		}
		h.Latest = oldest
		return h.save(queue)
	}
	f, err := os.Open(stage)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := f.ReadDir(queueLimit)
		for _, e := range entries {
			name := e.Name()
			if !e.Type().IsRegular() || s.postTime(name) == "" {
				continue
			}
			path := filepath.Join(stage, name)
			if err = os.Link(path, filepath.Join(queue, name)); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			if err = os.Remove(path); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	h.Complete = true
	return h.save(queue)
}

const queueLimit = 32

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
		entries, err := f.ReadDir(queueLimit)
		for _, e := range entries {
			name := e.Name()
			if !e.Type().IsRegular() || !strings.HasSuffix(name, ".md") {
				continue
			}
			if s.thread(name) == "" && !localName.MatchString(name) {
				continue
			}
			at, _ := slices.BinarySearch(names, name)
			if at == queueLimit {
				continue
			}
			if len(names) < queueLimit {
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
