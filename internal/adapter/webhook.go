package adapter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

const webhookInstallationFile = "slack-webhook-installation.json"

var (
	slackAppID             = regexp.MustCompile("^A[A-Z0-9]{3,24}$")
	webhookPath            = regexp.MustCompile("^/services/[A-Za-z0-9]+/[A-Za-z0-9]+/[A-Za-z0-9]+$")
	errWebhookInstallation = errors.New("Slack webhook installation is missing or does not match the configured credential and destination")
	errWebhookNoPost       = errors.New("Slack webhook was rate limited before posting")
	errWebhookUnknown      = errors.New("Slack webhook delivery outcome is unknown")
)

type webhookInstallation struct {
	Version          int    `json:"version"`
	App              string `json:"app_id"`
	Team             string `json:"team_id"`
	Channel          string `json:"channel_id"`
	CredentialSHA256 string `json:"credential_sha256"`
}

// The operator installs this evidence from the Slack installation that issued
// the URL. Neither bot auth nor the webhook's response attests its channel.
func installedWebhook(root, rawURL, app, team, channel string) (string, error) {
	box, err := os.OpenRoot(root)
	if err != nil {
		return "", errWebhookInstallation
	}
	defer func() { _ = box.Close() }()
	info, err := box.Stat(".")
	if err != nil || !privateOutboxEntry(info, true) {
		return "", errWebhookInstallation
	}
	data, err := readPrivateOutbox(box, webhookInstallationFile, 4096)
	if err != nil {
		return "", errWebhookInstallation
	}
	return validateWebhookInstallation(data, rawURL, app, team, channel)
}

func validateWebhookInstallation(data []byte, rawURL, app, team, channel string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host != "hooks.slack.com" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" ||
		!webhookPath.MatchString(u.Path) || rawURL != "https://hooks.slack.com"+u.Path {
		return "", errWebhookInstallation
	}
	digest := sha256.Sum256([]byte(rawURL))
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var record webhookInstallation
	if !slackJSONObject(data, &record, "version", "app_id", "team_id", "channel_id", "credential_sha256") ||
		dec.Decode(&record) != nil || dec.Decode(new(json.RawMessage)) != io.EOF ||
		record.Version != 1 || !slackAppID.MatchString(app) || !teamID.MatchString(team) ||
		!slackChannel.MatchString(channel) || record.App != app || record.Team != team ||
		record.Channel != channel || record.CredentialSHA256 != hex.EncodeToString(digest[:]) {
		return "", errWebhookInstallation
	}
	return rawURL, nil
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
