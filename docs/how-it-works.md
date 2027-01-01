# How It Works

**This page describes version 0.1.0, which is in development.** Versions `0.0.x` have no
sign-in, no expiry and no revocation. They admit only the address ranges in
[`KNOCKIN_STATIC`](configuration.md).

Your reverse proxy asks knockin about each request to a protected service.

1. The proxy sends the address of the client to knockin.
2. If the address is admitted, the request passes.
3. If not, a browser goes to the page of knockin. Any other client gets `403 Forbidden`.
4. The page shows the address. The member selects the button and signs in with your
   [OpenID Connect provider](sign-in.md). If they are in the configured group, knockin admits
   their address for a limited time.
5. The browser returns to the original page.

## Admitted Addresses

| Family | Admitted range     | Reason                                                 |
|--------|--------------------|--------------------------------------------------------|
| IPv4   | The single address | The router of a household has one public IPv4 address  |
| IPv6   | The `/64` prefix   | Each device has its own address in the prefix          |

## Expiry and Renewal

By default, use of a service renews the admission. An operator can turn renewal off. The
admission then ends a fixed time after the sign-in. An operator can also set a maximum
lifetime that renewal does not extend. See
[the settings](configuration.md#knockin_ttl-knockin_renew-and-knockin_max_ttl).

If the public address of a household changes, a member signs in again. The old admission
stays active until it expires or its owner revokes it.

## Revocation

Members can see and revoke their own admissions. They can sign in to do this without
admitting their current address. See [Manage admissions](manage-admissions.md).
