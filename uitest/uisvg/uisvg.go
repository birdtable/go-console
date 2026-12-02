// Package uisvg draws a screen as an SVG in a ui theme's own colours. It is built on ui and uitest.SVG, adds SVGTheme and SVGLight (the light halves of a ui.Theme), and the program configures its theme and a map of its own colours after it.
// It is a package of its own because uitest cannot name ui: ui's tests drive their screens
// with uitest, and a package may not import one that imports it back.
package uisvg

import (
	"encoding/hex"
	"image/color"
	"strconv"
	"strings"

	"github.com/birdtable/go-console/ui"
	"github.com/birdtable/go-console/uitest"
)

// SVGTheme draws on the light ground (#ffffff, text #1e1e1e), with every colour in the text equal to
// the Dark of one of t's roles drawn as that role's Light. A role whose Dark or Light is empty is left as it is; the
// others are "#rrggbb", or "0" to "15" for the xterm default palette's. Give a program's own map to
// uitest.SVGColours after it.
func SVGTheme(t ui.Theme) uitest.SVGOption {
	pairs := map[string]color.Color{}
	for _, c := range []ui.Colour{t.Bad, t.Attn, t.Good, t.Action, t.Muted, t.CodeGround} {
		d, l := parse(c.Dark), parse(c.Light)
		if d != nil && l != nil {
			pairs[key(d)] = l
		}
	}
	return uitest.SVGOptions(uitest.SVGOnLight(), uitest.SVGColours(func(c color.Color) color.Color {
		return pairs[key(c)]
	}))
}

// SVGLight is SVGTheme(ui.Contrast()): the light halves of go-console's own roles.
func SVGLight() uitest.SVGOption { return SVGTheme(ui.Contrast()) }

func parse(s string) color.Color {
	switch {
	case strings.HasPrefix(s, "#") && len(s) == 7:
		b, err := hex.DecodeString(s[1:])
		if err != nil {
			return nil
		}
		return color.RGBA{R: b[0], G: b[1], B: b[2], A: 0xff}
	case s != "":
		if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 15 {
			return uitest.SVGColour16(n)
		}
	}
	return nil
}

func key(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return strconv.FormatUint(uint64(r>>8)<<16|uint64(g>>8)<<8|uint64(b>>8), 16)
}
