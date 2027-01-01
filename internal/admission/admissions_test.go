package admission

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

var (
	home      = netip.MustParsePrefix("192.0.2.5/32")
	atHome    = netip.MustParseAddr("192.0.2.5")
	elsewhere = netip.MustParseAddr("192.0.2.6")
	start     = time.UnixMilli(1_800_000_000_000)
	errStore  = errors.New("disk full")
)

// memoryStore is a Store that can fail.
type memoryStore struct {
	mu         sync.Mutex
	admissions map[Key]Admission
	err        error
	renewals   int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{admissions: map[Key]Admission{}}
}

func (s *memoryStore) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *memoryStore) get(key Key) (Admission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.admissions[key]
	return a, ok
}

func (s *memoryStore) Load(context.Context) ([]Admission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var loaded []Admission
	for _, a := range s.admissions {
		loaded = append(loaded, a)
	}
	return loaded, s.err
}

func (s *memoryStore) Save(_ context.Context, a Admission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.admissions[a.Key()] = a
	}
	return s.err
}

func (s *memoryStore) Renew(_ context.Context, a Admission) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.renewals++
	if stored, ok := s.admissions[a.Key()]; ok && stored.Created.Equal(a.Created) {
		s.admissions[a.Key()] = a
	}
	return nil
}

func (s *memoryStore) Remove(_ context.Context, key Key) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		delete(s.admissions, key)
	}
	return s.err
}

type clock struct{ time time.Time }

func (c *clock) now() time.Time          { return c.time }
func (c *clock) advance(d time.Duration) { c.time = c.time.Add(d) }

func open(t *testing.T, store Store, policy Policy, now func() time.Time) *Admissions {
	t.Helper()
	a, err := Open(t.Context(), store, policy, now, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func admit(t *testing.T, a *Admissions, owner string) Key {
	t.Helper()
	if _, _, err := a.Admit(t.Context(), home, owner, "name of "+owner); err != nil {
		t.Fatal(err)
	}
	return Key{Prefix: home, Owner: owner}
}

func expectUse(t *testing.T, a *Admissions, address netip.Addr, want bool) {
	t.Helper()
	if got := a.Use(address); got != want {
		t.Errorf("Use(%s) = %v, want %v", address, got, want)
	}
}

func TestExpiry(t *testing.T) {
	const ttl = 10 * time.Hour
	type step struct {
		after time.Duration
		want  bool
	}
	tests := []struct {
		name   string
		policy Policy
		steps  []step
	}{
		{"without renewal", Policy{TTL: ttl}, []step{{ttl - 1, true}, {1, false}}},
		{"unused", Policy{TTL: ttl, Renew: true}, []step{{ttl, false}, {0, false}}},
		{"renewed on use", Policy{TTL: ttl, Renew: true}, []step{{9 * time.Hour, true}, {9 * time.Hour, true}, {ttl, false}}},
		{"maximum", Policy{TTL: ttl, Renew: true, MaxTTL: 20 * time.Hour},
			[]step{{9 * time.Hour, true}, {9 * time.Hour, true}, {2*time.Hour - time.Millisecond, true}, {time.Millisecond, false}}},
		{"short TTL", Policy{TTL: time.Minute, Renew: true}, []step{{50 * time.Second, true}, {50 * time.Second, true}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := &clock{start}
			a := open(t, newMemoryStore(), test.policy, c.now)
			admit(t, a, "ada")
			for i, s := range test.steps {
				c.advance(s.after)
				if got := a.Use(atHome); got != s.want {
					t.Errorf("step %d: Use() = %v, want %v", i, got, s.want)
				}
			}
		})
	}
}

func TestShorterMaxTTLAppliesAfterRestart(t *testing.T) {
	c := &clock{start}
	store := newMemoryStore()
	key := admit(t, open(t, store, Policy{TTL: 10 * time.Hour}, c.now), "ada")
	c.advance(2 * time.Hour)
	a := open(t, store, Policy{TTL: time.Hour, MaxTTL: time.Hour}, c.now)
	expectUse(t, a, atHome, false)
	if _, ok := store.get(key); ok {
		t.Error("the store still has the expired admission")
	}
}

func TestRenewalIsWrittenOncePerStep(t *testing.T) {
	c := &clock{start}
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: 100 * time.Hour, Renew: true}, c.now)
	key := admit(t, a, "ada")
	for range 180 {
		c.advance(time.Minute)
		a.Use(atHome)
		if err := a.Flush(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if store.renewals != 3 {
		t.Errorf("%d renewals in three hours, want 3", store.renewals)
	}
	if stored, _ := store.get(key); !stored.Expires.Equal(c.time.Add(100 * time.Hour)) {
		t.Errorf("stored end = %v, want %v", stored.Expires, c.time.Add(100*time.Hour))
	}
}

func TestUseRenewsAllOwners(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: 10 * time.Hour, Renew: true}, c.now)
	admit(t, a, "ada")
	admit(t, a, "bob")
	c.advance(5 * time.Hour)
	expectUse(t, a, atHome, true)
	for _, owner := range []string{"ada", "bob"} {
		owned := a.OwnedBy(owner)
		if len(owned) != 1 || !owned[0].Expires.Equal(c.time.Add(10*time.Hour)) {
			t.Errorf("OwnedBy(%s) = %+v, want one renewed admission", owner, owned)
		}
	}
}

func TestAdmit(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: time.Hour}, c.now)
	expectUse(t, a, atHome, false)
	if _, _, err := a.Admit(t.Context(), netip.MustParsePrefix("2001:db8::5/64"), "ada", "Ada"); err != nil {
		t.Fatal(err)
	}
	expectUse(t, a, netip.MustParseAddr("2001:db8::9"), true)
	expectUse(t, a, elsewhere, false)
	c.advance(time.Minute)
	admit(t, a, "ada")
	c.advance(time.Minute)
	admit(t, a, "ada")
	owned := a.OwnedBy("ada")
	if len(owned) != 2 || owned[0].Prefix != home || !owned[0].Created.Equal(c.time) {
		t.Errorf("OwnedBy() = %+v, want the new admission of %s first, and one more", owned, home)
	}
}

func TestAdmitRejects(t *testing.T) {
	a := open(t, newMemoryStore(), Policy{TTL: time.Hour}, time.Now)
	tests := map[string]struct {
		prefix netip.Prefix
		owner  string
	}{
		"no range":           {netip.Prefix{}, "ada"},
		"IPv4-mapped range":  {netip.MustParsePrefix("::ffff:192.0.2.5/128"), "ada"},
		"range with no user": {home, ""},
	}
	for name, test := range tests {
		if _, _, err := a.Admit(t.Context(), test.prefix, test.owner, ""); err == nil {
			t.Errorf("%s: Admit() returned no error", name)
		}
	}
}

func TestAdmitFailsClosed(t *testing.T) {
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: time.Hour}, time.Now)
	store.fail(errStore)
	if _, _, err := a.Admit(t.Context(), home, "ada", ""); !errors.Is(err, errStore) {
		t.Errorf("Admit() = %v, want %v", err, errStore)
	}
	expectUse(t, a, atHome, false)
}

func TestOpenReportsStoreErrors(t *testing.T) {
	store := newMemoryStore()
	store.fail(errStore)
	if _, err := Open(t.Context(), store, Policy{TTL: time.Hour}, time.Now, slog.New(slog.DiscardHandler)); !errors.Is(err, errStore) {
		t.Errorf("Open() = %v, want %v", err, errStore)
	}
}

func TestRevoke(t *testing.T) {
	a := open(t, newMemoryStore(), Policy{TTL: time.Hour}, time.Now)
	ada, bob := admit(t, a, "ada"), admit(t, a, "bob")
	for i, step := range []struct {
		key       Key
		found     bool
		canAccess bool
	}{
		{ada, true, true},
		{ada, false, true},
		{bob, true, false},
	} {
		found, err := a.Revoke(t.Context(), step.key)
		if err != nil || found != step.found {
			t.Errorf("step %d: Revoke() = %v, %v, want %v", i, found, err, step.found)
		}
		expectUse(t, a, atHome, step.canAccess)
	}
}

func TestLateRenewalDoesNotUndoRevoke(t *testing.T) {
	c := &clock{start}
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: 10 * time.Hour, Renew: true}, c.now)
	key := admit(t, a, "ada")
	c.advance(5 * time.Hour)
	expectUse(t, a, atHome, true)
	if _, err := a.Revoke(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if err := a.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.get(key); ok {
		t.Error("the revoked admission is in the store")
	}
}

func TestFailedRevokeIsRetried(t *testing.T) {
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: time.Hour}, time.Now)
	key := admit(t, a, "ada")
	store.fail(errStore)
	if found, err := a.Revoke(t.Context(), key); !found || !errors.Is(err, errStore) {
		t.Errorf("Revoke() = %v, %v, want true, %v", found, err, errStore)
	}
	expectUse(t, a, atHome, false)
	if err := a.Flush(t.Context()); !errors.Is(err, errStore) {
		t.Errorf("Flush() = %v, want %v", err, errStore)
	}
	store.fail(nil)
	if err := a.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.get(key); ok {
		t.Error("the revoked admission is still in the store")
	}
}

func TestRetriedRevokeKeepsNewAdmission(t *testing.T) {
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: time.Hour}, time.Now)
	key := admit(t, a, "ada")
	store.fail(errStore)
	_, _ = a.Revoke(t.Context(), key)
	store.fail(nil)
	admit(t, a, "ada")
	if err := a.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.get(key); !ok {
		t.Error("the retry removed the new admission")
	}
}

func TestRunWritesRetriesAndCleansUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := newMemoryStore()
		a := open(t, store, Policy{TTL: 10 * time.Hour, Renew: true}, time.Now)
		key := admit(t, a, "ada")
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); a.Run(ctx) }()

		renewAndExpect := func(wait time.Duration, written bool) {
			t.Helper()
			time.Sleep(wait)
			synctest.Wait()
			want := a.OwnedBy("ada")[0].Expires
			if stored, _ := store.get(key); stored.Expires.Equal(want) != written {
				t.Errorf("stored end %v, end in memory %v, want equal: %v", stored.Expires, want, written)
			}
		}
		time.Sleep(90 * time.Minute)
		expectUse(t, a, atHome, true)
		renewAndExpect(0, true)

		store.fail(errStore)
		time.Sleep(2 * time.Hour)
		expectUse(t, a, atHome, true)
		renewAndExpect(0, false)
		store.fail(nil)
		renewAndExpect(retryInterval, true)

		time.Sleep(11*time.Hour + time.Second)
		synctest.Wait()
		if _, ok := store.get(key); ok {
			t.Error("the store still has the expired admission")
		}
		cancel()
		<-done
	})
}

func TestConcurrentUse(t *testing.T) {
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: 10 * time.Millisecond, Renew: true}, time.Now)
	ctx, cancel := context.WithCancel(t.Context())
	var group sync.WaitGroup
	group.Go(func() { a.Run(ctx) })
	for range 4 {
		group.Go(func() {
			for ctx.Err() == nil {
				a.Use(atHome)
			}
		})
	}
	for range 200 {
		key := admit(t, a, "ada")
		if _, err := a.Revoke(t.Context(), key); err != nil {
			t.Error(err)
		}
		if a.Use(atHome) {
			t.Error("a revoked admission is active")
		}
	}
	cancel()
	group.Wait()
	if err := a.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(store.admissions) != 0 {
		t.Errorf("the store has %d admissions, want none", len(store.admissions))
	}
}

func TestUseDoesNotAllocate(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: 10 * time.Hour, Renew: true}, c.now)
	key := admit(t, a, "ada")
	if allocations := testing.AllocsPerRun(100, func() {
		c.advance(2 * time.Hour)
		a.Use(atHome)
	}); allocations != 0 {
		t.Errorf("%v allocations, want 0", allocations)
	}
	if e := find(*a.entries.Load(), key); !e.unsaved.Load() {
		t.Error("the use did not renew the admission")
	}
}

func TestUntil(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: 10 * time.Hour, Renew: true, MaxTTL: 12 * time.Hour}, c.now)
	expect := func(want time.Time, active bool) {
		t.Helper()
		if got, ok := a.Until(atHome); ok != active || ok && !got.Equal(want) {
			t.Errorf("Until() = %v, %v, want %v, %v", got, ok, want, active)
		}
	}
	expect(time.Time{}, false)
	admit(t, a, "ada")
	c.advance(5 * time.Hour)
	expect(start.Add(10*time.Hour), true)
	expectUse(t, a, atHome, true)
	expect(start.Add(12*time.Hour), true)
	admit(t, a, "bob")
	expect(c.time.Add(10*time.Hour), true)
	c.advance(10 * time.Hour)
	expect(time.Time{}, false)
}

func TestAdmitTellsWhetherItIsNew(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: time.Hour}, c.now)
	for i, step := range []struct {
		after time.Duration
		owner string
		want  bool
	}{
		{0, "ada", true},
		{time.Minute, "ada", false},
		{0, "bob", true},
		{2 * time.Hour, "ada", true},
	} {
		c.advance(step.after)
		admission, isNew, err := a.Admit(t.Context(), home, step.owner, "")
		if err != nil || isNew != step.want || !admission.Expires.Equal(c.time.Add(time.Hour)) {
			t.Errorf("step %d: Admit() = %+v, %v, %v, want new: %v", i, admission, isNew, err, step.want)
		}
	}
}

func TestOwnedByIncludesTheMaximumTTL(t *testing.T) {
	c := &clock{start}
	a := open(t, newMemoryStore(), Policy{TTL: 10 * time.Hour, Renew: true, MaxTTL: 12 * time.Hour}, c.now)
	admit(t, a, "ada")
	c.advance(5 * time.Hour)
	expectUse(t, a, atHome, true)
	if owned := a.OwnedBy("ada"); len(owned) != 1 || !owned[0].Expires.Equal(start.Add(12*time.Hour)) {
		t.Errorf("OwnedBy() = %+v, want the end at the maximum TTL", owned)
	}
}

func TestRevokeDoesNotFindAnExpiredAdmission(t *testing.T) {
	c := &clock{start}
	store := newMemoryStore()
	a := open(t, store, Policy{TTL: time.Hour}, c.now)
	key := admit(t, a, "ada")
	c.advance(time.Hour)
	if found, err := a.Revoke(t.Context(), key); found || err != nil {
		t.Errorf("Revoke() = %v, %v, want false, nil", found, err)
	}
	if _, ok := store.get(key); ok {
		t.Error("the store still has the expired admission")
	}
}
