//go:build js && wasm

// Package main is the knob grid drawn in the page's DOM from Go, the way
// chaosrack draws its panel: a knob is a .knobwrap holding a .value-dial of
// LED ticks and a .knob with its .knob-ptr, its readout a dot-matrix SVG of
// two paths. Each frame turns every pointer by its --a property, lights every
// ring by its data-lit attribute and rewrites every readout's paths, as
// chaosrack's turnStyle, lightRing and setDotText do. ?bench=N reports the
// frame statistics after N seconds.
package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"github.com/0magnet/audioprism-go/pkg/framestats"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// panelCSS is chaosrack's panel.css for these parts, sized for a cell of the
// grid: the knob, its gradient-drawn pointer, the fine disc, the LED ring and
// the dot-matrix window.
const panelCSS = `
html,body{margin:0;background:#14181c;overflow:hidden;}
#panel{display:grid;grid-template-columns:repeat(%[1]d,1fr);grid-template-rows:repeat(%[2]d,1fr);width:%[3]dpx;height:%[4]dpx;
  --led-col:#ff3b30;--led-glow:#ff2a20;--led-bg:#170000;--led-bd:#3a0000;}
.punit{position:relative;display:flex;flex-direction:column;align-items:center;padding-top:%[5]gpx;box-sizing:border-box;}
.dmdwin{display:inline-flex;background:var(--led-bg);border:1px solid var(--led-bd);border-radius:2px;box-shadow:inset 0 0 3px rgba(0,0,0,0.85);padding:1px %[6]gpx;--dmd-pitch:%[7]gpx;}
.dmd{display:block;height:calc(7*var(--dmd-pitch));width:auto;}
.dmd .dmd-on{fill:var(--led-col);filter:drop-shadow(0 0 0.6px var(--led-glow));}
.dmd .dmd-off{fill:var(--led-col);opacity:0.07;}
.knobwrap{position:absolute;left:calc(50%% - %[8]gpx);top:%[9]gpx;width:%[10]gpx;height:%[10]gpx;display:flex;align-items:center;justify-content:center;}
.knob-dial{position:absolute;left:0;top:0;width:100%%;height:100%%;pointer-events:none;z-index:0;}
.value-dial .vdial-tick{position:absolute;width:%[11]gpx;height:%[11]gpx;border-radius:50%%;background:var(--led-bg);box-shadow:inset 0 0 0 1px var(--led-bd);}
.knob{display:block;position:relative;width:%[12]gpx;height:%[12]gpx;border-radius:50%%;background:radial-gradient(circle at 35%% 28%%,#888,#3a3a3a 68%%,#222);border:1px solid #111;box-shadow:0 1px 2px #000,inset 0 1px 1px #9a9a9a,inset 0 -2px 3px #000;z-index:1;}
.knob-ptr{--a:0deg;--plen:%[13]gpx;--pw:2px;--pg:3px;--pcol:#f0f0f0;--pglow:#fff;position:absolute;left:50%%;top:50%%;width:calc(2*(var(--plen) + var(--pg)));height:calc(2*(var(--plen) + var(--pg)));transform:translate(-50%%,-50%%);background:linear-gradient(calc(var(--a) + 90deg),transparent calc(50%% - var(--pw)/2 - var(--pg)),color-mix(in srgb,var(--pglow) 55%%,transparent) calc(50%% - var(--pw)/2),var(--pcol) calc(50%% - var(--pw)/2) calc(50%% + var(--pw)/2),color-mix(in srgb,var(--pglow) 55%%,transparent) calc(50%% + var(--pw)/2),transparent calc(50%% + var(--pw)/2 + var(--pg)));--pmask:conic-gradient(from calc(var(--a) - 90deg),#000 0 180deg,transparent 0),radial-gradient(closest-side,#000 calc(100%% - var(--pg)),transparent);-webkit-mask-image:var(--pmask);mask-image:var(--pmask);-webkit-mask-composite:source-in;mask-composite:intersect;pointer-events:none;z-index:3;}
.knob-fine{position:absolute;left:50%%;top:50%%;width:%[14]gpx;height:%[14]gpx;transform:translate(-50%%,-50%%);border-radius:50%%;background:radial-gradient(circle at 35%% 30%%,#9a9a9a,#484848 72%%);border:1px solid #171717;box-shadow:inset 0 1px 1px #b8b8b8,0 1px 1px #000;z-index:2;}
`

// dialBox is the side of the square the LED ring is drawn in.
const dialBox = 2*knobgrid.LEDRadius + knobgrid.LEDDiameter

func pageCSS() string {
	var b strings.Builder
	fmt.Fprintf(&b, panelCSS, knobgrid.Columns, knobgrid.Rows, knobgrid.Width, knobgrid.Height,
		knobgrid.ReadoutTop, knobgrid.ReadoutPad, knobgrid.ReadoutPitch,
		dialBox/2, knobgrid.KnobCenterY-dialBox/2, dialBox, knobgrid.LEDDiameter,
		knobgrid.KnobDiameter, knobgrid.PointerOuter-1, knobgrid.FineDiameter)
	// The lit LEDs, named in the dial's data-lit, as chaosrack's panel.css
	// lights them ("THE LED RING").
	for k := range knobgrid.LEDs {
		if k > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `.value-dial[data-lit~="%d"]>.vdial-tick:nth-of-type(%d)`, k, k+1)
	}
	b.WriteString("{background:var(--led-col);box-shadow:0 0 4px var(--led-glow);}\n")
	return b.String()
}

// controlMarkup is one control, as chaosrack's dotDisplay, makeKnob and
// addValueDial build it.
func controlMarkup(b *strings.Builder) {
	lit, dark := knobgrid.ReadoutPaths("")
	fmt.Fprintf(b, `<div class="punit dmdcell ledring"><span class="dmdwin dmdval" data-chars="%d">`+
		`<svg class="dmd" viewBox="0 0 %d 7" aria-label=""><path class="dmd-off" d="%s"></path><path class="dmd-on" d="%s"></path></svg></span>`+
		`<span class="knobwrap has-dial"><span class="knob-dial value-dial" data-lit="">`,
		knobgrid.ReadoutChars, knobgrid.ReadoutDotsWide, dark, lit)
	off := 100 * knobgrid.LEDRadius / dialBox
	for k := range knobgrid.LEDs {
		d := knobgrid.LEDDegrees(k)
		r := d * math.Pi / 180
		x := 50 + off*math.Sin(r)
		y := 50 - off*math.Cos(r)
		fmt.Fprintf(b, `<span class="vdial-tick" style="left:%.1f%%;top:%.1f%%;transform:translate(-50%%,-50%%) rotate(%.1fdeg)"></span>`, x, y, d)
	}
	b.WriteString(`</span><span class="knob knobb"><i class="knob-ptr"></i><span class="knob-fine"></span></span></span></div>`)
}

// control is what a frame writes to: the pointer's style, the dial, and the
// readout's SVG and its two paths, looked up once.
type control struct {
	pointerStyle, dial, svg, dotsLit, dotsDark js.Value
}

func main() {
	page := js.Global()
	doc := page.Get("document")
	style := doc.Call("createElement", "style")
	style.Set("textContent", pageCSS())
	doc.Get("head").Call("appendChild", style)

	var markup strings.Builder
	for range knobgrid.Count {
		controlMarkup(&markup)
	}
	panel := doc.Call("createElement", "div")
	panel.Set("id", "panel")
	panel.Set("innerHTML", markup.String())
	doc.Get("body").Call("appendChild", panel)

	controls := make([]control, knobgrid.Count)
	cells := panel.Get("children")
	for i := range controls {
		cell := cells.Index(i)
		controls[i] = control{
			pointerStyle: cell.Call("querySelector", ".knob-ptr").Get("style"),
			dial:         cell.Call("querySelector", ".value-dial"),
			svg:          cell.Call("querySelector", "svg"),
			dotsLit:      cell.Call("querySelector", ".dmd-on"),
			dotsDark:     cell.Call("querySelector", ".dmd-off"),
		}
	}

	benchSeconds := 0
	query := page.Get("URLSearchParams").New(page.Get("location").Get("search"))
	if v := query.Call("get", "bench"); !v.IsNull() {
		if n, err := strconv.Atoi(v.String()); err == nil {
			benchSeconds = n
		}
	}
	var (
		stats   = framestats.Recorder{Warmup: time.Second}
		started time.Time
		frame   js.Func
	)
	frame = js.FuncOf(func(js.Value, []js.Value) any {
		now := time.Now()
		if started.IsZero() {
			started = now
		}
		seconds := now.Sub(started).Seconds()
		for i, c := range controls {
			v := knobgrid.Value(i, seconds)
			c.pointerStyle.Call("setProperty", "--a", strconv.FormatFloat(knobgrid.PointerDegrees(v), 'f', 1, 64)+"deg")
			c.dial.Call("setAttribute", "data-lit", knobgrid.LitList(v))
			text := knobgrid.Readout(v)
			lit, dark := knobgrid.ReadoutPaths(text)
			c.svg.Call("setAttribute", "aria-label", text)
			c.dotsLit.Call("setAttribute", "d", lit)
			c.dotsDark.Call("setAttribute", "d", dark)
		}
		stats.Frame(now, 0)
		if benchSeconds > 0 && now.Sub(started) >= stats.Warmup+time.Duration(benchSeconds)*time.Second {
			rep := stats.Report("dom-wasm")
			rep.Scene = "knobs"
			rep.PublishToPage()
			benchSeconds = -1
		}
		page.Call("requestAnimationFrame", frame)
		return nil
	})
	page.Call("requestAnimationFrame", frame)
	select {}
}
