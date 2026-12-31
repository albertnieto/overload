# Security policy

`ol` runs as you, makes no network connections, and needs no privileges. The
parts that deserve scrutiny are the ones that move files: `ol clean` and
`ol trash` (see [`internal/trash`](internal/trash/trash.go)).

## Reporting a vulnerability

Please report privately, not in a public issue, if you find:

- a path that `ol trash` or `ol clean` moves but shouldn't (a bypass of the
  allowlist, home-folder protection, symlink resolution or ownership check),
- a way to make `ol` run commands or write files it shouldn't, or
- anything that leaks data from the disk cache or the process list.

Use GitHub's [private vulnerability reporting](https://github.com/albertnieto/overload/security/advisories/new).
You can expect a first response within a few days. Fixes ship in a patch
release with credit to the reporter if you'd like it.

## Supported versions

Only the latest release is supported.
