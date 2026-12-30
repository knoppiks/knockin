# Sign-In

- Start Date: 2026-12-30
- Status: Accepted
- Issues: #3

## Summary

A browser that knockin refuses goes to a page of knockin. The page shows the address and one
button. The button starts a sign-in with OpenID Connect. If the member is in the configured group,
knockin admits their address and sends the browser back to the original page.

## Motivation

The [admissions](2026-12-30-admissions-design.md) exist, but nothing creates one. The design must
achieve this:

- One sign-in on a phone gives all devices of the household access.
- Only members of one group can admit an address, and nobody can make them do it unnoticed.
- knockin does not admit an address that many unrelated clients share because of the network
  setup.
- knockin never becomes a way to redirect a victim to a foreign site.
- Providers differ in their scopes and in where they send groups. The operator can adapt to that.
- `/check` does not depend on the provider.

Not part of this design:

- The list of admissions, their revocation, and a session for them (#5).
- Both address families with one sign-in (#6).
- The tests with a real proxy and a real provider (#4).

## Design

### Requests

| Request         | Purpose                                                                      |
|-----------------|------------------------------------------------------------------------------|
| `GET /check`    | As before, but a refused page load gets a redirect to `/`                    |
| `GET /`         | Shows the address, its state and the sign-in button                          |
| `POST /sign-in` | Stores the sign-in in a cookie and redirects to the provider                 |
| `GET /callback` | Completes the sign-in, admits the address and redirects to the original page |

The pages exist only on the host of `KNOCKIN_URL`. They refuse each request with
`X-Forwarded-Method` or `X-Forwarded-Uri`, because a proxy sends these headers when it asks about a
request. If an operator forgets the path `/check`, the status `200` of a page would let everyone
pass.

The proxy must route the host of `KNOCKIN_URL` to knockin, without the ForwardAuth middleware. The
port of knockin stays unpublished.

### Settings

| Variable                     | Default                 | Value                                          |
|------------------------------|-------------------------|------------------------------------------------|
| `KNOCKIN_URL`                | Required                | The public URL of knockin, `https` and no path |
| `KNOCKIN_DOMAIN`             | Required                | The domain of the services                     |
| `KNOCKIN_OIDC_GROUP`         | Required                | The group whose members can admit an address   |
| `KNOCKIN_OIDC_ISSUER`        | Required                | The issuer URL of the provider                 |
| `KNOCKIN_OIDC_CLIENT_ID`     | Required                | The client ID                                  |
| `KNOCKIN_OIDC_CLIENT_SECRET` | Required                | The client secret                              |
| `KNOCKIN_OIDC_SCOPES`        | `openid profile groups` | The scopes, separated by spaces                |
| `KNOCKIN_OIDC_GROUPS_CLAIM`  | `groups`                | The name of the claim with the groups          |

If none of these variables is set, the sign-in is off. knockin then admits only static ranges,
answers `403` to all refused clients, and logs at startup that the sign-in is off. If at least one
is set, all required ones must be set. knockin has no default for the domain, because a guess such
as the parent of the host can be a domain that strangers share.

### Redirect of Refused Clients

`/check` redirects only if all of these conditions are true. All other refused clients get `403`.

- The peer is a trusted proxy.
- `X-Forwarded-Method` is `GET`.
- The request is a page load: `Sec-Fetch-Mode` is `navigate` and `Sec-Fetch-Dest` is `document`.
  If the client sends neither header, `Accept` must contain `text/html`.

The redirect goes to `KNOCKIN_URL` with the original URL as a parameter. It has the status `303`
and `Cache-Control: no-store`, so that a browser does not repeat it after the sign-in. A request
that passes stays free of allocations.

### Original Page

knockin validates the URL of the original page each time it receives it, also when it comes from
its own cookie. The URL must meet all of these conditions:

- The scheme is `https`.
- The host is `KNOCKIN_DOMAIN` or a subdomain of it. `evil-example.org` is not a subdomain of
  `example.org`.
- The host is not the one of `KNOCKIN_URL`, because this could cause a loop.
- It has no user name and no password, and is not longer than 2048 characters.

knockin redirects to the URL that it parsed and wrote again, not to the text that it received. If
the URL is not valid, the browser goes to `/` after the sign-in.

### Page

- The page shows the address of the client and tells the member that all devices behind this
  address get access. A member on a mobile network or in a hotel can see that this is the wrong
  place.
- If the address already has access, the page says so, and for how long. It does not name the
  member. To look at the page does not renew an admission.
- If knockin cannot admit the address, the page explains why and has no button.
- The page needs no JavaScript. Its text is in one typed catalog. Times are relative, such as "in
  14 days", because the server does not know the time zone.

### Start of the Sign-In

Only a `POST` from the page of knockin starts a sign-in. knockin refuses other origins with
`http.CrossOriginProtection` from the standard library.

This is necessary because most providers do not ask again if the member already has a session
there. With a plain link, a stranger in the same hotel could send it to a member. One click would
then admit the hotel, without a question.

The flow is the authorization code flow with PKCE (`S256`), `state` and `nonce`. The random values
and the original page are in the cookie `__Host-knockin-sign-in`:

- It is `Secure`, `HttpOnly` and `SameSite=Lax`, and ends after ten minutes.
- Browsers accept the prefix `__Host-` only from this exact host. A protected service on a sibling
  host thus cannot set the cookie.
- It has no signature. A member can change only their own cookie, and gains nothing: the provider
  confirms the identity, and knockin validates the original page again.

knockin thus needs no secret of its own and keeps no state for open sign-ins. A sign-in survives a
restart, and works with several replicas (#8). If a member starts two sign-ins, the last one
counts.

### Completion of the Sign-In

The steps are in this order. If one fails, knockin admits nothing.

1. Delete the cookie, and compare its `state` with the one in the request.
2. Exchange the code for the tokens.
3. Verify the ID token: signature, issuer, audience, expiry and `nonce`.
4. Read the groups and the user name from the ID token. If one of them is missing, ask the
   userinfo endpoint. Its `sub` must equal the one in the ID token.
5. Refuse a member who is not in `KNOCKIN_OIDC_GROUP`.
6. Admit the address of this request, if the rules below permit it.
7. Redirect to the original page.

More rules:

- The groups claim is a list of texts or one text. The comparison is exact.
- `sub` is the owner. The name is `preferred_username`, then `name`, then `sub`.
- If the userinfo endpoint fails and only the name is missing, the sign-in continues.
- knockin keeps no token. It knows only at a sign-in whether someone is in the group.
- Each failure shows a page with a link to `/`. It has no sign-in button, because a stranger can
  send a member to it, and it does not show the address. It never starts again by itself, because
  that can cause an endless loop. The log has the reason, but no token, code or secret.
- knockin logs each new admission with its range, `sub` and name.

### Addresses

The address comes from `X-Forwarded-For` by the same rules as for `/check`, in the same code. The
address at the completion counts, because the phone can change its network during the sign-in.

An IPv4 admission is for the single address. An IPv6 admission is for its `/64`.

knockin refuses to admit these addresses:

| Address                                                                                | Reason                              |
|----------------------------------------------------------------------------------------|-------------------------------------|
| An address of a trusted proxy                                                          | The setup hides the client          |
| Private, loopback, link-local, carrier-grade NAT                                       | The setup probably hides the client |
| Other special IPv4 ranges: `0.0.0.0/8`, `192.0.0.0/24`, `198.18.0.0/15`, `224.0.0.0/3` | Not the address of a household      |
| IPv6 outside `2000::/3`, for example NAT64 (`64:ff9b::/96`)                            | One `/64` can contain all of IPv4   |
| Teredo (`2001::/32`)                                                                   | One `/64` contains unrelated users  |

The documentation ranges are not in this list, because the end-to-end tests use them as public
addresses. No real client has one.

There is no setting that permits these addresses. An operator who wants to admit a private
network, for example a VPN, uses `KNOCKIN_STATIC`.

If the address is already in a static range, the sign-in creates no admission.

### Provider

- The library is `github.com/coreos/go-oidc/v3`, with `golang.org/x/oauth2`.
- knockin reads the metadata of the provider at the first sign-in, not at startup, and tries again
  after a failure. The provider can thus start later than knockin, or be behind the same proxy.
- If the provider is not available, the sign-in shows an error. `/check` and `/healthz` do not
  change.
- The client authenticates with `client_secret_basic`. It uses `client_secret_post` only if the
  metadata does not permit the first one. It never tries both, because a code is valid only once.
- All calls to the provider for one request share a time limit of 7 seconds. This is shorter than
  the time that the server has to stop. These requests get a longer write timeout than the others.

### HTTP Headers

All pages have these headers:

- `Content-Security-Policy` permits only the style sheet of knockin and forbids frames, so that
  another site cannot trick a member into a click. It has no `form-action`: browsers apply it to
  the redirects after a form too, and a provider can redirect to hosts that knockin does not know.
- `Referrer-Policy: same-origin`. With `no-referrer`, browsers send `Origin: null` with the form.
- `X-Content-Type-Options: nosniff` and `Cache-Control: no-store`.

### Tests

- A fake provider in the test process signs real tokens. The tests cover a wrong `state`, `nonce`,
  issuer, audience, signature and `sub`, an expired token, and groups in each of the two places.
- Tables of attacks test the original page and the refused addresses.
- A test proves that no failure creates an admission.
- The smoke test covers the page and the redirect. The whole sign-in in a browser is part of #4.

## Alternatives

### Libraries

| Library                        | Modules in the binary | People with commits in the last year                 |
|--------------------------------|-----------------------|------------------------------------------------------|
| `github.com/coreos/go-oidc/v3` | 3                     | One regular. Its list of maintainers has three names |
| `github.com/zitadel/oidc/v3`   | 15                    | Several, from a company that builds a provider       |

`zitadel/oidc` has the more active team, but it brings OpenTelemetry and other modules that
knockin does not use. knockin verifies tokens and needs little else. Fewer modules mean fewer
updates that ship without a person. Only one package of knockin uses the library, so a later
change is small.

### An existing authentication proxy

oauth2-proxy and similar projects give access to a browser with a cookie. A TV has no cookie.
knockin would still need the group, the owner and the address of each sign-in from it, and
operators would need one more service.

### No page before the provider

A redirect from `/check` straight to the provider saves one click. It makes the attack in "Start
of the Sign-In" possible, and a wrong setup can cause an endless loop between the service and the
provider.

### A signed cookie, or open sign-ins in memory

A signature needs one more secret from the operator, and it protects nothing here. Open sign-ins
in memory do not survive a restart, do not work with several replicas, and let strangers fill the
memory.

### A setting for the length of the IPv6 prefix

Some households have a `/56` with several networks. A longer list of settings can come later. A
shorter prefix can also admit neighbors if the provider assigns only a `/64`.
