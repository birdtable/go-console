package ui

import (
	"os"
	"testing"
	"time"
)

// PLANTED, scratch branch only, never lands: on a CI runner it sleeps past -timeout so CI shows the dump.
func TestPlantedSleeperForTheDump(t *testing.T) {
	t.Parallel()
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		time.Sleep(time.Hour)
	}
}
