# uitest/uisvg

Draws a screen as an SVG in a `ui` theme's own colours.

    go get github.com/birdtable/go-console

- **Built on:** `ui` and `uitest`.
- **Adds:** `SVGTheme`, which draws each colour equal to a role's dark half as its light half on the light ground, and `SVGLight`, which is go-console's own roles.
- **The program configures:** its theme, and a map of its own colours after it.

It is a package of its own because `uitest` cannot name `ui`: `ui`'s tests drive their screens with `uitest`. The API is on [pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-console/uitest/uisvg). The [root README](../../README.md) says what the module is for, and v0 means the API may change between minor versions.
