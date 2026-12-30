# Traefik

Traefik asks knockin about each request through its ForwardAuth middleware.

**The sign-in on this page needs version 0.1.0, which is in development.** The first example works
with all versions. It gives access only to the addresses in `KNOCKIN_STATIC`, and all other clients
get `403 Forbidden`.

## Example

This Docker Compose file protects the service `whoami`. Replace `VERSION` with a version from the
[releases page](https://github.com/knoppiks/knockin/releases), and `192.0.2.0/24` with your
own range.

```yaml
services:
  traefik:
    image: traefik:v3.8
    command:
      - --entrypoints.web.address=:80
      - --providers.docker.exposedbydefault=false
      - --providers.docker.network=proxy
    ports:
      - "80:80"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    networks:
      proxy:
        ipv4_address: 172.30.0.2

  knockin:
    image: ghcr.io/knoppiks/knockin:VERSION
    environment:
      KNOCKIN_TRUSTED_PROXIES: 172.30.0.2
      KNOCKIN_STATIC: 192.0.2.0/24
    volumes:
      - knockin:/data
    networks:
      - proxy

  whoami:
    image: traefik/whoami
    labels:
      traefik.enable: "true"
      traefik.http.routers.whoami.rule: Host(`whoami.example.org`)
      traefik.http.routers.whoami.middlewares: knockin
      traefik.http.middlewares.knockin.forwardauth.address: http://knockin:3000/check
      traefik.http.middlewares.knockin.forwardauth.trustForwardHeader: "false"
    networks:
      - proxy

networks:
  proxy:
    name: proxy
    ipam:
      config:
        - subnet: 172.30.0.0/24
          ip_range: 172.30.0.128/25

volumes:
  knockin:
```

The example uses HTTP to stay short. Use HTTPS for real services.

## Add the Sign-In

Set up your provider first: see [Sign-in](sign-in.md). The sign-in needs HTTPS, for knockin and for
the protected services. Save this file as `compose.override.yaml` next to the first example, and
replace the host names. Docker Compose combines the two files. Traefik then gets certificates from
Let's Encrypt.

```yaml
services:
  traefik:
    # This list replaces the one in the first file.
    command:
      - --entrypoints.websecure.address=:443
      - --entrypoints.websecure.http.tls.certresolver=letsencrypt
      - --certificatesresolvers.letsencrypt.acme.tlschallenge=true
      - --certificatesresolvers.letsencrypt.acme.storage=/acme/acme.json
      - --providers.docker.exposedbydefault=false
      - --providers.docker.network=proxy
    ports:
      - "443:443"
    volumes:
      - acme:/acme

  knockin:
    environment:
      KNOCKIN_URL: https://knockin.example.org
      KNOCKIN_DOMAIN: example.org
      KNOCKIN_OIDC_ISSUER: https://id.example.org
      KNOCKIN_OIDC_CLIENT_ID: knockin
      KNOCKIN_OIDC_CLIENT_SECRET: ${KNOCKIN_OIDC_CLIENT_SECRET}
      KNOCKIN_OIDC_GROUP: household
    labels:
      traefik.enable: "true"
      traefik.http.routers.knockin.rule: Host(`knockin.example.org`)
      traefik.http.services.knockin.loadbalancer.server.port: "3000"

volumes:
  acme:
```

The router of knockin must not use the middleware `knockin`.

## Settings That Matter

- `KNOCKIN_TRUSTED_PROXIES` is the address of Traefik in the network that it shares with
  knockin. The example gives Traefik a fixed address, so the list has only one entry. The
  `ip_range` keeps Docker from giving this address to another container. In Kubernetes,
  Traefik has no fixed address: see [Kubernetes](configuration.md#kubernetes).
- `trustForwardHeader: "false"` makes Traefik replace the `X-Forwarded-For` header from the
  client with the address that Traefik sees.
- Do not publish the port of knockin. Browsers reach the sign-in through Traefik.

## Traefik Must See the Real Address

If a load balancer or a tunnel is in front of Traefik, Traefik sees the address of that system
for all clients. knockin then gives the same answer to all of them. Use the PROXY protocol
between the two systems, so that Traefik sees the address of the client.

In Kubernetes, a Service with `externalTrafficPolicy: Cluster`, the default, can replace the
address of the client with the address of a node. Set `externalTrafficPolicy: Local` on the
Service of Traefik. Only nodes with a Traefik pod then accept requests from outside the cluster.

If knockin refuses a client that is in a static range, set `KNOCKIN_LOG_LEVEL` to `debug`. The log
then shows the address that Traefik sent.
