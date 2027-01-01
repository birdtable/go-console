# ptytest

Runs a program at a terminal, types at it, and gives the raw bytes it wrote and its exit code. It is for tests of
programs that behave differently at a terminal than at a pipe. It holds no terminal emulator: to read the screen a
program draws, use [`uitest`](../uitest).

- **Built on:** [`x/xpty`](https://github.com/charmbracelet/x/tree/main/xpty), which opens the Unix pty or the ConPTY; `golang.org/x/sys` for the system calls beside it.
- **Adds:** the steps typed, the output limit, the end of everything in the program's group, and a return in bounded time.
- **The program configures:** the size, the steps, the output limit and, by the context, the deadline.

`github.com/birdtable/go-console/ptytest` is a module of its own, so that a program that takes it links six modules
on Linux beside it, listed in [`modules.txt`](modules.txt):

    go get github.com/birdtable/go-console/ptytest

```go
func TestTheMenuTakesAChoice(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	res, err := ptytest.Run(ctx, exec.CommandContext(ctx, "./menu"), ptytest.Options{
		Cols: 80, Rows: 24, MaxOutput: 1 << 20,
		Steps: []ptytest.Step{{Await: "choose:", Send: "2\r"}},
	})
	if err != nil {
		t.Fatalf("%v, after %q", err, res.Output)
	}
	if res.ExitCode != 0 || !bytes.Contains(res.Output, []byte("you chose 2")) {
		t.Errorf("exit %d, output %q", res.ExitCode, res.Output)
	}
}
```

## What ends a run

An exit code other than 0 is a result, not an error. The errors are told apart with `errors.Is`, and after a start the
output read so far comes with them:

| Error | What happened |
|---|---|
| `ErrStart` | no program was started: it could not be, or a size or the output limit is out of range |
| the context's | the deadline passed or the context was cancelled, and the program was ended |
| `ErrOutputLimit` | the program wrote more than `MaxOutput`, and was ended |
| `ErrAwait` | the program ended before a step's `Await` came |
| `ErrHeld` | the terminal did not come to its end: a process out of reach holds it, or its output is stopped |

## What it leaves running

Nothing of the program's process group (on Windows, its job object). A process that left the group or the session is
out of reach and may run on. Where it holds the terminal, the call ends with `ErrHeld`; where it let go of the
terminal, nothing tells of it. On Windows, a process the program starts before it is put in its job is out of reach
too.

## The program's session

On Linux and macOS the program runs in a session of its own with no controlling terminal: `/dev/tty` doesn't open, and
a typed Ctrl-C signals nobody. On Linux, a program that opens its own terminal by name, without `O_NOCTTY`, may get
it as its controlling one. A session of its own is no wall: a program that knows a terminal's path can still open it. The command's `SysProcAttr` changes that:

- `Setsid` and `Setctty` make the terminal the program's controlling one.
- `Setpgid` is the way back into the caller's session, in a process group of its own.

On Windows the program's console is the terminal.
