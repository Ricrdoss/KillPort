# KillPort

Find the process using a TCP port, see its project and Git branch, and
stop it from your terminal. Available on **Linux, macOS and Windows**.

When your dev server reports `EADDRINUSE`, run `killport list --port 3000`
with the port from the error. Run `killport` for the interactive view.

![KillPort showing a selected development server, its command, working directory and listening addresses](docs/terminal.svg)

[Installation](#installation) · [Quick start](#quick-start) ·
[Keyboard shortcuts](#keyboard-shortcuts) · [CLI examples](#cli-examples) ·
[Configuration](#configuration)

## Features

- Group IPv4 and IPv6 endpoints by owner and port. Separate processes sharing
  the same port stay on separate rows.
- Inspect the command, executable, working directory, resident memory, uptime
  and Git branch or detached commit when available.
- Filter a live view, open a localhost URL or copy a PID to the clipboard.
- Get sorted JSON for scripts and review targets before stopping a process.

## Installation

### Quick install (recommended)

#### Native installers (GitHub Releases)

Download the installer for your system from the
[Releases](https://github.com/Ricrdoss/KillPort/releases/latest) page:

- **Windows (`.exe` setup)** — Run
  `killport_<version>_windows_amd64_setup.exe`. Installs `killport.exe` for
  your user account (or all users), adds it to `PATH`, optionally creates
  shortcuts and registers a standard Windows uninstaller.
- **macOS (`.pkg` universal installer)** — Open
  `killport_<version>_darwin_universal.pkg` (works on both Apple Silicon and
  Intel Macs). Installs `killport` to `/usr/local/bin/killport` and includes
  an uninstaller at `/usr/local/share/killport/uninstall.sh`. Because the
  package is unsigned, use right-click → **Open** (or **Privacy & Security →
  Open Anyway**) on first launch.
- **Linux (`.deb`, `.rpm`, `.apk`)** — Download the matching `amd64` or
  `arm64` package and install it with your package manager (or double-click it
  in your desktop software manager):

```sh
# Debian / Ubuntu / Linux Mint
sudo apt install ./killport_<version>_linux_amd64.deb

# Fedora / RHEL / Rocky / openSUSE
sudo dnf install ./killport_<version>_linux_amd64.rpm

# Alpine Linux
sudo apk add --allow-untrusted ./killport_<version>_linux_amd64.apk
```

#### One-line install scripts

- **Windows (PowerShell)** — Downloads the latest Windows release archive,
  verifies its SHA-256 checksum against `checksums.txt`, installs
  `killport.exe` to `%LOCALAPPDATA%\Programs\KillPort` and adds it to your user
  `PATH`:

```powershell
irm https://raw.githubusercontent.com/Ricrdoss/KillPort/main/install.ps1 | iex
```

- **macOS and Linux** — Downloads the matching release archive, verifies its
  SHA-256 checksum against `checksums.txt` and installs `killport` to
  `~/.local/bin` (override with `KILLPORT_INSTALL_DIR` or `KILLPORT_VERSION`):

```sh
curl -fsSL https://raw.githubusercontent.com/Ricrdoss/KillPort/main/install.sh | sh
```

Review [install.ps1](install.ps1) or [install.sh](install.sh) before running if
you prefer to inspect remote scripts first.

### With Go

Install the latest published source with Go 1.26 or later.

```sh
go install github.com/Ricrdoss/KillPort/cmd/killport@latest
```

### From a source checkout

Go 1.26 is the minimum version. Go 1.27.5 is recommended and may be
downloaded automatically according to [go.mod](go.mod). Run this
command from the repository root.

```sh
go install ./cmd/killport
```

Add the directory printed by `go env GOBIN` to your `PATH`. If it is empty,
use the `bin` directory under the first path in `go env GOPATH`. Run
`killport version` to verify the installation.

On Windows, the default install directory is `%USERPROFILE%\go\bin`.
Once it is on your user `Path`, open a new Command Prompt in any directory.

```bat
where killport
killport
```

Run `go install ./cmd/killport` again from the checkout to update the installed
executable after changing the source.

### From a release archive

When a release is published, download the matching archive and `checksums.txt`
from the repository's **Releases** page. Compare the archive's SHA-256 digest
with its entry in that file before extracting it.

- **Linux** — Choose `linux_amd64` or `linux_arm64` (`.tar.gz`). Verify with
  `sha256sum`, extract with `tar -xzf` and put `killport` in a directory on
  your `PATH`, such as `~/.local/bin`.
- **macOS** — Choose `darwin_arm64` for Apple silicon or `darwin_amd64` for
  Intel (`.tar.gz`). Verify with `shasum -a 256`, extract with `tar -xzf`
  and put `killport` in a directory on your `PATH`.
- **Windows** — Choose `windows_amd64` (`.zip`). Verify with PowerShell's
  `Get-FileHash -Algorithm SHA256`, extract `killport.exe` and add its folder
  to your user `Path`. Open a new terminal.

Run `killport version` to check the installation. The
[Homebrew and Scoop templates](packaging/README.md) are for maintainers.
Neither package is published.

## Quick start

```sh
killport
```

The selected process appears beside the table in wide terminals and below
it in smaller windows. Press `/` to edit the search prompt at the bottom.
Type a port, process name or project, then press `Enter` to keep
the filter. Press `Enter` again to inspect the selected owner. Check its
command and working directory before requesting a stop. Press `Esc` to return
to the list or `q` to quit.

### Demo

The preview above uses sample processes. To try it locally, start a
development server in another terminal. Find its port in KillPort and
press `c` to copy its localhost URL. Stop the server in its own terminal
and watch the row disappear on refresh.

## Keyboard shortcuts

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Select a row or scroll a panel |
| `PgUp`, `PgDn`, `Home`, `End` | Move by page or jump to either end |
| `/` | Filter as you type |
| `Enter` | Finish editing a filter or toggle process details |
| `Esc` | Cancel a prompt, close a panel or clear the filter |
| `r` | Refresh immediately, including Git information |
| `o`, `c` | Open or copy `http://localhost:<port>` |
| `C` | Copy the selected PID |
| `x`, `X` | Request a graceful stop or force termination |
| `y`, `n` | Confirm or cancel a stop |
| `?` | Toggle help |
| `q`, `Ctrl+C` | Quit |

The filter searches ports, PIDs, names, commands, working directories, Git
roots and branches without regard to case. While typing, `x` and `X` enter
text. Both stop actions require confirmation and affect only the selected
PID, even on a shared port.

## CLI examples

### Find a listener

```sh
killport list
killport list --port 3000
killport list --pid 1234
killport list --process node --sort memory
killport list --no-enrich
killport list --json
```

Combine exact `--port` and `--pid` filters with a case-insensitive name
substring (`--process`). Specify each filter and `--sort` at most once.

Use `--no-enrich` to omit optional process details.
A name filter still requires a process lookup. Without a name filter,
`--no-enrich` skips those lookups, so the raw list can include system
processes that are identifiable only from their metadata.

`--sort` accepts `port` (default), `pid`, `process`, `memory`, `uptime` or
`project`. Memory and uptime sort highest first. Other keys sort ascending.
Port and PID break ties. With `--no-enrich`, missing sort fields compare
as equal, so a memory, uptime or project sort falls back to port and PID.

### Stop a process

**Stopping a process affects every port it owns. Forced termination can
discard unsaved work.** Run only the example that matches your intended
target and mode. Replace the sample port or PID first.

```sh
killport kill 3000
killport kill 3000 --force
killport kill --pid 1234
killport kill 3000 --all
killport kill 3000 --json
```

- A port selects its owner. On a shared port, use `--all` to select every
  identified owner or `kill --pid PID` to select just one. Display filters
  do not limit the owners considered by `kill PORT`.
- `--pid` addresses a process directly, even if it has no TCP listener.
  It cannot be combined with a port or `--all`.
- Review the prompt and answer `y` or `yes` followed by Enter. Any other
  answer cancels. Use `--yes` to approve the selected targets and mode
  without a prompt. This is required when stdin or stderr is redirected.
  Neither `--yes` nor `--json` authorizes multiple owners by itself.
- KillPort checks all selected owners before the first stop. Each must have
  a verifiable PID, start time, name and executable. Unknown owners,
  protected processes and incomplete listener scans block a port stop.
- Before each stop KillPort rechecks the confirmed identity and any selected
  endpoints. A group stop is sequential. A process can exit or change after
  confirmation, so earlier stops may succeed while a later one fails.
  KillPort waits for exit and never escalates a graceful stop to a forced stop.

On Windows, use the application's own shutdown mechanism for a graceful exit.
KillPort reports an unsupported graceful stop before asking for confirmation
on Windows. Only explicit forced termination is supported there.

### JSON output

JSON goes to stdout. Prompts and diagnostics go to stderr. Check the exit
code even when stdout contains valid JSON. Argument parsing or a failed
scan can leave stdout empty.

`list --json` writes a sorted array, or `[]` when nothing matches. Each item
contains `port`, `protocol` (`tcp`), `pid`, `endpoints` (objects with `address`
and `family`, either `ipv4` or `ipv6`) and `process`. PID zero means the owner
could not be resolved.

`process` includes `pid`, `name`, `is_accessible` and `git.is_repository`.
Optional fields include `command`, `args`, `executable`, `cwd`, `memory_bytes`,
`started_at` (RFC 3339), `uptime` (nanoseconds), `system`, `warnings` and Git
`root`, `branch` and `detached`. A detached branch value is a short commit ID.

`kill --json` returns the requested `mode` (`graceful` or `force`), the parsed
`port` or `pid`, a `results` array and an optional overall `error`. Each attempt
has a `pid`, a boolean `success` and an optional `error`. If the operation
stops before any attempt, `results` is empty.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success, including an empty list |
| 1 | General error, invalid configuration or unconfirmed operation |
| 2 | Invalid arguments or multiple owners without explicit selection |
| 3 | Target process or listener not found |
| 4 | Permission denied |
| 5 | Unsupported operation |
| 6 | Partial discovery or mixed results across multiple targets |
| 7 | Unsafe or changed target, or failure to terminate |

Missing metadata can produce a warning on an individual row without causing
a nonzero exit code.

### Help, version and shell completion

Use `killport help` to see all commands or `killport help kill` for one command.
`killport version` prints version, commit, build date and Go version.
`killport completion bash` writes a completion script to stdout. Replace `bash`
with `zsh`, `fish` or `powershell` for other shells.

## Supported platforms

- **Linux** reads `/proc/net/tcp` and `/proc/net/tcp6` and maps sockets to
  owners via `/proc/<pid>/fd`. Stopping requires `pidfd_open`,
  `pidfd_send_signal` and a matching PID in `/proc/self/fdinfo`. An older
  kernel or a container policy can prevent stops.
- **macOS** requires `/usr/sbin/lsof` for discovery. A PID can still be reused
  between the last identity check and the signal.
- **Windows 10 and 11** use `GetExtendedTcpTable`. Graceful stops return an
  unsupported-operation error. Force uses `TerminateProcess` on a verified
  handle and refuses critical and session-zero processes.

Linux and macOS use `SIGTERM` for graceful stops and `SIGKILL` for force.
Permissions can limit which owners and details are visible on every platform.
Git detection reads `HEAD` directly and never runs Git. Some repositories
are intentionally skipped, including those reached through symbolic links,
Windows network drives or reparse points. Set `git_detection: false` to
skip repository lookups on slow or untrusted mounts.

Browser and clipboard shortcuts require desktop access. Linux uses `xdg-open`
and `wl-copy`, `xclip` or `xsel`. macOS uses `open` and `pbcopy`. Windows uses
native APIs. A TCP listener may not serve HTTP or accept localhost connections.

## Configuration

Run `killport config path` for the exact location of the optional file.
KillPort uses Go's per-user configuration directory.

- Linux — `$XDG_CONFIG_HOME/killport/config.yaml` or
  `~/.config/killport/config.yaml`
- macOS — `~/Library/Application Support/killport/config.yaml`
- Windows — `%AppData%\killport\config.yaml`

Create the parent directory and file only if you want to override defaults.
Omitted keys keep the values shown below.

```yaml
refresh_interval: 2s
termination_timeout: 3s
show_ipv6: true
show_system_processes: false
git_detection: true
memory_display: true
default_sort: port
confirm_force_kill: true
theme: auto
```

Use one YAML mapping up to 64 KiB. KillPort rejects unknown or duplicate keys
and null values. If the file is invalid, `killport config path` still works.

- Set `refresh_interval` from `250ms` to `1h` and `termination_timeout` from
  `100ms` to `1m`.
- Use any `--sort` key for `default_sort`. The theme can be `auto` or `plain`.
  Set `NO_COLOR` or choose `plain` to disable color.
- `confirm_force_kill` must stay `true`. Only the CLI's explicit `--yes` can
  skip a prompt.

## Development setup

From the repository root with Go 1.26 or later, run the application directly
or build an executable in `bin/`.

```sh
go mod download
go run ./cmd/killport
go build -o bin/ ./cmd/killport
```

## Testing

```sh
go test ./...
go test -race ./...
```

The race detector requires a supported platform, cgo and a compatible C
compiler. See the [contributor guide](CONTRIBUTING.md) for lint and build
checks.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) and the
[code of conduct](CODE_OF_CONDUCT.md) before opening a pull request.
See the [changelog](CHANGELOG.md) for unreleased changes.

## Security

KillPort works locally without telemetry or automatic privilege elevation.
Commands, paths and Git metadata can reveal secrets. Redact terminal output,
JSON and screenshots before sharing. Follow the [security policy](SECURITY.md)
to report a vulnerability privately.

## License

[MIT](LICENSE) © 2026 KillPort contributors.
