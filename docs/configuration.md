# Configuration

knockin reads its settings from environment variables. If a setting is invalid, knockin stops
at startup and names the setting in its message.

**This page describes version 0.1.0, which is in development.** Versions `0.0.x` have no sign-in and
admit only the addresses in `KNOCKIN_STATIC`.

| Variable                  | Required | Default            | Value                                             |
|---------------------------|----------|--------------------|---------------------------------------------------|
| `KNOCKIN_TRUSTED_PROXIES` | Yes      |                    | The addresses of your reverse proxies             |
| `KNOCKIN_STATIC`          | No       | Empty              | The address ranges that always get access         |
| `KNOCKIN_DB`              | No       | `/data/knockin.db` | The path of the file with the admissions          |
| `KNOCKIN_TTL`             | No       | `14d`              | How long an admission lasts without use           |
| `KNOCKIN_RENEW`           | No       | `true`             | Whether use of a service renews an admission      |
| `KNOCKIN_MAX_TTL`         | No       | Empty              | The time after the sign-in at which access ends   |
| `KNOCKIN_NTFY_URL`        | No       | Empty              | The ntfy topic for notifications                  |
| `KNOCKIN_NTFY_TOKEN`      | No       | Empty              | The access token for the ntfy topic               |
| `KNOCKIN_LISTEN`          | No       | `:3000`            | The address and the port on which knockin listens |
| `KNOCKIN_LOG_LEVEL`       | No       | `info`             | `debug`, `info`, `warn` or `error`                |

These variables turn on the [sign-in](sign-in.md). If you set none of them, knockin admits only the
addresses in `KNOCKIN_STATIC`. If you set at least one, you must set all required ones.

| Variable                     | Required | Default                 | Value                                        |
|------------------------------|----------|-------------------------|----------------------------------------------|
| `KNOCKIN_URL`                | Yes      |                         | The public URL of knockin, `https`, no path  |
| `KNOCKIN_DOMAIN`             | Yes      |                         | The domain of your services                  |
| `KNOCKIN_OIDC_ISSUER`        | Yes      |                         | The issuer URL of your provider, `https`     |
| `KNOCKIN_OIDC_CLIENT_ID`     | Yes      |                         | The client ID                                |
| `KNOCKIN_OIDC_CLIENT_SECRET` | Yes      |                         | The client secret                            |
| `KNOCKIN_OIDC_GROUP`         | Yes      |                         | The group whose members can admit an address |
| `KNOCKIN_OIDC_SCOPES`        | No       | `openid profile groups` | The scopes, separated by spaces              |
| `KNOCKIN_OIDC_GROUPS_CLAIM`  | No       | `groups`                | The name of the claim with the groups        |

## KNOCKIN_TRUSTED_PROXIES

A comma-separated list of addresses and CIDR ranges, for example `172.30.0.2,2001:db8::/64`.

knockin reads the client address from the last entry of the `X-Forwarded-For` header. It does
this only if the request comes from one of these addresses. It refuses all other requests and
writes a warning to the log, at most once each minute.

Keep the list as small as possible. Any host in these ranges can claim any client address.

### Kubernetes

In Kubernetes, the address of the proxy pod changes, so the list usually contains the address
range of all pods. Any pod can then claim any client address. Use a NetworkPolicy that lets
only the proxy connect to knockin. Change the labels in this example to those of your cluster:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: knockin
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/name: knockin
  policyTypes: [Ingress]
  ingress:
    - from:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: traefik
          podSelector:
            matchLabels:
              app.kubernetes.io/name: traefik
      ports:
        - port: 3000
```

A NetworkPolicy has an effect only if the network plugin of the cluster supports it. To test the
policy, connect to knockin from another pod. The connection must fail.

This policy protects only knockin. Pods can still connect directly to a protected service, unless
that service has its own NetworkPolicy.

## KNOCKIN_STATIC

A comma-separated list of CIDR ranges, for example `192.0.2.0/24,2001:db8:a::/64`. A single
IPv4 address needs the suffix `/32`.

**Do not include the address ranges of your pods, nodes or proxies.** If the network setup hides
the client, the proxy can see an address from these ranges for every client. knockin then admits
everyone. See [Traefik must see the real address](traefik.md#traefik-must-see-the-real-address).
If the list overlaps `KNOCKIN_TRUSTED_PROXIES`, knockin writes a warning to the log at startup.

Write IPv4 ranges in their IPv4 form, not as `::ffff:192.0.2.0/120`. Ranges cannot have an IPv6
zone such as `%eth0`. knockin ignores the zone of an address when it compares the address with
a range.

## KNOCKIN_DOMAIN

After the sign-in, knockin sends the browser back only to `https` URLs on this domain and its
subdomains, for example `tv.example.org` for `example.org`. Use a domain that only you control. All
hosts below it must be yours.

## KNOCKIN_DB

knockin keeps the admissions in one SQLite file, so that they survive a restart. If knockin
cannot open or write the file, it stops at startup.

- **Mount a volume at `/data`.** Without a volume, all admissions are lost when you replace the
  container.
- knockin runs as the user `65532`. A new Docker volume gets the correct owner. If you mount a
  directory of the host, make this user its owner: `chown 65532:65532 DIRECTORY`. In Kubernetes,
  set `fsGroup: 65532` in the security context of the pod.
- Only one instance can use the file. A second one waits for five seconds and then stops. In
  Kubernetes, use one replica and the strategy `Recreate`.
- Other tools can read the file only while knockin is stopped. It contains the addresses, user
  IDs and names of the members, so protect it and its backups.

## KNOCKIN_TTL, KNOCKIN_RENEW and KNOCKIN_MAX_TTL

A duration is a number of days, such as `14d`, or hours, minutes and seconds, such as `36h` or
`1h30m`. The shortest value is one minute. `KNOCKIN_MAX_TTL` must not be shorter than
`KNOCKIN_TTL`.

- With `KNOCKIN_RENEW=true`, an admission ends when nobody used a service for the time in
  `KNOCKIN_TTL`. To limit writes to the file, use renews an admission at most once each hour, or
  once in each tenth of `KNOCKIN_TTL` if that is shorter.
- With `KNOCKIN_RENEW=false`, an admission always ends at that time after the sign-in.
- `KNOCKIN_MAX_TTL` sets an end that use does not move. **Without it, a household that uses a
  service keeps its access, even after the member lost their account.** A new value also applies
  to existing admissions. A new `KNOCKIN_TTL` applies to them only from their next renewal.

## KNOCKIN_NTFY_URL and KNOCKIN_NTFY_TOKEN

The URL of a topic on an [ntfy](https://ntfy.sh/) server, for example
`https://ntfy.example.org/knockin`. knockin then sends a message for each new admission, such as
"Ada gave access to 203.0.113.7/32 for about 14 days." If the topic needs an access token, set
`KNOCKIN_NTFY_TOKEN`.

- **The message contains a name and an address.** Anyone who knows the name of a topic on a public
  server can read it. Use your own server, or at least an access token.
- If the same member admits the same address again while it still has access, knockin sends nothing.
- Use `https`. knockin also accepts `http`, but then it sends the message and the token without
  encryption.
- knockin tries only once, and a failure does not stop the sign-in. The log has a warning about the
  failure, and it has all admissions.

## KNOCKIN_LOG_LEVEL

With `debug`, knockin also logs each refused client with its `X-Forwarded-For` header. Use this
level to find out why knockin refuses a client.

## Endpoints

`GET /` and the requests of the sign-in exist only on the host of `KNOCKIN_URL`. The proxy must ask
`/check`, not `/`, about the requests to your services.

| Request           | Answer                                                                                                                                         |
|-------------------|------------------------------------------------------------------------------------------------------------------------------------------------|
| `GET /check`      | `200` if the address is in a static range or admitted. If not, `303` to the sign-in for a page load in a browser, and `403` in all other cases |
| `GET /healthz`    | `200` while knockin runs                                                                                                                       |
| `GET /`           | The page with the address of the client and the sign-in button                                                                                 |
| `GET /admissions` | The page on which members see their admissions                                                                                                 |
| `POST /revoke`    | Revokes an admission, only from the page of knockin                                                                                            |
| `POST /sign-in`   | Starts the sign-in, only from the page of knockin                                                                                              |
| `GET /callback`   | The provider sends the browser here after the sign-in                                                                                          |
