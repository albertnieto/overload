<div align="center">

# `ol` — what's loading your Mac

**A fast, tiny terminal tool that shows what is eating your CPU, RAM and GPU,<br>finds what fills your disk, and safely trashes dev caches.**

[![CI](https://github.com/albertnieto/overload/actions/workflows/ci.yml/badge.svg)](https://github.com/albertnieto/overload/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/albertnieto/overload?sort=semver&color=89b4fa)](https://github.com/albertnieto/overload/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/albertnieto/overload.svg)](https://pkg.go.dev/github.com/albertnieto/overload)
[![Go Report Card](https://goreportcard.com/badge/github.com/albertnieto/overload)](https://goreportcard.com/report/github.com/albertnieto/overload)
[![License: MIT](https://img.shields.io/badge/license-MIT-a6e3a1.svg)](LICENSE)
![Platform: macOS](https://img.shields.io/badge/platform-macOS-cdd6f4?logo=apple&logoColor=white)
![Dependencies: none](https://img.shields.io/badge/dependencies-none-f9e2af)

<img src="docs/demo.gif" alt="ol live view cycling through metrics and styles" width="860">

</div>

## Why

Activity Monitor is a window, `top` is a wall of numbers, and neither tells you
that PID 38751 is *your training run in `atlas`*. `ol` does:

- **Names things the way you think of them.** `python3 train.py --out runs/exp7`
  becomes `train.py · atlas · runs/exp7`. Electron helpers, app bundles, shells
  and one-liners get readable labels, and Apple Virtualization VMs are traced
  to Docker, UTM, Lima, OrbStack, Parallels or VMware, with their CPU/RAM
  allotment and the busiest container.
- **Per-process GPU use without `sudo`.** Read from the IORegistry, ranked by
  how busy each process is right now and how much GPU time it has used in total.
- **Finds your disk hogs in a second.** `ol disk` caches its scan and, using
  FSEvents, re-reads only the folders that changed since last time.
- **Cleans safely.** `ol clean` and `ol trash` use an allowlist, never touch
  logs, `~/Library` or security software, and always go through the Trash.
- **Light and dependency-free.** One static binary, standard library only,
  under 3,000 lines of Go. It never opens a network connection.

## Install

```sh
go install github.com/albertnieto/overload/cmd/ol@latest
```

or from source:

```sh
git clone https://github.com/albertnieto/overload && cd overload
make install            # builds dist/ol and installs it to /usr/local/bin
```

Prebuilt universal binaries are attached to each
[release](https://github.com/albertnieto/overload/releases).

Requires macOS and, to build, Go 1.25+ and the Xcode Command Line Tools (FSEvents
is reached through cgo). GPU numbers target Apple Silicon.

## Usage

| Command | What it does |
| --- | --- |
| `ol` | live view, refreshed every second |
| `ol zen` · `ol panels` | other looks (`dense` is the default) |
| `ol cpu` · `ol ram` · `ol gpu` | rank by, or focus on, one metric |
| `ol -1` | print one frame and exit (works in pipes and scripts) |
| `ol -n 10` | rows per section |
| `ol disk [path]` | biggest folders and files, read-only and cached |
| `ol disk -r` | ignore the cache and rescan |
| `ol clean` | pick dev caches to move to the Trash |
| `ol trash <path>…` | move your own files to the Trash, with safety checks |

Words and flags combine in any order: `ol gpu panels -n 5`.
In the live view: <kbd>c</kbd> <kbd>r</kbd> <kbd>g</kbd> pick a metric,
<kbd>a</kbd> shows all, <kbd>s</kbd> cycles styles, <kbd>q</kbd> quits.
`NO_COLOR` is respected.

<div align="center">
<img src="docs/disk.gif" alt="ol disk and ol clean on a sample home folder" width="860">
</div>

## Safety

`ol clean` and `ol trash` move files, so they are deliberately conservative:

- `ol clean` may only touch a fixed list of rebuildable caches (pip, uv, npm,
  pnpm, Yarn, Bun, Homebrew, Go, Cargo, Gradle, Xcode DerivedData, Playwright,
  Hugging Face, …). See [`internal/trash`](internal/trash/trash.go).
- `ol trash` refuses anything outside `$HOME`, top-level home folders
  (`~/Documents` itself, any dotfolder), everything in `~/Library`, files you
  don't own, and any path containing a log, credential, VPN or endpoint-security
  name. Symlinks are resolved first, so a link can't smuggle a protected folder in.
- Nothing is deleted: files go to `~/.Trash`, and you confirm each step.
- Both refuse to run as root.

A false refusal is acceptable; a wrong move is not. Found a way around a check?
Please read [SECURITY.md](SECURITY.md).

## How it works

`ol` shells out to the tools every Mac has and parses their output, so it needs
no privileges and no kernel extensions:

| Reading | Source |
| --- | --- |
| processes, CPU, RAM | `ps` |
| GPU use per process, GPU memory | `ioreg` (IOAccelerator) |
| memory used, load | `vm_stat`, `sysctl` |
| VM and Docker labels | `lsof`, `docker stats` (only when a VM is running) |
| disk changes | FSEvents history, replayed since the last scan |

`ps`, `ioreg` and `vm_stat` run concurrently with timeouts, so a sample takes
about 100 ms and a stuck tool can't freeze the screen. Slow lookups for VMs run
in the background and the last known label stays on screen meanwhile.

The disk cache lives in `~/Library/Caches/overload` (mode `0700`).

Want screenshots or a bug report without showing your real processes? Run
`OL_DEMO=1 ol` for synthetic data.

## Development

```sh
make test      # go test ./...
make race      # with the race detector
make lint      # gofmt, go vet, golangci-lint
make demo      # re-record the GIFs (needs vhs)
```

The code is split into small packages under `internal/`: `sample` (what the
machine is doing), `label` (naming processes and VMs), `view` (pure rendering,
golden-tested), `disk`, `trash` and `term`. Contributions are welcome, see
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE)
