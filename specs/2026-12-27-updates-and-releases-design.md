# Updates and Releases

- Start Date: 2026-12-27
- Status: Accepted
- Issues: #1, #4

## Summary

Renovate proposes dependency updates, and most of them merge without a person. The label of a
pull request decides whether its merge publishes a release. One workflow does the whole release.

## Motivation

knockin protects other services, so a security fix must reach operators without a wait for a
review. A release must need no manual build steps. The automation must not become a way to ship a
hijacked dependency.

## Design

### Merge

| Update                                      | Merge                                                       |
|---------------------------------------------|-------------------------------------------------------------|
| Fix for a known vulnerability               | Automatic when CI passes, with no waiting time              |
| Patch, minor, digest of the base image      | Automatic when CI passes. Module versions must be 3 days old |
| Indirect Go modules                         | Like direct ones                                            |
| Major                                       | The maintainer                                              |

Until #4 is on `main`, the maintainer merges all updates.

### Release

- A label on each pull request sets the release: `release/patch`, `release/minor` or
  `release/none`. Renovate sets the label on its own pull requests.
- Release Drafter calculates the version from the labels of all pull requests since the last
  release. It only calculates: its job cannot write. If a release fails, the next one includes
  its changes.
- The maintainer starts the first release by hand, because Release Drafter needs an earlier
  release to find pull requests.
- A security fix ships when it merges. Other dependency updates ship once a week.
- One workflow tests, builds, scans, signs, pushes to GHCR, tags and publishes.
- Images are for `amd64` and `arm64`, with provenance and an SBOM.
- A nightly job scans the latest published image. It finds what Renovate does not see.
- GitHub sends an email about a failed scan or release to the person who started the run. If a
  bot merged the pull request, no person gets it. Issue #4 must solve this before automatic
  merges start, for example with a GitHub issue for each failure.

### Supply chain

A hijacked package with a false advisory could ship itself. These rules limit the risk:

- few runtime dependencies,
- npm only for the end-to-end tests, without install scripts,
- actions and images pinned by digest,
- permission to publish only in the release job, which never runs for a pull request.

## Alternatives

- **Separate workflows for the tag and the image:** a tag that a workflow pushes with
  `GITHUB_TOKEN` does not start another workflow. The release would stop without an error.
- **Our own program for the version:** the first implementation had one, with more than 600 lines.
  Release Drafter does the same and also finds the changes of a failed release.
- **Notifications through ntfy:** they need a secret and a script. The emails from GitHub are
  enough while a person merges.
