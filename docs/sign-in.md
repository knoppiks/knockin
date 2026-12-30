# Sign-In

**This page describes version 0.1.0, which is in development.** Versions `0.0.x` have no sign-in.

A member signs in with your OpenID Connect provider. If they are in the configured group, knockin
admits the address of their connection. All devices behind that address then get access.

## Set Up the Provider

Create a client for knockin in your provider with these values:

| Setting               | Value                                                                  |
|-----------------------|------------------------------------------------------------------------|
| Type                  | Confidential, with a client secret                                     |
| Flow                  | Authorization code, with PKCE (`S256`)                                 |
| Redirect URL          | `KNOCKIN_URL` with `/callback`: `https://knockin.example.org/callback` |
| Client authentication | `client_secret_basic`, or `client_secret_post`                         |
| Scopes                | `openid`, `profile` and `groups`                                       |

Then create a group for the members who can give access, and set its exact name in
`KNOCKIN_OIDC_GROUP`.

```sh
KNOCKIN_URL=https://knockin.example.org
KNOCKIN_DOMAIN=example.org
KNOCKIN_OIDC_ISSUER=https://id.example.org
KNOCKIN_OIDC_CLIENT_ID=knockin
KNOCKIN_OIDC_CLIENT_SECRET=...
KNOCKIN_OIDC_GROUP=household
```

- The issuer must be exactly the one that the provider names in
  `/.well-known/openid-configuration`. A `/` at the end makes a difference.
- If the provider refuses the scope `groups`, remove it from `KNOCKIN_OIDC_SCOPES`.
- If the provider sends the groups in a different claim, set `KNOCKIN_OIDC_GROUPS_CLAIM`. knockin
  reads the claim from the ID token, and from the userinfo endpoint if it is not there.
- Do not change to a provider with other user IDs without a new `KNOCKIN_DB`. knockin identifies a
  member by the `sub` of the provider.

## Set Up the Proxy

The proxy must send the host of `KNOCKIN_URL` to knockin. **Do not protect this host with the
middleware of knockin.** Nobody could then reach the sign-in. See [Traefik](traefik.md).

knockin connects to the provider itself. The container must be able to resolve and reach the issuer
URL, and it must trust its certificate. For a private certificate authority, mount its certificate
and set `SSL_CERT_FILE` to the path.

## Addresses That knockin Does Not Admit

knockin admits only public addresses. It refuses private, loopback, link-local and carrier-grade NAT
addresses, and the addresses in `KNOCKIN_TRUSTED_PROXIES`. If a member sees such an address on the
page, the proxy usually hides the client: see
[Traefik must see the real address](traefik.md#traefik-must-see-the-real-address).

To give a private network access, for example your home network or a VPN, use
[`KNOCKIN_STATIC`](configuration.md#knockin_static).

## Solve Problems

| The member sees                             | Cause                                                                                                                                                                                                         |
|---------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| "Your account cannot give access"           | They are not in the group, or the provider does not send the groups. The log has the number of groups that arrived                                                                                            |
| "The sign-in failed"                        | The log has the reason, for example a wrong issuer or client secret                                                                                                                                           |
| "This sign-in is too old"                   | The sign-in took longer than 10 minutes, or it started in another browser or tab                                                                                                                              |
| The page of knockin again after the sign-in | The browser uses IPv6 for one host and IPv4 for the other. Give both hosts the same types of DNS records. If the address on the page has access, the service does not use HTTPS or is not in `KNOCKIN_DOMAIN` |
