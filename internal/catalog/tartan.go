package catalog

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Stripe is one colour in a tartan and how many threads of it there are.
type Stripe struct {
	Colour  string
	Threads int
}

// The dye pots: dark grounds, E_DX Rose, and colours off the hills.
var (
	grounds = []string{"#3b1a2a", "#4a2735", "#2b3a44", "#33402f", "#4b3148", "#5a2536"}
	middles = []string{"#933f53", "#c46b78", "#4f6a7a", "#647a52", "#7d6291", "#a8624a"}
	lines   = []string{"#f3c1c9", "#fff4f6", "#e3b66f", "#a9c7cf", "#e7a3ad", "#c3cf9b"}
)

// Tartan weaves half a sett from a checksum. The same file always gives the same cloth.
func Tartan(sum string) []Stripe {
	b := sha256.Sum256([]byte("tartan:" + sum))
	i := 0
	n := func(m int) int { i++; return int(b[i-1]) % m }
	g, m, l := grounds[n(6)], middles[n(6)], lines[n(6)]
	m2 := middles[n(6)]
	for m2 == m {
		m2 = middles[n(6)]
	}
	s := []Stripe{{g, 10 + n(12)}, {m, 4 + n(9)}, {g, 2 + n(4)}}
	if n(2) == 0 {
		s = append(s, Stripe{l, 1 + n(2)}, Stripe{g, 2 + n(3)})
	}
	s = append(s, Stripe{m2, 5 + n(10)})
	switch n(3) {
	case 0:
		s = append(s, Stripe{g, 2}, Stripe{l, 1}, Stripe{g, 2})
	case 1:
		s = append(s, Stripe{l, 2}, Stripe{m, 3 + n(4)})
	case 2:
		s = append(s, Stripe{g, 3 + n(5)}, Stripe{l, 1 + n(2)})
	}
	return s
}

// sett is the whole repeat: the half, then the half again backwards, turning on its end stripes.
func sett(half []Stripe) []Stripe {
	out := append([]Stripe{}, half...)
	for i := len(half) - 2; i > 0; i-- {
		out = append(out, half[i])
	}
	return out
}

// TartanSVG draws the cloth as a repeating picture, for a page that shows it width by height.
func TartanSVG(id, sum string, width, height int, scale float64) string {
	s := sett(Tartan(sum))
	total := 0
	for _, x := range s {
		total += x.Threads
	}
	size := float64(total) * scale
	var o strings.Builder
	fmt.Fprintf(&o, `<svg class="cloth" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMin slice" aria-hidden="true" focusable="false"><defs>`, width, height)
	// Twill: the crossing threads show on the diagonal.
	fmt.Fprintf(&o, `<pattern id="%s-t" width="4" height="4" patternUnits="userSpaceOnUse"><path d="M-1 1 1-1M0 4 4 0M3 5 5 3" stroke="#fff" stroke-width="1.5"/></pattern>`, id)
	fmt.Fprintf(&o, `<pattern id="%s-w" width="%.1f" height="%.1f" patternUnits="userSpaceOnUse">`, id, size, size)
	bands := func(f string) {
		at := 0.0
		for _, x := range s {
			w := float64(x.Threads) * scale
			fmt.Fprintf(&o, f, at, w+0.3, x.Colour)
			at += w
		}
	}
	bands(`<rect x="%.1f" width="%.1f" height="100%%" fill="%s"/>`)
	o.WriteString(`</pattern>`)
	fmt.Fprintf(&o, `<pattern id="%s-h" width="%.1f" height="%.1f" patternUnits="userSpaceOnUse">`, id, size, size)
	bands(`<rect y="%.1f" height="%.1f" width="100%%" fill="%s"/>`)
	fmt.Fprintf(&o, `</pattern><mask id="%s-m"><rect width="100%%" height="100%%" fill="#000"/><rect width="100%%" height="100%%" fill="url(#%s-t)"/></mask></defs>`, id, id)
	fmt.Fprintf(&o, `<rect width="100%%" height="100%%" fill="url(#%s-w)"/><g mask="url(#%s-m)"><rect width="100%%" height="100%%" fill="url(#%s-h)"/></g></svg>`, id, id, id)
	return o.String()
}

// Threads is the cloth as a grid of colours, for drawing it in a terminal.
func Threads(sum string, width, height int) [][]string {
	var t []string
	for _, x := range sett(Tartan(sum)) {
		for range x.Threads {
			t = append(t, x.Colour)
		}
	}
	out := make([][]string, height)
	for y := range out {
		out[y] = make([]string, width)
		for x := range out[y] {
			if (x+y)%3 == 0 { // where the crossing thread comes over the top
				out[y][x] = t[y*2%len(t)]
			} else {
				out[y][x] = t[x%len(t)]
			}
		}
	}
	return out
}
