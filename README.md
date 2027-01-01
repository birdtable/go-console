<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-console-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/mark/go-console-banner-light.svg">
    <img src="docs/mark/go-console-banner-light.svg" width="348" alt="go-console">
  </picture>
</p>

# go-console

Give your Go CLI one style: painted at a terminal, plain in a pipe, JSON for scripts.

[![Latest release](https://img.shields.io/github/v/release/birdtable/go-console)](https://github.com/birdtable/go-console/releases)
[![Go reference](https://pkg.go.dev/badge/github.com/birdtable/go-console.svg)](https://pkg.go.dev/github.com/birdtable/go-console)
[![License](https://img.shields.io/github/license/birdtable/go-console)](LICENSE)

## Features

- Write your output once: it's painted at a terminal, plain in a pipe and one document with `--json`.
- Commands that change things can run dry first, then offer you the line that applies them.
- Tables, charts, menus, forms, a pager and a live view, all in the same style.
- Every run ends with a one-line result and the exit code that goes with it.
- No built-in English: every message comes from you, so you can translate it.
- Test your screens: press keys at a fixed size and check what's drawn.

## Install

```sh
go get github.com/birdtable/go-console
```

You need Go 1.27.5 or later.

## Quick start

A command that prints a line and a table, then says how it ended:

```go
package main

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/birdtable/go-console/ui"
)

func main() {
	table, yours := setup() // your exit codes, flag names and sentences: see words.go
	newRoot := func(run *ui.Session) *cobra.Command {
		return &cobra.Command{Use: "app", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
			run.Info("two services")
			run.Log(run.Table(
				[]ui.TableColumn{{Title: "name", Priority: 2}, {Title: "state", Priority: 1}},
				[][]string{{"web", "running"}, {"worker", "stopped"}},
			))
			return run.End(table.End("done", "listed 2 services", ""))
		}}
	}
	os.Exit(ui.Main(context.Background(), newRoot, ui.Brand{Name: "app"}, yours))
}
```

Piped, it prints:

```text
  two services
name    state
web     running
worker  stopped

  done       listed 2 services
```

At a terminal, the same table is drawn and painted. To run it, add
[`words.go`](ui/testdata/quickstart/words.go) next to it.

## Packages

| Package | What it does |
|---|---|
| [`ui`](https://pkg.go.dev/github.com/birdtable/go-console/ui) | Everything your program prints and asks. Built on [Charm](https://charm.sh) and [cobra](https://github.com/spf13/cobra). |
| [`pty`](https://pkg.go.dev/github.com/birdtable/go-console/pty) | Opens the pseudo-terminal a password is read through, for a program that asks for one. Built on `x/xpty`. |
| [`measure`](https://pkg.go.dev/github.com/birdtable/go-console/measure) | Pads text to terminal columns and checks the contrast of two colours. |
| [`uitest`](https://pkg.go.dev/github.com/birdtable/go-console/uitest) | Drives a screen with keys in a test and reads back what's drawn. |
| [`ptytest`](ptytest) | Runs a program at a terminal and gives its raw output and exit code. A module of its own. Built on `x/xpty`. |
| [`uitest/golden`](https://pkg.go.dev/github.com/birdtable/go-console/uitest/golden) | Compares test output with saved files, byte for byte. |
| [`uitest/uisvg`](https://pkg.go.dev/github.com/birdtable/go-console/uitest/uisvg) | Draws a screen as an SVG, for the pictures in your docs. |

Under the hood: `bubbletea`, `bubbles`, `huh` and `lipgloss` draw the screens, `fang`, `cobra` and `pflag` run
your commands and flags, and `log` is your logger. `colorprofile`, `x/term`, `x/ansi` and `ultraviolet` handle
the terminal and text widths, `x/vt` powers `uitest`, `x/xpty` powers `pty` and `ptytest`, which `uitest` stands on, `go-humanize` formats counts, `x/sys` makes
system calls, `go-run` supplies exit codes and `go-shell` quotes and splits command lines. Our tests also use `go-testkit` and its `taskfile` package.

## Platforms

go-console is tested on Linux (amd64), macOS (arm64) and Windows (amd64). It's also built for
FreeBSD, but not tested there. On Windows, programs are tested through ConPTY; the look hasn't been
checked in a native console window yet.

`Session.HoldTerminal` turns input echo off and drops typed-ahead keys, tested on Linux and
macOS; on Windows and FreeBSD it builds, not tested. On any other system it only runs your function.

## Compared with

- [**Lip Gloss, Bubble Tea and Huh**](https://charm.sh): go-console is built on them. Use them directly to design your own look or a full-screen app.
- [**Fang**](https://github.com/charmbracelet/fang): styled help and errors for cobra. Pick it if that's all you need.
- [**PTerm**](https://github.com/pterm/pterm): lots of ready-made printers you can drop into any program, without cobra.
- [**go-pretty**](https://github.com/jedib0t/go-pretty): rich tables and progress bars, if those are what you're after.

If you only want exit codes and run records, [go-run](https://github.com/birdtable/go-run) has them
without any terminal libraries.

## Status

go-console is v0, so the API may still change between minor versions. Every change is listed in the
[CHANGELOG](CHANGELOG.md) and on the [releases page](https://github.com/birdtable/go-console/releases).

## Docs

- [API reference](https://pkg.go.dev/github.com/birdtable/go-console)
- [Using ui](docs/using.md): endings, sessions, streams and `--json`
- [Contributing](CONTRIBUTING.md)
- [Reporting a security problem](SECURITY.md): please don't open a public issue.

## License

[Apache-2.0](LICENSE). See also [NOTICE](NOTICE).
