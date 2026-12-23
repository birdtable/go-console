package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-shell/shell"
)

// The choice of dialect from the ancestors' image names, nearest first, on every system.
//
// What it costs when this fails: on Windows a program quotes its pasted line for the wrong shell, and a value
// with a backtick or a $ reaches the person's shell as code; under pwsh 7 or bash, which no host of ours has run
// live, nothing else would catch it.
func TestDialectOfChain(t *testing.T) {
	t.Parallel()
	nine := []string{"a.exe", "b.exe", "c.exe", "d.exe", "e.exe", "f.exe", "g.exe", "h.exe", "cmd.exe"}
	rows := []struct {
		name  string
		chain []string
		want  shell.Dialect
	}{
		{"powershell.exe", []string{"powershell.exe"}, shell.PowerShell},
		{"pwsh.exe", []string{"pwsh.exe"}, shell.PowerShell},
		{"cmd.exe", []string{"cmd.exe"}, shell.Cmd},
		{"the nearest wins: cmd under pwsh", []string{"cmd.exe", "pwsh.exe"}, shell.Cmd},
		{"the nearest wins: pwsh under cmd", []string{"pwsh.exe", "cmd.exe"}, shell.PowerShell},
		{"case does not matter", []string{"PWSH.EXE"}, shell.PowerShell},
		{"pwsh-preview", []string{"pwsh-preview"}, shell.PowerShell},
		{"pwsh-lts", []string{"pwsh-lts"}, shell.PowerShell},
		{"PWSH-PREVIEW.EXE", []string{"PWSH-PREVIEW.EXE"}, shell.PowerShell},
		{"pwsh-preview in front of bash", []string{"pwsh-preview", "bash"}, shell.PowerShell},
		{"pwsh-previewx is no whole name and is passed over", []string{"pwsh-previewx", "cmd.exe"}, shell.Cmd},
		{"pwsh- is no whole name and is passed over", []string{"pwsh-", "cmd.exe"}, shell.Cmd},
		{"case does not matter for cmd", []string{"CMD.exe"}, shell.Cmd},
		{"others are passed over", []string{"explorer.exe", "cmd.exe"}, shell.Cmd},
		{"none within 8", nine, shell.PowerShell},
		{"the eighth counts", nine[1:], shell.Cmd},
		{"no match", []string{"explorer.exe"}, shell.PowerShell},
		{"empty chain", nil, shell.PowerShell},
		{"ash.exe", []string{"ash.exe"}, shell.MSYS},
		{"ksh93.exe", []string{"ksh93.exe"}, shell.MSYS},
		{"ash in front of cmd", []string{"ash.exe", "cmd.exe"}, shell.MSYS},
		{"ksh93 in front of cmd", []string{"ksh93.exe", "cmd.exe"}, shell.MSYS},
		{"a versioned busybox", []string{"busybox-w64-FRP-6354-g5f09fb446.exe"}, shell.MSYS},
		{"a versioned busybox in front of cmd", []string{"BusyBox64.exe", "cmd.exe"}, shell.MSYS},
		{"a name with no .exe is the same name: busybox", []string{"busybox", "cmd.exe"}, shell.MSYS},
		{"[zsh login]", []string{"zsh", "login"}, shell.MSYS},
		{"[bash tmux fish]", []string{"bash", "tmux", "fish"}, shell.MSYS},
		{"[tmux sshd] names none and is the default", []string{"tmux", "sshd"}, shell.PowerShell},
		{"[Zsh] in any case", []string{"Zsh"}, shell.MSYS},
		{"an unnamed shell in front of cmd", []string{"rc.exe", "cmd.exe"}, shell.Cmd},
		{"git, make: the nearest sh wins", []string{"sh.exe", "make.exe", "powershell.exe"}, shell.MSYS},
		{"bash under cmd", []string{"bash.exe", "cmd.exe"}, shell.MSYS},
		{"sh under powershell", []string{"sh.exe", "powershell.exe"}, shell.MSYS},
		{"conhost, bash, cmd", []string{"conhost.exe", "bash.exe", "cmd.exe"}, shell.MSYS},
		{"BASH under cmd", []string{"BASH.EXE", "cmd.exe"}, shell.MSYS},
		{"mintty, bash", []string{"mintty.exe", "bash.exe"}, shell.MSYS},
		{"cmd under bash", []string{"cmd.exe", "bash.exe"}, shell.Cmd},
	}
	for _, n := range []string{"bash", "sh", "zsh", "dash", "ash", "ksh", "ksh93", "mksh", "busybox"} {
		rows = append(rows, struct {
			name  string
			chain []string
			want  shell.Dialect
		}{n + ".exe", []string{n + ".exe"}, shell.MSYS})
	}
	for _, c := range rows {
		if got, err := dialectOfChain(c.chain); got != c.want || err != nil {
			t.Errorf("%s: %d, %v, want %d, nil", c.name, got, err, c.want)
		}
	}
}

// A shell the kit knows and shell.Quote writes no dialect for is an error that names it, and the walk ends there:
// a cmd behind it is not reached.
//
// What it costs when this fails: a program in fish or tcsh gets a POSIX-quoted line in which a backslash or a !
// is read as code, or a cmd's quoting behind it.
func TestDialectOfChainNoDialect(t *testing.T) {
	t.Parallel()
	for _, c := range [][]string{{"fish"}, {"login", "fish"}, {"fish", "tmux", "zsh"}, {"FISH", "bash"}} {
		got, err := dialectOfChain(c)
		if got != 0 || !errors.Is(err, ErrNoDialect) || !strings.Contains(strings.ToLower(err.Error()), "fish") {
			t.Errorf("%v: %d, %v, want 0 and an error wrapping ErrNoDialect", c, got, err)
		}
	}
	for _, image := range []string{"fish.exe", "csh.exe", "tcsh.exe", "xonsh.exe", "nu.exe", "elvish.exe", "wsl.exe", "wslhost.exe", "FISH.EXE"} {
		for _, chain := range [][]string{{image}, {image, "cmd.exe"}, {"conhost.exe", image, "bash.exe"}} {
			got, err := dialectOfChain(chain)
			if got != 0 || !errors.Is(err, ErrNoDialect) || !strings.Contains(err.Error(), image) {
				t.Errorf("%v: %d, %v, want 0 and an error wrapping ErrNoDialect that names %s", chain, got, err, image)
			}
		}
	}
	if got, err := dialectOfChain([]string{"cmd.exe", "fish.exe"}); got != shell.Cmd || err != nil {
		t.Errorf("cmd in front of fish: %d, %v, want Cmd, nil", got, err)
	}
}

// With no shell in the chain the default is the caller's: POSIX off Windows, PowerShell on it.
//
// What it costs when this fails: a program in a shell the kit does not name gets the Windows default on Linux.
func TestDialectOfChainOrDefault(t *testing.T) {
	t.Parallel()
	for _, chain := range [][]string{nil, {"tmux", "sshd"}} {
		if got, err := dialectOfChainOr(chain, shell.POSIX, false); got != shell.POSIX || err != nil {
			t.Errorf("%v: %d, %v, want POSIX, nil", chain, got, err)
		}
	}
}

// Off Windows cmd, powershell, wsl and wslhost are not shells and are passed over, and pwsh, pwsh-preview and
// pwsh-lts stay. A name that only begins with pwsh- is no shell: the table holds whole names.
//
// What it costs when this fails: a Go tool built as cmd, which `go build ./cmd` names a binary, makes a program
// quote for the Windows shell on Linux or macOS, and a ; or a $ in the line reaches the person's shell as code.
func TestDialectOfChainOffWindows(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		chain []string
		want  shell.Dialect
		err   bool
	}{
		{"[cmd zsh]", []string{"cmd", "zsh"}, shell.POSIX, false},
		{"[cmd fish]", []string{"cmd", "fish"}, 0, true},
		{"[powershell bash]", []string{"powershell", "bash"}, shell.POSIX, false},
		{"[pwsh]", []string{"pwsh"}, shell.PowerShell, false},
		{"[pwsh-preview]", []string{"pwsh-preview"}, shell.PowerShell, false},
		{"[pwsh-lts]", []string{"pwsh-lts"}, shell.PowerShell, false},
		{"[PWSH-PREVIEW.EXE]", []string{"PWSH-PREVIEW.EXE"}, shell.PowerShell, false},
		{"[pwsh-preview bash]", []string{"pwsh-preview", "bash"}, shell.PowerShell, false},
		{"[pwsh-previewx bash]", []string{"pwsh-previewx", "bash"}, shell.POSIX, false},
		{"[pwsh- bash]", []string{"pwsh-", "bash"}, shell.POSIX, false},
		{"[cmd.exe]", []string{"cmd.exe"}, shell.POSIX, false},
		{"[wsl fish]", []string{"wsl", "fish"}, 0, true},
		{"[wslhost zsh]", []string{"wslhost", "zsh"}, shell.POSIX, false},
	} {
		got, err := dialectOfChainOr(c.chain, shell.POSIX, false)
		if got != c.want || (err != nil) != c.err || (c.err && !errors.Is(err, ErrNoDialect)) {
			t.Errorf("%s: %d, %v, want %d, error %v", c.name, got, err, c.want, c.err)
		}
	}
}

// Every name that answers POSIX off Windows answers MSYS on it, and POSIX still off it: the shell may sit on a runtime
// that rewrites a word that looks like a path, and no name tells Git Bash from another bash.
//
// What it costs when this fails: on Windows a line for Git Bash is written without the two assignments and a switch such
// as /setowner reaches the program as a path; or off Windows a line begins with two assignments nobody needs.
func TestAPOSIXShellIsMSYSOnWindowsAndPOSIXOffIt(t *testing.T) {
	t.Parallel()
	for _, n := range []string{"bash", "sh", "zsh", "dash", "ash", "ksh", "ksh93", "mksh", "busybox", "busybox64", "BASH.EXE", "sh.exe"} {
		if got, err := dialectOfChainOr([]string{n}, 0, true); got != shell.MSYS || err != nil {
			t.Errorf("on Windows %s: %d, %v, want MSYS, nil", n, got, err)
		}
		if got, err := dialectOfChainOr([]string{n}, 0, false); got != shell.POSIX || err != nil {
			t.Errorf("off Windows %s: %d, %v, want POSIX, nil", n, got, err)
		}
		if got, err := dialectOfGroups([]string{n}, []bool{false}); got != shell.POSIX || err != nil {
			t.Errorf("off Windows, by groups, %s: %d, %v, want POSIX, nil", n, got, err)
		}
	}
}

// The names are go-shell's: each name here is one that only shell.ProgramDialect knows as a shell, or one it reads
// by what follows the last separator.
//
// What it costs when this fails: go-console keeps a second table of shells again, and rbash or a shell under a
// decorated name gets a line quoted for what lies behind it.
func TestDialectOfChainNamesAreGoShells(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name           string
		chain          []string
		windows, unix  shell.Dialect
		winErr, nixErr bool
	}{
		{"rbash", []string{"rbash", "fish"}, shell.MSYS, shell.POSIX, false, false},
		{"a long s", []string{"ba\u017fh", "fish"}, shell.MSYS, shell.POSIX, false, false},
		{"a trailing dot", []string{"bash.", "fish"}, shell.MSYS, shell.POSIX, false, false},
		{"a trailing space", []string{"bash.exe ", "fish"}, shell.MSYS, shell.POSIX, false, false},
		{"after a colon", []string{"x:fish", "bash"}, 0, 0, true, true},
		{"after a slash", []string{"x/bash", "fish"}, shell.MSYS, shell.POSIX, false, false},
		{"busybox before a separator is no shell", []string{"busybox: x", "fish"}, 0, 0, true, true},
	} {
		for _, s := range []struct {
			windows bool
			want    shell.Dialect
			err     bool
		}{{true, c.windows, c.winErr}, {false, c.unix, c.nixErr}} {
			got, err := dialectOfChainOr(c.chain, 0, s.windows)
			if got != s.want || (err != nil) != s.err || (s.err && !errors.Is(err, ErrNoDialect)) {
				t.Errorf("%s, windows %v: %d, %v, want %d, error %v", c.name, s.windows, got, err, s.want, s.err)
			}
		}
	}
	// In the program's own group rbash is passed over, as a wrapper script's interpreter is.
	if got, err := dialectOfGroups([]string{"rbash", "fish"}, []bool{true, false}); got != 0 || !errors.Is(err, ErrNoDialect) {
		t.Errorf("rbash in the own group: %d, %v, want 0 and ErrNoDialect", got, err)
	}
}

// A process is named by whoever started it, and the error is printed: the image is quoted, so no escape in a name
// reaches the terminal. The error is go-console's alone.
func TestDialectErrorQuotesTheImage(t *testing.T) {
	t.Parallel()
	_, err := dialectOfChain([]string{"\x1b]0;owned\a:fish"})
	if !errors.Is(err, ErrNoDialect) || errors.Is(err, shell.ErrNoDialect) || strings.ContainsAny(err.Error(), "\x1b\a") {
		t.Errorf("%q: want ui.ErrNoDialect alone, and no raw control byte", err)
	}
}
