package main

import (
	"fmt"
	"os"

	"charm.land/huh/v2"

	"github.com/birdtable/go-console/ui"
)

// signalledMenu is the bare run with PTYPROG=signalled: a Session.Ask of the one field PTYPROG_FIELD names. A
// prompt that reads as answered says so with its value and exits 0.
func signalledMenu(run *ui.Session) ([]string, bool) {
	var (
		yes    bool
		picked string
		typed  string
		field  huh.Field
	)
	switch os.Getenv("PTYPROG_FIELD") {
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
		os.Exit(e.Code())
	}
	fmt.Printf("\nANSWERED yes=%v picked=%q typed=%q\n", yes, picked, typed)
	os.Exit(0)
	return nil, false
}
