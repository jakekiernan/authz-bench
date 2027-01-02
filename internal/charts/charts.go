// Package charts writes SVG from results/bench.json using the standard library.
package charts

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakekiernan/authz-bench/internal/bench"
)

// WriteAll regenerates the chart set from a bench report.
func WriteAll(reportPath, outDir string) error {
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		return err
	}
	var rep bench.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := writeLatency(filepath.Join(outDir, "latency_p50.svg"), rep, false); err != nil {
		return err
	}
	if err := writeLatency(filepath.Join(outDir, "latency_p99.svg"), rep, true); err != nil {
		return err
	}
	if err := writeThroughput(filepath.Join(outDir, "throughput.svg"), rep); err != nil {
		return err
	}
	if err := writeLoad(filepath.Join(outDir, "load_ms.svg"), rep); err != nil {
		return err
	}
	if len(rep.Scaling) > 0 {
		if err := writeScaling(filepath.Join(outDir, "scale_depth.svg"), rep, "drive_depth"); err != nil {
			return err
		}
		if err := writeScaling(filepath.Join(outDir, "scale_docs.svg"), rep, "drive_docs"); err != nil {
			return err
		}
	}
	return nil
}

// WriteScale regenerates tuple-curve charts from a scale report.
func WriteScale(reportPath, outDir string) error {
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		return err
	}
	var rep bench.ScaleReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := writeCurve(filepath.Join(outDir, "scale_p99.svg"), "Drive tuple scale p99 (µs, log)", rep, true, func(p bench.ScaleCurvePoint) float64 {
		return p.P99US
	}); err != nil {
		return err
	}
	return writeCurve(filepath.Join(outDir, "scale_heap.svg"), "Drive tuple scale heap (bytes)", rep, false, func(p bench.ScaleCurvePoint) float64 {
		return float64(p.HeapBytes)
	})
}

func writeLatency(path string, rep bench.Report, p99 bool) error {
	title := "Warm check latency p50 (µs)"
	if p99 {
		title = "Warm check latency p99 (µs)"
	}
	var labels []string
	var values []float64
	for _, r := range rep.Results {
		labels = append(labels, r.Domain+"/"+r.Engine)
		if p99 {
			values = append(values, r.Warm.P99)
		} else {
			values = append(values, r.Warm.P50)
		}
	}
	return writeBars(path, title, labels, values)
}

func writeThroughput(path string, rep bench.Report) error {
	var labels []string
	var values []float64
	for _, r := range rep.Results {
		labels = append(labels, r.Domain+"/"+r.Engine)
		values = append(values, r.ThroughputPS)
	}
	return writeBars(path, "Check throughput (checks/s)", labels, values)
}

func writeLoad(path string, rep bench.Report) error {
	var labels []string
	var values []float64
	for _, r := range rep.Results {
		labels = append(labels, r.Domain+"/"+r.Engine)
		values = append(values, r.LoadMS)
	}
	return writeBars(path, "Load time (ms)", labels, values)
}

func writeScaling(path string, rep bench.Report, dimension string) error {
	var labels []string
	var values []float64
	for _, p := range rep.Scaling {
		if p.Dimension != dimension {
			continue
		}
		labels = append(labels, fmt.Sprintf("%s@%d", p.Engine, p.Value))
		values = append(values, p.P50US)
	}
	return writeBars(path, "Drive "+dimension+" p50 (µs)", labels, values)
}

func writeBars(path, title string, labels []string, values []float64) error {
	const (
		width  = 920
		height = 420
		left   = 70
		bottom = 110
		top    = 40
	)
	peak := 1.0
	for _, v := range values {
		if v > peak {
			peak = v
		}
	}
	plotW := width - left - 20
	plotH := height - top - bottom
	barW := 20
	if len(values) > 0 {
		barW = plotW / len(values) * 2 / 3
		if barW < 8 {
			barW = 8
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, width, height, width, height)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	fmt.Fprintf(&b, `<text x="%d" y="24" font-family="sans-serif" font-size="16">%s</text>`, left, escape(title))
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#333"/>`, left, top, left, top+plotH)
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#333"/>`, left, top+plotH, left+plotW, top+plotH)

	for i, v := range values {
		h := int(float64(plotH) * (v / peak))
		x := left + 10 + i*(plotW/max(len(values), 1))
		y := top + plotH - h
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#2b6cb0"/>`, x, y, barW, h)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="sans-serif" font-size="10" transform="rotate(55 %d %d)">%s</text>`,
			x, top+plotH+14, x, top+plotH+14, escape(labels[i]))
	}
	fmt.Fprintf(&b, `<text x="8" y="%d" font-family="sans-serif" font-size="11">%.1f</text>`, top+10, peak)
	b.WriteString(`</svg>`)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func writeCurve(path, title string, rep bench.ScaleReport, logY bool, value func(bench.ScaleCurvePoint) float64) error {
	engines := []string{"rebac", "openfga", "cedar", "opa"}
	colors := map[string]string{
		"rebac":   "#2b6cb0",
		"openfga": "#2f855a",
		"cedar":   "#c05621",
		"opa":     "#6b46c1",
	}
	series := map[string][]bench.ScaleCurvePoint{}
	var targets []int
	seen := map[int]struct{}{}
	peak := 1.0
	for _, p := range rep.Points {
		series[p.Engine] = append(series[p.Engine], p)
		if _, ok := seen[p.Target]; !ok {
			seen[p.Target] = struct{}{}
			targets = append(targets, p.Target)
		}
		if v := value(p); v > peak {
			peak = v
		}
	}

	const (
		width  = 920
		height = 420
		left   = 70
		bottom = 70
		top    = 40
		right  = 140
	)
	plotW := width - left - right
	plotH := height - top - bottom

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, width, height, width, height)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	fmt.Fprintf(&b, `<text x="%d" y="24" font-family="sans-serif" font-size="16">%s</text>`, left, escape(title))
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#333"/>`, left, top, left, top+plotH)
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="#333"/>`, left, top+plotH, left+plotW, top+plotH)

	n := len(targets)
	xAt := func(i int) int {
		if n <= 1 {
			return left + plotW/2
		}
		return left + i*plotW/(n-1)
	}
	yAt := func(v float64) int {
		if !logY {
			return top + plotH - int(float64(plotH)*(v/peak))
		}
		if v < 1 {
			v = 1
		}
		lo := 0.0
		hi := math.Log10(peak)
		if hi <= lo {
			hi = 1
		}
		frac := (math.Log10(v) - lo) / (hi - lo)
		return top + plotH - int(float64(plotH)*frac)
	}
	for i, t := range targets {
		x := xAt(i)
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="sans-serif" font-size="11" text-anchor="middle">%d</text>`, x, top+plotH+18, t)
	}
	for ei, eng := range engines {
		pts := series[eng]
		if len(pts) == 0 {
			continue
		}
		byTarget := map[int]bench.ScaleCurvePoint{}
		for _, p := range pts {
			byTarget[p.Target] = p
		}
		var d strings.Builder
		for i, t := range targets {
			p, ok := byTarget[t]
			if !ok {
				continue
			}
			cmd := "L"
			if d.Len() == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&d, "%s%d %d ", cmd, xAt(i), yAt(value(p)))
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="3" fill="%s"/>`, xAt(i), yAt(value(p)), colors[eng])
		}
		fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="2"/>`, strings.TrimSpace(d.String()), colors[eng])
		ly := top + 16 + ei*16
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="10" height="10" fill="%s"/>`, left+plotW+16, ly, colors[eng])
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="sans-serif" font-size="12">%s</text>`, left+plotW+30, ly+10, escape(eng))
	}
	fmt.Fprintf(&b, `<text x="8" y="%d" font-family="sans-serif" font-size="11">%.1f</text>`, top+10, peak)
	fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="sans-serif" font-size="11">tuples</text>`, left+plotW/2-16, height-12)
	b.WriteString(`</svg>`)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
