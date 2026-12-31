package report

import (
	"fmt"
	"strings"

	"github.com/recess/game-server/internal/bot/bench"
)

// severity is the ordinal ramp of the mistake chart, from agreeing with the
// reference to the largest mistakes. One hue that darkens (lightens in the
// dark theme) with size, and every bucket is named in the legend and in
// each segment's tooltip, so the order never rests on hue alone.
var severity = []struct{ light, dark string }{
	{"#cfd6dd", "#3a4048"},
	{"#fdd0a2", "#6e4421"},
	{"#fd9a4e", "#a85a1c"},
	{"#e6550d", "#e6550d"},
	{"#8c2d04", "#ff9a5c"},
}

// MistakeRow is one configuration's bar: the share of its decisions in each
// bucket of MistakeBuckets.
type MistakeRow struct {
	Name    string
	Samples int
	Shares  []float64
}

// MistakeChart is a 100% stacked bar per configuration.
type MistakeChart struct {
	Title string
	Rows  []MistakeRow
}

// MistakeBuckets names the bars' segments, in order.
func MistakeBuckets() []string {
	t := bench.MistakeThresholds
	pct := func(v float64) string { return fmt.Sprintf("%.0f%%", 100*v) }
	out := []string{"agrees", "under " + pct(t[0])}
	for k := 1; k < len(t); k++ {
		out = append(out, pct(t[k-1])+" to "+pct(t[k]))
	}
	return append(out, pct(t[len(t)-1])+" or more")
}

// mistakeShares splits a configuration's decisions into MistakeBuckets.
func mistakeShares(m bench.MistakeStats) []float64 {
	if m.Samples == 0 || len(m.Over) != len(bench.MistakeThresholds) {
		return nil
	}
	out := []float64{m.AgreeRate, 1 - m.AgreeRate - m.Over[0]}
	for k := 1; k < len(m.Over); k++ {
		out = append(out, m.Over[k-1]-m.Over[k])
	}
	out = append(out, m.Over[len(m.Over)-1])
	for i, v := range out {
		// Shares come rounded from the results file; keep their sum at 1
		// without negative slivers.
		out[i] = max(v, 0)
	}
	return out
}

func mistakeChart(game string, r bench.Result) (MistakeChart, bool) {
	c := MistakeChart{Title: game + ": mistake size per decision (share of evaluated decisions)"}
	for _, m := range r.Mistakes {
		if s := mistakeShares(m); s != nil {
			c.Rows = append(c.Rows, MistakeRow{Name: m.Name, Samples: m.Samples, Shares: s})
		}
	}
	return c, len(c.Rows) > 0
}

// SVG renders the chart, themed like Chart.SVG.
func (c MistakeChart) SVG() string {
	const (
		w      = 760.0
		labelW = 210.0
		barX   = labelW + 10
		barW   = w - barX - 64
		rowH   = 28.0
		barH   = 18.0
		topY   = 74.0
	)
	buckets := MistakeBuckets()
	h := topY + float64(len(c.Rows))*rowH + 36
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`+"\n",
		w, h, w, h, esc(c.Title))
	b.WriteString("<style>\n:root{--surface:#ffffff;--text:#191919;--muted:#666666;--grid:#e6e6e6;")
	for i, s := range severity {
		fmt.Fprintf(&b, "--m%d:%s;", i, s.light)
	}
	b.WriteString("}\n@media (prefers-color-scheme: dark){:root{--surface:#0d1117;--text:#efefef;--muted:#9c9c9c;--grid:#30363d;")
	for i, s := range severity {
		fmt.Fprintf(&b, "--m%d:%s;", i, s.dark)
	}
	b.WriteString("}}\n")
	b.WriteString("text{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;fill:var(--text);font-size:12px}\n")
	b.WriteString(".muted{fill:var(--muted)}.title{font-size:15px;font-weight:600}\n</style>\n")
	fmt.Fprintf(&b, `<title>%s</title>`+"\n", esc(c.Title))
	b.WriteString(`<rect width="100%" height="100%" fill="var(--surface)"/>` + "\n")
	fmt.Fprintf(&b, `<text x="16" y="24" class="title">%s</text>`+"\n", esc(c.Title))

	// Legend, in bucket order.
	x := barX
	for i, name := range buckets {
		fmt.Fprintf(&b, `<rect x="%.1f" y="40" width="12" height="12" fill="var(--m%d)"/>`+"\n", x, i)
		fmt.Fprintf(&b, `<text x="%.1f" y="50">%s</text>`+"\n", x+16, esc(name))
		x += 16 + float64(len(name))*6.6 + 18
	}

	// Gridlines at every quarter.
	for q := 0; q <= 4; q++ {
		gx := barX + barW*float64(q)/4
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="var(--grid)" stroke-width="1"/>`+"\n",
			gx, topY-6, gx, topY+float64(len(c.Rows))*rowH)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" class="muted">%d%%</text>`+"\n",
			gx, topY+float64(len(c.Rows))*rowH+16, q*25)
	}

	for r, row := range c.Rows {
		y := topY + float64(r)*rowH
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="end">%s</text>`+"\n", labelW, y+barH/2+4, esc(truncate(row.Name, 30)))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" class="muted">n=%d</text>`+"\n", barX+barW+6, y+barH/2+4, row.Samples)
		total := 0.0
		for _, s := range row.Shares {
			total += s
		}
		if total <= 0 {
			continue
		}
		sx := barX
		for i, s := range row.Shares {
			sw := barW * s / total
			if sw <= 0 {
				continue
			}
			// A thin surface-coloured stroke separates neighbouring
			// segments whose colours are close.
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="var(--m%d)" stroke="var(--surface)" stroke-width="1"><title>%s, %s: %.1f%%</title></rect>`+"\n",
				sx, y, sw, barH, i, esc(row.Name), esc(buckets[i]), 100*s)
			sx += sw
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func writeMistakes(b *strings.Builder, r bench.Result, chart string) {
	if len(r.Mistakes) == 0 || r.MistakeConfig == nil {
		return
	}
	mc := r.MistakeConfig
	samples, evalMS, thinkMS := 0, 0.0, 0.0
	for _, g := range r.Games {
		samples += len(g.Mistakes)
		evalMS += g.EvalMS
		for _, t := range g.ThinkMS {
			thinkMS += t
		}
	}
	b.WriteString("### Mistakes\n\n")
	sampling := "every decision"
	if mc.Every > 1 {
		sampling = fmt.Sprintf("one decision in %d of each seat", mc.Every)
	}
	if mc.GameFraction > 0 && mc.GameFraction < 1 {
		sampling += fmt.Sprintf(", in %.0f%% of the games", 100*mc.GameFraction)
	}
	ref := fmt.Sprintf("`%s` profile, %d iterations", mc.Profile, mc.Iterations)
	if mc.Determinizations > 0 {
		ref += fmt.Sprintf(", %d determinizations", mc.Determinizations)
	}
	if mc.ExplorationC > 0 {
		ref += fmt.Sprintf(", C %.2g", mc.ExplorationC)
	}
	fmt.Fprintf(b, "Reference: %s. Evaluated %s: %d decisions, %s of reference time (%s of bot thinking).\n\n",
		ref, sampling, samples, durationNote(evalMS/1000), durationNote(thinkMS/1000))
	fmt.Fprintf(b, "![Mistake size per configuration](%s)\n\n", chart)
	b.WriteString("Mean is the clipped mistake; Unclipped keeps the negative differences of near ties, so the gap between them is roughly the noise.\n\n")
	b.WriteString("| Configuration | Decisions | Agrees | Mean | 95% interval | Unclipped | Median | p90 |")
	for _, t := range bench.MistakeThresholds {
		fmt.Fprintf(b, " >= %.0f%% |", 100*t)
	}
	b.WriteString("\n|---|---:|---:|---:|---|---:|---:|---:|")
	for range bench.MistakeThresholds {
		b.WriteString("---:|")
	}
	b.WriteString("\n")
	for _, m := range r.Mistakes {
		if m.Samples == 0 {
			continue
		}
		fmt.Fprintf(b, "| `%s` | %d | %.0f%% | %.1f%% | %.1f%% to %.1f%% | %.1f%% | %.1f%% | %.1f%% |", m.Name, m.Samples,
			100*m.AgreeRate, 100*m.Mean, 100*m.MeanLow, 100*m.MeanHigh, noNegZero(100*m.SignedMean), 100*m.Median, 100*m.P90)
		for _, o := range m.Over {
			fmt.Fprintf(b, " %.0f%% |", 100*o)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

// noNegZero maps a value that prints as -0.0 to 0.
func noNegZero(v float64) float64 {
	if v > -0.05 && v < 0.05 {
		return 0
	}
	return v
}

func writeBehaviour(b *strings.Builder, r bench.Result) {
	if len(r.Metrics) == 0 || len(r.Behaviour) == 0 {
		return
	}
	b.WriteString("### Behaviour\n\n")
	b.WriteString("| Configuration |")
	for _, m := range r.Metrics {
		fmt.Fprintf(b, " %s |", m.Label)
	}
	b.WriteString("\n|---|")
	for range r.Metrics {
		b.WriteString("---:|")
	}
	b.WriteString("\n")
	for _, s := range r.Behaviour {
		if s.Games == 0 {
			continue
		}
		fmt.Fprintf(b, "| `%s` |", s.Name)
		for _, m := range r.Metrics {
			v, ok := s.Values[m.Name]
			switch {
			case !ok:
				b.WriteString(" |")
			case m.Percent:
				fmt.Fprintf(b, " %.1f%% |", 100*v)
			default:
				fmt.Fprintf(b, " %.2f |", v)
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}
