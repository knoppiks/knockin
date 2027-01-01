# Manage Admissions

- Start Date: 2026-12-31
- Status: Accepted
- Issues: #5

## Summary

A member sees their active admissions on a page and can revoke each one. They can sign in for this
without admitting the current address. An operator can get a notification through ntfy for each
new admission.

## Motivation

The [sign-in](2026-12-30-sign-in-design.md) admits an address, but nobody can undo it. The design
must achieve this:

- A member can correct a mistake at once, from any network.
- Nobody can see or revoke the admissions of another member.
- The operator can notice an unusual admission.
- A failed notification does not stop or delay a sign-in.

Not part of this design:

- The revocation of another member's admission by an operator. See "Limits".
- The location of an address (#15).
- Metrics (#7).

## Design

### Requests

| Request           | Purpose                                                                   |
|-------------------|---------------------------------------------------------------------------|
| `GET /admissions` | Shows the admissions of the member, or a sign-in button without a session |
| `POST /revoke`    | Revokes one admission of the member                                       |
| `POST /sign-in`   | As before. A new field selects whether the sign-in admits the address     |

The rules of the sign-in for all pages apply here too: the host of `KNOCKIN_URL` only, no
forward-auth requests, the same headers, and each `POST` only from the pages of knockin.

### Sign-In Without an Admission

- The page `/` links to `/admissions`. The link is there for each address, also if knockin cannot
  admit it.
- The button on `/admissions` starts a sign-in with the purpose "manage". The cookie of the open
  sign-in holds the purpose. After such a sign-in, the browser goes to `/admissions`, and knockin
  admits nothing.
- If the purpose is missing or unknown, the callback fails. A mistake thus never admits an
  address.
- This sign-in does not need the group. A member who left the group can still revoke their
  admissions. Revocation only takes access away, and any other user of the provider sees an empty
  list.

### Session

Both kinds of sign-in start a session, so that a member can correct a mistake directly after the
sign-in.

- The session is in the cookie `__Host-knockin-session`: `Secure`, `HttpOnly`, `SameSite=Lax`. It
  holds the `sub`, the name and the end.
- It ends one hour after the sign-in. Use does not extend it.
- knockin signs it with HMAC-SHA256 from the standard library. In contrast to the cookie of the
  open sign-in, a member could gain something from a change: the admissions of someone else.
- knockin creates a random key at each start and keeps it only in memory. The operator needs no
  additional secret. After a restart, members sign in again, which is usually one click. Several
  replicas (#8) need a common key. That design decides where it comes from.
- The session gives no access to a service, and it cannot admit an address. Each admission needs a
  new sign-in with a check of the group.

### Page

- The list shows the active admissions of the member, the newest first: the range, the time since
  the sign-in, and the time until the access ends without use. The end includes `KNOCKIN_MAX_TTL`.
  All times are relative, as on the other page.
- The entry that contains the current address has a mark.
- Each entry has a button to revoke it. There is no second question, because a new sign-in
  restores the access.

### Revocation

- The owner is always the `sub` from the session. The form contains only the range. If the member
  has no such admission, for example because it expired, the page says so and shows the current
  list.
- The revocation is effective for the next request to `/check`. Connections that are already open,
  such as a video stream, can continue until they end. The proxy asks only at the start of a
  request.
- If another admission or a static range still gives access to the revoked range, the page says so.
  Otherwise, a member could believe that a device has no access anymore. The page does not name the
  other member.
- If knockin cannot write the file, the access ends, but the page shows an error: the admission
  can come back after a restart. knockin tries again, as described in the design of the
  admissions.
- knockin logs each revocation with the range, the `sub` and the name.

### Notification

| Variable             | Default    | Value                                                            |
|----------------------|------------|------------------------------------------------------------------|
| `KNOCKIN_NTFY_URL`   | Empty: off | The URL of the topic, such as `https://ntfy.example.org/knockin` |
| `KNOCKIN_NTFY_TOKEN` | Empty      | An access token, if the topic needs one                          |

- An admission is new if the member had no active one for the same range. A repeated sign-in sends
  nothing.
- The message has the name of the member, the range and the duration. It has no link and no `sub`.
- knockin sends it as one `POST` in the background, after the admission is stored. The limit is 10
  seconds. There is one attempt. If it fails, the log has a warning with the reason. The log has
  each admission in any case.
- knockin follows no redirects, because they could send the token to another host.
- At most 10 notifications are open at the same time. knockin drops others and logs that. After
  SIGTERM, knockin waits for open ones for at most one second, together with the last renewals.
- `http` is permitted, because ntfy is often in the same internal network. The documentation warns
  that the message contains a name and an address, and that anyone who knows a topic on a public
  server can read it.

### Log of a Refused Sign-In

If a member is not in the group, the log names `KNOCKIN_OIDC_GROUP` and the groups that the provider
sent. An operator can then see a wrong name at once. The text has a limit of 1000 bytes.

### Limits

An operator cannot revoke the admission of a member in the user interface. They have these
options:

- `KNOCKIN_MAX_TTL` limits the access of a former member.
- While knockin is stopped, any SQLite tool can delete the row from `KNOCKIN_DB`.
- With Kubernetes objects (#8), `kubectl` can do it at any time.

### Tests

- A member cannot see or revoke the admission of another member, also not with a changed, expired
  or foreign cookie.
- A sign-in to manage creates no admission, for each kind of address and group.
- A revocation is effective for the next check, and stays effective after a restart.
- A slow or failed ntfy server does not delay or stop a sign-in. A fake server checks the content
  and that no redirect gets the token.

## Alternatives

### A session in memory

A random token in the cookie and a list of sessions in memory need no signature. But the list must
be cleaned, and it does not work with several replicas.

### A secret from the operator

Sessions would survive a restart. They last only one hour, so this is not worth one more required
setting.

### No session

Each revocation could start its own sign-in. That is simpler, but a member cannot look at the
list, and each action needs a round trip to the provider.

### A longer session

The prototype used 12 hours. One hour is enough to correct a mistake, and limits the risk on a
device of someone else.

### Repeated attempts for a notification

They would help while ntfy restarts, but need a queue that survives a restart to be reliable. The
log is the reliable record.

### A page for the operator

It needs a second role, and then a rule for who has it. Real use must show whether the options
above are enough.
