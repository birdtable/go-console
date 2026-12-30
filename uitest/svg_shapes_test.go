package uitest_test

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// svgBody is what SVG draws for the rows of out, without the window around them.
func svgBody(t *testing.T, out string, opts ...uitest.SVGOption) string {
	t.Helper()
	got := string(uitest.SVG("t", out, 80, opts...))
	_, body, ok := strings.Cut(got, "xml:space=\"preserve\">\n")
	body, end := strings.CutSuffix(body, "</g>\n</svg>\n")
	if !ok || !end {
		t.Fatalf("no body in:\n%s", got)
	}
	return body
}

// svgBoxes is every rectangle of the paths of body, as "x,y wxh" from the first cell's top left corner.
func svgBoxes(t *testing.T, body string) []string {
	t.Helper()
	num := func(s string) float64 {
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	var boxes []string
	for _, m := range regexp.MustCompile(`M([\d.]+) ([\d.]+)h([\d.]+)v([\d.]+)h-[\d.]+z`).FindAllStringSubmatch(body, -1) {
		boxes = append(boxes, fmt.Sprintf("%.2f,%.2f %sx%s", num(m[1])-16, num(m[2])-48, m[3], m[4]))
	}
	return boxes
}

// Reverse video swaps the text's colour and the ground's, where neither, one or both are set, on the dark
// ground and the light; a colour set after the 7 is swapped too, 27 ends it, and a reversed space at the
// end of a line is drawn.
//
// What it costs when this fails: a picture loses the line a program marked as chosen.
func TestSVGReverseVideoSwapsTextAndGround(t *testing.T) {
	t.Parallel()
	rect := func(x, w, fill string) string {
		return `<rect x="` + x + `" y="48" width="` + w + `" height="20" fill="` + fill + `"/>` + "\n"
	}
	text := func(x, attrs, s string) string { return `<text x="` + x + `" y="63"` + attrs + `>` + s + "</text>\n" }
	light := []uitest.SVGOption{uitest.SVGOnLight()}
	for _, c := range []struct {
		name, out, want string
		opts            []uitest.SVGOption
	}{
		{"neither set", "\x1b[7ma", rect("16", "8.4", "#d4d4d4") + text("16", ` fill="#1e1e1e"`, "a"), nil},
		{"neither set, on light", "\x1b[7ma", rect("16", "8.4", "#1e1e1e") + text("16", ` fill="#ffffff"`, "a"), light},
		{"the text's set", "\x1b[31;7ma", rect("16", "8.4", "#cd0000") + text("16", ` fill="#1e1e1e"`, "a"), nil},
		{"the text's set, on light", "\x1b[31;7ma", rect("16", "8.4", "#cd0000") + text("16", ` fill="#ffffff"`, "a"), light},
		{"the ground's set", "\x1b[44;7ma", rect("16", "8.4", "#d4d4d4") + text("16", ` fill="#0000ee"`, "a"), nil},
		{"the ground's set, on light", "\x1b[44;7ma", rect("16", "8.4", "#1e1e1e") + text("16", ` fill="#0000ee"`, "a"), light},
		{"both set", "\x1b[31;44;7ma", rect("16", "8.4", "#cd0000") + text("16", ` fill="#0000ee"`, "a"), nil},
		{"both set, on light", "\x1b[31;44;7ma", rect("16", "8.4", "#cd0000") + text("16", ` fill="#0000ee"`, "a"), light},
		{"set after the 7", "\x1b[7m\x1b[31ma", rect("16", "8.4", "#cd0000") + text("16", ` fill="#1e1e1e"`, "a"), nil},
		{"ended by 27", "\x1b[31;7ma\x1b[27mb", rect("16", "8.4", "#cd0000") + text("16", ` fill="#1e1e1e"`, "a") + text("24.4", ` fill="#cd0000"`, "b"), nil},
		{"a trailing space", "a\x1b[7m ", rect("24.4", "8.4", "#d4d4d4") + text("16", "", "a"), nil},
		{"faint and underline stay on the letters", "\x1b[2;4;7ma", rect("16", "8.4", "#d4d4d4") + text("16", ` fill="#1e1e1e" opacity="0.6" text-decoration="underline"`, "a"), nil},
	} {
		if got := svgBody(t, c.out, c.opts...); got != c.want {
			t.Errorf("%s: SVG(%q) draws\n%swant\n%s", c.name, c.out, got, c.want)
		}
	}
}

// Every block element is drawn as rectangles of its cell, the shades as the whole cell, thinned.
//
// What it costs when this fails: a bar or a chart is drawn as the reader's font has it, with gaps or
// uneven steps.
func TestSVGDrawsEveryBlockElementAsRectangles(t *testing.T) {
	t.Parallel()
	const (
		full = "0.00,0.00 8.4x20"
		ul   = "0.00,0.00 4.2x10"
		ur   = "4.20,0.00 4.2x10"
		ll   = "0.00,10.00 4.2x10"
		lr   = "4.20,10.00 4.2x10"
	)
	want := [][]string{
		{"0.00,0.00 8.4x10"}, // U+2580
		{"0.00,17.50 8.4x2.5"},
		{"0.00,15.00 8.4x5"},
		{"0.00,12.50 8.4x7.5"},
		{"0.00,10.00 8.4x10"},
		{"0.00,7.50 8.4x12.5"},
		{"0.00,5.00 8.4x15"},
		{"0.00,2.50 8.4x17.5"},
		{full}, // U+2588
		{"0.00,0.00 7.35x20"},
		{"0.00,0.00 6.3x20"},
		{"0.00,0.00 5.25x20"},
		{"0.00,0.00 4.2x20"},
		{"0.00,0.00 3.15x20"},
		{"0.00,0.00 2.1x20"},
		{"0.00,0.00 1.05x20"},
		{"4.20,0.00 4.2x20"}, // U+2590
		{full},
		{full},
		{full},
		{"0.00,0.00 8.4x2.5"},
		{"7.35,0.00 1.05x20"},
		{ll}, // U+2596
		{lr},
		{ul},
		{ul, ll, lr},
		{ul, lr},
		{ul, ur, ll},
		{ul, ur, lr},
		{ur},
		{ur, ll},
		{ur, ll, lr},
	}
	opacity := map[rune]string{0x2591: "0.25", 0x2592: "0.5", 0x2593: "0.75"}
	for i, boxes := range want {
		r := rune(0x2580 + i)
		body := svgBody(t, string(r))
		if got := svgBoxes(t, body); strings.Join(got, "; ") != strings.Join(boxes, "; ") {
			t.Errorf("%U covers %q, want %q", r, got, boxes)
		}
		if strings.Contains(body, "<text") || !strings.Contains(body, `shape-rendering="crispEdges"`) {
			t.Errorf("%U is not drawn as a shape:\n%s", r, body)
		}
		if o := opacity[r]; (o == "") == strings.Contains(body, "fill-opacity") || o != "" && !strings.Contains(body, `fill-opacity="`+o+`"`) {
			t.Errorf("%U: want fill-opacity %q:\n%s", r, o, body)
		}
	}
}

// A braille cell is drawn as its dots, two across and four down, and the empty cell draws nothing.
//
// What it costs when this fails: a graph drawn in braille is a smear of one font's dots, or wrong ones.
func TestSVGDrawsBrailleAsItsDots(t *testing.T) {
	t.Parallel()
	dot := func(col, row int) string {
		return fmt.Sprintf("%.2f,%.2f 2x2", 1.1+4.2*float64(col), 1.5+5*float64(row))
	}
	for _, c := range []struct {
		r    rune
		want []string
	}{
		{0x2800, nil},
		{0x2801, []string{dot(0, 0)}},
		{0x2802, []string{dot(0, 1)}},
		{0x2804, []string{dot(0, 2)}},
		{0x2808, []string{dot(1, 0)}},
		{0x2810, []string{dot(1, 1)}},
		{0x2820, []string{dot(1, 2)}},
		{0x2840, []string{dot(0, 3)}},
		{0x2880, []string{dot(1, 3)}},
		{0x28ff, []string{dot(0, 0), dot(0, 1), dot(0, 2), dot(1, 0), dot(1, 1), dot(1, 2), dot(0, 3), dot(1, 3)}},
	} {
		body := svgBody(t, string(c.r))
		if got := svgBoxes(t, body); strings.Join(got, "; ") != strings.Join(c.want, "; ") || strings.Contains(body, "<text") {
			t.Errorf("%U draws dots %q, want %q:\n%s", c.r, got, c.want, body)
		}
	}
}

// The letters on either side of a shape stay on their columns, and shapes side by side are one path, each
// in its own cell, in the text's colour and faint as letters are.
//
// What it costs when this fails: a line with a bar in it slides out of its columns.
func TestSVGKeepsTextOnItsColumnsAroundAShape(t *testing.T) {
	t.Parallel()
	want := `<text x="16" y="63" fill="#cd0000" opacity="0.6">ab</text>` + "\n" +
		`<path d="M32.8 48h8.4v20h-8.4zM41.2 58h8.4v10h-8.4z" fill="#cd0000" opacity="0.6" shape-rendering="crispEdges"/>` + "\n" +
		`<text x="49.6" y="63" fill="#cd0000" opacity="0.6">c</text>` + "\n"
	if got := svgBody(t, "\x1b[31;2mab█▄c"); got != want {
		t.Errorf("SVG draws\n%swant\n%s", got, want)
	}
}

// A block with a combining mark on it is not that character, so it stays text.
//
// What it costs when this fails: the mark is lost from the picture.
func TestSVGLeavesAMarkedBlockAsText(t *testing.T) {
	t.Parallel()
	want := `<text x="16" y="63">a█` + "\u0301" + `b</text>` + "\n"
	if got := svgBody(t, "a█\u0301b"); got != want {
		t.Errorf("SVG draws\n%swant\n%s", got, want)
	}
}

// A shape in reverse video is drawn in the ground's colour, on a cell of the text's.
//
// What it costs when this fails: a chosen row's bar vanishes into its own ground.
func TestSVGDrawsAShapeInReverseVideo(t *testing.T) {
	t.Parallel()
	want := `<rect x="16" y="48" width="8.4" height="20" shape-rendering="crispEdges" fill="#cd0000"/>` + "\n" +
		`<path d="M16 58h8.4v10h-8.4z" fill="#1e1e1e" shape-rendering="crispEdges"/>` + "\n"
	if got := svgBody(t, "\x1b[31;7m▄"); got != want {
		t.Errorf("SVG draws\n%swant\n%s", got, want)
	}
}
