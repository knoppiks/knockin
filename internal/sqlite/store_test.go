package sqlite

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/knoppiks/knockin/internal/admission"
)

var stored = admission.Admission{
	Prefix:  netip.MustParsePrefix("2001:db8:a::/64"),
	Owner:   "ada",
	Name:    "Ada",
	Created: time.UnixMilli(1_800_000_000_123),
	Expires: time.UnixMilli(1_800_000_100_456),
}

func open(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(t.Context(), path, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func save(t *testing.T, store *Store, a admission.Admission) {
	t.Helper()
	if err := store.Save(t.Context(), a); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, store *Store, want ...admission.Admission) {
	t.Helper()
	got, err := store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestAdmissionsSurviveReopening(t *testing.T) {
	// SQLite must not read these characters as a part of the URL.
	path := filepath.Join(t.TempDir(), "a ?b%20#c.db")
	store := open(t, path)
	expect(t, store)
	save(t, store, stored)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	expect(t, open(t, path), stored)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestSaveReplacesSameKey(t *testing.T) {
	store := open(t, filepath.Join(t.TempDir(), "knockin.db"))
	save(t, store, stored)
	again := stored
	again.Name, again.Created = "Ada L.", stored.Created.Add(time.Hour)
	save(t, store, again)
	expect(t, store, again)
}

func TestRenew(t *testing.T) {
	store := open(t, filepath.Join(t.TempDir(), "knockin.db"))
	renewed := stored
	renewed.Expires = stored.Expires.Add(time.Hour)
	renew := func(a admission.Admission) {
		t.Helper()
		if err := store.Renew(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	renew(renewed)
	expect(t, store)
	save(t, store, stored)
	older := renewed
	older.Created = stored.Created.Add(-time.Hour)
	renew(older)
	expect(t, store, stored)
	renew(renewed)
	expect(t, store, renewed)
}

func TestRemove(t *testing.T) {
	store := open(t, filepath.Join(t.TempDir(), "knockin.db"))
	other := stored
	other.Owner = "bob"
	save(t, store, stored)
	save(t, store, other)
	for range 2 {
		if err := store.Remove(t.Context(), stored.Key()); err != nil {
			t.Fatal(err)
		}
		expect(t, store, other)
	}
}

func TestOpenLocksTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knockin.db")
	// The second round opens a file whose schema is up to date.
	for round := range 2 {
		first := open(t, path)
		if second, err := Open(t.Context(), path, 10*time.Millisecond); err == nil {
			_ = second.Close()
			t.Errorf("round %d: a second instance opened the file", round)
		}
		time.AfterFunc(50*time.Millisecond, func() { _ = first.Close() })
		second, err := Open(t.Context(), path, 5*time.Second)
		if err != nil {
			t.Fatalf("round %d: the lock was not released: %v", round, err)
		}
		_ = second.Close()
	}
}

func TestOpenRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knockin.db")
	store := open(t, path)
	if _, err := store.db.ExecContext(t.Context(), fmt.Sprintf("PRAGMA user_version = %d", len(migrations)+1)); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	if _, err := Open(t.Context(), path, 0); err == nil || !strings.Contains(err.Error(), "schema version") {
		t.Errorf("Open() = %v, want an error about the schema version", err)
	}
}

func TestOpenKeepsDamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knockin.db")
	damaged := strings.Repeat("not a database ", 500)
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), path, 0); err == nil {
		t.Error("Open() returned no error")
	}
	if content, _ := os.ReadFile(path); string(content) != damaged {
		t.Error("the damaged file was changed")
	}
}

func TestOpenReportsMissingDirectory(t *testing.T) {
	if _, err := Open(t.Context(), filepath.Join(t.TempDir(), "missing", "knockin.db"), 0); err == nil {
		t.Error("Open() returned no error")
	}
}
