package uisvg_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/birdtable/go-console/ui"
	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-console/uitest/golden"
	"github.com/birdtable/go-console/uitest/uisvg"
)

// SVGLight draws each of go-console's roles, in the dark half a screen paints them in, as the light half
// on the light ground, and a colour that is no role's stays.
//
// What it costs when this fails: a README's picture on a white page shows amber or cyan text it cannot read.
func TestSVGLightDrawsEachRoleByItsLightHalf(t *testing.T) {
	t.Parallel()
	const out = "\x1b[38;2;248;113;113mbad\x1b[0m \x1b[38;2;251;191;36mattn\x1b[0m \x1b[38;2;74;222;128mgood\x1b[0m \x1b[38;2;34;211;238maction\x1b[0m \x1b[48;2;42;42;42mcode\x1b[0m \x1b[31mred\x1b[0m"
	got := uitest.SVG("demo", out, 40, uisvg.SVGLight())
	golden.File(t, "svg-light.svg", got)
	for _, want := range []string{"#b91c1c", "#a16207", "#15803d", "#0e7490", "#f3f3f1", "#cd0000"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the drawing lacks %s", want)
		}
	}
	for _, not := range []string{"#f87171", "#fbbf24", "#4ade80", "#22d3ee", "#2a2a2a"} {
		if strings.Contains(string(got), not) {
			t.Errorf("the drawing still holds the dark half %s", not)
		}
	}
}

// SVGTheme takes the pairs of any theme, numbered colours included, and a program's own SVGColours
// runs after it.
//
// What it costs when this fails: a program with its own theme gets none of it, or its own map is
// overruled by the theme's.
func TestSVGThemeMapsAThemesOwnPairsAndTheProgramsMapRunsAfter(t *testing.T) {
	t.Parallel()
	th := ui.ANSI() // the code ground is 8 on a dark terminal and 7 on a light one
	got := string(uitest.SVG("demo", "\x1b[100mcode\x1b[0m \x1b[31mred", 20, uisvg.SVGTheme(th)))
	if !strings.Contains(got, `fill="#e5e5e5"`) || strings.Contains(got, "#7f7f7f") {
		t.Errorf("the ANSI theme did not draw colour 8 as colour 7:\n%s", got)
	}
	got = string(uitest.SVG("demo", "\x1b[31mred", 20, uisvg.SVGTheme(ui.Contrast()), uitest.SVGColours(func(color.Color) color.Color {
		return color.RGBA{R: 1, G: 2, B: 3, A: 0xff}
	})))
	if !strings.Contains(got, `fill="#010203"`) {
		t.Errorf("the program's map did not run after the theme's:\n%s", got)
	}
}
