# Configuration

knockin reads its settings from environment variables. If a setting is invalid, knockin stops
at startup and names the setting in its message.

There is no sign-in yet. This version admits only the addresses in `KNOCKIN_STATIC`.

| Variable                  | Required | Default | Value                                                 |
|---------------------------|----------|---------|-------------------------------------------------------|
| `KNOCKIN_TRUSTED_PROXIES` | Yes      |         | The addresses of your reverse proxies                 |
| `KNOCKIN_STATIC`          | No       | Empty   | The address ranges that always get access             |
| `KNOCKIN_LISTEN`          | No       | `:3000` | The address and the port on which knockin listens     |
| `KNOCKIN_LOG_LEVEL`       | No       | `info`  | `debug`, `info`, `warn` or `error`                    |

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
IPv4 address needs the suffix `/32`. If the list is empty, knockin refuses all requests.

**Do not include the address ranges of your pods, nodes or proxies.** If the network setup hides
the client, the proxy can see an address from these ranges for every client. knockin then admits
everyone. See [Traefik must see the real address](traefik.md#traefik-must-see-the-real-address).

Write IPv4 ranges in their IPv4 form, not as `::ffff:192.0.2.0/120`. Ranges cannot have an IPv6
zone such as `%eth0`. knockin ignores the zone of an address when it compares the address with
a range.

## KNOCKIN_LOG_LEVEL

With `debug`, knockin also logs each refused client with its `X-Forwarded-For` header. Use this
level to find out why knockin refuses a client.

## Endpoints

| Request        | Answer                                                                       |
|----------------|------------------------------------------------------------------------------|
| `GET /check`   | `200` if the client address is in a static range, `403` in all other cases   |
| `GET /healthz` | `200` while knockin runs                                                     |
