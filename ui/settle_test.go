package ui

import "testing"

// A DA1 answer is found wherever it is in what settleReplies read, a key typed behind it included: the settle
// ends at the answer and does not wait on for the idle bound.
//
// What it costs when this fails: a question held up to three seconds, and for ever while keys keep coming, when
// a key was typed right behind the terminal's answer.
func TestADeviceAttributesAnswerIsFoundBehindAKey(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"\x1b[?64;1;2c", true},
		{"\x1b[?64;1;2chunter2\n", true},
		{"ahead\x1b[?2027;0$y\x1b[?62;4chunter2\nhunter2\n", true},
		{"\x1b[?2027;0$yhunter2\n", false},
		{"hunter2\n", false},
		{"\x1b[c", false},
		{"", false},
	} {
		if got := hasDA1([]byte(c.in)); got != c.want {
			t.Errorf("hasDA1(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// The answer settleReplies waits for is a DA1 answer at the end of what was read, however long, and nothing else.
//
// What it costs when this fails: a question waits its whole second for an answer that came, or goes on with a
// reply to an earlier query still to come.
func TestADeviceAttributesAnswerEndsWhatSettleReads(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"\x1b[?6c", true},
		{"\x1b[?62;1;2;6;7;8;9;15;18;21;22;23;24;28;32;42;44;45;46c", true}, // the longest an xterm sends is about 40 bytes
		{"\x1b[?2027;0$y\x1b[?64;1;2c", true},                               // the reply to an earlier query, then the answer
		{"abc\x1b[?1;2c", true},
		{"\x1b[?2027;0$y", false},
		{"\x1b[?6", false},
		{"\x1b[c", false},
		{"\x1b[?c", false},
		{"\x1b[?1;2cx", false},
		{"", false},
	} {
		if got := endsWithDA1([]byte(c.in)); got != c.want {
			t.Errorf("endsWithDA1(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
