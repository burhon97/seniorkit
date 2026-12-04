# Security policy

## Supported versions

Security fixes go into the latest release. Please upgrade before reporting.

## Reporting a vulnerability

Please do not open a public issue. Report it privately through
[GitHub's private vulnerability reporting](https://github.com/burhon97/senior-kit/security/advisories/new).

Include what you found, how to reproduce it, and the impact you expect. You will get a reply within 7 days, and we will agree on a disclosure date once a fix is ready.

## Scope

SeniorKit runs on your machine and has no server or accounts. Relevant reports include, for example:

- a generated hook or config that can be bypassed or that runs untrusted code,
- a way for a malicious repository to make `seniorkit` execute code or write outside the project,
- secrets the secret scanner should catch but misses,
- tampered release archives (see [verifying a release](docs/releasing.md#verifying-a-release)).
