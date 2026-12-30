# Configuration

knockin reads its settings from environment variables. If a setting is invalid, knockin stops
at startup and names the setting in its message.

There is no sign-in yet. Until version 0.1.0, knockin admits only the addresses in
`KNOCKIN_STATIC`. The settings for admissions have no effect on access before that version, but
knockin already needs the file `KNOCKIN_DB`.

| Variable                  | Required | Default            | Value                                             |
|---------------------------|----------|--------------------|---------------------------------------------------|
| `KNOCKIN_TRUSTED_PROXIES` | Yes      |                    | The addresses of your reverse proxies             |
| `KNOCKIN_STATIC`          | No       | Empty              | The address ranges that always get access         |
| `KNOCKIN_DB`              | No       | `/data/knockin.db` | The path of the file with the admissions          |
| `KNOCKIN_TTL`             | No       | `14d`              | How long an admission lasts without use           |
| `KNOCKIN_RENEW`           | No       | `true`             | Whether use of a service renews an admission      |
| `KNOCKIN_MAX_TTL`         | No       | Empty              | The time after the sign-in at which access ends   |
| `KNOCKIN_LISTEN`          | No       | `:3000`            | The address and the port on which knockin listens |
| `KNOCKIN_LOG_LEVEL`       | No       | `info`             | `debug`, `info`, `warn` or `error`                |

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

## KNOCKIN_LOG_LEVEL

With `debug`, knockin also logs each refused client with its `X-Forwarded-For` header. Use this
level to find out why knockin refuses a client.

## Endpoints

| Request        | Answer                                                                       |
|----------------|------------------------------------------------------------------------------|
| `GET /check`   | `200` if the address is in a static range or admitted, `403` in other cases  |
| `GET /healthz` | `200` while knockin runs                                                     |
