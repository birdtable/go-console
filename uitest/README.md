# uitest

Drives a screen with keys in a test, at a fixed size, and reads the last frame back.

    go get github.com/birdtable/go-console

- **Built on:** bubbletea, huh, [`ptytest`](../ptytest), vt and cobra.
- **Adds:** the screen and wait helpers, so a key that does the wrong thing fails a test, and `SVG`, a screen's text and colours drawn as an SVG terminal window, for a README's pictures (the theme's light halves are in `uitest/uisvg`), and `EveryCommand`, which names each runnable command of a cobra tree that has no `--json` (`Exempt` lets one off, with a reason).
- **The program configures:** the size, the keys, `mute` and the exempted commands.

The API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-console/uitest). The [root README](../README.md) says what the module is for, and v0 means the API may change between minor versions.
