package scratchbreak

import "testing"

// A scratch commit that breaks task release and is never landed: each test needs the one before it to
// have run, which source order gives (pre-push) and -shuffle=on (release) does not.
var step int

func need(t *testing.T, n int) {
	t.Helper()
	if step != n {
		t.Fatalf("test %d ran after %d tests of this chain", n+1, step)
	}
	step++
}

func TestChain1(t *testing.T) { need(t, 0) }
func TestChain2(t *testing.T) { need(t, 1) }
func TestChain3(t *testing.T) { need(t, 2) }
func TestChain4(t *testing.T) { need(t, 3) }
func TestChain5(t *testing.T) { need(t, 4) }
func TestChain6(t *testing.T) { need(t, 5) }
func TestChain7(t *testing.T) { need(t, 6) }
func TestChain8(t *testing.T) { need(t, 7) }
