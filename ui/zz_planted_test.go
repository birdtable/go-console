package ui

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// PLANTED, scratch branch only, never lands: on a Windows CI runner it sleeps past -timeout so CI shows the dump.
func TestPlantedSleeperForTheDump(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("planted for the Windows CI dump only")
	}
	time.Sleep(time.Hour)
}
