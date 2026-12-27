# pty

The pseudo-terminal a password is read through, for a program that asks for one.

    go get github.com/birdtable/go-console

- **Built on:** [`x/xpty`](https://github.com/charmbracelet/x/tree/main/xpty).
- **Adds:** `Open`, the two ends of a pty as files, to hand to `ui.PasswordPty`. `ui` links no pty module, so a program that asks no password carries none.
- **The program configures:** nothing.

The API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-console/pty). The [root README](../README.md) says what the module is for, and v0 means the API may change between minor versions.
