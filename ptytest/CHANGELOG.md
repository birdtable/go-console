# Changelog

## ptytest/v0.1.0

### Added

- `ptytest`, a new module (`github.com/birdtable/go-console/ptytest`): runs a program at a terminal, types at it, and gives the raw bytes it wrote and its exit code. It links six modules on Linux beside itself.
- It runs on Linux, macOS and Windows.
- On Linux and macOS, a process that left the program's process group or session may run on after the call has ended.
- On Windows before build 26100 (Windows 11 24H2), closing the terminal is bounded by design, and that was not tested there.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.
