package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall" //nolint:depguard // the signals a caller takes on under ui.WithoutSignals (arch.ports.24)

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
	case "yes":
		yes = true
		field = huh.NewConfirm().Title("Which way?").Value(&yes)
	case "confirm":
		field = huh.NewConfirm().Title("Which way?").Value(&yes)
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
