package adapter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

var (
	slackAppID             = regexp.MustCompile("^A[A-Z0-9]{3,24}$")
	webhookPath            = regexp.MustCompile("^/services/[A-Za-z0-9]+/[A-Za-z0-9]+/[A-Za-z0-9]+$")
	errWebhookInstallation = errors.New("Slack webhook is missing, invalid, or does not match its pinned destination")
	errWebhookNoPost       = errors.New("Slack webhook was rate limited before posting")
	errWebhookUnknown      = errors.New("Slack webhook delivery outcome is unknown")
)

// The operator attests the installed URL's destination. Slack token
// authentication and a successful webhook receipt do not attest that channel.
func (s slackBridge) webhookBinding(destination string) (workspace.SlackWebhookBinding, error) {
	u, err := url.Parse(s.webhook)
	if err != nil || u.Scheme != "https" || u.Host != "hooks.slack.com" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" ||
		!webhookPath.MatchString(u.Path) || s.webhook != "https://hooks.slack.com"+u.Path ||
		!slackAppID.MatchString(s.app) || !teamID.MatchString(s.team) || !slackChannel.MatchString(s.channel) ||
		destination != s.team+"-"+s.channel {
		return workspace.SlackWebhookBinding{}, errWebhookInstallation
	}
	digest := sha256.Sum256([]byte(s.webhook))
	return workspace.SlackWebhookBinding{
		App: s.app, Team: s.team, Channel: s.channel, Destination: destination,
		URLSHA256: fmt.Sprintf("%x", digest),
	}, nil
}

func postSlackWebhook(ctx context.Context, transport http.RoundTripper, endpoint, text string) error {
	body, err := json.Marshal(struct {
		Text        string `json:"text"`
		UnfurlLinks bool   `json:"unfurl_links"`
		UnfurlMedia bool   `json:"unfurl_media"`
	}{Text: text})
	if err != nil {
		return errWebhookUnknown
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errWebhookUnknown
	}
	// Disable Go's implicit retry for a replayable request body.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return errWebhookUnknown
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return errWebhookNoPost
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65))
	if err != nil || resp.StatusCode != http.StatusOK || (string(raw) != "ok" && string(raw) != "ok\n") {
		return errWebhookUnknown
	}
	return nil
}
