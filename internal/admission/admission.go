// Package admission keeps the address ranges that members admitted, and renews them on use.
package admission

import (
	"context"
	"net/netip"
	"sync/atomic"
	"time"
)

// Admission gives an address range access for a limited time.
type Admission struct {
	Prefix  netip.Prefix
	Owner   string // The sub of the member.
	Name    string // The user name, for display only.
	Created time.Time
	Expires time.Time // The end, if nobody uses the admission.
}

// Key identifies an admission. Each member has their own admission for a range.
type Key struct {
	Prefix netip.Prefix
	Owner  string
}

// Key returns the key of the admission.
func (a Admission) Key() Key {
	return Key{Prefix: a.Prefix, Owner: a.Owner}
}

// Store keeps admissions across a restart. It must keep times to the millisecond.
type Store interface {
	Load(ctx context.Context) ([]Admission, error)
	// Save adds an admission or replaces the one with the same key.
	Save(ctx context.Context, admission Admission) error
	// Renew stores a new end, but only if key and creation time are still the same.
	Renew(ctx context.Context, admission Admission) error
	Remove(ctx context.Context, key Key) error
}

// Policy decides how long admissions last.
type Policy struct {
	TTL    time.Duration
	Renew  bool
	MaxTTL time.Duration // Zero: no limit.
}

const longestRenewStep = time.Hour

// renewStep is the smallest renewal. Without it, each request would cause a write.
func (p Policy) renewStep() time.Duration {
	return min(longestRenewStep, p.TTL/10)
}

// entry is an admission in memory. Only its end changes, so checks need no lock.
type entry struct {
	admission Admission // Expires is out of date: use expires.
	created   int64     // Unix time in milliseconds, like expires.
	expires   atomic.Int64
	unsaved   atomic.Bool
}

func newEntry(admission Admission) *entry {
	e := &entry{admission: admission, created: admission.Created.UnixMilli()}
	e.expires.Store(admission.Expires.UnixMilli())
	return e
}

func (e *entry) current() Admission {
	admission := e.admission
	admission.Expires = time.UnixMilli(e.expires.Load())
	return admission
}

// end is the time at which access ends if nobody uses the entry.
func (e *entry) end(policy Policy) int64 {
	expires := e.expires.Load()
	if policy.MaxTTL > 0 {
		return min(expires, e.created+policy.MaxTTL.Milliseconds())
	}
	return expires
}

func (e *entry) active(now int64, policy Policy) bool {
	return now < e.end(policy)
}

// renew moves the end of an active entry and tells whether it did.
func (e *entry) renew(now int64, policy Policy) bool {
	previous := e.expires.Load()
	next := now + policy.TTL.Milliseconds()
	if !policy.Renew || next-previous < policy.renewStep().Milliseconds() {
		return false
	}
	return e.expires.CompareAndSwap(previous, next)
}
