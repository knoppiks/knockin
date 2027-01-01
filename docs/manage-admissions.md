# Manage Admissions

**This page describes version 0.1.0, which is in development.** Versions `0.0.x` cannot show or
revoke admissions.

## For Members

Open `/admissions` on the host of knockin, for example `https://knockin.example.org/admissions`. The
page of knockin also has a link to it. Sign in there to see the addresses that you gave access to.
**This sign-in does not give access to your current address**, so you can use it in any network.

- "Revoke" ends the access of an address. Use it if you admitted the wrong network, for example a
  VPN or a hotel.
- You see and revoke only your own admissions. If another member gave access to the same address, it
  keeps its access, and the page tells you that.
- The page shows how long each address still has access. Use of a service can extend this time, if
  the operator did not turn that off.
- A connection that is already open, such as a video stream, can continue until it ends.
- After one hour, or after a restart of knockin, you must sign in again to see the list.

## For Operators

- To get a message about each new admission, set
  [`KNOCKIN_NTFY_URL`](configuration.md#knockin_ntfy_url-and-knockin_ntfy_token).
- The log contains each admission and each revocation with the range, the user ID and the name.
- Members who are not in the group anymore can still revoke their admissions, but not add new ones.
- **If you remove a member from the group, their admissions do not end.** You cannot revoke them on
  the page. Set
  [`KNOCKIN_MAX_TTL`](configuration.md#knockin_ttl-knockin_renew-and-knockin_max_ttl) to limit
  them. To end them at once, stop knockin and delete them from the file `KNOCKIN_DB` with an SQLite
  tool. The log has the user ID as `owner`:

```sql
DELETE FROM admissions WHERE owner = 'the-user-id';
```
