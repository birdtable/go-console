# Changelog

What each release of go-console changed.

## v0.31.0 (2027-01-01)

### Changed
- `uitest` starts and ends the program at its terminal through `ptytest`, a module of its own (`github.com/birdtable/go-console/ptytest` v0.2.1). No name of `uitest` changes. What behaves differently:
  - On Linux and macOS the program runs in a session of its own with no controlling terminal, so `/dev/tty` doesn't open. `Setpgid` in the command's `SysProcAttr` keeps the caller's session.
  - A size under 1 or over the system's largest is an error, and so is a context that has already ended.
  - A command with no `WaitDelay` gets 5 s.
  - The end of the context ends the program's whole group.

Names added, removed or moved since v0.30.0: none.

One dependency is new: `github.com/birdtable/go-console/ptytest` v0.2.1. No other moves.

Size: the non-test Go lines are 11714, at the ceiling of 11714, where v0.30.0 had 11073: 641 more (5.8 percent). `ptytest`, which is a module of its own, has 1053 of them; go-console's own module has 412 fewer.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.30.0 (2026-12-30)

### Added
- `Session.PickOutcome` is `Session.Pick` that also says how the menu ended: `PickNotAsked`, `PickBackedOut`, `PickFailed` or `PickAnswered`, of the new type `PickOutcome`. `Pick` answers and prints as before.

### Fixed
- `uitest.SVG` reads a true colour in the colon form with a colour space, such as `38:2::r:g:b`, whole: before, its last number was taken for a style of its own.

Names added, removed or moved since v0.29.1: added in `ui`: `Session.PickOutcome`, `PickOutcome`, `PickNotAsked`, `PickBackedOut`, `PickFailed`, `PickAnswered`. None removed or moved.

No dependency moves: go.mod is as it was at v0.29.1.

Size: the non-test Go lines are 11073, at the ceiling of 11073, where v0.29.1 had 11029: 44 more (0.4 percent), for the menu's outcomes and the colon form.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.29.1 (2026-12-30)

### Fixed
- `Session.Table` draws a column title that wraps whole, with the rule under its last line: before, its last words were lost. A table with such a title is drawn differently from before; one whose titles fit on a line each is drawn as before.
- `uitest.SVG` reads past the arguments of SGR 58, the underline's colour, and no longer takes them for styles of their own, such as reverse video.

Names added, removed or moved since v0.29.0: none.

No dependency moves: go.mod is as it was at v0.29.0.

Size: the non-test Go lines are 11029, at the ceiling of 11029, where v0.29.0 had 11008: 21 more (0.2 percent), for the titles that wrap.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.29.0 (2026-12-30)

### Changed
- `uitest.SVG` draws reverse video (SGR 7, ended by 27), and a block element or braille character that stands alone in its cell as a shape: rectangles and dots, not a font's glyph, with no underline under it. A picture drawn before may change, in `uitest/uisvg` too: draw your golden files again on purpose.

Names added, removed or moved since v0.28.0: none.

No dependency moves: go.mod is as it was at v0.28.0.

Size: the non-test Go lines are 11008, at the ceiling of 11008, where v0.28.0 had 10892: 116 more (1.1 percent), for reverse video and the shapes.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.28.0 (2026-12-30)

### Added
- ui: `EndKinds.Symbols` names a mark for a kind of ending, by the kind's name. In accessible mode, under `--accessible` or the Terminal's `Accessible`, the ending is drawn as the mark, a space and its closing word. `--plain` alone draws none, and a program that names no symbol sees no change. A session is refused when a name is no kind of its table, or a symbol is empty or one `ui.Name` would change.

Names added, removed or moved since v0.27.0, by package: ui adds the field `EndKinds.Symbols`. None is removed or moved.

No dependency moves: go.mod is as it was at v0.27.0.

Size: the non-test Go lines are 10892, at the ceiling of 10892, where v0.27.0 had 10860: 32 more (0.3 percent), for the symbols.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.27.0 (2026-12-27)

### Breaking
- On Linux, macOS and the BSDs, a program that asks for a password as a plain line, `Session.Secret` included, must now give its Session `ui.PasswordPty(pty.Open)`, from the new package `go-console/pty`: without it the question is not asked and ends with `ui.ErrNoPasswordPty`. The line to add is `ui.New(ui.PasswordPty(pty.Open), ...)`, or `ui.Main(ctx, newRoot, brand, ui.WithSession(ui.PasswordPty(pty.Open)))`; ask your password once with `--accessible` at a terminal, since a form shows the error only there.
- ui: a password whose pty cannot be had (the opener fails or gives no pty, or there is no descriptor left) now ends with `ui.ErrNoPasswordPty` and the reason, where it was read from the terminal itself before. A machine with no pty to give, a small container say, now gets an error at a terminal; a piped password still works there.

### Added
- pty: a new package, whose `Open` opens the pty a password is read through. ui.PasswordPty takes it, and ui.ErrNoPasswordPty is the error without it. ui links no pty module.

### Fixed
- ui: at a Windows console, a line typed at a plain password field after Ctrl+C or the end of the context is dropped, in a form that writes to the session: no validator sees it and no variable holds it. The field, and Secret, return once Enter is pressed and answer huh.ErrUserAborted.
- ui: a panic at a plain password field or Secret, of the field's validator or of the error stream Secret puts its prompt on, leaves the terminal's mode as it was, where it could be left with no echo.
- ui: on Linux, macOS and the BSDs, a key that comes before a password's read has set the pty's mode, or between a refused password and the next read, is not shown.

Names added, removed or moved since v0.26.2, by package: ui adds `PasswordPty` and `ErrNoPasswordPty`; `pty` is new, with `Open`. None is removed or moved.

No dependency moves: go.mod is as it was at v0.26.2.

Size: the non-test Go lines are 10860, at the ceiling of 10860, where v0.26.2 had 10734: 126 more (1.2 percent), for the pty package and the path that asks for one.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.26.2 (2026-12-24)

### Fixed
- ui: SIGINT or SIGTERM under Execute, and the end of a caller's context under ui.WithoutSignals, now end a plain password field and Secret too on Linux, macOS and the BSDs, and every other plain question on Windows, all of which v0.26.1 left as they were. Each is answered as backed out of (huh.ErrUserAborted). On Windows a password field and Secret are still not ended: they wait for their answer, or the end of the input. On Windows, and at a password where no pty can be made elsewhere, the read cannot be ended: the next line typed is dropped, and may be shown as it is typed, and until then a further plain question is backed out of. A form with an output of its own, in a session with none, keeps it, and there that line is not dropped. On Linux, macOS and the BSDs, where a pty can be made, an end of input with no line typed answers a password field and Secret the same way. Typed text with no line end, ended by a second Ctrl-D, is dropped and answers huh.ErrUserAborted at a plain question. A panic in a plain question now prints the stack of where it happened.

Names added, removed or moved since v0.26.1: none.

No dependency moves: go.mod is as it was at v0.26.1.

Size: the non-test Go lines are 10734, at the ceiling of 10734, where v0.26.1 had 10357: 377 more (3.6 percent), for the end of the plain questions v0.26.1 left as they were.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.26.1 (2026-12-24)

### Fixed
- ui: a plain confirm, select, multi-select or text at a terminal (--accessible, --plain, TERM=dumb) is ended by SIGINT or SIGTERM under Execute, and answers as backed out of (huh.ErrUserAborted). Linux, macOS and the BSDs; a password, and Windows, are as before. Under ui.WithoutSignals the end of the caller's context ends those too.
- ui: an end of input (Ctrl-D) with no line typed at a plain confirm, select, multi-select or text at a terminal answers huh.ErrUserAborted, and no longer takes the default. Input from a pipe or a file is as before.

Names added, removed or moved since v0.26.0: none.

No dependency moves: go.mod is as it was at v0.26.0.

Size: the non-test Go lines are 10357, at the ceiling of 10357, where v0.26.0 had 10213: 144 more (1.4 percent), for the end of a plain question on a signal or an end of input.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.26.0 (2026-12-24)

### Added
- ui.WithoutSignals: an Option that leaves os.Interrupt and SIGTERM to the caller. Execute, and the prompts and views it runs, do not listen for them; the end of the caller's context ends the prompt or view that is up, and puts the terminal back. A plain question (--accessible, --plain, TERM=dumb) is not ended by it.

### Changed
- ui: HereDialect takes the names of shells from go-shell v0.5.0 (shell.ProgramDialect), so rbash is a shell, a name is read by what follows its last separator, and the error for a shell with no dialect quotes the name.

### Fixed
- ui: a prompt that SIGTERM ends answers as backed out of (huh.ErrUserAborted), not as answered with the value it held, and Follow.Run returns ErrInterrupted, not nil.

Names added since v0.25.4: `ui.WithoutSignals`. None removed or moved.

Dependency: github.com/birdtable/go-shell goes from v0.2.1 to v0.5.0.

Size: the non-test Go lines are 10213, at the ceiling of 10213, where v0.25.4 had 10160: 53 more (0.5 percent), for ui.WithoutSignals and the end of a prompt on SIGTERM.

v0.26.0 has no release page: its tree still held these entries as unreleased files. Use v0.26.1.

## v0.25.4 (2026-12-22)

### Security
- The repository's own pre-push hook is hatch v0.24.1's, byte for byte. It reads every commit of a push and the text of commit and tag messages, and a branch runs another hatch only as a newer release the public checksum database vouches for, unless the person pushing allows it. Nothing in the library changes by this.

### Changed
- uitest: on Linux, macOS and the BSDs, what a program at a pseudo-terminal left running in its process group is ended when Wait returns, not only at Close. On every system but Windows, Close after Wait signals nothing, and Close no longer waits for the group to empty.

### Fixed
- uitest: a pseudo-terminal's process group is signalled only when its id is above 1, so a wrong id can never reach every process of the user.
- ui: a question no longer takes a terminal of another devpts instance (a container's, for example) with the same number for its own.
- ui: at a stopped terminal that can't be opened by name, as after su, the watch for a gone terminal no longer waits for the terminal's output to run again, so the reading of a password ends at Enter. What the question then writes to that terminal still waits.

Names added, removed or moved since v0.25.3: none.

No dependency moves: go.mod is as it was at v0.25.3.

Size: the non-test Go lines are 10160, at the ceiling of 10160, where v0.25.3 had 10000: 160 more (1.6 percent), for the end of a pseudo-terminal's process group and the checks of the input's terminal.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.25.3 (2026-12-16)

### Fixed
- A reply to a terminal query that comes after the settle ended with no answer is no longer read into a password asked as a plain line (--accessible) or into a Session.Secret code. When the settle ended with no answer, and only then, the terminal is read through a filter that drops a whole device attributes or mode reply wherever it sits among the typed bytes, and the line is read from the other end of a pty; a terminal that answered is read as before. A person who pastes a whole reply-shaped sequence into a password loses it; a prefix, a lone escape, `[` and `?` are kept. This is on Unix systems; other systems read as before.
- A question asked at a terminal that has gone, with no hang-up signal sent to the program (nohup, an input that is not its controlling terminal), now ends with an error that names the gone terminal and no longer holds a processor core. A gone terminal is told by what the system says (a hang-up, a failed read, a write it refuses), never by how fast reads come back, and this holds at /dev/tty opened for reading only, at a descriptor select cannot hold, and in a program with no controlling terminal.
- A password asked at such a terminal, at a form or at Session.Secret, ends with the same error, where it waited on for ever. This holds at a terminal that went before the question is asked, on Linux as on macOS, and in a program with no descriptor left.
- A terminal that is there is no longer told gone when another terminal goes: an input redirected from a terminal other than the controlling one, or held at a high descriptor, is read as before while the controlling terminal closes. The terminal's echo and the input descriptor are put back when a read is ended, and a stopped terminal does not hold a question's end.

Names added, removed or moved since v0.25.2: none.

No dependency moves: go.mod is as it was at v0.25.2.

Size: the non-test Go lines are 10000, at the ceiling of 10000, where v0.25.2 had 9575: 425 more (4.4 percent), for the layer that reads a terminal after a settle that got no answer and the watch that ends a question at a terminal that went.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.25.2 (2026-12-16)

### Fixed
- The wait that keeps a terminal's reply out of a password question or a Session.Secret now ends at the answer to its own query, and no longer at an answer that is still on its way from an earlier one. Before, a reply to someone else's device attributes query that came after ui's own was written ended the wait, and the answer to ui's own was read into the password or the code. The query now carries a private mode only ui asks, so its answer is told from the others, and the wait ends at the device attributes answer behind it. A terminal that ignores the mode is waited on for a short grace after a device attributes answer, and a further answer inside the grace restarts it. A terminal that prints the mode query's trailing p (Terminal.app, GNU screen) is asked for device attributes alone, and the wait ends as it does at a terminal that ignores the mode.
- That wait's grace and its bound run on the process's own clock, not on the session's, so a Session whose Clock is fixed no longer holds a question open for the bound or for ever.

Names added, removed or moved since v0.25.1: none.

No dependency moves: go.mod is as it was at v0.25.1.

Size: the non-test Go lines are 9575, at the ceiling of 9575, where v0.25.1 had 9456: 119 more, for the answer's mark and the settle's own clock.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.25.1 (2026-12-16)

### Fixed
- A password asked as a plain line (--accessible) no longer reads a terminal's reply to an earlier query as typed: before such a question opens, ui asks the terminal for its primary device attributes and drops the input up to the answer, so a reply still in flight is gone first. This drops what was typed ahead of the question too, and a terminal that never answers holds the question for 3 seconds, and is then gone on from, where a reply can still land. Nothing typed is ever stripped by its shape.
- Session.Secret at a terminal no longer reads a terminal's reply to an earlier query as part of the code, as a password question no longer does, and the wait for that reply no longer panics on a read the system interrupts. The terminal's echo is off before the query is written, so an answer that comes at once is not shown. Like the password question, Secret drops what was typed ahead of it, and a terminal that never answers holds it for 3 seconds.
- A plain question no longer reads the tail of a long terminal reply as typed: the answer to a device attributes query, about 40 bytes from a terminal that lists many features, is dropped whole, where a reply over 32 bytes was kept as text.

Names added, removed or moved since v0.25.0: none.

No dependency moves: go.mod is as it was at v0.25.0.

Size: the non-test Go lines are 9456, at the ceiling of 9456, where v0.25.0 had 9237: 219 more, for the reader that settles a terminal's replies before a question.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.25.0 (2026-12-13)

v0.25.0 moves the `shell` package to go-shell and takes `hooks/` to hatch's fixed shim. Quote and Split output bytes do not change, and no stored format changes.

### Breaking
- **shell:** the `shell` package moved to github.com/birdtable/go-shell (v0.2.1) and is removed here, with no alias and no forwarding package, so a program imports `github.com/birdtable/go-shell/shell` for Quote, Split, Dialect and the rest. The code is go-shell's, byte-identical: Quote and Split output bytes do not change. `ui.HereDialect` answers go-shell's `shell.Dialect`, so its type path changes.

### Changed
- tools/hatch.mod pins hatch v0.19.3, and hooks/pre-push is hatch's shim, byte for byte, so a push runs the hatch the pin names.

### Removed
- hooks/pre-push-tier is gone: hooks/ holds hatch's pre-push shim alone, and a push runs the hatch that tools/hatch.mod pins.
- **tools:** `internal/bestfit` and `tools/bestfit`, the best-fit table's source and generator, moved with the shell package to go-shell.

### Security
- Go 1.27.5, for GO-2026-7038.

Names removed since v0.24.2: package `shell` (moved to github.com/birdtable/go-shell/shell, no alias) and `tools/bestfit`; `ui.HereDialect` now answers go-shell's `shell.Dialect`. Listed in api/breaks/v0.24.2.txt and api/breaks/v0.24.2.contract.txt.

New dependency: github.com/birdtable/go-shell v0.2.1.

Size: the non-test Go lines are 9237, at the ceiling of 9237, where v0.24.2 had 9943: 706 fewer, with the shell package.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.24.2 (2026-12-10)

v0.24.2 fixes one thing in a question asked as plain lines. No exported name is added, removed or moved since v0.24.1, no dependency moves, and no output or stored format changes beyond the fix.

### Fixed
- **ui:** a terminal's reply to a query `ui` sent, such as `ESC [ ? 2027 ; 0 $ y`, is no longer typed into the answer of a question asked as plain lines (`--accessible`, `--plain`), whether the reply arrives before the question opens or after, inside `Session.HoldTerminal` or not. The reply is read by its shape and dropped whole, however the reads split it, with no wait. In v0.24.1 a form asked in a held run took the reply into its answer: a name of 3 typed bytes read 14. A password Input asked this way still reads from the terminal's own descriptor with the echo off, as before, and a form a program gave its own input with `WithInput` is read from the session's input, as `Ask` says: "on the session's streams".

Names added, removed or moved since v0.24.1: none.

Size: the non-test Go lines are 9943, at the ceiling of 9943, where v0.24.1 had 9837: 106 more, for the reader that drops the replies.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.24.1 (2026-12-10)

v0.24.1 fixes one thing in a menu at a terminal. No exported name is added, removed or moved since v0.24.0, no dependency moves, and no output or stored format changes beyond the fix.

### Fixed
- **ui:** a `Pick` of more choices than fit the screen says how many are out of view, above and below, at a terminal that does not draw UTF-8 as well. In v0.24.0 the line was missing there, where no locale is set and the field's border is drawn as `|`: a list of 28 showed 20 and nothing said the other 8 were there. A terminal that draws UTF-8 was not affected.

Names added, removed or moved since v0.24.0: none.

Size: the non-test Go lines are 9837, at the ceiling of 9837, as in v0.24.0.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.24.0 (2026-12-10)

v0.24.0 adds one method and two `Messages` fields to `ui`, and fixes three things in a menu at a terminal. No exported name is removed or moved since v0.23.0, no dependency moves, and no output or stored format changes beyond the two fixes.

### Added
- **ui:** `Session.HoldTerminal(run func() error) error` turns input echo off and drops typed-ahead input around a run the program does itself, calls `run`, drops typed-ahead input again, and gives back the mode it found, on every return and on a panic. It returns `run`'s error unchanged. Off a terminal, inside another hold, and on a system with no adapter it only calls `run`. A question asked inside it (`Pick`, `Ask`, `Confirm` and the form methods) gets the terminal as found for as long as it is asked, so a typed answer still shows. Echo and flush are tested on Linux and macOS; on Windows and FreeBSD they build, not tested. `Main` holds the terminal this way around the command a menu picked.

### Fixed
- **ui:** an answered `Pick` leaves its question on the screen once, not twice.
- **ui:** keys typed while the command a menu picked runs are no longer echoed into its output.
- **ui:** a `Pick` of more choices than fit the screen says how many are out of view, above and below, on the line under the list, in the words of `Messages.PickMoreAbove` and `Messages.PickMoreBelow`. Before, a list of 28 showed 21 and nothing said the other 7 were there. Every choice is reached with the arrow keys and by the filter, and a list that fits has no such line. `Execute` refuses a session whose `Messages` leave either field empty, as it does for any other.

Names added, removed or moved since v0.23.0, by package: ui adds `Session.HoldTerminal`, `Messages.PickMoreAbove` and `Messages.PickMoreBelow`.

Size: the non-test Go lines are 9837, at the ceiling of 9837, where v0.23.0 had 9416: 421 more, 4.5%, for the hold and its system adapters, the title fix, and the count of choices out of view.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.23.0 (2026-12-09)

v0.23.0 adds one opt-in field and one type to `ui`, and nothing a program on v0.22.1 draws changes: a `Brand` with no `Gradient` draws its banner as before. No dependency moves.

### Added
- **ui:** `Brand.Gradient`, a `*Gradient` of two colour stops for a dark ground and two for a light one (`ui.Gradient{Dark, Light [2]string}`, "#rrggbb"), paints the banner's wordmark in a blend from its first column to its last, one colour to each column. On a terminal of 24 bits it is the blend; on 256 colours each column is its nearest colour; on 16 colours, with colour off (`NO_COLOR` among the ways), or off a terminal, the wordmark is drawn as before, in the action colour or plain. The depth is `Terminal.ColourBits`, which `Detect` fills: a `Terminal` written by hand without it gets the action colour. The mark and the tagline keep their roles.

Names added, removed or moved since v0.22.1, by package: ui adds `Gradient` and `Brand.Gradient`.

Size: the non-test Go lines are 9416, at the ceiling of 9416, where v0.22.1 had 9362: 54 more, 44 in the banner's colours and drawing, 9 for `Gradient` and its field, and 1 for the colour depth on the stream.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.22.1 (2026-12-09)

v0.22.1 is a patch, and nothing a program that uses go-console sees changes: no exported name is added, removed or moved since v0.22.0, no dependency moves, no output or stored format changes. It changes how go-console is tested.

### Changed
- **CI:** for people working on go-console, a pull request's run is short: tests on Linux, macOS and Windows with the race detector on Linux alone, one Linux checks job, one lint job for all three systems, and a `verdict` job that is the one check main requires. A pull request that changes only the changelog runs no test job, and a rename of a code file into `.changes/` counts as code. A tag push runs nothing. The slow runs (the other architectures, shuffled raced runs, fuzzing, the pseudo-terminal stress loops, govulncheck) are a daily run on main. The release tier runs no test: it asks for a run of the tests at the tagged tree with its tests on three systems, checks and lint green, the builds for every system, the changelog (red on an unbatched tree), the notices and the API gate.

Names added, removed or moved since v0.22.0, by package: none.

Size: the non-test Go lines are 9362, at the ceiling of 9362, no change from v0.22.0.

Where the checks ran: Linux, macOS and Windows in CI on the last pull request, and the release tier at the tag; the run ids are in Tag check: The proved runs.

## v0.22.0 (2026-12-07)

No exported name, dependency or output changes: a program on v0.21.0 builds and prints as it did.

### Changed
- **README:** the Platforms section names the architectures CI tests: Linux (amd64), macOS (arm64) and Windows (amd64). The README's rewrite for people deciding whether to use go-console is in the v0.21.0 tag already, whose section does not name it.
- **Lint:** the repository pins gragas v0.1.0-rc.2 and takes its lint preset, which holds lines changed from here on. A CI job runs the lint for Linux, macOS and Windows, then `gragas check`. Its findings changed no library code.
- **Size:** the non-test Go lines are 9362, at the ceiling of 9362, as in v0.21.0. CI's size step printed 9362 at aaf60f607ede4b786aad93f9bb39ffec4b4ae79c, whose tree is that of main at f721cec2fada9b9e71dcb9ea4adaa0b9573ed3d5.

## v0.21.0 (2026-12-07)

No exported name is removed or moved, so a program on v0.20.0 builds as it did. The help text `ui` prints changes, so a golden file of it needs updating.

### Added
- **uitest:** `uitest.EveryCommand(t, root)` fails a test for each runnable command of a cobra tree that has no `--json` flag, its own or inherited, and names it. `uitest.Exempt(name, reason)` lets one command off, and `go test -v` prints the reason.

### Changed
- **Size:** the non-test Go lines are 9362, at the ceiling of 9362, where v0.20.0 had 9301: 61 more, 46 from `uitest.EveryCommand`, 11 from help and 4 from the Windows job calls. CI's size step printed 9362 at f1b5694331da8933cf20a759f3b3fb6bbec2657f, whose tree is that of main at f9bc7c05993599bad9aefbd1dacecfe82a665daa.

### Fixed
- **ui:** help no longer lists the built-in `help` command, and a command with no group, `completion` among them, is listed under the program's own "commands" group when it has one, so that heading is printed once. A program that passed `WithoutBuiltins` only to work around this no longer needs to.
- **ui:** help has one blank line on each side of the usage and examples blocks, piped and at a terminal, where piped help had two. At a terminal each block loses the painted row above and below its text.
- **uitest:** on Windows, `StartPty` and `Close` no longer hand a job call the address of a variable on the stack, which could fail `StartPty` with "set the program's job to end it on close: The parameter is incorrect."

## v0.20.0 (2026-12-02)

No exported name is removed or moved, and nothing breaks: every change is an addition, so a program on v0.19.0 builds and runs as it did.

### Added
- **ui:** the apply flow, for a command that writes. `Flags.Apply` names an apply flag (an empty name gives none, as for the other flags). `ui.Writes(cmd)` marks a command, and the commands below it, as one that writes; only those get the flag, and the flag turns the dry run off. A dry run of such a command that ends done with no line to type of its own ends on `Session.ApplyLine()`: the command as typed plus the apply flag, quoted by `shell.Quote` for the shell the program was started from, or the step in words when no line can be written. At a terminal, `Main` then offers to run that line on a fresh tree (`NoApplyOffer` turns the offer off); `--yes` never answers it. The line is the one place `ui` prints typed values back, so it is narrow: it is built only for a program that names the flag and a command that is marked, it is written to a terminal only (never under `--json`, never to a pipe, and never kept in the run's ending or result), a flag marked with `ui.Secret(cmd, name)` is a placeholder in it, and an argument is always echoed, so a secret belongs in a marked flag. `Messages` has three new fields, `ApplyHelp`, `ApplyOffer` and `ApplyInWords`, which `Execute` asks for only of a session whose `Flags.Apply` is set: a program that names no apply flag and marks no command sees no new flag, line, offer or required word. Experimental.
- **uitest:** `uitest.SVG` draws a screen as an SVG terminal window.
- **uitest/uisvg:** a new package, `SVGTheme` and `SVGLight`, which give `SVG` a `ui` theme's light halves.
- **uitest/golden:** `golden.FileIn` compares a file in a folder other than `testdata`.

### Changed
- **uitest:** `StartPty` starts the program in a process group of its own (on Windows, a job object). `Close` ends that group, waits up to 5 s for it to be gone, and does nothing on a second call.
- **go.mod:** the `go` line is 1.27.4, where v0.19.0 had `go 1.27.1` and `toolchain go1.27.4`. No requirement moves, none is added or removed.
- **Size:** the non-test Go lines are 9301, at the ceiling of 9301, where v0.19.0 had 8480 under a ceiling of 8480: 821 more, from the apply flow, `uitest.SVG`, `uitest/uisvg` and the process group of `StartPty`. CI's size step printed 9301 on main at 48ef98d9232dadecc7b2c864b935ae8068760482.
- For contributors: a push runs the leak check and gofmt alone, from a hook that `hatch hook arm` installs from main; tests, lint and the API gates run in CI on the pull request. `hooks/` holds the pre-push hook and the script it runs, `pre-push-tier`.

### Security
- Go 1.27.4, for GO-2026-6604 on Windows, GO-2026-6859 (net/http) and GO-2026-6809 (crypto/x509).

## v0.19.0 (2026-12-01)

### Breaking
- **shell:** the list of dialects has a fifth member, `MSYS`, named `msys`. `Dialects()` returns five dialects where it returned four, with `MSYS` last, after `Windows`. `Dialect.String` names the value 5 `msys` where it printed `Dialect(5)`. `ParseDialect("msys")` returns `MSYS` where it refused it, and its refusal now lists five names: `want posix, powershell, cmd, windows or msys`. `Quote(MSYS, ...)` writes a line where it returned `ErrDialect`. `Split` does not read `MSYS` and returns `ErrDialect` for it. A caller that switches over the dialects adds a case for `MSYS`, or lets its default case handle it: a table keyed by dialect, a menu of dialects or a test that counts four needs the fifth row. No exported name is removed or moved.
- **ui:** on Windows, `HereDialect` answers `shell.MSYS` where it answered `shell.POSIX`: when the program was started from Git Bash, MSYS2 or another POSIX shell (`bash.exe`, `sh.exe`, `zsh.exe`, `dash.exe`, `ash.exe`, the ksh family and any `busybox*.exe`). Off Windows it answers `shell.POSIX` as before. A caller that passes the answer to `shell.Quote` changes nothing and gets the safer line. A caller that compares the answer with `shell.POSIX` on Windows compares it with `shell.MSYS` as well, and one that passes it to `shell.Split` gets `ErrDialect` there now. The documented promise of `TestHereDialectNamesTheShellOnWindows` changes with it: it read "HereDialect names the shell the program was started from on Windows: cmd, PowerShell, or POSIX under bash." and now says MSYS under bash.

### Added
- **shell:** `MSYS`, a dialect for a person who pastes a command into Git Bash or MSYS2 on Windows. Those shells hand a native Windows program a different argument from the one on the line: after the shell has read the line, the runtime turns any word that looks like a POSIX path into a Windows path, and quoting does not stop it. `icacls <path> /setowner ...` pasted into Git Bash gave icacls a path under the MSYS root in place of `/setowner`. A `POSIX` line promises what the shell reads, not what the program gets there; an `MSYS` line promises what the program gets. It is the `POSIX` line, word for word, behind `MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*'`, which turn the rewriting off for that one command in Git for Windows and in MSYS2; Cygwin and busybox, also covered for safety, read them as two variables the program ignores. Where `Quote` cannot promise that, it refuses: everything `POSIX` refuses, and, with `ErrBestFit`, a character Windows would turn into a double quote, a backslash, a space or a tab, as `Cmd` and `PowerShell` refuse it. An empty argument list is the empty line. The promise is for a line the shell reads, pasted or from a script, not for one passed to `bash -c`, which goes through another round of reading first. A caller needs no new code: it passes `ui.HereDialect`'s answer to `Quote` and, on an error, says the step in words. Experimental.

### Changed
- **go.mod:** one requirement moves since v0.18.1: github.com/charmbracelet/ultraviolet v0.0.0-20261008173134-6b8d4baf91b4 goes from indirect to direct, as `ui` now imports it for the type of an input sequence bubbletea passes on unread; its version does not move. No other requirement moves, none is added or removed, and the `go` line stays 1.27.1.
- hooks/ holds pre-push alone, and a test on CI is red on any other file there: a clone that points core.hooksPath at it runs the hooks a checked-out branch carries.

### Fixed
- **ui:** a terminal's answer to the synchronised-output query no longer types into a menu on Windows.
- ui: on Windows outside Windows Terminal, a menu or a question no longer takes the console's own answer as typed text, which left a menu matching nothing and Enter picking nothing. A terminal there whose TERM contains ghostty, wezterm, alacritty, kitty or rio is still asked, and can still show this fault. A fault in the library that reads the Windows console remains until a release of it carries the fix: two pieces of input that arrive close together on Windows, such as a fast paste, can still be cut or mixed. There, a caller of RunLive that passes its own tea.WithFilter also sees an added SSH_TTY= in tea.EnvMsg.

## v0.18.1 (2026-11-26)

### Changed
- Tests: the banner test draws neutral sample names and marks.

## v0.18.0 (2026-11-25)

First public release.

Tested on Linux (amd64), macOS (arm64) and Windows (amd64).

- [`ui`](https://github.com/birdtable/go-console/blob/main/ui/README.md): everything a program prints: lines with a role, the banner, tables, charts, menus, forms, a pager, a live view, a wait, a secret read without echo, and the closing words.
- [`shell`](https://github.com/birdtable/go-console/blob/main/shell/README.md): quotes an argument list as one line a person can paste into POSIX, PowerShell or cmd, and reads it back as the same list.
- [`measure`](https://github.com/birdtable/go-console/blob/main/measure/README.md): pure text and colour measures with no I/O.
- [`uitest`](https://github.com/birdtable/go-console/blob/main/uitest/README.md): drives a screen with keys in a test, at a fixed size, and reads the last frame back.
- [`uitest/golden`](https://github.com/birdtable/go-console/blob/main/uitest/golden/README.md): compares a test's bytes with a file under `testdata`, exactly, and a folder of files with a folder.

### Added
- **measure:** a new leaf package of pure text and colour measures: `Column`, `RelativeLuminance` and `ContrastRatio`. It takes only the standard library and `charmbracelet/x/ansi`, does no I/O and has no `init`, so a layer that must stay pure can measure text without taking `ui`. The three moved here from `ui`, and `ui.Column`, `ui.RelativeLuminance` and `ui.ContrastRatio` keep their names and call `measure`, so no caller changes. Experimental.
- **shell:** `Split(d, line)` and `ErrNotQuoted`, the inverse of `Quote` for POSIX, PowerShell and Windows. It reads exactly what `Quote` writes and expands nothing: an unclosed quote, an operator, a `$`, a glob or any other form `Quote` never writes returns `ErrNotQuoted`, naming the byte offset. `Split(d, Quote(d, a))` gives back `a`, held by a fuzz test. Cmd is not read (`ErrDialect`). Experimental.
- **shell:** `Invisible(r)` and `Shown(s)`. `Invisible` is the rune test `Quote` uses to refuse hidden characters, and `Shown` is false exactly when `Quote` would refuse a text for them. A caller that names a value in prose no longer needs its own table. Experimental.
- **ui:** `MainFunc(name, run, b, opts...)`, the whole of `main` for a program that is one function with no command tree. `run` gets the arguments unparsed, the context `Main` gives (Ctrl+C and SIGTERM handled as in `Main`), and returns the exit code. Experimental.
### Changed
- **ui:** `ui.Name` and a followed line hide a rune exactly when `shell.Quote` would refuse it. A name holding an unassigned rune, a space other than U+0020, or a rune that draws as blank is now quoted as its number, where before it printed as it stood. The emoji joiner and selectors stay the one exception.
- The README is rewritten, with an install line, a quick start and a stability note.
