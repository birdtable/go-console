# Changelog

## ptytest/v0.2.1

### Fixed

- On Windows, a `Read` that starts after `Close` gives an error and uses no handle. Before, it read at a handle number that Windows may have given to something else.
- On Windows, what is typed after the program has exited, or after `Close`, no longer goes to a handle number that Windows may have given to something else. After `Close`, a `Write` gives an error and uses no handle.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## ptytest/v0.2.0

### Changed

- **The default is a session of its own.** On Linux and macOS a command that asks for no session and no process group now runs as the leader of its own session, with no controlling terminal, so `/dev/tty` doesn't open, also where the caller has a terminal. Before, it ran in a group of its own in the caller's session. To keep that, set `Setpgid` in the command's `SysProcAttr`. On Windows nothing changes.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## ptytest/v0.1.0

### Added

- `ptytest`, a new module (`github.com/birdtable/go-console/ptytest`): runs a program at a terminal, types at it, and gives the raw bytes it wrote and its exit code. It links six modules on Linux beside itself.
- It runs on Linux, macOS and Windows.
- On Linux and macOS, a process that left the program's process group or session may run on after the call has ended.
- On Windows before build 26100 (Windows 11 24H2), closing the terminal is bounded by design, and that was not tested there.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.
