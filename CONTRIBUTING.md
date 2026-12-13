# Contributing

Thank you for helping. Small, focused changes are the easiest to review.

## Run the checks

The checks run with [Task](https://taskfile.dev), pinned in the repository, so nothing is installed on your machine:

```sh
go tool -modfile=tools/task.mod task pre-commit
go tool -modfile=tools/task.mod task pre-push
```

`pre-commit` is quick: format, build, vet, a scan for secrets and the Taskfile check. `pre-push` is what a push runs: a check of what leaves (the hooks, the public text, private names and secrets) and `gofmt`. It runs no test, build or lint: a pull request runs those in CI, on Linux, macOS and Windows. The `release` task runs everything, the pseudo-terminal tests included. CI runs the slow ones, those among them, once a day on `main`.

Arm a clone once, and `pre-push` runs before every push:

```sh
go run github.com/birdtable/hatch/cmd/hatch@v0.19.3 hook arm
```

It installs the `hooks/` folder of `origin/main` into the git directory, with the [hatch](https://github.com/birdtable/hatch) that `origin/main` pins, and points `core.hooksPath` there, so no branch you check out changes what runs. A push never arms: once `origin/main` moves the hooks or the pin, the push is refused with the line that arms the clone again, and the `hooks` task does the same. A push that changes `hooks/`, `tools/hatch.mod` or `tools/hatch.sum` is refused unless `HATCH_ALLOW_HOOKS=1` is set: read that diff first. The private-names check reads the list whose path is in `GRAGAS_NAMES_FILE`.

A clone that points `core.hooksPath` at the tracked `hooks/` runs the hooks folder as the checked-out tree has it, so a branch can change what runs on your machine: arm it instead. A test keeps `hooks/` to `pre-push` and `pre-push-tier`, which stays until a change that deletes it, and holds `pre-push` to hatch's shim byte for byte: the shim runs the hatch that `tools/hatch.mod` pins, so what a push checks changes by moving the pin.

## Commits and pull requests

- One change to a commit, with a message that says what changed and why. Do not amend a commit after a review began; add a new one.
- A pull request says what it changes, and closes the issue it answers. Open an issue first for anything large.
- A change to behaviour comes with a test that fails without it. A change to an exported name comes with a line in `api/contract.txt`, and an entry in `api/breaks/` when it takes a promise back.
- Add a file to `.changes/unreleased` for anything a user of the library would notice: `go tool -modfile=tools/changie.mod changie new`.
- The code is written for Linux, macOS and Windows alike. A file limited to some systems says so in its name or its build line.
