# Admissions

- Start Date: 2026-12-30
- Status: Accepted
- Issues: #2

## Summary

knockin keeps all admissions in memory and answers `/check` only from there. One SQLite file
keeps them across a restart. Use of an admission renews it, and an optional maximum lifetime
sets a limit that use cannot move.

## Motivation

knockin knows only the ranges in its configuration. The sign-in (#3) needs a place for the
addresses that members admit. The design must achieve this:

- An admission has an owner and an end, and survives a restart.
- `/check` never waits for the file and stays free of allocations.
- A household that uses a service keeps its access. An operator can turn this off.
- With a maximum lifetime, a former member loses access at a known time.
- Kubernetes objects (#8) can replace the file without a change to the callers.

Not part of this design:

- How a member creates an admission, and which addresses knockin refuses (#3). Until then, only
  tests create admissions.
- The list and the revocation in the user interface (#5). The operations for them are here.
- More than one instance (#8).

## Design

### Admission

| Field     | Content                                                                    |
|-----------|----------------------------------------------------------------------------|
| `prefix`  | The admitted range, without an IPv4-mapped form and without host bits      |
| `owner`   | The `sub` of the member                                                    |
| `name`    | The user name, for display only                                            |
| `created` | The time of the last sign-in for this range by this owner                  |
| `expires` | The end, if nobody uses the admission                                      |

`prefix` and `owner` together are the key. If two members of a household sign in, each has an
admission. If one member revokes theirs, the other one stays, and the household keeps its
access. A new sign-in of the same member for the same range replaces their admission.

### Settings

| Variable               | Default            | Value                                               |
|------------------------|--------------------|-----------------------------------------------------|
| `KNOCKIN_DB`           | `/data/knockin.db` | The path of the SQLite file                         |
| `KNOCKIN_TTL`          | `14d`              | How long an admission lasts without use             |
| `KNOCKIN_RENEW`        | `true`             | Whether use renews an admission                     |
| `KNOCKIN_MAX_TTL`      | Empty: no limit    | The time after the sign-in at which access ends     |

In this document, the lifetime is the value of `KNOCKIN_TTL`, and the maximum lifetime is the value
of `KNOCKIN_MAX_TTL`. A duration is a number of days, such as `14d`, or a Go duration, such as
`36h`. The shortest lifetime is one minute. knockin refuses to start if the maximum lifetime is
shorter than the
lifetime.

### Expiry

An admission is active while both conditions are true:

- the time is before `expires`,
- there is no maximum lifetime, or the time is before `created` plus the maximum lifetime.

Each check calculates the second condition from the current setting. A shorter maximum lifetime
thus applies to all existing admissions after a restart.

### Renewal

- If renewal is on, a check that an admission lets pass moves `expires` to the current time plus
  the lifetime.
- knockin cannot know which member uses a range. Use renews all active admissions that contain the
  address.
- A renewal occurs only if it moves `expires` by at least one hour, or by a tenth of the lifetime
  if that is shorter. Without this limit, each request causes a write.
- An address in a static range passes first and renews nothing.
- An expired admission never becomes active again. It needs a new sign-in.

### Memory and File

- At startup, knockin deletes the expired admissions from the file and loads the others.
- `/check` reads a list in memory. It takes no lock that a write to the file holds. A renewal
  changes the time in memory, marks the admission and wakes a writer in the background.
- A sign-in waits for the file. If the write fails, the address is not admitted.
- A revocation ends the admission in memory first, and then waits for the file. If the write
  fails, the member sees an error, because the admission would come back after a restart. The
  writer tries again.
- The writer stores a renewal with an `UPDATE` for the same key and the same `created`. A late
  renewal thus cannot bring back a revoked admission or change a newer one.
- If a renewal cannot be written, knockin logs it, keeps the mark and tries again. Checks continue.
- After SIGTERM, knockin first completes the open requests and then writes the marked renewals.
  After a crash, an admission ends earlier by one renewal step at most, plus the time of failed
  writes.
- The writer deletes expired admissions each hour. They contain an address and a name, so knockin
  does not keep them longer than necessary.

The store is an interface with the operations load, save, renew and remove. Each one takes a
context and returns an error. Only the code that manages the admissions calls it.

### SQLite

- The library is `modernc.org/sqlite`. It needs no C code, so the image stays one static binary.
- knockin holds an exclusive lock on the file while it runs. A second instance waits a few seconds
  and then stops with a message. Two instances on one file would each miss the changes of the other.
- `PRAGMA user_version` holds the version of the schema. knockin updates an older schema at startup
  and refuses a newer one.
- Temporary data stays in memory, because the file system of the container can be read-only.
- If knockin cannot open, lock or read the file, it stops at startup and names `KNOCKIN_DB`. It
  never deletes or replaces a damaged file.
- The image has a directory `/data` that belongs to the user of knockin. A new Docker volume takes
  over this owner.

### Warnings at Startup

knockin logs a warning, but starts, in these cases:

- `KNOCKIN_STATIC` and `KNOCKIN_TRUSTED_PROXIES` overlap. If the network setup hides the client, the
  address of the proxy would admit everyone. A home network that contains the proxy is a valid
  reason for an overlap, so this is not an error.
- `KNOCKIN_TRUSTED_PROXIES` contains all addresses. Any client can then claim any address.

### Tests

An injected clock controls all tests of expiry and renewal. The smoke test runs the image with a
read-only file system and a volume. The test for allocations covers a check that renews.

## Alternatives

### One admission for each range

The prototype did this. A second sign-in took over the admission of the first member, who then
could not revoke it. A former member could also stay admitted under the name of someone else.

### Other stores

| Store                            | Reason against it                                                    |
|----------------------------------|----------------------------------------------------------------------|
| `github.com/mattn/go-sqlite3`    | Needs C code                                                         |
| `github.com/ncruces/go-sqlite3`  | Needs no C code, but only one person maintains it                    |
| `go.etcd.io/bbolt`               | Good and smaller, but operators cannot read the file with usual tools |
| Our own JSON file                | No dependency, but we must get safe writes and schema updates right  |

The cost of SQLite is about nine more modules and several megabytes in the binary. More modules
also mean more updates.

### Write-ahead log

It lets others read during a write. knockin has only one connection, and it writes rarely. The
default journal is simpler and leaves no extra files. The exclusive lock has a cost: other tools
can read the file only while knockin is stopped.

### A write for each use

It would keep the exact time of the last use, but each request to a service would cause a write.

### A fixed renewal step of one hour

The prototype did this. With a lifetime of less than one hour, it never renewed an admission.

### Checks that read the file

They would need no copy in memory, but a slow disk would then delay each request to each service.
