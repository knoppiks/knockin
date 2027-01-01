# Specs

This directory holds the decisions about knockin and the reasons for them. It is for
contributors. The documentation for operators is in [`docs/`](../docs/index.md).

- [Decisions](decisions.md): a table of small decisions.
- [End-to-end tests](2026-12-27-end-to-end-tests-design.md)
- [Updates and releases](2026-12-27-updates-and-releases-design.md)
- [Admissions](2026-12-30-admissions-design.md)
- [Sign-in](2026-12-30-sign-in-design.md)
- [Manage admissions](2026-12-31-manage-admissions-design.md)

## Design Documents

Write a design document before you implement a feature with real design decisions, for example
the sign-in. The GitHub issue is enough for a bug fix or a small enhancement.

Name the file `YYYY-MM-DD-<topic>-design.md`, with the start date. The header names the status
and the issues. These sections follow:

| Section      | Content                                             |
|--------------|-----------------------------------------------------|
| Summary      | The design in one paragraph                         |
| Motivation   | The problem, and what the design must achieve       |
| Design       | The rules that the code must follow, not the steps  |
| Alternatives | What else was possible, and why it was not chosen   |

The status is `Proposed` during the review and `Accepted` before the merge. Do not rewrite an
accepted design when a decision changes. Write a new one, set the old one to `Superseded`, and
link each to the other. You can always correct errors.

Do not commit implementation plans. They are out of date when the code exists.

This format is a short form of the one in [Blaze](https://github.com/samply/blaze/tree/main/specs).
