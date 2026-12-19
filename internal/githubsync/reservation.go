package githubsync

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/i9wa4/tmux-panepals/internal/config"
)

// The reservation lifetime follows the product's built-in sync cadence, not
// the operator's daemon --every override or a workspace's scheduling default.
const reservationCadenceFactor = 3

func BuiltinReservationLifetime(ctx context.Context) (time.Duration, error) {
	cadence, err := config.BuiltinGithubSyncCadence(ctx)
	if err != nil || cadence > time.Duration(1<<63-1)/reservationCadenceFactor {
		return 0, errors.New("embedded sync-gh-issue cadence cannot define a reservation lifetime")
	}
	return cadence * reservationCadenceFactor, nil
}

// ReservationOptions identifies a verified workspace/session, independent of
// the replaceable pane ID. WithVerified holds the workspace lock for its fn.
type ReservationOptions struct {
	RegistryPath, Workspace, Session, Identity, BindingKey, LegacyBindingPath string
	Lifetime                                                                  time.Duration
	StatePathFor                                                              func(Issue) (string, error)
	WithVerified                                                              func(func() error) error
}

type reservationRecord struct {
	Issue, Workspace, Session, Identity, BindingKey string
	ClaimedAt, RenewedAt, ExpiresAt                 string
}

type reservationRegistry struct {
	Version  int                          `json:"version"`
	Sessions map[string]reservationRecord `json:"sessions"`
}

func canonicalIssue(i Issue) Issue {
	i.Owner = strings.ToLower(i.Owner)
	i.Repo = strings.ToLower(i.Repo)
	return i
}

func reservationSessionKey(workspace, identity string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(workspace+"\x00"+identity)))
}

func readReservationRegistry(path string) (reservationRegistry, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return reservationRegistry{Version: 1, Sessions: map[string]reservationRecord{}}, nil
	}
	if err != nil {
		return reservationRegistry{}, err
	}
	var r reservationRegistry
	if err := json.Unmarshal(raw, &r); err != nil || r.Version != 1 || r.Sessions == nil {
		return reservationRegistry{}, errors.New("sync-gh-issue reservation registry is unreadable; inspect it before continuing")
	}
	return r, nil
}

// lockRegistry waits only for the short registry critical section. All Issue
// locks have already been acquired and the caller holds a verified workspace
// lock, so every writer reloads the latest map before its atomic save.
func lockRegistry(ctx context.Context, path string) (func(), error) {
	for {
		unlock, err := lockState(path)
		if !errors.Is(err, errStateBusy) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func saveReservationRegistry(path string, r reservationRegistry) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(raw, '\n'))
}

func recordIssuePath(r reservationRecord, f func(Issue) (string, error)) (string, error) {
	if r.Issue == "" {
		return "", nil
	}
	i, err := ParseIssueURL(r.Issue)
	if err != nil || canonicalIssue(i).URL() != r.Issue {
		return "", errors.New("sync-gh-issue reservation has an invalid Issue; inspect it before continuing")
	}
	return f(i)
}

var errReservationChanged = errors.New("sync-gh-issue reservation changed while acquiring Issue locks; retry")

// beginReservation acquires affected Issue locks in path order. The verified
// workspace lock is next; only inside it is the short registry lock acquired.
// The registry is reloaded and validated while both locks are held. This order
// prevents disjoint workspaces from overwriting one another's atomic update.
func beginReservation(ctx context.Context, o Options, backoffPrior ...*reservationRecord) (time.Time, func(), func() error, error) {
	p := o.Reservation
	if p == nil || p.RegistryPath == "" || p.Workspace == "" || p.Session == "" || p.Identity == "" || p.Lifetime <= 0 || p.StatePathFor == nil || p.WithVerified == nil {
		return time.Time{}, nil, nil, errors.New("sync-gh-issue requires a verified reservation identity")
	}
	key := reservationSessionKey(p.Workspace, p.Identity)
	wanted := canonicalIssue(o.Issue).URL()
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return time.Time{}, nil, nil, err
		}
		observed, err := readReservationRegistry(p.RegistryPath)
		if err != nil {
			return time.Time{}, nil, nil, err
		}
		paths := []string{o.StatePath}
		if prior, ok := observed.Sessions[key]; ok {
			oldPath, err := recordIssuePath(prior, p.StatePathFor)
			if err != nil {
				return time.Time{}, nil, nil, err
			}
			if oldPath != "" && oldPath != o.StatePath {
				paths = append(paths, oldPath)
			}
		}
		sort.Strings(paths)
		unlocks := make(map[string]func(), len(paths))
		release := func() {
			for i := len(paths) - 1; i >= 0; i-- {
				if unlock := unlocks[paths[i]]; unlock != nil {
					unlock()
					delete(unlocks, paths[i])
				}
			}
		}
		for _, path := range paths {
			unlock, err := lockState(path)
			if err != nil {
				release()
				return time.Time{}, nil, nil, err
			}
			unlocks[path] = unlock
		}
		var claimedAt time.Time
		err = p.WithVerified(func() error {
			unlockRegistry, err := lockRegistry(ctx, p.RegistryPath)
			if err != nil {
				return err
			}
			defer unlockRegistry()
			current, err := readReservationRegistry(p.RegistryPath)
			if err != nil {
				return err
			}
			if len(backoffPrior) != 0 && backoffPrior[0] != nil {
				prior, ok := current.Sessions[key]
				if !ok || prior != *backoffPrior[0] || prior.Issue != wanted || prior.Workspace != p.Workspace || prior.Session != p.Session || prior.Identity != p.Identity || prior.BindingKey != p.BindingKey {
					return errors.New("sync-gh-issue expired backoff reservation changed before renewal")
				}
			}
			if prior, ok := current.Sessions[key]; ok {
				oldPath, err := recordIssuePath(prior, p.StatePathFor)
				if err != nil {
					return err
				}
				if oldPath != "" && oldPath != o.StatePath && !containsPath(paths, oldPath) {
					return errReservationChanged
				}
			}
			now := o.Now().UTC()
			for ownerKey, record := range current.Sessions {
				if ownerKey == key || record.Issue != wanted {
					continue
				}
				expiry, err := time.Parse(time.RFC3339Nano, record.ExpiresAt)
				if err != nil {
					return errors.New("sync-gh-issue reservation expiry is unreadable")
				}
				if now.Before(expiry) {
					return fmt.Errorf("Issue %s is reserved by another verified session until %s", wanted, record.ExpiresAt)
				}
			}
			prior, hadPrior := current.Sessions[key]
			if hadPrior {
				renewedAt, err := time.Parse(time.RFC3339Nano, prior.RenewedAt)
				if err != nil {
					return errors.New("sync-gh-issue reservation renewal time is unreadable")
				}
				if now.Before(renewedAt) {
					return errors.New("sync-gh-issue clock moved backward before the reservation's last renewal")
				}
			}
			if hadPrior && prior.Issue != wanted {
				expiry, err := time.Parse(time.RFC3339Nano, prior.ExpiresAt)
				if err != nil {
					return errors.New("sync-gh-issue reservation expiry is unreadable")
				}
				if now.Before(expiry) {
					return fmt.Errorf("session %s already reserves %s until %s", p.Session, prior.Issue, prior.ExpiresAt)
				}
			}
			claimedAt = now
			if hadPrior && prior.Issue == wanted {
				claimedAt, err = time.Parse(time.RFC3339Nano, prior.ClaimedAt)
				if err != nil {
					return errors.New("sync-gh-issue reservation claim time is unreadable")
				}
			} else if !hadPrior && p.LegacyBindingPath != "" {
				legacyURL, at, readErr := ReadClaim(p.LegacyBindingPath)
				if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
					return readErr
				}
				if readErr == nil {
					if canonicalLegacyURL(legacyURL) != wanted {
						return fmt.Errorf("legacy binding claim %s conflicts with requested Issue %s; inspect it before continuing", legacyURL, wanted)
					}
					claimedAt = at
				}
			}
			current.Sessions[key] = reservationRecord{
				Issue: wanted, Workspace: p.Workspace, Session: p.Session, Identity: p.Identity, BindingKey: p.BindingKey,
				ClaimedAt: claimedAt.Format(time.RFC3339Nano), RenewedAt: now.Format(time.RFC3339Nano),
				ExpiresAt: now.Add(p.Lifetime).Format(time.RFC3339Nano),
			}
			return saveReservationRegistry(p.RegistryPath, current)
		})
		if errors.Is(err, errReservationChanged) {
			release()
			continue
		}
		if err != nil {
			release()
			return time.Time{}, nil, nil, err
		}
		// The previous Issue is needed only through the registry transition.
		for _, path := range paths {
			if path != o.StatePath {
				unlocks[path]()
				delete(unlocks, path)
			}
		}
		renew := func() error {
			return p.WithVerified(func() error {
				unlockRegistry, err := lockRegistry(ctx, p.RegistryPath)
				if err != nil {
					return err
				}
				defer unlockRegistry()
				current, err := readReservationRegistry(p.RegistryPath)
				if err != nil {
					return err
				}
				record, ok := current.Sessions[key]
				if !ok || record.Issue != wanted || record.Workspace != p.Workspace || record.Session != p.Session || record.Identity != p.Identity || record.BindingKey != p.BindingKey || record.ClaimedAt != claimedAt.Format(time.RFC3339Nano) {
					return errors.New("sync-gh-issue reservation changed during this pass")
				}
				now := o.Now().UTC()
				renewedAt, err := time.Parse(time.RFC3339Nano, record.RenewedAt)
				if err != nil {
					return errors.New("sync-gh-issue reservation renewal time is unreadable")
				}
				if now.Before(renewedAt) {
					return errors.New("sync-gh-issue clock moved backward before the reservation's last renewal")
				}
				record.RenewedAt, record.ExpiresAt = now.Format(time.RFC3339Nano), now.Add(p.Lifetime).Format(time.RFC3339Nano)
				current.Sessions[key] = record
				return saveReservationRegistry(p.RegistryPath, current)
			})
		}
		return claimedAt, release, renew, nil
	}
	return time.Time{}, nil, nil, errReservationChanged
}

func containsPath(paths []string, path string) bool {
	for _, existing := range paths {
		if existing == path {
			return true
		}
	}
	return false
}

func canonicalLegacyURL(raw string) string {
	i, err := ParseIssueURL(raw)
	if err != nil {
		return ""
	}
	return canonicalIssue(i).URL()
}

// ReservationIssueForSession reads only the current unexpired reservation.
// A send must recheck it under the verified workspace lock before committing.
func ReservationIssueForSession(path, workspace, session, identity, bindingKey string, now time.Time) (string, error) {
	r, err := readReservationRegistry(path)
	if err != nil {
		return "", err
	}
	record, ok := r.Sessions[reservationSessionKey(workspace, identity)]
	if !ok || record.Workspace != workspace || record.Session != session || record.Identity != identity || record.BindingKey != bindingKey {
		return "", os.ErrNotExist
	}
	expiry, err := time.Parse(time.RFC3339Nano, record.ExpiresAt)
	if err != nil || !now.Before(expiry) {
		return "", os.ErrNotExist
	}
	issue, err := ParseIssueURL(record.Issue)
	if err != nil || canonicalIssue(issue).URL() != record.Issue {
		return "", errors.New("sync-gh-issue reservation has an invalid Issue; inspect it before continuing")
	}
	return record.Issue, nil
}

func ReservationRegistryPath(home string) string { return filepath.Join(home, "reservations.json") }
