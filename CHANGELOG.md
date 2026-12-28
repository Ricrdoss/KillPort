# Changelog

## Unreleased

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
