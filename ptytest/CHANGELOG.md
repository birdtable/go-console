# Changelog

## ptytest/v0.1.0

### Added

- `ptytest`, a new module (`github.com/birdtable/go-console/ptytest`): runs a program at a terminal, types at it, and gives the raw bytes it wrote and its exit code. It links six modules on Linux beside itself.
- It runs on Linux, macOS and Windows.
- On Linux and macOS, a process that left the program's process group or session may run on after the call has ended.
