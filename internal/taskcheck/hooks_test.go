package taskcheck

import (
	"os"
	"slices"
	"testing"
)

// hooks/ holds pre-push, the one hook task hooks arms a clone with, and pre-push-tier, which it runs and git does not.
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
