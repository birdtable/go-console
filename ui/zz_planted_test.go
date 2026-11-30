package ui

import (
	"testing"
	"time"
)

// PLANTED, scratch branch only, never lands: sleeps past -timeout so CI shows the dump.
func TestPlantedSleeperForTheDump(t *testing.T) {
	time.Sleep(time.Hour)
}
