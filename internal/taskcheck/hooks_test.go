package taskcheck

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"
	"testing"
)

// shimSum is the sha256 of the shim of the hatch that tools/hatch.mod pins (v0.19.3), what `hatch hook shim` prints.
// The shim runs the pinned hatch itself, so what a push checks changes by moving the pin; moving it to a hatch whose
// shim differs moves this sum and hooks/pre-push in the same commit.
const shimSum = "a8ce21b0bc10b03e761dc07300efbdcf3705c892cf6a90e576c08858178dd4ea"

// What it costs when this fails: a line of its own in hooks/pre-push lets the pushed branch choose its own check, and a
// review's eye alone keeps it off main.
func TestPrePushIsHatchsShimByteForByte(t *testing.T) {
	t.Parallel()
	sum := sha256.Sum256([]byte(read(t, "hooks/pre-push")))
	if got := hex.EncodeToString(sum[:]); got != shimSum {
		t.Errorf("hooks/pre-push has sha256 %s, want hatch's shim at the pinned version, %s", got, shimSum)
	}
}

// hooks/ holds pre-push, the one hook task hooks arms a clone with, which is hatch's own shim, and pre-push-tier, which
// stays as main has it until the commit that deletes it.
// A clone whose core.hooksPath names the tracked hooks/ runs the hooks of whatever tree it has checked out, so a
// branch that adds a post-checkout, a post-merge or any other hook there runs it on the machine of whoever checks it
// out, merges it or rebases onto it.
//
// What it costs when this fails: a pull request that adds a hook is red here, on CI, before anyone takes
// it into a clone. Without the check it is a review's eye alone that keeps the hook from running.
func TestHooksHoldsThePushHookAndItsTierAlone(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir("../../hooks")
	if err != nil {
		t.Fatal(err)
	}
	// An entry that is not a regular file is named with what it is, so a pre-push made a link reads as one.
	var names []string
	for _, e := range entries {
		switch {
		case e.Type().IsRegular():
			names = append(names, e.Name())
		case e.Type()&os.ModeSymlink != 0:
			names = append(names, e.Name()+" (link)")
		case e.IsDir():
			names = append(names, e.Name()+" (folder)")
		default:
			names = append(names, e.Name()+" ("+e.Type().String()+")")
		}
	}
	if want := []string{"pre-push", "pre-push-tier"}; !slices.Equal(names, want) {
		t.Errorf("hooks/ holds %q; it holds the regular files %q alone", names, want)
	}
}
