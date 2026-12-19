package githubsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func reservationPass(t *testing.T, dir, workspace, session, rawIssue string, now *time.Time) Options {
	t.Helper()
	issue, err := ParseIssueURL(rawIssue)
	if err != nil {
		t.Fatal(err)
	}
	pathFor := func(i Issue) (string, error) {
		i = canonicalIssue(i)
		return filepath.Join(dir, i.Owner, i.Repo, "issue-"+strconv.Itoa(i.Number)+".json"), nil
	}
	path, err := pathFor(issue)
	if err != nil {
		t.Fatal(err)
	}
	return Options{
		Issue: issue, StatePath: path, Now: func() time.Time { return *now },
		Reservation: &ReservationOptions{
			RegistryPath: filepath.Join(dir, "reservations.json"), Workspace: workspace, Session: session, Identity: "server\x00incarnation\x00" + session,
			BindingKey: workspace + session, Lifetime: 15 * time.Second, StatePathFor: pathFor,
			WithVerified: func(fn func() error) error { return fn() },
		},
	}
}

func TestReservationConflictExpiryAndRenewal(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	one := reservationPass(t, dir, "workspace", "one", "https://github.com/o/r/issues/1", &now)
	other := reservationPass(t, dir, "workspace", "two", "https://github.com/o/r/issues/1", &now)
	different := reservationPass(t, dir, "workspace", "one", "https://github.com/o/r/issues/2", &now)
	claimed, release, renew, err := beginReservation(context.Background(), one)
	if err != nil || !claimed.Equal(now) {
		t.Fatalf("first reservation: %v %v", claimed, err)
	}
	release()
	if _, release, _, err := beginReservation(context.Background(), other); err == nil {
		release()
		t.Fatal("another session took an active Issue")
	}
	if _, release, _, err := beginReservation(context.Background(), different); err == nil {
		release()
		t.Fatal("one session took another active Issue")
	}
	now = now.Add(8 * time.Second)
	if err := renew(); err != nil {
		t.Fatal(err)
	}
	if _, release, _, err := beginReservation(context.Background(), other); err == nil {
		release()
		t.Fatal("renewed Issue expired too early")
	}
	now = now.Add(one.Reservation.Lifetime + time.Second)
	_, release, _, err = beginReservation(context.Background(), other)
	if err != nil {
		t.Fatalf("expired Issue not taken over: %v", err)
	}
	release()
	_, release, _, err = beginReservation(context.Background(), different)
	if err != nil {
		t.Fatalf("expired session could not switch Issue: %v", err)
	}
	release()
}

func TestExpiredBackoffProofCannotRenewChangedReservation(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	one := reservationPass(t, dir, "workspace", "one", "https://github.com/o/r/issues/1", &now)
	_, release, _, err := beginReservation(context.Background(), one)
	if err != nil {
		t.Fatal(err)
	}
	release()
	registry, err := readReservationRegistry(one.Reservation.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	key := reservationSessionKey(one.Reservation.Workspace, one.Reservation.Identity)
	proof := registry.Sessions[key]
	now = now.Add(one.Reservation.Lifetime + time.Second)
	changed := proof
	changed.BindingKey = "different binding"
	registry.Sessions[key] = changed
	if err := saveReservationRegistry(one.Reservation.RegistryPath, registry); err != nil {
		t.Fatal(err)
	}
	if _, release, _, err := beginReservation(context.Background(), one, &proof); err == nil {
		release()
		t.Fatal("changed expired reservation inherited backoff proof")
	}
	after, err := readReservationRegistry(one.Reservation.RegistryPath)
	if err != nil || after.Sessions[key] != changed {
		t.Fatalf("changed reservation was mutated: %+v %v", after.Sessions[key], err)
	}
}

func TestLegacyClaimIsReadOnlyOnFirstMigrationThenLeaseCanMove(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	a := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/1", &now)
	legacy := filepath.Join(dir, "legacy-claim.json")
	if _, err := claimBinding(legacy, a.Issue, now, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	a.Reservation.LegacyBindingPath = legacy
	claimed, release, _, err := beginReservation(context.Background(), a)
	if err != nil || !claimed.Equal(now) {
		t.Fatalf("migrate A: %v %v", claimed, err)
	}
	release()
	now = now.Add(a.Reservation.Lifetime + time.Second)
	b := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/2", &now)
	b.Reservation.LegacyBindingPath = legacy
	claimedB, release, _, err := beginReservation(context.Background(), b)
	if err != nil || !claimedB.Equal(now) {
		t.Fatalf("expired A did not move to B: %v %v", claimedB, err)
	}
	release()
	now = now.Add(b.Reservation.Lifetime + time.Second)
	claimedA, release, _, err := beginReservation(context.Background(), a)
	if err != nil || !claimedA.Equal(now) {
		t.Fatalf("expired B did not move back to A: %v %v", claimedA, err)
	}
	release()
	legacyURL, legacyAt, err := ReadClaim(legacy)
	if err != nil || legacyURL != a.Issue.URL() || !legacyAt.Equal(time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("legacy record changed: %s %v %v", legacyURL, legacyAt, err)
	}
}

func TestSameNameSessionRecreationDoesNotInheritReservation(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	one := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/1", &now)
	claimed, release, _, err := beginReservation(context.Background(), one)
	if err != nil {
		t.Fatal(err)
	}
	release()
	// A replacement pane has the same server incarnation and native session ID.
	replacement := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/1", &now)
	continued, release, _, err := beginReservation(context.Background(), replacement)
	if err != nil || !continued.Equal(claimed) {
		t.Fatalf("replacement pane lost its session reservation: %v %v", continued, err)
	}
	release()
	// A new native session can reuse the name, but has a different identity.
	recreated := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/2", &now)
	recreated.Reservation.Identity = "server\x00new-incarnation\x00$2"
	if _, err := ReservationIssueForSession(one.Reservation.RegistryPath, "workspace", "team", recreated.Reservation.Identity, one.Reservation.BindingKey, now); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new session inherited retired reservation: %v", err)
	}
	newClaim, release, _, err := beginReservation(context.Background(), recreated)
	if err != nil || !newClaim.Equal(now) {
		t.Fatalf("new session could not reserve its own Issue: %v %v", newClaim, err)
	}
	release()
}

func TestExpiredReservationWaitsForOldIssuePassToRelease(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	old := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/1", &now)
	_, release, _, err := beginReservation(context.Background(), old)
	if err != nil {
		t.Fatal(err)
	}
	// The original pass still owns Issue A's lock after its lease expires.
	now = now.Add(old.Reservation.Lifetime)
	next := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/2", &now)
	_, nextRelease, _, err := beginReservation(context.Background(), next)
	if err == nil {
		nextRelease()
		release()
		t.Fatal("expired reservation moved while its old pass could still write")
	}
	release()
	_, nextRelease, _, err = beginReservation(context.Background(), next)
	if err != nil {
		t.Fatalf("expired reservation did not move after old pass released: %v", err)
	}
	oldUnlock, err := lockState(old.StatePath)
	if err != nil {
		nextRelease()
		t.Fatalf("old Issue lock held after replacement save: %v", err)
	}
	oldUnlock()
	nextRelease()
}

func TestReservationRejectsBackwardClockWithoutChangingLease(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	pass := reservationPass(t, dir, "workspace", "team", "https://github.com/o/r/issues/1", &now)
	_, release, renew, err := beginReservation(context.Background(), pass)
	if err != nil {
		t.Fatal(err)
	}
	release()
	before, err := os.ReadFile(pass.Reservation.RegistryPath)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(-time.Second)
	if err := renew(); err == nil {
		t.Fatal("backward clock renewed the lease")
	}
	if _, release, _, err := beginReservation(context.Background(), pass); err == nil {
		release()
		t.Fatal("backward clock reacquired the lease")
	}
	after, err := os.ReadFile(pass.Reservation.RegistryPath)
	if err != nil || string(after) != string(before) {
		t.Fatalf("backward clock changed reservation: %v", err)
	}
}

func TestReservationLifetimeReadsEmbeddedSchedulerCadence(t *testing.T) {
	lifetime, err := BuiltinReservationLifetime(context.Background())
	if err != nil || lifetime != 15*time.Second {
		t.Fatalf("embedded 5s cadence must give 15s lifetime: %v %v", lifetime, err)
	}
	// The derivation receives no daemon --every or workspace scheduling input.
	// A different daemon interval cannot change this embedded policy value.
}

func TestReservationDisjointConcurrentUpdatesKeepBothRecords(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	first := reservationPass(t, dir, "work-a", "session-a", "https://github.com/o/r/issues/1", &now)
	second := reservationPass(t, dir, "work-b", "session-b", "https://github.com/o/r/issues/2", &now)
	var arrived sync.WaitGroup
	arrived.Add(2)
	gate := make(chan struct{})
	for _, pass := range []*Options{&first, &second} {
		pass.Reservation.WithVerified = func(fn func() error) error { arrived.Done(); <-gate; return fn() }
	}
	errs := make(chan error, 2)
	for _, pass := range []Options{first, second} {
		go func(o Options) {
			_, release, _, err := beginReservation(context.Background(), o)
			if release != nil {
				release()
			}
			errs <- err
		}(pass)
	}
	arrived.Wait()
	close(gate)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	registry, err := readReservationRegistry(first.Reservation.RegistryPath)
	if err != nil || len(registry.Sessions) != 2 {
		t.Fatalf("disjoint reservations lost: %+v %v", registry, err)
	}
}

func TestReservationInterruptedBeforeWriteLeavesNoOwner(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	pass := reservationPass(t, dir, "workspace", "session", "https://github.com/o/r/issues/1", &now)
	pass.Reservation.WithVerified = func(func() error) error { return errors.New("interrupted before registry save") }
	_, release, _, err := beginReservation(context.Background(), pass)
	if release != nil {
		release()
	}
	if err == nil {
		t.Fatal("interrupted reservation accepted")
	}
	if _, err := os.Stat(pass.Reservation.RegistryPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("registry should not exist: %v", err)
	}
	pass.Reservation.WithVerified = func(fn func() error) error { return fn() }
	_, release, _, err = beginReservation(context.Background(), pass)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestReservationIssueForSessionRequiresLiveMatchingBinding(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	pass := reservationPass(t, dir, "workspace", "session", "https://github.com/o/r/issues/1", &now)
	_, release, _, err := beginReservation(context.Background(), pass)
	if err != nil {
		t.Fatal(err)
	}
	release()
	path := pass.Reservation.RegistryPath
	key := pass.Reservation.BindingKey
	if got, err := ReservationIssueForSession(path, "workspace", "session", pass.Reservation.Identity, key, now); err != nil || got != canonicalIssue(pass.Issue).URL() {
		t.Fatalf("live matching reservation: %q %v", got, err)
	}
	for _, binding := range []string{"other", ""} {
		if _, err := ReservationIssueForSession(path, "workspace", "session", pass.Reservation.Identity, binding, now); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("mismatched binding %q was accepted: %v", binding, err)
		}
	}
	if _, err := ReservationIssueForSession(path, "workspace", "session", pass.Reservation.Identity, key, now.Add(pass.Reservation.Lifetime)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired reservation was accepted: %v", err)
	}
}
