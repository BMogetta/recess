// Package report turns committed benchmark results into SVG charts and the
// benchmarks README, with no dependency beyond the standard library. The
// committed JSON stays the source of truth: everything here is regenerated
// from it.
package report

import (
	"fmt"
	"html"
	"math"
	"strings"
)

// palette is the categorical order for series, light and dark steps. The
// order is part of the color-vision safety (adjacent hues stay apart), so
// series take slots in order and never cycle: a chart shows at most
// len(palette) series.
var palette = []struct{ light, dark string }{
	{"#257de0", "#338ced"},
	{"#f47230", "#e76624"},
	{"#00b894", "#00a888"},
	{"#f2a600", "#d28e05"},
	{"#ee7fac", "#e24d8b"},
	{"#008a17", "#0aac23"},
	{"#6a4ce2", "#9887ef"},
	{"#ec4647", "#eb6263"},
}

// MaxSeries is how many series one chart draws.
var MaxSeries = len(palette)

// Point is one value with its interval.
type Point struct {
	X, Y, Low, High float64
}

// Series is one line of a chart.
type Series struct {
	Name   string
	Points []Point
	// Dashed draws a horizontal reference line at the first point's Y
	// instead of a line through points (the anchors in a budget chart).
	Reference bool
}

// Chart is a line chart with interval bands.
type Chart struct {
	Title, XLabel, YLabel string
	// XTicks labels positions on the x axis; when empty, ticks are
	// computed from the data.
	XTicks []Tick
	LogX   bool
	Series []Series
}

// Tick is an axis label at a position.
type Tick struct {
	At    float64
	Label string
}

const (
	width   = 760.0
	height  = 380.0
	left    = 64.0
	right   = 190.0 // room for the legend
	top     = 44.0
	bottom  = 64.0
	plotW   = width - left - right
	plotH   = height - top - bottom
	legendX = width - right + 20
)

// SVG renders the chart. Colors come from CSS custom properties with a
// prefers-color-scheme override, so the file reads in GitHub's light and
// dark themes.
func (c Chart) SVG() string {
	series := c.Series
	if len(series) > MaxSeries {
		series = series[:MaxSeries]
	}
	xmin, xmax, ymin, ymax := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, s := range series {
		for _, p := range s.Points {
			if !s.Reference {
				xmin, xmax = math.Min(xmin, c.fx(p.X)), math.Max(xmax, c.fx(p.X))
			}
			ymin, ymax = math.Min(ymin, math.Min(p.Low, p.Y)), math.Max(ymax, math.Max(p.High, p.Y))
		}
	}
	for _, t := range c.XTicks {
		xmin, xmax = math.Min(xmin, c.fx(t.At)), math.Max(xmax, c.fx(t.At))
	}
	if math.IsInf(xmin, 0) {
		xmin, xmax = 0, 1
	}
	if math.IsInf(ymin, 0) {
		ymin, ymax = 0, 1
	}
	if xmax == xmin {
		xmin, xmax = xmin-1, xmax+1
	}
	// Pad the x range so end points and their whiskers clear the axes.
	padX := (xmax - xmin) * 0.06
	xmin, xmax = xmin-padX, xmax+padX
	yticks := niceTicks(ymin, ymax, 6)
	ymin, ymax = math.Min(ymin, yticks[0]), math.Max(ymax, yticks[len(yticks)-1])

	px := func(x float64) float64 { return left + (c.fx(x)-xmin)/(xmax-xmin)*plotW }
	py := func(y float64) float64 { return top + (ymax-y)/(ymax-ymin)*plotH }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`+"\n",
		width, height, width, height, esc(c.Title))
	b.WriteString("<style>\n:root{--surface:#ffffff;--text:#191919;--muted:#666666;--grid:#e6e6e6;")
	for i, p := range palette {
		fmt.Fprintf(&b, "--s%d:%s;", i, p.light)
	}
	b.WriteString("}\n@media (prefers-color-scheme: dark){:root{--surface:#0d1117;--text:#efefef;--muted:#9c9c9c;--grid:#30363d;")
	for i, p := range palette {
		fmt.Fprintf(&b, "--s%d:%s;", i, p.dark)
	}
	b.WriteString("}}\n")
	b.WriteString("text{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;fill:var(--text);font-size:12px}\n")
	b.WriteString(".muted{fill:var(--muted)}.title{font-size:15px;font-weight:600}\n</style>\n")
	fmt.Fprintf(&b, `<title>%s</title>`+"\n", esc(c.Title))
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="var(--surface)"/>`+"\n")
	fmt.Fprintf(&b, `<text x="%.0f" y="24" class="title">%s</text>`+"\n", left, esc(c.Title))

	// Grid and y axis.
	for _, t := range yticks {
		y := py(t)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="var(--grid)" stroke-width="1"/>`+"\n", left, y, left+plotW, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end" class="muted">%s</text>`+"\n", left-8, y+4, formatTick(t))
	}
	fmt.Fprintf(&b, `<text transform="translate(16 %.1f) rotate(-90)" text-anchor="middle" class="muted">%s</text>`+"\n", top+plotH/2, esc(c.YLabel))

	// X axis.
	xticks := c.XTicks
	if len(xticks) == 0 {
		xticks = c.autoXTicks(xmin+padX, xmax-padX)
	}
	for _, t := range xticks {
		x := px(t.At)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="var(--grid)" stroke-width="1"/>`+"\n", x, top+plotH, x, top+plotH+5)
		for k, line := range strings.Split(t.Label, "\n") {
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" class="muted">%s</text>`+"\n", x, top+plotH+19+float64(k)*14, esc(line))
		}
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" class="muted">%s</text>`+"\n", left+plotW/2, height-8, esc(c.XLabel))

	// Series sharing an x (one run, or equal budgets) are dodged a few
	// pixels apart so their whiskers do not hide each other.
	lines := 0
	for _, s := range series {
		if !s.Reference {
			lines++
		}
	}
	slot := 0
	for i, s := range series {
		color := fmt.Sprintf("var(--s%d)", i)
		if len(s.Points) == 0 {
			continue
		}
		offset := (float64(slot) - float64(lines-1)/2) * 7
		if !s.Reference {
			slot++
		}
		sx := func(x float64) float64 { return px(x) + offset }
		if s.Reference {
			y := py(s.Points[0].Y)
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="6 4"><title>%s: %s</title></line>`+"\n",
				left, y, left+plotW, y, color, esc(s.Name), formatTick(s.Points[0].Y))
			continue
		}
		if len(s.Points) > 1 {
			var band []string
			for _, p := range s.Points {
				band = append(band, fmt.Sprintf("%.1f,%.1f", sx(p.X), py(p.High)))
			}
			for k := len(s.Points) - 1; k >= 0; k-- {
				p := s.Points[k]
				band = append(band, fmt.Sprintf("%.1f,%.1f", sx(p.X), py(p.Low)))
			}
			fmt.Fprintf(&b, `<polygon points="%s" fill="%s" fill-opacity="0.15" stroke="none"/>`+"\n", strings.Join(band, " "), color)
			var line []string
			for _, p := range s.Points {
				line = append(line, fmt.Sprintf("%.1f,%.1f", sx(p.X), py(p.Y)))
			}
			fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="%s" stroke-width="2" stroke-linejoin="round"/>`+"\n", strings.Join(line, " "), color)
		}
		for _, p := range s.Points {
			x := sx(p.X)
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="1.5"/>`+"\n", x, py(p.Low), x, py(p.High), color)
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="4" fill="%s" stroke="var(--surface)" stroke-width="2"><title>%s: %s [%s, %s]</title></circle>`+"\n",
				x, py(p.Y), color, esc(s.Name), formatTick(p.Y), formatTick(p.Low), formatTick(p.High))
		}
	}

	// Legend: identity never rests on color alone.
	for i, s := range series {
		y := top + 8 + float64(i)*20
		color := fmt.Sprintf("var(--s%d)", i)
		if s.Reference {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="6 4"/>`+"\n", legendX, y, legendX+18, y, color)
		} else {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s" stroke-width="2"/>`+"\n", legendX, y, legendX+18, y, color)
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="4" fill="%s"/>`+"\n", legendX+9, y, color)
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f">%s</text>`+"\n", legendX+26, y+4, esc(truncate(s.Name, 22)))
	}
	if len(c.Series) > len(series) {
		y := top + 8 + float64(len(series))*20
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="muted">+%d more in the table</text>`+"\n", legendX, y+4, len(c.Series)-len(series))
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// fx maps a data x to the axis scale.
func (c Chart) fx(x float64) float64 {
	if c.LogX {
		return math.Log10(math.Max(x, 1e-9))
	}
	return x
}

func (c Chart) autoXTicks(lo, hi float64) []Tick {
	if c.LogX {
		var out []Tick
		for e := math.Floor(lo); e <= math.Ceil(hi); e++ {
			for _, m := range []float64{1, 2, 5} {
				v := m * math.Pow(10, e)
				if f := math.Log10(v); f >= lo-1e-9 && f <= hi+1e-9 {
					out = append(out, Tick{At: v, Label: formatTick(v)})
				}
			}
		}
		if len(out) == 0 {
			v := math.Pow(10, lo)
			out = append(out, Tick{At: v, Label: formatTick(v)})
		}
		return out
	}
	var out []Tick
	for _, v := range niceTicks(lo, hi, 6) {
		out = append(out, Tick{At: v, Label: formatTick(v)})
	}
	return out
}

// niceTicks returns about n round tick values covering [lo, hi].
func niceTicks(lo, hi float64, n int) []float64 {
	if hi <= lo {
		lo, hi = lo-1, hi+1
	}
	raw := (hi - lo) / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	step := mag
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*mag >= raw {
			step = m * mag
			break
		}
	}
	var out []float64
	for v := math.Floor(lo/step) * step; v <= hi+step*1e-9; v += step {
		out = append(out, math.Round(v/step)*step)
	}
	if out[len(out)-1] < hi {
		out = append(out, out[len(out)-1]+step)
	}
	return out
}

func formatTick(v float64) string {
	if math.Abs(v) >= 100 || v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	if math.Abs(v) >= 1 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func esc(s string) string { return html.EscapeString(s) }
