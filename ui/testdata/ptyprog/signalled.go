package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall" //nolint:depguard // the signals a caller takes on under ui.WithoutSignals (arch.ports.24)
	"time"

	"charm.land/huh/v2"

	"github.com/birdtable/go-console/ui"
)

// signalledMenu is the bare run with PTYPROG=signalled: askSignalled outside Execute, as a menu is.
func signalledMenu(run *ui.Session) ([]string, bool) {
	if code := askSignalled(run); code != 0 {
		os.Exit(code)
	}
	os.Exit(0)
	return nil, false
}

// askSignalled is a Session.Ask of the one field PTYPROG_FIELD names, and the ending's code when it was not
// answered. A prompt that reads as answered says so with its value.
func askSignalled(run *ui.Session) int {
	var (
		yes    bool
		picked string
		typed  string
		field  huh.Field
	)
	switch os.Getenv("PTYPROG_FIELD") {
	case "secret":
		return askSecret(run)
	case "own-output": // a form with an output of the program's own
		return askOwnOutput(run)
	case "late": // an ended password whose validator says when it is called, and then a wait for what is typed after
		return askLate(run)
	case "twice": // an ended Secret, and then one that reads its own line
		if code := askSecret(run); code != 6 {
			return 1
		}
		return askSecret(run)
	case "password":
		field = huh.NewInput().Title("Which way?").EchoMode(huh.EchoModePassword).Value(&typed)
	case "yes":
		yes = true
		field = huh.NewConfirm().Title("Which way?").Value(&yes)
	case "confirm":
		field = huh.NewConfirm().Title("Which way?").Value(&yes)
	case "refused", "multi", "novalue", "then-password", "own-then-password", "panics", "refused-text":
		return askForm(run, os.Getenv("PTYPROG_FIELD"))
	case "select":
		field = huh.NewSelect[string]().Title("Which way?").
			Options(huh.NewOption("north", "north"), huh.NewOption("south", "south")).Value(&picked)
	default:
		field = huh.NewInput().Title("Which way?").Value(&typed)
	}
	if e := run.Ask(huh.NewForm(huh.NewGroup(field)), "--way"); e != nil {
		_ = run.End(e)
		return e.Code()
	}
	fmt.Printf("\nANSWERED yes=%v picked=%q typed=%q\n", yes, picked, typed)
	return 0
}

// askForm is a Session.Ask of a form that an end of input does not stop by itself: its fields, their validators
// and its ending, as askSignalled's.
func askForm(run *ui.Session, name string) int {
	var (
		yes           bool
		picked, typed string
		many          []string
		calls         int
	)
	// refuse accepts nothing. A form that goes on asking it ends the program, so that its output is bounded.
	refuse := func() error {
		if calls++; calls > 20 {
			fmt.Println("SPUN")
			os.Exit(9)
		}
		return errors.New("not that one")
	}
	options := huh.NewOptions("north", "south")
	var fields []huh.Field
	switch name {
	case "refused":
		fields = []huh.Field{huh.NewSelect[string]().Title("Which way?").Options(options...).Value(&picked).
			Validate(func(string) error { return refuse() })}
	case "multi":
		fields = []huh.Field{huh.NewMultiSelect[string]().Title("Which way?").Options(options...).Value(&many).
			Validate(func([]string) error { return refuse() })}
	case "novalue":
		fields = []huh.Field{huh.NewSelect[string]().Title("Which way?").Options(options...).Key("way")}
	case "then-password", "own-then-password":
		fields = []huh.Field{
			huh.NewConfirm().Title("Which way?").Value(&yes),
			huh.NewInput().Title("Password?").EchoMode(huh.EchoModePassword).Value(&typed),
		}
	case "panics":
		fields = []huh.Field{huh.NewInput().Title("Which way?").Value(&typed).
			Validate(theValidatorsPanic)}
	default:
		fields = []huh.Field{huh.NewInput().Title("Which way?").Value(&typed).
			Validate(func(string) error { return refuse() })}
	}
	form := huh.NewForm(huh.NewGroup(fields...))
	if name == "own-then-password" {
		form = form.WithOutput(os.Stderr)
	}
	if e := run.Ask(form, "--way"); e != nil {
		_ = run.End(e)
		return e.Code()
	}
	fmt.Printf("\nANSWERED yes=%v picked=%q typed=%q many=%q\n", yes, picked, typed, many)
	return 0
}

// askOwnOutput asks a form that has its own output, and says whether the question was written to it.
func askOwnOutput(run *ui.Session) int {
	var typed string
	var own strings.Builder
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Which way?").Value(&typed))).
		WithOutput(io.MultiWriter(&own, os.Stdout))
	e := run.Ask(form, "--way")
	fmt.Printf("\nOWN=%v typed=%q\n", strings.Contains(own.String(), "Which way?"), typed)
	if e == nil {
		return 0
	}
	return e.Code()
}

// theValidatorsPanic is a validator a panic's stack can be asked for by name.
func theValidatorsPanic(string) error { panic("the validator's own") }

// askLate asks for a password that is refused, and once the question has ended waits for the line a read left
// behind may still take.
func askLate(run *ui.Session) int {
	var typed string
	field := huh.NewInput().Title("Which way?").EchoMode(huh.EchoModePassword).Value(&typed).
		Validate(func(string) error {
			fmt.Println("VALIDATED")
			return errors.New("not that one")
		})
	e := run.Ask(huh.NewForm(huh.NewGroup(field)), "--way")
	fmt.Println("\nWAITING")
	time.Sleep(5 * time.Second)
	fmt.Printf("\nLATE typed=%q\n", typed)
	if e == nil {
		return 0
	}
	return e.Code()
}

// askSecret is a Session.Secret: 6, the declined ending's code, when it was backed out of.
func askSecret(run *ui.Session) int {
	typed, err := run.Secret("Which way?", 100)
	switch {
	case errors.Is(err, huh.ErrUserAborted):
		fmt.Println("ABORTED")
		return 6
	case err != nil:
		fmt.Println(err)
		return 1
	}
	fmt.Printf("\nANSWERED typed=%q\n", typed)
	return 0
}

// takenSignals is the context and the Options of a program that takes os.Interrupt and SIGTERM itself:
// PTYPROG=cancelled ends its context on the first, with it as the cause, and PTYPROG=listening only says it heard.
func takenSignals() (context.Context, []ui.Option) {
	prog := os.Getenv("PTYPROG")
	if prog != "cancelled" && prog != "listening" {
		return context.Background(), nil
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM) //nolint:forbidigo // the caller's own listener, under test
	go func() {
		sig := <-ch
		if prog == "cancelled" {
			cancel(&ui.SignalError{Signal: sig})
			return
		}
		fmt.Fprint(os.Stderr, "\r\nHEARD\r\n")
	}()
	return ctx, []ui.Option{ui.WithoutSignals()}
}
