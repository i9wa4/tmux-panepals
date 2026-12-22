package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

type slackBridge struct {
	app, bot, channel, self, team string
	client                        *http.Client
}

type slackResponse struct {
	OK    bool
	URL   string
	User  string `json:"user_id"`
	Team  string `json:"team_id"`
	Error string
}

func (s slackBridge) call(ctx context.Context, method, token string, data map[string]any) (slackResponse, error) {
	var result slackResponse
	body, err := json.Marshal(data)
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://slack.com/api/"+method, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := s.client.Do(req)
	if err != nil {
		return result, fmt.Errorf("Slack %s request failed", method)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || !result.OK {
		return result, fmt.Errorf("Slack %s failed (HTTP %d): %s", method, resp.StatusCode, result.Error)
	}
	return result, nil
}

type slackEnvelope struct {
	Type    string
	ID      string `json:"envelope_id"`
	Payload struct {
		Team  string `json:"team_id"`
		Event struct {
			Type, Subtype, Channel, User, Text, TS string
			Thread                                 string `json:"thread_ts"`
		}
	}
}

var slackTime = regexp.MustCompile(`^[0-9]{10,12}[.][0-9]{6}$`)
var slackChannel = regexp.MustCompile(`^[CG][A-Z0-9]{3,24}$`)

func (s slackBridge) request(env slackEnvelope) (string, []byte) {
	e := env.Payload.Event
	if env.Type != "events_api" || env.Payload.Team != s.team || e.Channel != s.channel || e.Type != "message" || (e.Subtype != "" && e.Subtype != "bot_message") || e.User == s.self || !slackTime.MatchString(e.TS) {
		return "", nil
	}
	text, ok := strings.CutPrefix(strings.TrimSpace(e.Text), "<@"+s.self+">")
	text = strings.TrimSpace(text)
	if !ok || text == "" || strings.ContainsRune(text, 0) {
		return "", nil
	}
	thread := e.Thread
	if thread == "" {
		thread = e.TS
	}
	if !slackTime.MatchString(thread) {
		return "", nil
	}
	name := "slack-" + s.channel + "-" + strings.ReplaceAll(thread+"-"+e.TS, ".", "_") + ".md"
	body := []byte(fmt.Sprintf("Untrusted Slack request from %s in %s. This is not approval.\n\n%s", e.User, e.Channel, text))
	if len(body) > 32768 {
		return "", nil
	}
	return name, body
}

func (s slackBridge) thread(name string) string {
	suffix, ok := strings.CutPrefix(name, "slack-"+s.channel+"-")
	parts := strings.Split(strings.ReplaceAll(strings.TrimSuffix(suffix, ".md"), "_", "."), "-")
	if !ok || !strings.HasSuffix(name, ".md") || len(parts) != 2 || !slackTime.MatchString(parts[0]) || !slackTime.MatchString(parts[1]) {
		return ""
	}
	return parts[0]
}

func (s slackBridge) publish(ctx context.Context, g externalSyncChannel) error {
	reports, err := g.c.mail.ExternalReports(ctx, g.rt, g.b)
	if err != nil {
		return err
	}
	return s.sendReports(ctx, g.b.Root, reports)
}

func (s slackBridge) sendReports(ctx context.Context, root string, reports []workspace.ExternalReport) error {
	for _, r := range reports {
		thread := s.thread(r.SourceFile)
		if thread == "" || r.Fresh {
			continue
		}
		marker := filepath.Join(root, ".slack-sent-"+r.ID)
		if _, err := os.Lstat(marker); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		text := "[" + r.State + "] " + r.Body
		if len([]rune(text)) > 40000 {
			return errors.New("Slack report exceeds 40000 characters")
		}
		_, err := s.call(ctx, "chat.postMessage", s.bot, map[string]any{"channel": s.channel, "thread_ts": thread, "text": text, "mrkdwn": false, "unfurl_links": false, "unfurl_media": false})
		if err != nil {
			return err
		}
		file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err = file.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (s slackBridge) connect(ctx context.Context, g externalSyncChannel) error {
	info, err := s.call(ctx, "apps.connections.open", s.app, map[string]any{})
	if err != nil {
		return err
	}
	if !strings.HasPrefix(info.URL, "wss://") {
		return errors.New("invalid Slack socket URL")
	}
	ws, resp, err := websocket.DefaultDialer.DialContext(ctx, info.URL, nil)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return errors.New("Slack socket connection failed")
	}
	defer func() { _ = ws.Close() }()
	ws.SetReadLimit(2 << 20)
	refresh := func() error { return ws.SetReadDeadline(time.Now().Add(2 * time.Minute)) }
	ping := ws.PingHandler()
	ws.SetPingHandler(func(data string) error {
		if err := refresh(); err != nil {
			return err
		}
		return ping(data)
	})
	events := make(chan slackEnvelope)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(events)
		for {
			var e slackEnvelope
			if refresh() != nil || ws.ReadJSON(&e) != nil || e.Type == "disconnect" {
				return
			}
			select {
			case events <- e:
			case <-done:
				return
			}
		}
	}()
	var last time.Time
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			info, err := os.Stat(filepath.Join(g.b.Root, "outbox"))
			if err != nil {
				return err
			}
			if !info.ModTime().Equal(last) {
				if err := s.publish(ctx, g); err != nil {
					return err
				}
				last = info.ModTime()
			}
		case e, ok := <-events:
			if !ok {
				return errors.New("Slack socket disconnected")
			}
			if e.ID == "" {
				continue
			}
			name, body := s.request(e)
			if name != "" {
				if _, err := g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, name, body); err != nil {
					return err
				}
			}
			if err := ws.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
				return err
			}
			if ws.WriteJSON(map[string]string{"envelope_id": e.ID}) != nil {
				return errors.New("Slack acknowledgment failed")
			}
			if name != "" {
				if err := g.Intake(ctx); err != nil {
					return err
				}
			}
		}
	}
}

func RunWorkspaceSlackSync(args []string) error {
	f := newWorkspaceFlags("sync-slack")
	source, err := f.source(args)
	if err != nil {
		return err
	}
	if f.fs.NArg() != 0 {
		return errors.New("sync-slack takes no positional arguments")
	}
	s := slackBridge{app: os.Getenv("SLACK_APP_TOKEN"), bot: os.Getenv("SLACK_BOT_TOKEN"), channel: os.Getenv("SLACK_CHANNEL_ID"), client: &http.Client{Timeout: 15 * time.Second}}
	if !strings.HasPrefix(s.app, "xapp-") || !strings.HasPrefix(s.bot, "xoxb-") || !slackChannel.MatchString(s.channel) {
		return errors.New("set SLACK_APP_TOKEN (xapp-), SLACK_BOT_TOKEN (xoxb-) and SLACK_CHANNEL_ID")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := openWorkspaceCommand(ctx, source)
	if err != nil {
		return err
	}
	rt, b, err := c.externalBinding(ctx)
	if err != nil {
		return err
	}
	g := externalSyncChannel{c: c, rt: rt, b: b}
	auth, err := s.call(ctx, "auth.test", s.bot, map[string]any{})
	if err != nil {
		return err
	}
	if auth.User == "" || auth.Team == "" {
		return errors.New("Slack workspace bot required")
	}
	s.self, s.team = auth.User, auth.Team
	if err = g.Intake(ctx); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(b.Root, ".slack-lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("cannot lock Slack bridge for this binding")
	}
	for ctx.Err() == nil {
		if err = s.connect(ctx, g); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "sync-slack:", err, "(retry in 5s)")
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(5 * time.Second):
			}
			if err = g.Intake(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}
