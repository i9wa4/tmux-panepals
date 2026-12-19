package githubsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	pageSize         = 100
	maxPages         = 20
	maxFirstRunPages = 500
	transientBackoff = 60 * time.Second
	defaultRateWait  = 60 * time.Second
)

// Report is one retained channel report to publish. SourceFile is the channel
// file of the claimed request it answers (for GitHub input: "<comment-id>.md").
type Report struct {
	ID, Body, SourceFile string
	FreshIssue           string
	ParentIssue          string
	// Fresh marks a message the interface sent to the virtual recipient
	// without answering a comment. CreatedAt is when it was committed.
	Fresh     bool
	CreatedAt time.Time
}

// Channel is the external filesystem channel as this pass uses it.
type Channel interface {
	// Deliver publishes one request file; it reports false when the name was
	// already delivered, which is never an error.
	Deliver(ctx context.Context, name string, text []byte) (bool, error)
	// Intake runs the channel's own acceptance scan for newly delivered files.
	Intake(ctx context.Context) error
	Reports(ctx context.Context) ([]Report, error)
}

// ReplyChannel is implemented by a workspace channel that can retain a
// confirmed native source when a GitHub comment answers a posted message.
type ReplyChannel interface {
	DeliverReply(context.Context, string, []byte, string) (bool, error)
}

// Options configures one pass.
type Options struct {
	Issue     Issue
	StatePath string
	// BindingPath is the claim file of the external binding. When set, the
	// first Issue to run claims it and any other Issue is refused.
	BindingPath string
	Reservation *ReservationOptions
	Client      Client
	Channel     Channel
	Now         func() time.Time
	Stderr      io.Writer
}

// Result summarizes one pass. Skipped is the single visible line printed when a
// pass did nothing because GitHub asked it to wait.
type Result struct {
	Delivered, Posted int
	Skipped           string
}

type comment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	User      struct {
		ID int64 `json:"id"`
	} `json:"user"`
}

var sourceFile = regexp.MustCompile(`^([1-9][0-9]*)\.md$`)

// Run performs one bounded pass: fetch new comments, deliver them, run channel
// intake, then publish outstanding reports. A rate limit or GitHub 5xx ends the
// pass with Skipped set and no error; anything else unexpected is an error.
func Run(ctx context.Context, o Options) (result Result, retErr error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	started := o.Now().UTC()
	var claimedAt time.Time
	var unlock func()
	var renew func() error
	var err error
	if o.Reservation != nil {
		if skipped, stop, prior, preflightErr := reservationPreflight(ctx, o, started); preflightErr != nil || stop {
			return skipped, preflightErr
		} else {
			claimedAt, unlock, renew, err = beginReservation(ctx, o, prior)
		}
	} else {
		unlock, err = lockState(o.StatePath)
	}
	if err != nil {
		return result, err
	}
	defer unlock()
	if renew != nil {
		defer func() { retErr = errors.Join(retErr, renew()) }()
	}
	st, err := loadState(o.StatePath)
	if err != nil {
		return result, err
	}
	if until, err := time.Parse(time.RFC3339, st.NotBefore); err == nil && o.Now().Before(until) {
		result.Skipped = fmt.Sprintf("sync-gh-issue: skipped until %s (waiting as GitHub asked)", until.Format(time.RFC3339))
		say(o, result.Skipped)
		return result, nil
	}
	save := func() error { return saveState(o.StatePath, st) }
	wait := func(reason string, d time.Duration) (Result, error) {
		until := o.Now().Add(d).UTC()
		st.NotBefore = until.Format(time.RFC3339)
		result.Skipped = fmt.Sprintf("sync-gh-issue: skipped until %s (%s)", until.Format(time.RFC3339), reason)
		say(o, result.Skipped)
		return result, save()
	}

	if o.Reservation == nil && o.BindingPath != "" {
		claimedAt, err = claimBinding(o.BindingPath, o.Issue, started, func() error {
			return requirePrivateRepository(ctx, o)
		})
		if err != nil {
			return repositoryFailure(o, result, err, wait)
		}
	}
	if st.FirstRunAt == "" {
		st.FirstRunAt = started.Format(time.RFC3339Nano)
		if err := saveState(o.StatePath, st); err != nil {
			return result, err
		}
	}

	fetched, resp, err := fetchComments(ctx, o, &st)
	if err != nil {
		return repositoryFailure(o, result, err, wait)
	}
	if resp != nil {
		switch {
		case isRateLimit(*resp):
			return wait(fmt.Sprintf("HTTP %d rate limit", resp.Status), rateDelay(*resp, o.Now()))
		case resp.Status >= 500:
			return wait(fmt.Sprintf("HTTP %d from GitHub", resp.Status), transientBackoff)
		default:
			return result, fmt.Errorf("GitHub returned HTTP %d for the Issue's comments (check the login and the Issue URL)", resp.Status)
		}
	}
	// Pending POSTs remain uncertain even when fetched comments have the same
	// body. Only a confirmed POST response may establish a native reply parent.
	if !st.Initialized {
		// First run: the newest comment is "seen"; nothing is delivered.
		if n := len(fetched.comments); n > 0 {
			last := fetched.comments[n-1]
			st.LastSeenID, st.LastSeenCreatedAt = last.ID, last.CreatedAt
		}
		st.Initialized = true
		if err := save(); err != nil {
			return result, err
		}
	} else if err := ingest(ctx, o, &st, fetched.comments, &result, save); err != nil {
		return result, err
	}
	if fetched.complete && !fetched.notModified {
		st.ETag, st.ETagURL, st.ETagFull = fetched.etag, fetched.etagURL, fetched.full
	}
	if err := save(); err != nil {
		return result, err
	}
	// A previous pass may have saved its delivery cursor before Intake failed.
	// The channel also accepts independently published files on a shared binding.
	// Always reconcile its durable inbox and read archives, even on a quiet pass.
	if err := o.Channel.Intake(ctx); err != nil {
		return result, err
	}
	return post(ctx, o, &st, claimedAt, result, save, wait)
}

// Hold the target Issue lock across ownership checks, visibility verification,
// and any transient wait write. Another session's live Issue is never touched.
func reservationPreflight(ctx context.Context, o Options, now time.Time) (Result, bool, *reservationRecord, error) {
	unlock, err := lockState(o.StatePath)
	if err != nil {
		return Result{}, false, nil, err
	}
	defer unlock()
	p := o.Reservation
	registry, err := readReservationRegistry(p.RegistryPath)
	if err != nil {
		return Result{}, false, nil, err
	}
	wanted := canonicalIssue(o.Issue).URL()
	key := reservationSessionKey(p.Workspace, p.Identity)
	activeOwn := false
	var expiredOwn *reservationRecord
	for ownerKey, record := range registry.Sessions {
		expires, err := time.Parse(time.RFC3339Nano, record.ExpiresAt)
		if err != nil {
			return Result{}, false, nil, errors.New("sync-gh-issue reservation expiry is unreadable")
		}
		if !now.Before(expires) {
			if ownerKey == key && record.Issue == wanted && record.Workspace == p.Workspace && record.Session == p.Session && record.Identity == p.Identity && record.BindingKey == p.BindingKey {
				copy := record
				expiredOwn = &copy
			}
			continue
		}
		if ownerKey == key {
			if record.Issue != wanted {
				return Result{}, false, nil, fmt.Errorf("session %s already reserves %s until %s", p.Session, record.Issue, record.ExpiresAt)
			}
			if record.Workspace != p.Workspace || record.Session != p.Session || record.Identity != p.Identity || record.BindingKey != p.BindingKey {
				return Result{}, false, nil, errors.New("sync-gh-issue reservation identity or binding changed; inspect it before continuing")
			}
			activeOwn = true
		} else if record.Issue == wanted {
			return Result{}, false, nil, fmt.Errorf("Issue %s is reserved by another verified session until %s", wanted, record.ExpiresAt)
		}
	}
	if activeOwn {
		return Result{}, false, nil, nil
	}
	st, err := loadState(o.StatePath)
	if err != nil {
		return Result{}, false, nil, err
	}
	if until, err := time.Parse(time.RFC3339, st.NotBefore); err == nil && o.Now().Before(until) {
		if expiredOwn != nil {
			return Result{}, false, expiredOwn, nil
		}
		result := Result{Skipped: fmt.Sprintf("sync-gh-issue: skipped until %s (waiting as GitHub asked)", until.Format(time.RFC3339))}
		say(o, result.Skipped)
		return result, true, nil, nil
	}
	if err := requirePrivateRepository(ctx, o); err == nil {
		return Result{}, false, nil, nil
	} else {
		result, failure := repositoryFailure(o, Result{}, err, func(reason string, d time.Duration) (Result, error) {
			until := o.Now().Add(d).UTC()
			st.NotBefore = until.Format(time.RFC3339)
			result := Result{Skipped: fmt.Sprintf("sync-gh-issue: skipped until %s (%s)", until.Format(time.RFC3339), reason)}
			say(o, result.Skipped)
			return result, saveState(o.StatePath, st)
		})
		return result, true, nil, failure
	}
}

type repositoryHTTPError struct {
	response Response
}

func (e *repositoryHTTPError) Error() string {
	return fmt.Sprintf("GitHub returned HTTP %d while verifying the authenticated request", e.response.Status)
}

func requirePrivateRepository(ctx context.Context, o Options) error {
	expected := o.Issue.Owner + "/" + o.Issue.Repo
	resp, err := o.Client.Get(ctx, "repos/"+expected, "")
	if err != nil {
		return err
	}
	if resp.Status != http.StatusOK {
		return &repositoryHTTPError{response: resp}
	}
	var repo struct {
		FullName   string `json:"full_name"`
		Private    bool   `json:"private"`
		Visibility string `json:"visibility"`
	}
	if err := json.Unmarshal(resp.Body, &repo); err != nil {
		return fmt.Errorf("cannot verify GitHub repository visibility: %w", err)
	}
	if !strings.EqualFold(repo.FullName, expected) || !repo.Private || repo.Visibility != "private" {
		return errors.New("sync-gh-issue requires an Issue in the specified private GitHub repository")
	}
	return nil
}

func repositoryFailure(o Options, result Result, err error, wait func(string, time.Duration) (Result, error)) (Result, error) {
	var visibility *repositoryHTTPError
	if errors.As(err, &visibility) {
		switch resp := visibility.response; {
		case isRateLimit(resp):
			return wait(fmt.Sprintf("HTTP %d rate limit", resp.Status), rateDelay(resp, o.Now()))
		case resp.Status >= 500:
			return wait(fmt.Sprintf("HTTP %d from GitHub", resp.Status), transientBackoff)
		}
	}
	return result, err
}

func say(o Options, line string) {
	if o.Stderr != nil {
		_, _ = fmt.Fprintln(o.Stderr, line)
	}
}

type fetchResult struct {
	comments    []comment
	notModified bool
	complete    bool
	etag        string
	etagURL     string
	full        bool
}

func commentsURL(o Options, st State, page int) string {
	query := url.Values{"per_page": {strconv.Itoa(pageSize)}, "page": {strconv.Itoa(page)}}
	if st.Initialized && st.LastSeenCreatedAt != "" {
		query.Set("since", st.LastSeenCreatedAt)
	}
	return o.Issue.commentsEndpoint() + "?" + query.Encode()
}

// fetchComments reads the comments updated since the last seen comment was
// created. The stored ETag is sent only with the exact URL it came from, and
// never when the answer could hide a next page or a pending reply needs
// matching. A non-nil Response means GitHub refused or failed the request.
func fetchComments(ctx context.Context, o Options, st *State) (fetchResult, *Response, error) {
	var out fetchResult
	first := commentsURL(o, *st, 1)
	etag := ""
	if st.Initialized && st.ETagURL == first && !st.ETagFull && len(st.Pending) == 0 {
		etag = st.ETag
	}
	limit := maxPages
	if !st.Initialized {
		limit = maxFirstRunPages
	}
	for page := 1; page <= limit; page++ {
		endpoint, tag := commentsURL(o, *st, page), ""
		if page == 1 {
			tag = etag
		}
		if err := requirePrivateRepository(ctx, o); err != nil {
			return out, nil, err
		}
		resp, err := o.Client.Get(ctx, endpoint, tag)
		if err != nil {
			return out, nil, err
		}
		if resp.Status == http.StatusNotModified && page == 1 && tag != "" {
			out.notModified, out.complete = true, true
			return out, nil, nil
		}
		if resp.Status != http.StatusOK {
			return out, &resp, nil
		}
		var items []comment
		if err := json.Unmarshal(resp.Body, &items); err != nil {
			return out, nil, errors.New("GitHub returned comments that are not valid JSON")
		}
		if page == 1 {
			out.etag, out.etagURL, out.full = resp.Header["etag"], first, len(items) == pageSize
		}
		out.comments = append(out.comments, items...)
		if len(items) < pageSize {
			out.complete = true
			break
		}
	}
	if !out.complete && !st.Initialized {
		return out, nil, fmt.Errorf("the Issue has more than %d comments; the first run cannot find the newest one", maxFirstRunPages*pageSize)
	}
	sort.Slice(out.comments, func(i, j int) bool { return out.comments[i].ID < out.comments[j].ID })
	return out, nil, nil
}

func normalized(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(normalized(text)))
	return hex.EncodeToString(sum[:])
}

func postedID(st *State, comment int64) bool {
	for _, id := range st.Posted {
		if id == comment {
			return true
		}
	}
	return false
}

// Only an authenticated numeric author mismatch excludes an unresolved POST.
// GitHub timestamps can have lower precision or clock skew relative to the
// local attempt, so they never prove that a same-author comment came first.
func uncertainCandidate(st *State, c comment) bool {
	for reportID := range st.Pending {
		if actor := st.PendingAuthorID[reportID]; actor > 0 && c.User.ID > 0 && actor != c.User.ID {
			continue
		}
		return true
	}
	return false
}

func holdComment(o Options, st *State, c comment, reason string, save func() error) error {
	id := strconv.FormatInt(c.ID, 10)
	if _, exists := st.Held[id]; !exists {
		if err := validComment(c); err != nil {
			return err
		}
		st.Held[id] = digest(c.Body)
		st.HeldSnapshots[id] = heldSnapshot{Body: c.Body, CreatedAt: c.CreatedAt, AuthorID: c.User.ID, Reason: reason}
		say(o, fmt.Sprintf("sync-gh-issue: comment %d held: %s", c.ID, reason))
	}
	st.LastSeenID, st.LastSeenCreatedAt = c.ID, c.CreatedAt
	return save()
}

func validComment(c comment) error {
	text := []byte(c.Body)
	if len(text) > 32*1024 || !utf8.Valid(text) || strings.ContainsRune(c.Body, 0) {
		return fmt.Errorf("comment %d cannot be delivered or held (over 32768 bytes, not UTF-8 or contains NUL); edit or delete it on the Issue", c.ID)
	}
	return nil
}

func ingest(ctx context.Context, o Options, st *State, comments []comment, result *Result, save func() error) error {
	for _, c := range comments {
		if c.ID <= st.LastSeenID {
			continue
		}
		if !postedID(st, c.ID) {
			if uncertainCandidate(st, c) {
				if err := holdComment(o, st, c, "cannot exclude an unresolved POST by authenticated author", save); err != nil {
					return err
				}
				continue
			}
		}
		if !postedID(st, c.ID) && strings.TrimSpace(c.Body) != "" {
			if err := validComment(c); err != nil {
				return err
			}
			text := []byte(c.Body)
			name := fmt.Sprintf("%d.md", c.ID)
			var wrote bool
			var err error
			if sourceID, parented := confirmedReplySource(o, st, c.Body); parented {
				if sourceID == "" {
					if err := holdComment(o, st, c, "parent has no unique confirmed post in this Issue", save); err != nil {
						return err
					}
					continue
				}
				channel, ok := o.Channel.(ReplyChannel)
				if !ok {
					if err := holdComment(o, st, c, "channel cannot verify its native reply source", save); err != nil {
						return err
					}
					continue
				}
				wrote, err = channel.DeliverReply(ctx, name, text, sourceID)
			} else {
				wrote, err = o.Channel.Deliver(ctx, name, text)
			}
			if err != nil {
				return err
			}
			// Replies are posted only for comments this Issue delivered.
			st.Delivered[strconv.FormatInt(c.ID, 10)] = true
			if wrote {
				result.Delivered++
			}
		}
		st.LastSeenID, st.LastSeenCreatedAt = c.ID, c.CreatedAt
		if err := save(); err != nil {
			return err
		}
	}
	return nil
}

func confirmedReplySource(o Options, st *State, body string) (string, bool) {
	first, _, _ := strings.Cut(body, "\n")
	if !strings.HasPrefix(first, "to https://github.com/") || !strings.Contains(first, "#issuecomment-") {
		return "", false
	}
	var found string
	for sourceID, commentID := range st.Posted {
		if first == "to "+o.Issue.CommentURL(commentID) {
			// A recreated native session must not inherit the old sender's
			// confirmed post merely because it reused the session name.
			if o.Reservation != nil && st.PostedIdentity[sourceID] != o.Reservation.Identity {
				return "", true
			}
			if found != "" {
				return "", true
			}
			found = sourceID
		}
	}
	return found, true
}

func isRateLimit(r Response) bool {
	if r.Status == http.StatusTooManyRequests {
		return true
	}
	return r.Status == http.StatusForbidden && (r.Header["retry-after"] != "" || r.Header["x-ratelimit-remaining"] == "0")
}

// rateDelay honors Retry-After (seconds or an HTTP date), then the primary
// limit's reset time; otherwise it waits a default minute.
func rateDelay(r Response, now time.Time) time.Duration {
	if value := r.Header["retry-after"]; value != "" {
		if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
			return time.Duration(seconds) * time.Second
		}
		if at, err := http.ParseTime(value); err == nil {
			if d := at.Sub(now); d > 0 {
				return d
			}
			return time.Second
		}
	}
	if reset, err := strconv.ParseInt(r.Header["x-ratelimit-reset"], 10, 64); err == nil {
		if d := time.Unix(reset, 0).Sub(now); d > 0 {
			return d
		}
		return time.Second
	}
	return defaultRateWait
}

// replyTarget returns the comment a report answers, but only when this Issue
// delivered that comment. Reports without a source, or answering a comment of
// another Issue or one seen before the first run, are never posted here.
func replyTarget(o Options, st *State, claimedAt time.Time, report Report) (string, bool) {
	if report.Fresh {
		if o.BindingPath == "" {
			return "", false
		}
		if report.FreshIssue != "" {
			// A pinned report keeps its original Issue across reservation changes.
			if canonicalLegacyURL(report.FreshIssue) != canonicalIssue(o.Issue).URL() {
				return "", false
			}
			return canonicalIssue(o.Issue).URL(), true
		}
		if report.CreatedAt.Before(claimedAt) {
			return "", false
		}
		if o.Reservation != nil {
			// A binding-wide legacy row has no proven Issue. Time alone cannot
			// establish its destination after a reservation changes.
			return "", false
		}
		// Historical reports lack an exact Issue. Keep both time cutoffs.
		first, err := time.Parse(time.RFC3339Nano, st.FirstRunAt)
		if err != nil || report.CreatedAt.Before(first) {
			return "", false
		}
		return o.Issue.URL(), true
	}
	m := sourceFile.FindStringSubmatch(report.SourceFile)
	if m == nil || !st.Delivered[m[1]] {
		return "", false
	}
	if o.Reservation != nil && (report.ParentIssue == "" || canonicalLegacyURL(report.ParentIssue) != canonicalIssue(o.Issue).URL()) {
		return "", false
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return "", false
	}
	return o.Issue.CommentURL(id), true
}

func replyText(target string, report Report) string {
	return "to " + target + "\n\n" + strings.TrimSpace(report.Body)
}

// post publishes each report once. The pending record is written before the
// POST; a refusal clears it ("not sent"); an uncertain outcome keeps it so the
// next pass can match it against the fetched comments instead of resending.
func post(ctx context.Context, o Options, st *State, claimedAt time.Time, result Result, save func() error, wait func(string, time.Duration) (Result, error)) (Result, error) {
	reports, err := o.Channel.Reports(ctx)
	if err != nil {
		return result, err
	}
	for _, report := range reports {
		if _, done := st.Posted[report.ID]; done || strings.TrimSpace(report.Body) == "" {
			continue
		}
		target, ours := replyTarget(o, st, claimedAt, report)
		if !ours {
			if !st.Unposted[report.ID] {
				st.Unposted[report.ID] = true
				say(o, fmt.Sprintf("sync-gh-issue: report %s not posted: it does not answer a comment this Issue delivered", report.ID))
				if err := save(); err != nil {
					return result, err
				}
			}
			continue
		}
		if st.Pending[report.ID] != "" {
			say(o, fmt.Sprintf("sync-gh-issue: report %s held: unresolved POST outcome; inspect the Issue and local receipt before retrying", report.ID))
			continue
		}
		if err := requirePrivateRepository(ctx, o); err != nil {
			return repositoryFailure(o, result, err, wait)
		}
		actor, err := postingActorID(ctx, o.Client)
		if err != nil {
			return repositoryFailure(o, result, err, wait)
		}
		text := replyText(target, report)
		st.Pending[report.ID] = digest(text)
		st.PendingAt[report.ID] = o.Now().UTC().Format(time.RFC3339Nano)
		st.PendingAuthorID[report.ID] = actor
		if o.Reservation != nil {
			st.PendingIdentity[report.ID] = o.Reservation.Identity
		}
		if err := save(); err != nil {
			return result, err
		}
		resp, err := o.Client.Post(ctx, o.Issue.commentsEndpoint(), []byte(text))
		if err != nil {
			return result, fmt.Errorf("posting reply %s: outcome unknown, it will be matched against the Issue's comments next pass: %w", report.ID, err)
		}
		switch {
		case resp.Status == http.StatusCreated:
			var created comment
			if err := json.Unmarshal(resp.Body, &created); err != nil || created.ID == 0 {
				return result, fmt.Errorf("posting reply %s: GitHub accepted it but the answer was unreadable; it will be matched next pass", report.ID)
			}
			st.Posted[report.ID] = created.ID
			st.PostedIdentity[report.ID] = st.PendingIdentity[report.ID]
			delete(st.Pending, report.ID)
			delete(st.PendingIdentity, report.ID)
			delete(st.PendingAt, report.ID)
			delete(st.PendingAuthorID, report.ID)
			result.Posted++
			if err := save(); err != nil {
				return result, err
			}
		case isRateLimit(resp):
			delete(st.Pending, report.ID)
			delete(st.PendingIdentity, report.ID)
			delete(st.PendingAt, report.ID)
			delete(st.PendingAuthorID, report.ID)
			skipped, err := wait(fmt.Sprintf("HTTP %d rate limit; reply %s not sent", resp.Status, report.ID), rateDelay(resp, o.Now()))
			result.Skipped = skipped.Skipped
			return result, err
		case resp.Status >= 500:
			// Outcome unknown: keep the pending record, wait, and let the next
			// pass match it against the Issue's comments.
			skipped, err := wait(fmt.Sprintf("HTTP %d from GitHub; reply %s outcome unknown, matched next pass", resp.Status, report.ID), transientBackoff)
			result.Skipped = skipped.Skipped
			return result, err
		case resp.Status >= 400 && resp.Status < 500:
			delete(st.Pending, report.ID)
			delete(st.PendingIdentity, report.ID)
			delete(st.PendingAt, report.ID)
			delete(st.PendingAuthorID, report.ID)
			if err := save(); err != nil {
				return result, err
			}
			return result, fmt.Errorf("GitHub refused reply %s with HTTP %d; it was not posted", report.ID, resp.Status)
		default:
			return result, fmt.Errorf("posting reply %s: HTTP %d, outcome unknown; it will be matched next pass", report.ID, resp.Status)
		}
	}
	return result, save()
}

// Resolve the numeric identity through the same authenticated gh client as
// POST. Without it, an attempt must not start with ambiguous author evidence.
func postingActorID(ctx context.Context, client Client) (int64, error) {
	resp, err := client.Get(ctx, "user", "")
	if err != nil {
		return 0, fmt.Errorf("cannot verify GitHub posting actor: %w", err)
	}
	if resp.Status != http.StatusOK {
		return 0, &repositoryHTTPError{response: resp}
	}
	var actor struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &actor); err != nil || actor.ID <= 0 {
		return 0, errors.New("GitHub posting actor has no readable numeric ID")
	}
	return actor.ID, nil
}
