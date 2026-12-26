package main

import (
	"fmt"
	"html"
	"slices"
	"strings"
)

// barsSVG draws values as bars in a 600x260 viewBox. It sets no width or
// height, so the element that shows it decides the size.
func barsSVG(title string, values []int) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 260" font-family="system-ui, sans-serif">`)
	fmt.Fprintf(&b, `<text x="20" y="24" font-size="18">%s</text>`, html.EscapeString(title))
	if len(values) == 0 {
		b.WriteString(`</svg>`)
		return b.String()
	}
	top := max(slices.Max(values), 1)
	w := 560 / len(values)
	for i, v := range values {
		h := max(v, 0) * 190 / top
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#4a7"/>`, 20+i*w, 230-h, max(w-8, 1), h)
		fmt.Fprintf(&b, `<text x="%d" y="250" font-size="14">%d</text>`, 20+i*w, v)
	}
	b.WriteString(`</svg>`)
	return b.String()
}
