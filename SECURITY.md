# Security policy

## Supported versions

Security fixes go into the latest release. Please upgrade before reporting.

## Reporting a vulnerability

Please do not open a public issue. Report it privately through
[GitHub's private vulnerability reporting](https://github.com/burhon97/seniorkit/security/advisories/new).

Include what you found, how to reproduce it, and the impact you expect. You will get a reply within 7 days, and we will agree on a disclosure date once a fix is ready.

## Scope

SeniorKit runs on your machine and has no server or accounts. Relevant reports include, for example:

- a generated hook or config that can be bypassed or that runs untrusted code,
- a way for a malicious repository to make `seniorkit` execute code or write outside the project,
- secrets the secret scanner should catch but misses,
- tampered release archives (see [verifying a release](docs/releasing.md#verifying-a-release)).

## Known and accepted

- The docs site (https://burhon97.github.io/seniorkit/) can be shown inside another site's frame: GitHub Pages cannot send `X-Frame-Options` or a `frame-ancestors` policy, and browsers ignore `frame-ancestors` in a `<meta>` policy. The site has no accounts, forms, or actions, so there is nothing to trick a visitor into clicking.
- Without cosign, the install scripts check the download against the release's own `checksums.txt`. That catches a broken download, not a tampered release; install cosign, or run `seniorkit upgrade` later, to verify the signature too.
