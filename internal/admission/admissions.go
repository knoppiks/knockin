package admission

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	retryInterval   = time.Minute
	cleanupInterval = time.Hour
)

// Admissions keeps all admissions in memory and writes changes to a Store. Checks read only
// the memory.
type Admissions struct {
	store  Store
	policy Policy
	now    func() time.Time
	logger *slog.Logger
	wake   chan struct{}

	entries atomic.Pointer[[]*entry] // The slice never changes: update replaces it.
	mu      sync.Mutex               // Guards the replacement of entries.

	writing  sync.Mutex       // Held during each write to the store. Lock it before mu.
	unstored map[Key]struct{} // Revocations that the store refused. Guarded by writing.
}

// Open loads the admissions from store and removes the expired ones.
func Open(ctx context.Context, store Store, policy Policy, now func() time.Time, logger *slog.Logger) (*Admissions, error) {
	loaded, err := store.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load the admissions: %w", err)
	}
	a := &Admissions{
		store: store, policy: policy, now: now, logger: logger,
		wake: make(chan struct{}, 1), unstored: map[Key]struct{}{},
	}
	entries := make([]*entry, 0, len(loaded))
	for _, admission := range loaded {
		entries = append(entries, newEntry(admission))
	}
	a.entries.Store(&entries)
	if err := a.removeExpired(ctx); err != nil {
		return nil, err
	}
	return a, nil
}

// Use tells whether an active admission contains address, and renews all that do. It does not
// wait for the store.
func (a *Admissions) Use(address netip.Addr) bool {
	now := a.now().UnixMilli()
	found := false
	for _, e := range *a.entries.Load() {
		if !e.admission.Prefix.Contains(address) || !e.active(now, a.policy) {
			continue
		}
		found = true
		if e.renew(now, a.policy) {
			e.unsaved.Store(true)
			a.wakeWriter()
		}
	}
	return found
}

// Until returns the time at which the access of address ends if nobody uses it. It renews
// nothing.
func (a *Admissions) Until(address netip.Addr) (time.Time, bool) {
	now := a.now().UnixMilli()
	var end int64
	for _, e := range *a.entries.Load() {
		if e.admission.Prefix.Contains(address) {
			end = max(end, e.end(a.policy))
		}
	}
	return time.UnixMilli(end), now < end
}

// Admit gives prefix access. It returns after the store has the admission. isNew tells whether
// the owner had no active admission for prefix before.
func (a *Admissions) Admit(ctx context.Context, prefix netip.Prefix, owner, name string) (admission Admission, isNew bool, err error) {
	if !prefix.IsValid() || prefix.Addr().Is4In6() {
		return Admission{}, false, fmt.Errorf("cannot admit the range %q", prefix)
	}
	if owner == "" {
		return Admission{}, false, errors.New("an admission needs an owner")
	}
	now := a.now()
	admission = Admission{Prefix: prefix.Masked(), Owner: owner, Name: name, Created: now, Expires: now.Add(a.policy.TTL)}

	a.writing.Lock()
	defer a.writing.Unlock()
	if err := a.store.Save(ctx, admission); err != nil {
		return Admission{}, false, fmt.Errorf("save the admission: %w", err)
	}
	isNew = true
	a.update(func(entries []*entry) []*entry {
		if previous := find(entries, admission.Key()); previous != nil {
			isNew = !previous.active(now.UnixMilli(), a.policy)
		}
		return append(without(entries, admission.Key()), newEntry(admission))
	})
	return admission, isNew, nil
}

// Revoke ends an admission and tells whether it was active. After an error, the admission has
// ended, but it can come back if knockin restarts before a new attempt succeeds.
func (a *Admissions) Revoke(ctx context.Context, key Key) (bool, error) {
	now := a.now().UnixMilli()
	present, active := false, false
	a.update(func(entries []*entry) []*entry {
		if e := find(entries, key); e != nil {
			present, active = true, e.active(now, a.policy)
		}
		return without(entries, key)
	})
	if !present {
		return false, nil
	}
	a.writing.Lock()
	defer a.writing.Unlock()
	if err := a.removeStored(ctx, key); err != nil {
		a.wakeWriter()
		return active, err
	}
	return active, nil
}

// OwnedBy returns the active admissions of owner, the newest first. Expires includes the
// maximum TTL.
func (a *Admissions) OwnedBy(owner string) []Admission {
	now := a.now().UnixMilli()
	var owned []Admission
	for _, e := range *a.entries.Load() {
		if e.admission.Owner == owner && e.active(now, a.policy) {
			admission := e.admission
			admission.Expires = time.UnixMilli(e.end(a.policy))
			owned = append(owned, admission)
		}
	}
	slices.SortStableFunc(owned, func(x, y Admission) int { return y.Created.Compare(x.Created) })
	return owned
}

// Run writes renewals and removes expired admissions until ctx ends. Call Flush after that.
func (a *Admissions) Run(ctx context.Context) {
	cleanup := time.NewTicker(cleanupInterval)
	defer cleanup.Stop()
	var retry <-chan time.Time
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			err = a.removeExpired(ctx)
		case <-a.wake:
			if retry != nil {
				continue
			}
			err = a.Flush(ctx)
		case <-retry:
			retry = nil
			err = a.Flush(ctx)
		}
		if err != nil && ctx.Err() == nil {
			a.logger.ErrorContext(ctx, "cannot write admissions, trying again", "error", err)
			retry = time.After(retryInterval)
		}
	}
}

// Flush writes all changes that the store does not have yet.
func (a *Admissions) Flush(ctx context.Context) error {
	a.writing.Lock()
	defer a.writing.Unlock()
	var errs []error
	for _, key := range slices.Collect(maps.Keys(a.unstored)) {
		errs = append(errs, a.removeStored(ctx, key))
	}
	for _, e := range *a.entries.Load() {
		if !e.unsaved.Swap(false) {
			continue
		}
		if err := a.store.Renew(ctx, e.current()); err != nil {
			e.unsaved.Store(true)
			errs = append(errs, fmt.Errorf("renew an admission: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (a *Admissions) removeExpired(ctx context.Context) error {
	a.writing.Lock()
	defer a.writing.Unlock()
	now := a.now().UnixMilli()
	for _, e := range *a.entries.Load() {
		if e.active(now, a.policy) {
			continue
		}
		if err := a.store.Remove(ctx, e.admission.Key()); err != nil {
			return fmt.Errorf("remove an expired admission: %w", err)
		}
		a.update(func(entries []*entry) []*entry { return without(entries, e.admission.Key()) })
	}
	return nil
}

// removeStored removes a revoked admission from the store, unless the member admitted the
// range again. The caller holds writing.
func (a *Admissions) removeStored(ctx context.Context, key Key) error {
	delete(a.unstored, key)
	if find(*a.entries.Load(), key) != nil {
		return nil
	}
	if err := a.store.Remove(ctx, key); err != nil {
		a.unstored[key] = struct{}{}
		return fmt.Errorf("remove a revoked admission: %w", err)
	}
	return nil
}

func (a *Admissions) update(change func([]*entry) []*entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	entries := change(*a.entries.Load())
	a.entries.Store(&entries)
}

func (a *Admissions) wakeWriter() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func find(entries []*entry, key Key) *entry {
	for _, e := range entries {
		if e.admission.Key() == key {
			return e
		}
	}
	return nil
}

// without returns a copy, because checks can still read entries.
func without(entries []*entry, key Key) []*entry {
	kept := make([]*entry, 0, len(entries)+1)
	for _, e := range entries {
		if e.admission.Key() != key {
			kept = append(kept, e)
		}
	}
	return kept
}
