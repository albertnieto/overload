# Contributing

Thanks for helping! `ol` is meant to stay small, fast and dependency-free, so
the bar for new features is "does this belong in a tool you run to see what's
loading your Mac?"

## Setup

You need macOS, Go 1.25+ and the Xcode Command Line Tools.

```sh
git clone https://github.com/albertnieto/overload && cd overload
make test       # unit tests
make race       # tests with the race detector
make lint       # gofmt, go vet, golangci-lint
OL_DEMO=1 go run ./cmd/ol   # try it with synthetic data
```

## Guidelines

- **Standard library only.** A new dependency needs a very good reason.
- **Keep packages small and pure where possible.** `view` does no I/O and is
  covered by golden files (`go test ./internal/view -update` rewrites them;
  review the diff). `label` and `trash` are table-tested.
- **Add a test with every fix.** Parsers have fuzz targets; run one with
  `go test ./internal/label -fuzz FuzzCommand`.
- **Be conservative around files.** Anything in `internal/trash` must fail safe.
  Add a refusal test for every rule you add.
- **No global mutable state** in new code. Pass state in.
- Match the surrounding style; `make lint` must pass.

## Pull requests

Keep them focused, describe what changed and why, and mention how you tested it
(including on which macOS version and chip). If the screen changes, attach a
before/after. `make demo` re-records the README GIFs if yours needs it.

## Reporting bugs

Open an issue with `ol version`, your macOS version and chip, and, if the bug is
about labels, the command line that was labeled wrongly (with anything private
removed). Security problems: see [SECURITY.md](SECURITY.md).
