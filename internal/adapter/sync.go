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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/i9wa4/tmux-panepals/internal/workspace"
)

type slackBridge struct {
	dirty                                *atomic.Bool
	exchange                             Exchange
	app, bot, channel, self, team, botID string
	workspace                            string
	webhook                              string
	installation                         webhookInstallation
	client                               *http.Client
}

type slackResponse struct {
	OK    *bool
	URL   string
	User  string `json:"user_id"`
	BotID string `json:"bot_id"`
	Team  string `json:"team_id"`
	Error string
}

const maxSlackResponseBytes = 1 << 20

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
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("calling Slack %s failed (HTTP %d)", method, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxSlackResponseBytes)).Decode(&result); err != nil {
		return result, fmt.Errorf("invalid Slack %s response", method)
	}
	if result.OK == nil || !*result.OK {
		return result, fmt.Errorf("calling Slack %s failed (HTTP %d): %s", method, resp.StatusCode, result.Error)
	}
	return result, nil
}

type slackEnvelope struct {
	Type    string
	ID      string          `json:"envelope_id"`
	Payload json.RawMessage `json:"payload"`
}

type slackEventPayload struct {
	App   string          `json:"api_app_id"`
	Team  string          `json:"team_id"`
	Event json.RawMessage `json:"event"`
}

type slackMessage struct {
	Type, Subtype, Channel, User, Text, TS string
	BotID                                  string `json:"bot_id"`
	Thread                                 string `json:"thread_ts"`
}

var (
	slackTime    = regexp.MustCompile(`^[0-9]{10,12}[.][0-9]{6}$`)
	slackChannel = regexp.MustCompile(`^[CG][A-Z0-9]{3,24}$`)
	slackUser    = regexp.MustCompile(`^[UW][A-Z0-9]+$`)
)

func (s slackBridge) request(env slackEnvelope) (string, []byte) {
	var payload slackEventPayload
	var e slackMessage
	if env.Type != "events_api" || !slackJSONObject(env.Payload, &payload, "api_app_id", "team_id", "event") ||
		!fitsSlackArchive(payload.Event) || !slackJSONObject(payload.Event, &e, "type", "subtype", "channel", "user", "text", "ts", "bot_id", "thread_ts") ||
		payload.App != s.app || payload.Team != s.team ||
		e.Channel != s.channel || e.Type != "app_mention" || e.Subtype != "" ||
		!slackUser.MatchString(e.User) || e.User == s.self || (s.botID != "" && e.BotID == s.botID) ||
		!slackTime.MatchString(e.TS) || (e.Thread != "" && !slackTime.MatchString(e.Thread)) ||
		!strings.Contains(e.Text, "<@"+s.self+">") || !utf8.ValidString(e.Text) ||
		strings.ContainsRune(e.Text, 0) || len(e.Text) > 32768 {
		return "", nil
	}
	name := "mention-" + s.app + "-" + s.channel + "-" + strings.ReplaceAll(e.TS, ".", "_") + ".md"
	return name, payload.Event
}

// The native transaction JSON-encodes the body again. Reserve message
// metadata headroom below its 60 KiB durable record limit.
func fitsSlackArchive(event []byte) bool {
	if len(event) > 32*1024 {
		return false
	}
	encoded, err := json.Marshal(string(event))
	return err == nil && len(encoded) <= 56*1024
}

// Slack routing objects must contain one unambiguous value per field. Decode
// only for verification, retaining the raw event for native mail.
func slackJSONObject(raw []byte, target any, canonicalKeys ...string) bool {
	if !utf8.Valid(raw) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		folded := strings.ToLower(name)
		if err != nil || !ok || seen[folded] {
			return false
		}
		for _, canonical := range canonicalKeys {
			if name != canonical && strings.EqualFold(name, canonical) {
				return false
			}
		}
		seen[folded] = true
		if dec.Decode(new(json.RawMessage)) != nil {
			return false
		}
	}
	return json.Unmarshal(raw, target) == nil
}

func (s slackBridge) permalink(event string) string {
	return s.workspace + "/archives/" + s.channel + "/p" + strings.Replace(event, ".", "", 1)
}

func (s slackBridge) mentionTime(name string) string {
	suffix, ok := strings.CutPrefix(name, "mention-"+s.app+"-"+s.channel+"-")
	ts, markdown := strings.CutSuffix(suffix, ".md")
	ts = strings.ReplaceAll(ts, "_", ".")
	if !ok || !markdown || !slackTime.MatchString(ts) {
		return ""
	}
	return ts
}

func (s slackBridge) reportText(r Report) (string, bool) {
	if r.Fresh {
		return r.Body, r.State == "message" && r.VerifiedFreshAdapterMessage()
	}
	if r.State != "reply" {
		return "", false
	}
	if r.VerifiedLocalReply() || r.VerifiedScheduledReply() {
		return r.Body, true
	}
	if ts := s.mentionTime(r.SourceFile); ts != "" && r.VerifiedMentionReply() {
		return s.mentionReplyText(ts, r.Body), true
	}
	return "", false
}

func (s slackBridge) mentionReplyText(ts, body string) string {
	return "<" + s.permalink(ts) + "|↩︎ 返信先>\n\n" + body
}

func (s slackBridge) reportEligible(r Report) bool {
	_, ok := s.reportText(r)
	return ok
}

var slackReportID = regexp.MustCompile("^m-(?:[0-9a-f]{32}|[0-9]{8}T[0-9]{6}[.][0-9]{9}Z-(?:[A-Za-z0-9]{6}|[0-9a-f]{32}))$")

func validSlackReportID(id string) bool {
	if !slackReportID.MatchString(id) {
		return false
	}
	if len(id) == 34 {
		return true
	}
	const layout = "20060102T150405.000000000Z"
	at, err := time.Parse(layout, id[2:2+len(layout)])
	return err == nil && at.Year() >= 1
}

func matchesOutbox(r Report, raw []byte) bool {
	return bytes.Equal(raw, []byte(r.Body))
}

type slackOutbox struct {
	path, destination string
	root              *os.Root
	lock              *os.File
	binding           []byte
}

func privateOutboxEntry(info os.FileInfo, directory bool) bool {
	owner, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(owner.Uid) == os.Geteuid() && info.Mode().Perm()&0o077 == 0 &&
		((directory && info.IsDir()) || (!directory && info.Mode().IsRegular()))
}

func openSlackOutbox(path, destination string) (*slackOutbox, error) {
	physical, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(path) || physical != path {
		return nil, errors.New("report route for Slack must be a physical path")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	lock, err := root.OpenFile(".lock", os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return &slackOutbox{path: path, destination: destination, root: root, lock: lock}, nil
}

func samePrivateFile(root *os.Root, name string, file *os.File) bool {
	current, err := root.Lstat(name)
	info, infoErr := file.Stat()
	return err == nil && infoErr == nil && privateOutboxEntry(current, false) && os.SameFile(current, info)
}

func readPrivateOutbox(root *os.Root, name string, limit int64) ([]byte, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readPrivateOutboxFile(root, name, file, limit)
}

func readPrivateOutboxFile(root *os.Root, name string, file *os.File, limit int64) ([]byte, error) {
	if !samePrivateFile(root, name, file) {
		return nil, errors.New("unowned Slack report entry")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || int64(len(raw)) > limit || !samePrivateFile(root, name, file) {
		return nil, errors.New("invalid Slack report entry")
	}
	return raw, nil
}

func (o *slackOutbox) withLock(fn func() error) (resultErr error) {
	if err := syscall.Flock(int(o.lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, syscall.Flock(int(o.lock.Fd()), syscall.LOCK_UN)) }()
	physical, err := filepath.EvalSymlinks(o.path)
	current, pathErr := os.Lstat(o.path)
	opened, rootErr := o.root.Stat(".")
	if err != nil || physical != o.path || pathErr != nil || rootErr != nil ||
		!privateOutboxEntry(current, true) || !os.SameFile(current, opened) || !samePrivateFile(o.root, ".lock", o.lock) {
		return errors.New("report route or lock for Slack changed")
	}
	raw, err := readPrivateOutbox(o.root, "binding.json", 8192)
	if err != nil {
		return err
	}
	var binding struct {
		Destination, Root string
		GitHub            bool
	}
	if json.Unmarshal(raw, &binding) != nil || binding.Root != o.path || binding.Destination != o.destination ||
		binding.GitHub || o.binding != nil && !bytes.Equal(o.binding, raw) {
		return errors.New("slack report binding changed or does not match")
	}
	o.binding = raw
	return fn()
}

func (o *slackOutbox) checkBox(name string) error {
	info, err := o.root.Lstat(name)
	if err != nil {
		return err
	}
	if !privateOutboxEntry(info, true) {
		return errors.New("slack report box is not an owned private directory")
	}
	return nil
}

func syncReportBox(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	return dir.Sync()
}

func (o *slackOutbox) releaseClaim(name string, claim *os.File) error {
	if !samePrivateFile(o.root, name, claim) {
		return errors.New("slack report claim owner changed")
	}
	if err := o.root.Remove(name); err != nil {
		return err
	}
	return syncReportBox(o.root, "outbox")
}

func (o *slackOutbox) finishSentReport(name string, claim *os.File) error {
	if err := errors.Join(syncReportBox(o.root, "sent"), syncReportBox(o.root, "outbox")); err != nil {
		return err
	}
	return o.releaseClaim(name, claim)
}

func (s slackBridge) sendReports(ctx context.Context, root string, reports []Report) error {
	for _, r := range reports {
		text, eligible := s.reportText(r)
		if !eligible {
			continue
		}
		if err := s.sendReport(ctx, root, r, text); err != nil {
			return err
		}
	}
	return nil
}

func (s slackBridge) sendReport(ctx context.Context, root string, r Report, text string) error {
	if !validSlackReportID(r.ID) {
		return errors.New("invalid Slack report ID")
	}
	if utf8.RuneCountInString(text) > 40000 {
		return errors.New("outgoing Slack report exceeds 40000 characters")
	}
	outbox, err := openSlackOutbox(root, s.team+"-"+s.channel)
	if err != nil {
		return err
	}
	defer func() { _ = outbox.root.Close() }()
	defer func() { _ = outbox.lock.Close() }()

	original := "outbox/" + r.ID + ".md"
	sent := "sent/" + r.ID + ".md"
	claimName := "outbox/." + r.ID + ".claim"
	var claim *os.File
	var endpoint string
	var reportBytes, claimBytes []byte
	defer func() {
		if claim != nil {
			_ = claim.Close()
		}
	}()
	err = outbox.withLock(func() error {
		if _, err := outbox.root.Lstat(".slack-sent-" + r.ID); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := outbox.checkBox("outbox"); err != nil {
			return err
		}
		if err := outbox.checkBox("sent"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		archived, archivedErr := readPrivateOutbox(outbox.root, sent, 64*1024)
		if archivedErr != nil && !errors.Is(archivedErr, os.ErrNotExist) {
			return archivedErr
		}
		source, sourceErr := readPrivateOutbox(outbox.root, original, 64*1024)
		if archivedErr == nil {
			if !matchesOutbox(r, archived) || sourceErr == nil && !bytes.Equal(archived, source) ||
				sourceErr != nil && !errors.Is(sourceErr, os.ErrNotExist) {
				return errors.New("conflicting archived Slack report")
			}
			source = archived
		} else if sourceErr != nil || !matchesOutbox(r, source) {
			return errors.New("slack report does not match its outbox projection")
		}
		reportBytes = source
		claimBytes = fmt.Appendf(nil, "%x\n", sha256.Sum256(source))
		prior, err := outbox.root.OpenFile(claimName, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err == nil {
			defer func() { _ = prior.Close() }()
			priorBytes, err := readPrivateOutboxFile(outbox.root, claimName, prior, 65)
			if err != nil || !bytes.Equal(priorBytes, claimBytes) {
				return errors.New("conflicting Slack report claim")
			}
			// A previous delivery may have archived the Report before releasing its claim.
			if archivedErr == nil && errors.Is(sourceErr, os.ErrNotExist) {
				return outbox.finishSentReport(claimName, prior)
			}
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if archivedErr == nil {
			return nil
		}
		endpoint, err = s.installation.endpoint(s.webhook, s.app, s.team, s.channel)
		if err != nil {
			return err
		}
		claim, err = outbox.root.OpenFile(claimName, os.O_RDWR|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		if _, err := claim.Write(claimBytes); err != nil {
			return err
		}
		return errors.Join(claim.Sync(), syncReportBox(outbox.root, "outbox"))
	})
	if err != nil || claim == nil {
		return err
	}

	postErr := postSlackWebhook(ctx, s.client.Transport, endpoint, text)
	rejected := errors.Is(postErr, errWebhookNoPost)
	if postErr != nil && !rejected {
		return postErr
	}

	err = outbox.withLock(func() error {
		if err := outbox.checkBox("outbox"); err != nil {
			return err
		}
		if !samePrivateFile(outbox.root, claimName, claim) {
			return errors.New("slack report claim owner changed")
		}
		actualClaim, err := readPrivateOutbox(outbox.root, claimName, 65)
		if err != nil || !bytes.Equal(actualClaim, claimBytes) {
			return errors.New("slack report claim changed")
		}
		actualSource, err := readPrivateOutbox(outbox.root, original, 64*1024)
		if err != nil || !bytes.Equal(actualSource, reportBytes) {
			return errors.New("slack report outbox changed during delivery")
		}
		boxErr := outbox.checkBox("sent")
		if boxErr != nil && !errors.Is(boxErr, os.ErrNotExist) {
			return boxErr
		}
		if boxErr == nil {
			if _, err := outbox.root.Lstat(sent); !errors.Is(err, os.ErrNotExist) {
				return errors.New("slack report archive appeared during delivery")
			}
		}
		if rejected {
			return outbox.releaseClaim(claimName, claim)
		}
		if errors.Is(boxErr, os.ErrNotExist) {
			if err := outbox.root.Mkdir("sent", 0o700); err != nil {
				return err
			}
			if err := syncReportBox(outbox.root, "."); err != nil {
				return err
			}
		}
		if err := outbox.root.Rename(original, sent); err != nil {
			return err
		}
		return outbox.finishSentReport(claimName, claim)
	})
	return errors.Join(postErr, err)
}

func newBridge(ctx context.Context) (slackBridge, error) {
	s := slackBridge{
		app:     os.Getenv("SLACK_APP_ID"),
		bot:     os.Getenv("SLACK_BOT_TOKEN"),
		channel: os.Getenv("SLACK_CHANNEL_ID"),
		webhook: os.Getenv("SLACK_WEBHOOK_URL"),
		installation: webhookInstallation{
			App:       os.Getenv("SLACK_WEBHOOK_APP_ID"),
			Team:      os.Getenv("SLACK_WEBHOOK_TEAM_ID"),
			Channel:   os.Getenv("SLACK_WEBHOOK_CHANNEL_ID"),
			URLSHA256: os.Getenv("SLACK_WEBHOOK_URL_SHA256"),
		},
		client: &http.Client{Timeout: 15 * time.Second},
	}
	if !slackAppID.MatchString(s.app) || !strings.HasPrefix(s.bot, "xoxb-") || !slackChannel.MatchString(s.channel) {
		return s, errors.New("set SLACK_APP_ID, SLACK_BOT_TOKEN (xoxb-), and SLACK_CHANNEL_ID")
	}
	auth, err := s.call(ctx, "auth.test", s.bot, map[string]any{})
	if err != nil {
		return s, err
	}
	if !slackUser.MatchString(auth.User) || !teamID.MatchString(auth.Team) {
		return s, errors.New("expected a Slack workspace bot")
	}
	location, err := url.Parse(auth.URL)
	if err != nil || location.Scheme != "https" || location.Host != location.Hostname() ||
		!strings.HasSuffix(location.Hostname(), ".slack.com") || location.User != nil ||
		(location.Path != "" && location.Path != "/") || location.RawQuery != "" ||
		location.ForceQuery || location.Fragment != "" {
		return s, errors.New("invalid Slack workspace URL")
	}
	s.workspace = "https://" + location.Hostname()
	s.self, s.team, s.botID = auth.User, auth.Team, auth.BotID
	return s, nil
}

func (s slackBridge) pending(dir string) (string, error) {
	if !teamID.MatchString(s.team) || !slackChannel.MatchString(s.channel) {
		return "", errors.New("invalid Slack destination")
	}
	path := filepath.Join(dir, "mentions-v1", s.app+"-"+s.team+"-"+s.channel)
	return path, os.MkdirAll(path, 0o700)
}

var teamID = regexp.MustCompile(`^T[A-Z0-9]+$`)

func (s slackBridge) receive(queue string, e slackEnvelope) error {
	name, body := s.request(e)
	if name == "" {
		return nil
	}
	err := enqueue(queue, name, body)
	if err == nil && s.dirty != nil {
		s.dirty.Store(true)
	}
	return err
}

func readMentionQueueEntry(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !privateOutboxEntry(info, false) || info.Size() > 32*1024 {
		return nil, errors.New("unsafe Slack mention queue entry")
	}
	body, err := io.ReadAll(io.LimitReader(f, 32*1024+1))
	if err != nil || len(body) > 32*1024 {
		return nil, errors.New("cannot read bounded Slack mention queue entry")
	}
	return body, nil
}

func (s slackBridge) sync(ctx context.Context, queue string) error {
	entries, err := s.queuePage(ctx, queue)
	if err != nil {
		return err
	}
	for _, name := range entries {
		path := filepath.Join(queue, name)
		body, err := readMentionQueueEntry(path)
		if err != nil {
			return err
		}
		if _, err = s.exchange(ctx, name, body); err != nil {
			return err
		}
		if err = os.Remove(path); err != nil {
			return err
		}
	}
	result, err := s.exchange(ctx, "", nil)
	if err != nil {
		return err
	}
	return s.sendReports(ctx, result.Root, result.Reports)
}

type Report = workspace.ExternalReport

type Batch struct {
	Root    string
	Reports []Report
}

type Exchange func(context.Context, string, []byte) (Batch, error)
