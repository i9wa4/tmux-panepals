package cli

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
	"time"
)

func slackLog(level, format string, args ...any) {
	_ = writeSyncLog(os.Stderr, level, "sync-slack", fmt.Sprintf(format, args...))
}

type slackDelivery struct {
	name string
	body []byte
	ack  chan error
}

type slackHistory struct {
	oldest  string
	retryAt time.Time
}

type slackPage struct {
	OK       bool
	Error    string
	Messages []slackMessage
	More     bool `json:"has_more"`
	Metadata struct {
		Next string `json:"next_cursor"`
	} `json:"response_metadata"`
}

func (s slackBridge) page(ctx context.Context, h *slackHistory, cursor string) (slackPage, error) {
	var page slackPage
	q := url.Values{"channel": {s.channel}, "oldest": {h.oldest}, "limit": {"100"}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://slack.com/api/conversations.history?"+q.Encode(), nil)
	if err != nil {
		return page, err
	}
	req.Header.Set("Authorization", "Bearer "+s.bot)
	resp, err := s.client.Do(req)
	if err != nil {
		return page, errors.New("cannot read Slack channel history")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		if err != nil || seconds < 1 {
			seconds = 60
		}
		h.retryAt = time.Now().Add(time.Duration(seconds) * time.Second)
		return page, fmt.Errorf("history rate limited for %ds", seconds)
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&page) != nil || !page.OK {
		return page, fmt.Errorf("conversations.history channel %s failed (HTTP %d): %s", s.channel, resp.StatusCode, page.Error)
	}
	return page, nil
}

// History returns newest first. Do not advance past a partial fetch or a
// failed delivery. The socket and history share immutable mailbox filenames.
func (s slackBridge) poll(ctx context.Context, h *slackHistory, deliver func(string, []byte) (bool, error)) (int, error) {
	if time.Now().Before(h.retryAt) {
		return 0, nil
	}
	var messages []slackMessage
	cursor := ""
	for {
		page, err := s.page(ctx, h, cursor)
		if err != nil {
			return 0, err
		}
		messages = append(messages, page.Messages...)
		next := page.Metadata.Next
		if next == "" && !page.More {
			break
		}
		if next == "" || next == cursor {
			return 0, errors.New("incomplete Slack history pagination")
		}
		cursor = next
	}
	slices.Reverse(messages)
	count := 0
	newest := h.oldest
	for _, m := range messages {
		if !slackTime.MatchString(m.TS) || m.TS <= h.oldest {
			continue
		}
		newest = max(newest, m.TS)
		if m.Edited != nil {
			continue
		}
		var env slackEnvelope
		env.Type = "events_api"
		env.Payload.Team = s.team
		m.Channel = s.channel
		env.Payload.Event = m
		name, body := s.request(env)
		if name == "" {
			continue
		}
		wrote, err := deliver(name, body)
		if err != nil {
			return count, err
		}
		if wrote {
			count++
		}
	}
	h.oldest = newest
	return count, nil
}

func (s slackBridge) syncChannel(ctx context.Context, g externalSyncChannel, h *slackHistory, every time.Duration, events <-chan slackDelivery) error {
	deliver := func(name string, body []byte) (bool, error) {
		var wrote bool
		err := retryWorkspaceAdmission(ctx, func() (bool, error) {
			var err error
			wrote, err = g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, name, body)
			return !wrote, err
		})
		return wrote, err
	}
	var last time.Time
	tick := time.NewTicker(every)
	defer tick.Stop()
	delivered := 0
	for {
		status := "ok"
		if time.Now().Before(h.retryAt) {
			status = "backoff"
		}
		n, err := s.poll(ctx, h, deliver)
		delivered += n
		if err != nil {
			status = "failed"
			slackLog("ERROR", "%v", err)
		}
		if n > 0 {
			if err := g.Intake(ctx); err != nil {
				return err
			}
		}
		info, err := os.Stat(filepath.Join(g.b.Root, "outbox"))
		if err != nil {
			return err
		}
		if !info.ModTime().Equal(last) {
			if err := s.publish(ctx, g); err != nil {
				slackLog("ERROR", "outbox: %v", err)
			} else {
				last = info.ModTime()
			}
		}
		slackLog("INFO", "delivered=%d posted=%d history=%s channel=%s", delivered, s.posted, status, s.channel)
		s.posted = 0
		delivered = 0
	wait:
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				break wait
			case d := <-events:
				wrote, err := deliver(d.name, d.body)
				d.ack <- err
				if err != nil {
					return err
				}
				if wrote {
					delivered++
					if err := g.Intake(ctx); err != nil {
						return err
					}
				}
			}
		}
	}
}
