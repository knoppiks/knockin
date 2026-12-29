# End-to-End Tests

- Start Date: 2026-12-27
- Status: Accepted
- Issues: #4, #5, #6, #8, #9

## Summary

A test suite signs in through a real proxy and a real OpenID Connect provider. It runs the
production image in Docker Compose and controls the browsers with Playwright.

## Motivation

Dependency updates merge and ship without a person. This is safe only if the tests show that
knockin still lets the right clients in and keeps the others out. Unit tests cannot show how
the proxy, the provider and knockin work together.

## Design

### Main suite: Docker Compose and Playwright

The suite runs against the built production image, not the development server. It starts
the example Compose file from the documentation with a test overlay, so the example is
tested too.

| Service           | Role                                                                             |
|-------------------|----------------------------------------------------------------------------------|
| Traefik           | Terminates TLS and asks knockin about each request                               |
| Authelia          | OIDC provider with file-based users and groups. Sends groups through userinfo    |
| whoami            | The protected service                                                            |
| knockin           | On the internal network only                                                     |
| Browser clients   | Playwright, one for each household                                               |
| TV                | `curl` in the network namespace of a browser client: the same address, no cookies |

Each household is a Docker network with a documentation range, for example
`203.0.113.0/24` and `2001:db8:a::/64`. knockin sees these addresses as public. The tests
thus need no switch that turns off the refusal of private addresses.

Scenarios:

1. The TV gets 403. A member signs in on the phone. The TV gets 200.
2. A second household still gets 403.
3. A refused page load goes to the sign-in and returns to the original URL.
4. A user outside the group cannot admit an address.
5. A client that sends its own `X-Forwarded-For` gets 403.
6. A client with a private address signs in, and knockin refuses to admit the address.
7. An admission survives a restart of knockin.
8. A revoked admission stops the TV. A member cannot revoke the admission of another member (#5).
9. One sign-in admits both address families. A second device in the same `/64` passes (#6).

Expiry and renewal, on and off, are unit tests with an injected clock. The end-to-end tests do
not wait for time to pass.

The suite runs in Chromium and WebKit, because many members sign in on an iPhone. A failed
test uploads its Playwright trace.

### Kubernetes: one k3s container (#8)

There is one Kubernetes distribution, k3s, as one container in the same Compose stack.

1. **Store:** the main suite runs again with two knockin containers and
   `KNOCKIN_STORE=kubernetes`. They use the k3s API with the token of the ServiceAccount
   from the example manifests, so the tests cover the CRD and the RBAC rules. More
   scenarios: a revocation on one replica stops the other, `/check` answers while the API
   server is down, and the watch recovers.
2. **Manifests:** the example manifests deploy the image into k3s. The test checks that the
   pods become ready and that a rollout completes.

### Other proxies (#9)

The main suite runs with Caddy and with nginx in place of Traefik. The README names a proxy
only while its run is a required check.

### Where the suite runs

- On each pull request, as a required check.
- In the release workflow, against the exact image digest that the release then tags.

## Alternatives

- **The development server instead of the image:** faster, but it does not test what ships.
- **A switch that permits private addresses in tests:** not necessary, because the test networks
  use documentation ranges. Such a switch could also reach a real setup.
- **A second Kubernetes distribution, such as kind:** it tests the same API again and adds no
  coverage of knockin.
