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
