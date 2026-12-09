package ui

// The banner's gradient: opt-in, a blend from one column to the next where there are colours enough, and the
// action colour, or nothing, as before everywhere else.

import (
	"bytes"
	"image/color"
	"regexp"
	"strings"
	"testing"
)

// skeinGradient is the pair of stops skein sets.
func skeinGradient() *Gradient {
	return &Gradient{Dark: [2]string{"#22d3ee", "#818cf8"}, Light: [2]string{"#0e7490", "#4f46e5"}}
}

func gradientBrand(g *Gradient) Brand {
	return Brand{Name: "app", Row: "a made-up tagline", Gradient: g}
}

// bannerAt is the banner on a coloured stream of the given depth, in the ANSI theme, so that no other part of it is
// drawn in a 24-bit or 256-colour escape.
func bannerAt(bits int, dark bool, g *Gradient) string {
	return banner(stream{rich: true, dark: dark, bits: bits}, gradientBrand(g), "v1")
}

var (
	trueEscape = regexp.MustCompile(`38;2;(\d+);(\d+);(\d+)`)
	indexed    = regexp.MustCompile(`38;5;\d+`)
)

func near(t *testing.T, got color.Color, r, g, b uint8) {
	t.Helper()
	gr, gg, gb, _ := got.RGBA()
	for _, d := range []struct {
		got  uint32
		want uint8
	}{{gr, r}, {gg, g}, {gb, b}} {
		if diff := int(d.got>>8) - int(d.want); diff < -1 || diff > 1 {
			t.Errorf("a stop of the gradient is not drawn: got %d %d %d, want %d %d %d", gr>>8, gg>>8, gb>>8, r, g, b)
			return
		}
	}
}

// With 24 bits each column of the wordmark is its own colour, from the first stop to the second, on each ground.
func TestAGradientWordmarkIsBlendedPerColumnInTruecolor(t *testing.T) {
	t.Parallel()
	width := cells(wordmarkOf("app")[0])

	dark := wordmarkColours(skeinGradient(), stream{rich: true, dark: true, bits: 24}, width)
	if len(dark) != width {
		t.Fatalf("got %d colours for a wordmark %d cells wide", len(dark), width)
	}
	near(t, dark[0], 0x22, 0xd3, 0xee)
	near(t, dark[width-1], 0x81, 0x8c, 0xf8)

	light := wordmarkColours(skeinGradient(), stream{rich: true, bits: 24}, width)
	near(t, light[0], 0x0e, 0x74, 0x90)
	near(t, light[width-1], 0x4f, 0x46, 0xe5)

	out := bannerAt(24, true, skeinGradient())
	seen := map[string]bool{}
	for _, m := range trueEscape.FindAllString(out, -1) {
		seen[m] = true
	}
	if len(seen) < width/2 {
		t.Errorf("%d colours in a wordmark %d cells wide, so it is not a blend per column:\n%q", len(seen), width, out)
	}
	if got, want := Strip(out), Strip(bannerAt(24, true, nil)); got != want {
		t.Errorf("the gradient changed the letters:\n%s\nwant\n%s", got, want)
	}
}

// With 256 colours each column is its nearest of them, and nothing of 24 bits is written.
func TestAGradientWordmarkIsTheNearestOf256Colours(t *testing.T) {
	t.Parallel()
	out := bannerAt(8, true, skeinGradient())
	if trueEscape.MatchString(out) {
		t.Errorf("a 24-bit colour on a terminal of 256:\n%q", out)
	}
	if n := len(indexed.FindAllString(out, -1)); n < 3 {
		t.Errorf("%d colours of 256 in the wordmark, want a blend:\n%q", n, out)
	}
}

// With 16 colours a blend is two or three blocks, so the wordmark is in the action colour, byte for byte as without
// a gradient. So it is where the depth is not said, as in a Terminal that was written by hand.
func TestAGradientWordmarkInSixteenColoursIsTheActionColour(t *testing.T) {
	t.Parallel()
	for _, bits := range []int{4, 0} {
		if got, want := bannerAt(bits, true, skeinGradient()), bannerAt(bits, true, nil); got != want {
			t.Errorf("with %d bits the gradient drew\n%q\nwant\n%q", bits, got, want)
		}
	}
}

// NO_COLOR beats the force that would have kept the colour, and the wordmark is as without a gradient: no escape.
func TestAGradientWordmarkIsPlainUnderNOCOLOR(t *testing.T) {
	t.Parallel()
	rules := EnvRules{NoColour: "NO_COLOR", ForceColour: "CLICOLOR_FORCE", ColourTerm: "COLORTERM", Term: "TERM"}
	env := []string{"CLICOLOR_FORCE=1", "COLORTERM=truecolor", "TERM=xterm-256color"}

	forced := Detect(nil, &bytes.Buffer{}, &bytes.Buffer{}, env, rules)
	if !forced.Colour || forced.ColourBits != 24 {
		t.Fatalf("the force did not give 24 bits of colour, so this proves nothing: %+v", forced)
	}
	// The depth Detect gives is the depth the banner is drawn in.
	if out := banner(New(On(forced)).outStream(), gradientBrand(skeinGradient()), "v1"); !trueEscape.MatchString(out) {
		t.Errorf("a Detect'd terminal of 24 bits drew no gradient:\n%q", out)
	}

	plain := Detect(nil, &bytes.Buffer{}, &bytes.Buffer{}, append(env, "NO_COLOR=1"), rules)
	out := banner(New(On(plain)).outStream(), gradientBrand(skeinGradient()), "v1")
	if want := banner(New(On(plain)).outStream(), gradientBrand(nil), "v1"); out != want || strings.Contains(out, "\x1b") {
		t.Errorf("under NO_COLOR the banner is\n%q\nwant\n%q", out, want)
	}
}

// Off a terminal nothing is drawn, a gradient or not, and Arrive says so.
func TestAGradientDrawsNothingOffATerminal(t *testing.T) {
	t.Parallel()
	run := New()
	if run.Arrive(gradientBrand(skeinGradient()), "v1") {
		t.Error("a pipe was told a banner had been drawn")
	}
	if out := banner(run.outStream(), gradientBrand(skeinGradient()), "v1"); out != "" {
		t.Errorf("a banner off a terminal:\n%q", out)
	}
}

// A Brand with no Gradient draws what it drew before, whatever the depth.
func TestANilGradientDrawsTheActionColourAtEveryDepth(t *testing.T) {
	t.Parallel()
	for _, bits := range []int{0, 4, 8, 24} {
		out := bannerAt(bits, true, nil)
		if trueEscape.MatchString(out) || indexed.MatchString(out) {
			t.Errorf("with %d bits and no gradient the wordmark is not in the action colour:\n%q", bits, out)
		}
	}
}
