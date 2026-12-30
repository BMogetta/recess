# Security policy

## Reporting a vulnerability

Please do not open a public issue, pull request or discussion for a security
problem.

Report it privately through GitHub private vulnerability reporting:

1. Open the repository's **Security** tab.
2. Click **Report a vulnerability**.
3. Describe the issue: affected component (service name or `frontend`) and
   version, steps to reproduce, impact, and any proof of concept.

The report becomes a private draft security advisory that only the
maintainer and you can see. Further discussion, a fix and, when needed, a
CVE request happen inside that advisory.

## Supported versions

Recess is in alpha. Each deployable component (the Go services under
`services/` and `frontend`) is versioned and released on its own, with tags
like `<component>-v<version>`.

| Version | Supported |
|---|---|
| Latest alpha release of each component | Yes |
| Any older release | No |

Fixes land on `main` and ship in the next release of the affected
components. Older releases are not patched.

## What to expect

This is a single-maintainer project, so these are targets, not guarantees:

- Acknowledgement of the report within 7 days.
- A first assessment (accepted, needs more information, or declined, with
  the reason) within 14 days.
- For accepted reports, updates in the advisory until a fix is released, and
  credit in the published advisory unless you ask not to be named.

Please give a reasonable window to release a fix before disclosing details
publicly.

## Scope

In scope: the code in this repository (services, shared module, frontend,
workflows). Deployment configuration lives in a separate private repository;
reports about the running deployment are welcome through the same channel.

Out of scope: denial of service through volume alone, findings that need a
compromised maintainer account, and reports from automated scanners without
a demonstrated impact.
