package ui

import "testing"

// settleDone says, from the bytes read alone, what the settle has read. The DA1 answer that ends the settle is the one
// behind the marked answer, wherever in the read it ends: a key joined behind it in the same chunk is typed-ahead, and is
// no reason to wait on. A DA1 answer before the marked one is someone else's, and only starts the grace.
//
// Two faults fail it, and each is named by the case that shows it:
//   - the check of what is behind the marked answer taken out (settle.go's `hasDA1(b[i+j+1:])`): a stale answer before the
//     marked one, none behind it, ends the settle at an answer that is not its own (the "stale answer, marked answer
//     alone" case, which must be settleSoon).
//   - the check made to ask that the bytes end with the answer (endsWithDA1 in its place): a key joined behind the
//     answer is no answer, so the settle runs to the bound for a terminal that sent nothing after it (the "key behind"
//     cases, which must be settleEnd).
//
// What it costs when this fails: a sign-in code with a terminal's answer in front of it, or a question held for the
// bound by a terminal that answered.
func TestSettleDoneJudgesWhatWasRead(t *testing.T) {
	t.Parallel()
	const (
		stale  = "\x1b[?62;4c"
		marked = "\x1b[?4242;0$y"
		own    = "\x1b[?62;4c"
	)
	for _, tc := range []struct {
		name string
		got  string
		want settleVerdict
	}{
		{"nothing", "", settleOn},
		{"a key", "x", settleOn},
		{"a stale answer", stale, settleSoon},
		{"a stale answer, a key behind it", stale + "x", settleSoon},
		{"marked answer alone", marked, settleOn},
		{"marked answer, a key behind it", marked + "x", settleOn},
		{"marked answer, its DA1 answer", marked + own, settleEnd},
		{"marked answer, its DA1 answer, a key behind it", marked + own + "x", settleEnd},
		{"marked answer, its DA1 answer, keys behind it", marked + own + "xy\n", settleEnd},
		{"stale answer, marked answer alone", stale + marked, settleSoon},
		{"stale answer, marked answer, a key behind it", stale + marked + "x", settleSoon},
		{"stale answer, marked answer, its DA1 answer", stale + marked + own, settleEnd},
		{"stale answer, marked answer, its DA1 answer, a key behind it", stale + marked + own + "x", settleEnd},
		{"a key, marked answer, its DA1 answer", "x" + marked + own, settleEnd},
	} {
		if got := settleDone([]byte(tc.got)); got != tc.want {
			t.Errorf("%s: settleDone(%q) = %d, want %d", tc.name, tc.got, got, tc.want)
		}
	}
}
