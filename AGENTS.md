# AGENTS.md

Rules for work in this repository. The [specs](specs/README.md) hold the binding decisions. If a
task conflicts with them, stop and ask.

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
- `internal/admission`: the admissions in memory, their expiry and renewal.
- `internal/sqlite`: the file that keeps the admissions.
- `internal/signin`: the pages, and the rules for addresses and for the return to a service.
- `internal/provider`: the client of the OpenID Connect provider.
- `internal/ntfy`: the notifications.
- `internal/client`: the client address that the proxy reports.
- `internal/ranges`, `internal/config`, `internal/server`: address ranges, settings, HTTP.
- `.github/release-drafter*.yml`: the rules for whether to release, and which version.
- `docs/`: documentation for operators.
- `specs/`: decisions and design documents. Never put them in `docs/`.
- `.agents/`: local plans. Git ignores them.

## Invariants

- The client address is the **last** `X-Forwarded-For` entry, and only from a trusted proxy.
  The client can write all other entries.
- Fail closed: every case except a positive decision gives an answer other than 2xx.
- `/check` runs for each request to each protected service. Keep it free of allocations.
- This repository is public. Do not add host names, addresses or links from private
  infrastructure. Use the documentation ranges, for example `192.0.2.0/24` and `2001:db8::/32`.
- Pin actions by commit and images by digest. Renovate must be able to update each pin.
- `go.mod` names the Go version for the workflows and for the image.
- After SIGTERM, all servers of knockin must stop.
- Only jobs of the release workflow have write permissions. They never run for a pull request.

## Pull Requests

One issue is one branch and one pull request with one commit. A small change that does not affect
operators needs no issue. Do not stack pull requests. The maintainer commits.

Each pull request needs exactly one release label. Without it, the required check `release label`
fails. Set the label when you create the pull request: `gh pr create --label release/none`.

| Label           | Use                                                   | Merge                     |
|-----------------|-------------------------------------------------------|---------------------------|
| `release/none`  | Nothing changes for operators: tests, specs, pipeline | Publishes nothing         |
| `release/patch` | A fix or a small change                               | Publishes a patch release |
| `release/minor` | A new feature                                         | Publishes a minor release |

If you suggest a pull request, also name its release label.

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
Each pull request updates the pages that it affects.

A site on GitHub Pages can come later. There is no generator and no workflow for it now.
These rules keep `docs/` ready for one:

- Plain Markdown with one `#` title on each page. No HTML and no GitHub-only syntax such as
  `> [!NOTE]`.
- `docs/index.md` is the start page and links to all pages.
- File names are lowercase with hyphens, because they become URLs.
- Links between pages are relative and include `.md`. Links to files outside `docs/` are full
  URLs. Images are in `docs/images/`.
- Mark a feature that no release has yet, and name its version.
