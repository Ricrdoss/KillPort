# Changelog

## Unreleased

## v1.1.0 - 2026-12-28

### Added

- Windows graphical installer (`killport_<version>_windows_amd64_setup.exe`)
  built with Inno Setup 6, with per-user or all-users installation, `PATH`
  management, optional shortcuts and clean uninstallation.
- macOS universal installer package (`killport_<version>_darwin_universal.pkg`)
  supporting both Apple Silicon and Intel Macs, installing to
  `/usr/local/bin/killport` with an included uninstaller script.
- Native Linux packages (`.deb`, `.rpm` and `.apk`) for `amd64` and `arm64`,
  installing `/usr/bin/killport` and documentation.
- Cross-platform quick install scripts (`install.ps1` for Windows and
  `install.sh` for macOS and Linux) with mandatory SHA-256 verification against
  `checksums.txt`.

## v1.0.0 - 2026-12-28

### Added

- Local TCP listener discovery on Linux, macOS and Windows. Each process and
  port pair keeps its IPv4 and IPv6 endpoints together.
- An interactive terminal view with live filtering, scrollable process details,
  Git context, automatic refresh, clipboard shortcuts and browser opening.
- A scriptable CLI with listener filters, sorting, JSON output, exit codes and
  shell completion.
- Process termination by port or PID with identity checks, explicit
  confirmation and separate approval for multiple owners. Windows supports
  forced termination only.
- Optional per-user YAML settings for display, refresh and termination timeouts.
