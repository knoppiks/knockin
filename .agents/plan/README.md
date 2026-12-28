# Plan

knockin starts as a rewrite of a private prototype. The prototype is a reference, not a
source of commits: its history holds private host names and addresses. No part of it was
ever deployed, so there is no data to migrate.

The number of a slice is also the number of its
[issue](https://github.com/knoppiks/knockin/issues).

## Decisions

| #  | Decision                                                                                                       | Reason                                                                                              |
|----|----------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------|
| 1  | A new project, not a fork.                                                                                     | No active project has OIDC, owners and shared storage. Each one would need a new core.              |
| 2  | The name has no proxy in it.                                                                                   | The core answers one question over HTTP. The README names only proxies that the tests cover.        |
| 3  | Apache-2.0.                                                                                                    | Common in this field, with an explicit patent grant.                                                |
| 4  | SQLite in 0.1.0, Kubernetes objects in 0.2.0.                                                                  | Real use comes before the CRD schema.                                                               |
| 5  | `sub` owns an admission. The user name is for display only.                                                    | A user name can change. A change after the release needs a migration.                               |
| 6  | knockin refuses to admit private, loopback, link-local and carrier-grade NAT addresses by default.             | Such an address usually means that the proxy hides the client. One sign-in would admit everyone.    |
| 7  | knockin reads `X-Forwarded-For` only from configured proxies.                                                  | Any other peer can write the header.                                                                |
| 8  | Use renews an admission, up to an optional maximum lifetime. `KNOCKIN_RENEW=false` turns renewal off; the default is `true`. | Regular users keep access without a new sign-in. An operator who wants a fixed period can have one. |
| 9  | The scopes and the groups claim are configurable. knockin reads the claim from the ID token, then from userinfo. | Some providers reject the `groups` scope. Authelia sends groups only through userinfo by default.  |
| 10 | The CRD starts at `v1alpha1`.                                                                                  | The schema can still change.                                                                        |
| 11 | The UI is English. All text is in one typed catalog, and dates use the locale.                                 | A second language then needs no change to the pages. An i18n library waits until that time.         |
| 12 | Dependency updates merge and ship without a person.                                                            | knockin is a security component. A fix must not wait for a review.                                  |
| 13 | Go, with server-rendered HTML and little JavaScript. The image has one static binary and no shell. | See [Stack](#stack). |

## Stack

The prototype is a SvelteKit application. A benchmark compared its `/check` with a bare Node
server and a minimal Go server, each on two cores of a laptop:

| `/check`                         | SvelteKit | Bare Node | Go     |
|----------------------------------|-----------|-----------|--------|
| p99 at 1,000 requests per second | 15.3 ms   | 1.3 ms    | 1.2 ms |
| Memory after load                | 467 MB    | 110 MB    | 13 MB  |
| Ready after                      | 966 ms    | 200 ms    | 49 ms  |

Bare Node is fast enough. Go wins because the image needs no runtime, no npm packages and no
operating system packages. Fewer parts need fewer security updates, and these ship without a
person.

The prototype is the specification of the behavior, and its tests are a source of test cases.
Do not copy one defect: its metrics server kept the process alive after SIGTERM. knockin must
stop all its servers on SIGTERM.

## Slices

Each slice is one issue, one branch and one pull request with one commit. There are no
stacked pull requests. An implementer and a reviewer work on each slice until the review is
clean. The maintainer commits.

| # | Slice                                                                          | Release   |
|---|--------------------------------------------------------------------------------|-----------|
| 1 | `/check` with static ranges and trusted proxies, CI, Renovate, release pipeline | `0.0.x`   |
| 2 | SQLite store, optional renewal, maximum lifetime                                     |           |
| 3 | OIDC sign-in, refusal of shared addresses, text catalog                        |           |
| 4 | End-to-end tests. Automatic merges start here                                  |           |
| 5 | List and revoke, ntfy                                                          | **0.1.0** |
| 6 | Both address families                                                          |           |
| 7 | Metrics                                                                        |           |
| 8 | Kubernetes store, CRD, example manifests                                       | **0.2.0** |
| 9 | Caddy and nginx                                                                |           |

The `Store` interface is asynchronous from slice 2, so slice 8 adds a store and does not
change the callers.

## End-to-end tests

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
8. A revoked admission stops the TV. A member cannot revoke the admission of another member (slice 5).
9. One sign-in admits both address families. A second device in the same `/64` passes (slice 6).

Expiry and renewal, on and off, are unit tests with an injected clock. The end-to-end tests do not wait
for time to pass.

The suite runs in Chromium and WebKit, because many members sign in on an iPhone. A failed
test uploads its Playwright trace.

### Kubernetes: one k3s container (slice 8)

There is one Kubernetes distribution, k3s, as one container in the same Compose stack. A
second one, such as kind, tests the same API again and adds no coverage of knockin.

1. **Store:** the main suite runs again with two knockin containers and
   `KNOCKIN_STORE=kubernetes`. They use the k3s API with the token of the ServiceAccount
   from the example manifests, so the tests cover the CRD and the RBAC rules. More
   scenarios: a revocation on one replica stops the other, `/check` answers while the API
   server is down, and the watch recovers.
2. **Manifests:** the example manifests deploy the image into k3s. The test checks that the
   pods become ready and that a rollout completes.

### Other proxies (slice 9)

The main suite runs with Caddy and with nginx in place of Traefik. The README names a proxy
only while its run is a required check.

### Where the suite runs

- On each pull request, as a required check.
- In the release workflow, against the exact image digest that the release then tags.

## Updates and releases

### Merge

| Update                                      | Merge                                                       |
|---------------------------------------------|-------------------------------------------------------------|
| Fix for a known vulnerability               | Automatic when CI passes, with no waiting time              |
| Patch, minor, digest of the base image      | Automatic when CI passes. Module versions must be 3 days old |
| Indirect Go modules                         | Like direct ones                                            |
| Major                                       | The maintainer                                              |

Until slice 4 is on `main`, the maintainer merges all updates.

### Release

- A label on each pull request sets the release: `release/patch`, `release/minor` or
  `release/none`. Renovate sets the label on its own pull requests.
- Release Drafter calculates the version from the labels of all pull requests since the last
  release. It only calculates: its job cannot write. If a release fails, the next one includes
  its changes.
- The maintainer starts the first release by hand, because Release Drafter needs an earlier
  release to find pull requests.
- A security fix ships when it merges. Other dependency updates ship once a week.
- One workflow tests, builds, scans, signs, pushes to GHCR, tags and publishes. A tag that a
  workflow pushes with `GITHUB_TOKEN` does not start another workflow, so a split would stop
  without an error.
- Images are for `amd64` and `arm64`, with provenance and an SBOM.
- A nightly job scans the latest published image. It finds what Renovate does not see.
- GitHub sends an email about a failed scan or release to the person who started the run. If a
  bot merged the pull request, no person gets it. Slice 4 must solve this before automatic
  merges start, for example with a GitHub issue for each failure.

### Supply chain

A hijacked package with a false advisory could ship itself. These rules limit the risk:

- few runtime dependencies,
- npm only for the end-to-end tests, without install scripts,
- actions and images pinned by digest,
- permission to publish only in the release job, which never runs for a pull request.

## Labels

The labels, with their colors and descriptions, are a copy of the labels in
[fts-next](https://github.com/medizininformatik-initiative/fts-next/labels). They replace the
GitHub defaults.

- `kind/`: exactly one for each issue. `Bug`, `Enhancement`, `Epic`, `Feature`, `Question`,
  `Refactoring`.
- `aspect/`: one or more. `API`, `Configuration`, `Core`, `Dependencies`, `Documentation`,
  `Observability`, `Performance`, `Pipeline`, `Repository`, `Security`, `Tests`.
- `status/`: `Duplicate`, `Help wanted`, `Information Needed`, `Invalid`, `Wontfix`.
- `hint/`: `Good first issue`.

One scope is new: `release/patch`, `release/minor` and `release/none`, for pull requests only.
Renovate also sets `aspect/Dependencies` on its pull requests.

## Documentation

The README stays short: purpose, warning, quick start, links. Everything else is in `docs/`.
Each slice updates the pages that it affects.

A site on GitHub Pages can come later. There is no generator and no workflow for it now.
These rules keep `docs/` ready for one:

- Plain Markdown with one `#` title on each page. No HTML and no GitHub-only syntax such as
  `> [!NOTE]`.
- `docs/index.md` is the start page and links to all pages.
- File names are lowercase with hyphens, because they become URLs.
- Links between pages are relative and include `.md`. Links to files outside `docs/` are full
  URLs. Images are in `docs/images/`.
- `docs/` holds only public documentation. Plans stay in `.agents/plan/`.

## Before 0.1.0

- `SECURITY.md` with private vulnerability reports. Only the latest release gets fixes.
- The GHCR package is public.
- One real deployment with one replica runs the release candidate, with a provider that the
  suite does not cover.
