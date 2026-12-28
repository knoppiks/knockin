# AGENTS.md

Rules for work in this repository. The [plan](.agents/plan/README.md) holds the binding
decisions. If a task conflicts with it, stop and ask.

## Commands

| Command                       | Use                                                    |
|-------------------------------|--------------------------------------------------------|
| `make test`                   | Tests with the race detector                           |
| `make bench`                  | Benchmark of `/check`                                  |
| `make lint mod-check`         | `go vet`, golangci-lint and a tidy `go.mod`            |
| `make vulncheck secret-scan`  | Known vulnerabilities and secrets                      |
| `make pipeline-lint`          | Workflows and shell scripts                            |
| `make image smoke-test`       | Build the image and test it                            |
| `make image-scan`             | Vulnerabilities in the image                           |

The linters and scanners run in Docker. CI runs the same targets.

## Layout

- `cmd/knockin`: the server. It only connects the packages.
- `internal/check`: the decision about a request.
- `internal/ranges`, `internal/config`, `internal/server`: address ranges, settings, HTTP.
- `.github/release-drafter*.yml`: the rules for whether to release, and which version.
- `docs/`: public documentation. The plan has the rules for it.

## Invariants

- The client address is the **last** `X-Forwarded-For` entry, and only from a trusted proxy.
  The client can write all other entries.
- Fail closed: every case except a positive decision gives an answer other than 2xx.
- `/check` runs for each request to each protected service. Keep it free of allocations.
- This repository is public. Do not add host names, addresses or links from private
  infrastructure. Use the documentation ranges, for example `192.0.2.0/24` and `2001:db8::/32`.
- Pin actions by commit and images by digest. Renovate must be able to update each pin.
- `go.mod` names the Go version for the workflows and for the image.
- Only jobs of the release workflow have write permissions. They never run for a pull request.

## Pull Requests

Each pull request needs exactly one label: `release/patch`, `release/minor` or `release/none`.
A merge with `release/patch` or `release/minor` publishes a release.
