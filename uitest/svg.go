package uitest

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// An SVGOption changes how SVG draws.
type SVGOption func(*svgConfig)

type svgConfig struct {
	light bool
	maps  []func(color.Color) color.Color
}

// SVGOnLight draws on the light ground (#ffffff, text #1e1e1e) instead of the dark one (#1e1e1e, text
// #d4d4d4). A colour in the text is drawn as it is: SVGColours is what maps one to its light half.
func SVGOnLight() SVGOption { return func(c *svgConfig) { c.light = true } }

// SVGColours maps every colour the text sets, foreground and background alike, to the colour drawn
// in its place; nil from f leaves it. The maps run in the order the options were given, so a program's own
// map goes after a theme's. The sixteen numbered colours reach f as the xterm default palette's.
func SVGColours(f func(color.Color) color.Color) SVGOption {
	return func(c *svgConfig) { c.maps = append(c.maps, f) }
}

// SVGOptions is the options given, as one: a theme is a ground and a colour map together.
func SVGOptions(opts ...SVGOption) SVGOption {
	return func(c *svgConfig) {
		for _, o := range opts {
			o(c)
		}
	}
}

// xterm16 is the xterm default palette, the one table the sixteen numbered colours (SGR 30-37, 90-97,
// 40-47, 100-107 and 38;5;0-15) are drawn by, with or without an option.
var xterm16 = [16]string{ //nolint:gochecknoglobals // a constant table
	"#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
	"#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff",
}

// SVGColour16 is numbered colour n, 0 to 15, as the xterm default palette has it: the colour a map given to
// SVGColours is handed for SGR 30+n, so a theme that names a role by its number can match it.
func SVGColour16(n int) color.Color {
	if n < 0 || n > 15 {
		return color.RGBA{A: 0xff}
	}
	return hexColour(xterm16[n])
}

func hexColour(s string) color.Color {
	b, err := hex.DecodeString(strings.TrimPrefix(s, "#"))
	if err != nil || len(b) != 3 {
		return color.RGBA{A: 0xff}
	}
	return color.RGBA{R: b[0], G: b[1], B: b[2], A: 0xff}
}

func colourHex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// xterm256 is colour n of the 256-colour palette: the sixteen, the 6x6x6 cube and the grey ramp.
func xterm256(n int) color.Color {
	switch {
	case n < 16:
		return SVGColour16(n)
	case n < 232:
		lv := [6]uint8{0, 95, 135, 175, 215, 255}
		n -= 16
		return color.RGBA{R: lv[n/36], G: lv[n/6%6], B: lv[n%6], A: 0xff}
	default:
		g := uint8(8 + 10*(n-232)) //nolint:gosec // n is under 256
		return color.RGBA{R: g, G: g, B: g, A: 0xff}
	}
}

type svgStyle struct {
	fg, bg                  string // "#rrggbb", or "" for the ground's own
	bold, faint, underlined bool
}

type svgCell struct {
	text  string
	width int
	style svgStyle
}

// SVG draws out, text with ANSI escapes, at width cells as an SVG terminal window titled title, and
// returns the file. A cell is 8.4 by 20 px in 14 px monospace; a line past width wraps to the next
// row. Of the escapes only SGR is drawn: bold, faint, underline and the foreground and background
// colours (sixteen, 256 and true colour); any other SGR, and every other sequence, is ignored.
func SVG(title, out string, width int, opts ...SVGOption) []byte {
	cfg := &svgConfig{}
	SVGOptions(opts...)(cfg)
	if width < 1 {
		width = 1
	}
	rows := svgRows(out, width, cfg)
	ground, text, bar := "#1e1e1e", "#d4d4d4", "#2d2d2d"
	if cfg.light {
		ground, text, bar = "#ffffff", "#1e1e1e", "#ececec"
	}
	w, h := 320+84*width, 640+200*len(rows) // tenths of a pixel
	var b bytes.Buffer
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%s\" height=\"%s\" viewBox=\"0 0 %s %s\">\n", tenths(w), tenths(h), tenths(w), tenths(h))
	fmt.Fprintf(&b, "<rect width=\"%s\" height=\"%s\" rx=\"8\" fill=\"%s\"/>\n", tenths(w), tenths(h), ground)
	fmt.Fprintf(&b, "<path d=\"M0 32V8a8 8 0 0 1 8-8H%sa8 8 0 0 1 8 8V32z\" fill=\"%s\"/>\n", tenths(w-80), bar)
	for i, c := range []string{"#ff5f57", "#febc2e", "#28c840"} {
		fmt.Fprintf(&b, "<circle cx=\"%d\" cy=\"16\" r=\"6\" fill=\"%s\"/>\n", 16+20*i, c)
	}
	fmt.Fprintf(&b, "<text x=\"%s\" y=\"21\" text-anchor=\"middle\" font-family=\"%s\" font-size=\"13\" fill=\"%s\">%s</text>\n", tenths(w/2), svgFont, text, escape(title))
	fmt.Fprintf(&b, "<g font-family=\"%s\" font-size=\"14\" fill=\"%s\" xml:space=\"preserve\">\n", svgFont, text)
	for i, row := range rows {
		top := 480 + 200*i // the row's top, in tenths
		for _, run := range svgRuns(row, func(s svgStyle) string { return s.bg }) {
			if run.style.bg != "" {
				fmt.Fprintf(&b, "<rect x=\"%s\" y=\"%s\" width=\"%s\" height=\"20\" fill=\"%s\"/>\n", tenths(160+84*run.col), tenths(top), tenths(84*run.cells), run.style.bg)
			}
		}
		for _, run := range svgRuns(row, func(s svgStyle) string { s.bg = ""; return fmt.Sprint(s) }) {
			if strings.TrimLeft(run.text, " ") == "" && !run.style.underlined {
				continue
			}
			fmt.Fprintf(&b, "<text x=\"%s\" y=\"%s\"%s>%s</text>\n", tenths(160+84*run.col), tenths(top+150), svgAttrs(run.style), escape(run.text))
		}
	}
	b.WriteString("</g>\n</svg>\n")
	return b.Bytes()
}

const svgFont = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"

func tenths(n int) string {
	if n%10 == 0 {
		return strconv.Itoa(n / 10)
	}
	return fmt.Sprintf("%d.%d", n/10, n%10)
}

var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;").Replace //nolint:gochecknoglobals // a constant

func svgAttrs(s svgStyle) string {
	var a string
	if s.fg != "" {
		a += ` fill="` + s.fg + `"`
	}
	if s.bold {
		a += ` font-weight="bold"`
	}
	if s.faint {
		a += ` opacity="0.6"`
	}
	if s.underlined {
		a += ` text-decoration="underline"`
	}
	return a
}

type svgRun struct {
	col, cells int
	text       string
	style      svgStyle
}

// svgRuns cuts a row into runs of cells with one key.
func svgRuns(row []svgCell, key func(svgStyle) string) []svgRun {
	var runs []svgRun
	col := 0
	for i, c := range row {
		if i > 0 && key(row[i-1].style) == key(c.style) {
			r := &runs[len(runs)-1]
			r.text += c.text
			r.cells += c.width
		} else {
			runs = append(runs, svgRun{col: col, cells: c.width, text: c.text, style: c.style})
		}
		col += c.width
	}
	return runs
}

// svgRows reads out into rows of cells, each at most width wide.
func svgRows(out string, width int, cfg *svgConfig) [][]svgCell {
	paint := func(c color.Color) string {
		for _, f := range cfg.maps {
			if m := f(c); m != nil {
				c = m
			}
		}
		return colourHex(c)
	}
	var (
		rows  = [][]svgCell{nil}
		used  int
		st    svgStyle
		state byte
		p     = ansi.NewParser()
	)
	for s := out; s != ""; {
		seq, w, n, next := ansi.DecodeSequence(s, state, p)
		state, s = next, s[n:]
		switch {
		case seq == "\n":
			rows, used = append(rows, nil), 0
		case seq == "\r":
		case ansi.Cmd(p.Command()).Final() == 'm' && strings.HasPrefix(seq, "\x1b["):
			st = svgSGR(st, p.Params(), paint)
		case w > 0:
			if used+w > width {
				rows, used = append(rows, nil), 0
			}
			rows[len(rows)-1] = append(rows[len(rows)-1], svgCell{text: seq, width: w, style: st})
			used += w
		}
	}
	return rows
}

// svgSGR applies one SGR sequence's parameters to st.
func svgSGR(st svgStyle, ps ansi.Params, paint func(color.Color) string) svgStyle {
	if len(ps) == 0 {
		return svgStyle{}
	}
	get := func(i int) int { v, _, _ := ps.Param(i, 0); return v }
	for i := 0; i < len(ps); i++ {
		switch v := get(i); {
		case v == 0:
			st = svgStyle{}
		case v == 1:
			st.bold = true
		case v == 2:
			st.faint = true
		case v == 4:
			st.underlined = true
		case v == 22:
			st.bold, st.faint = false, false
		case v == 24:
			st.underlined = false
		case v >= 30 && v <= 37, v >= 90 && v <= 97:
			st.fg = paint(SVGColour16(v - 30 - 52*(v/90)))
		case v == 39:
			st.fg = ""
		case v >= 40 && v <= 47, v >= 100 && v <= 107:
			st.bg = paint(SVGColour16(v - 40 - 52*(v/100)))
		case v == 49:
			st.bg = ""
		case v == 38 || v == 48:
			var c color.Color
			switch get(i + 1) {
			case 5:
				c, i = xterm256(get(i+2)&0xff), i+2
			case 2:
				c, i = color.RGBA{R: uint8(get(i + 2)), G: uint8(get(i + 3)), B: uint8(get(i + 4)), A: 0xff}, i+4 //nolint:gosec // a byte by contract
			default:
				return st
			}
			if v == 38 {
				st.fg = paint(c)
			} else {
				st.bg = paint(c)
			}
		}
	}
	return st
}
