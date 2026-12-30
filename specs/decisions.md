# Decisions

These decisions are binding. If a task conflicts with one, stop and ask. A decision that needs
more than a few sentences gets a [design document](README.md).

| #  | Decision                                                                                                       | Reason                                                                                              |
|----|----------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------|
| 1  | A new project, not a fork.                                                                                     | No active project has OIDC, owners and shared storage. Each one would need a new core.              |
| 2  | The name has no proxy in it.                                                                                   | The core answers one question over HTTP. The README names only proxies that the tests cover.        |
| 3  | Apache-2.0.                                                                                                    | Common in this field, with an explicit patent grant.                                                |
| 4  | SQLite in 0.1.0, Kubernetes objects in 0.2.0.                                                                  | Real use comes before the CRD schema.                                                               |
| 5  | `sub` owns an admission. The user name is for display only.                                                    | A user name can change. A change after the release needs a migration.                               |
| 6  | knockin refuses to admit private, loopback, link-local and carrier-grade NAT addresses. No setting permits them: `KNOCKIN_STATIC` is for private networks.             | Such an address usually means that the proxy hides the client. One sign-in would admit everyone.    |
| 7  | knockin reads `X-Forwarded-For` only from configured proxies.                                                  | Any other peer can write the header.                                                                |
| 8  | Use renews an admission, up to an optional maximum lifetime. `KNOCKIN_RENEW=false` turns renewal off; the default is `true`. | Regular users keep access without a new sign-in. An operator who wants a fixed period can have one. |
| 9  | The scopes and the groups claim are configurable. knockin reads the claim from the ID token, then from userinfo. | Some providers reject the `groups` scope. Authelia sends groups only through userinfo by default.  |
| 10 | The CRD starts at `v1alpha1`.                                                                                  | The schema can still change.                                                                        |
| 11 | The UI is English. All text is in one typed catalog, and dates use the locale.                                 | A second language then needs no change to the pages. An i18n library waits until that time.         |
| 12 | Dependency updates merge and ship without a person.                                                            | knockin is a security component. A fix must not wait for a review.                                  |
| 13 | Go, with server-rendered HTML and little JavaScript. The image has one static binary and no shell. | See [Why Go](#why-go). |

## Why Go

A private prototype of knockin was a SvelteKit application. A benchmark compared its `/check`
with a bare Node server and a minimal Go server, each on two cores of a laptop:

| `/check`                         | SvelteKit | Bare Node | Go     |
|----------------------------------|-----------|-----------|--------|
| p99 at 1,000 requests per second | 15.3 ms   | 1.3 ms    | 1.2 ms |
| Memory after load                | 467 MB    | 110 MB    | 13 MB  |
| Ready after                      | 966 ms    | 200 ms    | 49 ms  |

Bare Node is fast enough. Go wins because the image needs no runtime, no npm packages and no
operating system packages. Fewer parts need fewer security updates, and these ship without a
person.
