package scratchbreak

import "testing"

// A scratch commit that breaks task release and is never landed: each test needs the one before it to
// have run, which source order gives (pre-push) and -shuffle=on (release) does not.
//
//nolint:gochecknoglobals // the order the chain ran in is the thing it tests
var step int

func need(t *testing.T, n int) {
	t.Helper()
	if step != n {
		t.Fatalf("test %d ran after %d tests of this chain", n+1, step)
	}
	step++
}

//nolint:paralleltest // the chain is serial by construction
func TestChain1(t *testing.T) { need(t, 0) }

//nolint:paralleltest // the chain is serial by construction
func TestChain2(t *testing.T) { need(t, 1) }

//nolint:paralleltest // the chain is serial by construction
func TestChain3(t *testing.T) { need(t, 2) }

//nolint:paralleltest // the chain is serial by construction
func TestChain4(t *testing.T) { need(t, 3) }

//nolint:paralleltest // the chain is serial by construction
func TestChain5(t *testing.T) { need(t, 4) }

//nolint:paralleltest // the chain is serial by construction
func TestChain6(t *testing.T) { need(t, 5) }

//nolint:paralleltest // the chain is serial by construction
func TestChain7(t *testing.T) { need(t, 6) }

//nolint:paralleltest // the chain is serial by construction
func TestChain8(t *testing.T) { need(t, 7) }
