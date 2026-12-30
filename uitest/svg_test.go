package uitest_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-console/uitest/golden"
)

// SVG draws a known string byte for byte: the red of SGR 31 is the xterm palette's, on the dark ground,
// and the same on the light ground, since a numbered colour is drawn by one table with or without an
// option; only SVGColours moves it.
//
// What it costs when this fails: a README's pictures change with no one asking, or stop matching what
// the program prints.
func TestSVGDrawsAKnownStringByteForByte(t *testing.T) {
	t.Parallel()
	const out = "\x1b[31mbad\x1b[0m ok"
	golden.File(t, "svg-plain.svg", uitest.SVG("demo", out, 20))
	golden.File(t, "svg-light.svg", uitest.SVG("demo", out, 20, uitest.SVGOnLight()))
	moved := uitest.SVG("demo", out, 20, uitest.SVGOnLight(), uitest.SVGColours(func(c color.Color) color.Color {
		if c == uitest.SVGColour16(1) {
			return color.RGBA{R: 0xb9, G: 0x1c, B: 0x1c, A: 0xff}
		}
		return nil
	}))
	if !strings.Contains(string(moved), `fill="#b91c1c"`) || strings.Contains(string(moved), "#cd0000") {
		t.Errorf("SVGColours did not move the xterm red to #b91c1c:\n%s", moved)
	}
}

// SVG draws bold, faint and underline as their attributes, 256-colour and true-colour values as they are,
// the background as a rect, escapes the text, and ignores any other SGR and other sequence.
//
// What it costs when this fails: a bold line is drawn plain, or a "<" in a screen breaks the file.
func TestSVGDrawsTheStylesAndEscapesTheText(t *testing.T) {
	t.Parallel()
	got := string(uitest.SVG("a<b", "\x1b[1mB\x1b[22m\x1b[2mf\x1b[0m\x1b[4mu\x1b[24m\x1b[38;5;196mx\x1b[0m\x1b[38;2;1;2;3my\x1b[48;5;21m z\x1b[0m\x1b[7m<&>\x1b[?25l\x1b]0;t\x07", 10))
	for _, want := range []string{
		">a&lt;b</text>", `font-weight="bold">B<`, `opacity="0.6">f<`, `text-decoration="underline">u<`,
		`fill="#ff0000">x<`, `fill="#010203">y z<`, `<rect x="`, `fill="#0000ff"/>`, "&lt;&amp;&gt;",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the drawing lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"\x1b", "25l", `reverse`} {
		if strings.Contains(got, not) {
			t.Errorf("the drawing holds %q:\n%s", not, got)
		}
	}
}

// The colon form of a true colour may hold a colour space, here empty, before red. It is read whole: the
// colour is the one of the semicolon form, and no number is left over as a style.
//
// What it costs when this fails: a picture draws the wrong colour, or a style nobody asked for.
func TestSVGReadsAColonColourWithAnEmptyColourSpace(t *testing.T) {
	t.Parallel()
	for name, pair := range map[string][2]string{
		"38": {"38:2::1:2:7", "38;2;1;2;7"},
		"48": {"48:2::1:2:7", "48;2;1;2;7"},
		"58": {"58:2::1:2:7", "0"},
	} {
		got := string(uitest.SVG("demo", "\x1b["+pair[0]+"mx", 10))
		if want := string(uitest.SVG("demo", "\x1b["+pair[1]+"mx", 10)); got != want {
			t.Errorf("%s: an empty colour space changed the drawing:\n%s", name, got)
		}
	}
}

// The numbers that follow SGR 58, the underline's colour, are that colour's and not styles of their own,
// and a style after them in the same sequence still holds.
//
// What it costs when this fails: a coloured underline turns a run into reverse video in a picture.
func TestSVGReadsPastAnUnderlinesColour(t *testing.T) {
	t.Parallel()
	for name, seq := range map[string]string{"256": "58;5;7", "true colour": "58;2;7;7;7"} {
		got := string(uitest.SVG("demo", "\x1b["+seq+"mx", 10))
		if want := string(uitest.SVG("demo", "x", 10)); got != want {
			t.Errorf("%s: the underline's colour changed the drawing:\n%s", name, got)
		}
		got = string(uitest.SVG("demo", "\x1b["+seq+";1mx", 10))
		if want := string(uitest.SVG("demo", "\x1b[1mx", 10)); got != want {
			t.Errorf("%s: the bold after the underline's colour is lost:\n%s", name, got)
		}
	}
}
