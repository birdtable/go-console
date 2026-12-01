// Command applyprog is the program the apply tests of ui run: `fix` is marked Writes and says whether it applied, `show`
// is not. With APPLYPROG=nooffer the session turns the offer to run the apply line off.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/birdtable/go-run/exit"
	"github.com/spf13/cobra"

	"github.com/birdtable/go-console/internal/english"
	"github.com/birdtable/go-console/ui"
)

func main() {
	table, err := exit.New(
		exit.Kind{Name: "done", Word: "done", Code: 0},
		exit.Kind{Name: "failed", Word: "failed", Code: 1},
		exit.Kind{Name: "usage", Word: "refused", Code: 2},
		exit.Kind{Name: "declined", Word: "declined", Code: 6},
	)
	if err != nil {
		panic(err)
	}
	session := []ui.SessionOption{
		ui.Endings(table, ui.EndKinds{Failed: "failed", Usage: "usage", Declined: "declined", Busy: "usage", NotReady: "usage", Refused: "usage", Roles: map[string]ui.EndRole{"done": ui.EndGood, "declined": ui.EndAttn, "failed": ui.EndBad, "usage": ui.EndBad}}),
		ui.WithMessages(english.Messages()),
		ui.FlagNames(ui.Flags{Plain: "plain", Accessible: "accessible", Yes: "yes", JSON: "json", NoColor: "no-color", Apply: "apply"}),
	}
	if os.Getenv("APPLYPROG") == "nooffer" {
		session = append(session, ui.NoApplyOffer())
	}
	os.Exit(ui.Main(context.Background(), func(run *ui.Session) *cobra.Command {
		root := &cobra.Command{Use: "applyprog", Short: "a program with a command that writes"}
		fix := ui.Writes(&cobra.Command{Use: "fix [files]", Short: "fix things", RunE: func(cmd *cobra.Command, _ []string) error {
			name, _ := cmd.Flags().GetString("name")
			run.Change("fix %s", name)
			fmt.Fprintf(cmd.OutOrStdout(), "applied=%v\n", !run.DryRun())
			return run.End(table.End("done", "fixed "+name, ""))
		}})
		fix.Flags().String("name", "", "the name to fix")
		show := &cobra.Command{Use: "show", Short: "show things", RunE: func(cmd *cobra.Command, _ []string) error {
			return run.End(table.End("done", "showed", ""))
		}}
		root.AddCommand(fix, show)
		return root
	}, ui.Brand{Name: "applyprog"}, ui.WithSession(session...)))
}
