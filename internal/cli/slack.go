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
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/i9wa4/tmux-panepals/internal/config"
	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

type slackBridge struct {
	app, bot, channel, self, team, botID string
	started                              int64
	client                               *http.Client
}

type slackResponse struct {
	OK    bool
	URL   string
	User  string `json:"user_id"`
	BotID string `json:"bot_id"`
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
		return result, fmt.Errorf("calling Slack %s request failed", method)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || !result.OK {
		return result, fmt.Errorf("calling Slack %s failed (HTTP %d): %s", method, resp.StatusCode, result.Error)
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
			BotID                                  string `json:"bot_id"`
			Thread                                 string `json:"thread_ts"`
		}
	}
}

var (
	slackTime    = regexp.MustCompile(`^[0-9]{10,12}[.][0-9]{6}$`)
	slackChannel = regexp.MustCompile(`^[CG][A-Z0-9]{3,24}$`)
)

func (s slackBridge) request(env slackEnvelope) (string, []byte) {
	e := env.Payload.Event
	if env.Type != "events_api" || env.Payload.Team != s.team || e.Channel != s.channel || e.Type != "message" || (e.Subtype != "" && e.Subtype != "bot_message") || e.User == s.self || !slackTime.MatchString(e.TS) {
		return "", nil
	}
	posted, err := strconv.ParseInt(strings.Replace(e.TS, ".", "", 1), 10, 64)
	if err != nil || posted < s.started || (s.botID != "" && e.BotID == s.botID) || strings.TrimSpace(e.Text) == "" || strings.ContainsRune(e.Text, 0) {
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
	body := []byte(e.Text)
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
		if !r.Fresh && thread == "" {
			continue
		}
		marker := filepath.Join(root, ".slack-sent-"+r.ID)
		if _, err := os.Lstat(marker); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		text := r.Body
		if !r.Fresh && r.State != "reply" {
			text = "[" + r.State + "] " + text
		}
		if len([]rune(text)) > 40000 {
			return errors.New("outgoing Slack report exceeds 40000 characters")
		}
		post := map[string]any{"channel": s.channel, "text": text, "mrkdwn": false, "unfurl_links": false, "unfurl_media": false}
		// Keep text for notifications, screen readers and clients without blocks.
		if len([]rune(text)) <= 12000 {
			post["blocks"] = []map[string]string{{"type": "markdown", "text": text}}
		}
		if !r.Fresh {
			post["thread_ts"] = thread
		}
		result, err := s.call(ctx, "chat.postMessage", s.bot, post)
		if err != nil && result.Error == "invalid_blocks" && post["blocks"] != nil {
			delete(post, "blocks")
			_, err = s.call(ctx, "chat.postMessage", s.bot, post)
		}
		if err != nil {
			return err
		}
		file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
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
		return errors.New("cannot connect to Slack socket")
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
					fmt.Fprintln(os.Stderr, "sync-slack: outbox:", err, "(retry in 5s)")
					continue
				}
				last = info.ModTime()
			}
		case e, ok := <-events:
			if !ok {
				return errors.New("lost Slack socket connection")
			}
			if e.ID == "" {
				continue
			}
			name, body := s.request(e)
			if name != "" {
				if err := retryWorkspaceAdmission(ctx, func() (bool, error) {
					wrote, err := g.c.mail.DeliverExternalInput(ctx, g.rt, g.b, name, body)
					return !wrote, err
				}); err != nil {
					return err
				}
			}
			if err := ws.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
				return err
			}
			if ws.WriteJSON(map[string]string{"envelope_id": e.ID}) != nil {
				return errors.New("could not acknowledge Slack event")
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
	started := time.Now().UnixMicro()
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
	g, err := slackInterface(ctx, source)
	if err != nil {
		return err
	}
	auth, err := s.call(ctx, "auth.test", s.bot, map[string]any{})
	if err != nil {
		return err
	}
	if auth.User == "" || auth.Team == "" {
		return errors.New("expected a Slack workspace bot")
	}
	s.self, s.team, s.botID, s.started = auth.User, auth.Team, auth.BotID, started
	base := g.b
	b, err := slackBinding(g.c.mail.Store.StateRoot, base, s.team+"-"+s.channel)
	if err != nil {
		return err
	}
	lock, err := lockSlack(filepath.Dir(b.Root), g.rt.SessionIdentity(), b.Slack)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	g.b = b
	fmt.Fprintf(os.Stderr, "sync-slack: channel %s, interface %s (%s), mailbox %s\n", s.channel, b.Node, g.c.runtime.Pane, b.Root)
	return runSlackListener(ctx, 5*time.Second, func() error {
		if err := g.Intake(ctx); err != nil {
			return err
		}
		return s.connect(ctx, g)
	}, func() error {
		next, err := slackInterface(ctx, source)
		if err != nil {
			return err
		}
		if next.rt.SessionIdentity() != g.rt.SessionIdentity() || next.b.Workspace != b.Workspace || next.b.Node != b.Node || next.b.Session != b.Session {
			return errors.New("waiting for the original workspace, session and interface")
		}
		next.b = b
		g = next
		return nil
	})
}

func slackInterface(ctx context.Context, source config.Source) (externalSyncChannel, error) {
	pane, _, err := syncInterfacePane(ctx, source, "sync-slack")
	if err != nil {
		return externalSyncChannel{}, err
	}
	c, err := openWorkspaceCommandAtPane(ctx, source, heartbeatRoute{}, workspace.CallerIdentity{}, pane)
	if err != nil {
		return externalSyncChannel{}, err
	}
	rt, err := c.namedCaller(ctx)
	if err != nil {
		return externalSyncChannel{}, err
	}
	if c.caller.Caller.Role != c.topology.InterfaceNode {
		return externalSyncChannel{}, errors.New("sync-slack requires the verified interface pane")
	}

	b := workspace.ExternalBinding{Workspace: c.caller.Root, Session: rt.Name(), Node: c.topology.InterfaceNode, Senders: c.remoteAllowedSenders()}
	return externalSyncChannel{c: c, rt: rt, b: b}, nil
}

// Recover the same interface after a pane restart. Never follow a different
// session just because its name or foreground role happens to match.
func runSlackListener(ctx context.Context, delay time.Duration, serve, refresh func() error) error {
	for ctx.Err() == nil {
		err := serve()
		for err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "sync-slack: %v (retry in %s)\n", err, delay)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(delay):
			}
			err = refresh()
		}

	}
	return nil
}
