// Package knobgrid is the knob grid benchmark scene: a panel of controls in
// the style of chaosrack's bank, each a knob with a pointer, an LED ring lit
// up to its value and a dot-matrix readout of it. Every value moves every
// frame, as a function of time alone, so every frontend shows the same panel
// at the same moment.
package knobgrid

import (
	"math"
	"strconv"
	"strings"
)

// The panel: Columns by Rows controls filling Width by Height pixels.
const (
	Columns = 25
	Rows    = 12
	Count   = Columns * Rows
	Width   = 1280
	Height  = 720
)

// CellWidth and CellHeight are one control's share of the panel.
const (
	CellWidth  = float64(Width) / Columns
	CellHeight = float64(Height) / Rows
)

// Geometry of one control, in pixels from its cell's top left corner.
const (
	ReadoutChars  = 4
	ReadoutPitch  = 1.5
	ReadoutTop    = 4.0
	ReadoutPad    = 3.0
	KnobCenterY   = 37.0
	KnobDiameter  = 22.0
	FineDiameter  = 10.0
	PointerInner  = 5.0
	PointerOuter  = 10.0
	PointerWidth  = 2.0
	LEDs          = 15
	LEDRadius     = 16.5
	LEDDiameter   = 3.5
	SweepDegrees  = 270.0
	charPitchDots = 6
)

// ReadoutDotsWide is how many dots wide a readout is: five a character and
// one between characters, as dotmatrix in chaosrack draws them.
const ReadoutDotsWide = ReadoutChars*charPitchDots - 1

// CellOrigin is the top left corner of control i.
func CellOrigin(i int) (x, y float64) {
	return float64(i%Columns) * CellWidth, float64(i/Columns) * CellHeight
}

func frac(x float64) float64 { return x - math.Floor(x) }

// Value is control i's value at seconds into the run, in [0, 1]. Each control
// swings at its own rate, between 0.05 and 0.5 Hz, from its own phase.
func Value(i int, seconds float64) float64 {
	rate := 0.05 + 0.45*frac(float64(i)*0.6180339887)
	phase := frac(float64(i) * 0.7548776662)
	return 0.5 + 0.5*math.Sin(2*math.Pi*(rate*seconds+phase))
}

// PointerDegrees is where the knob points for v, clockwise from straight up,
// across a 270 degree sweep.
func PointerDegrees(v float64) float64 { return -SweepDegrees/2 + SweepDegrees*v }

// LEDDegrees is where LED k of the ring sits, clockwise from straight up.
func LEDDegrees(k int) float64 {
	return -SweepDegrees/2 + SweepDegrees*float64(k)/float64(LEDs-1)
}

// LitThrough is the last LED lit for v: the ring lights from the first LED
// up to and including this one.
func LitThrough(v float64) int { return int(math.Round(v * (LEDs - 1))) }

// LitList is LitThrough as chaosrack writes it into a dial's data-lit
// attribute: the lit LEDs' indices, space separated.
func LitList(v float64) string {
	var b strings.Builder
	for k := 0; k <= LitThrough(v); k++ {
		if k > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Itoa(k))
	}
	return b.String()
}

// Readout is what the display says for v: 0 to 99.9, ReadoutChars wide.
func Readout(v float64) string {
	text := ReadoutText(v)
	return string(text[:])
}

// ReadoutText is Readout without allocating, for a frame that must not.
func ReadoutText(v float64) [ReadoutChars]byte {
	var digits [16]byte
	s := strconv.AppendFloat(digits[:0], v*99.9, 'f', 1, 64)
	var text [ReadoutChars]byte
	pad := max(0, ReadoutChars-len(s))
	for i := range text {
		text[i] = ' '
		if i >= pad && i-pad < len(s) {
			text[i] = s[i-pad]
		}
	}
	return text
}

// glyphs is the HD44780 5x7 font for what a readout says, as chaosrack's
// dotmatrix has it: a row a byte, the leftmost dot the highest of five bits.
var glyphs = map[byte][7]uint8{
	'0': {0b01110, 0b10001, 0b10011, 0b10101, 0b11001, 0b10001, 0b01110},
	'1': {0b00100, 0b01100, 0b00100, 0b00100, 0b00100, 0b00100, 0b01110},
	'2': {0b01110, 0b10001, 0b00001, 0b00010, 0b00100, 0b01000, 0b11111},
	'3': {0b11111, 0b00010, 0b00100, 0b00010, 0b00001, 0b10001, 0b01110},
	'4': {0b00010, 0b00110, 0b01010, 0b10010, 0b11111, 0b00010, 0b00010},
	'5': {0b11111, 0b10000, 0b11110, 0b00001, 0b00001, 0b10001, 0b01110},
	'6': {0b00110, 0b01000, 0b10000, 0b11110, 0b10001, 0b10001, 0b01110},
	'7': {0b11111, 0b00001, 0b00010, 0b00100, 0b01000, 0b01000, 0b01000},
	'8': {0b01110, 0b10001, 0b10001, 0b01110, 0b10001, 0b10001, 0b01110},
	'9': {0b01110, 0b10001, 0b10001, 0b01111, 0b00001, 0b00010, 0b01100},
	'.': {0b00000, 0b00000, 0b00000, 0b00000, 0b00000, 0b01100, 0b01100},
	'-': {0b00000, 0b00000, 0b00000, 0b11111, 0b00000, 0b00000, 0b00000},
}

// ReadoutDots calls dot for every dot of a readout saying text, in dot units
// from the display's top left, and whether it is lit.
func ReadoutDots(text string, dot func(x, y int, lit bool)) {
	for c := range ReadoutChars {
		var g [7]uint8
		if c < len(text) {
			g = glyphs[text[c]]
		}
		for row := range 7 {
			for col := range 5 {
				dot(c*charPitchDots+col, row, g[row]&(1<<(4-col)) != 0)
			}
		}
	}
}

// ReadoutPaths is a readout saying text as SVG path data in dot units, one
// path for the lit dots and one for the dark ones, the way chaosrack's
// dotmatrix.Paths draws a display.
func ReadoutPaths(text string) (lit, dark string) {
	var l, d strings.Builder
	ReadoutDots(text, func(x, y int, on bool) {
		b := &d
		if on {
			b = &l
		}
		b.WriteString("M" + strconv.Itoa(x) + ".1 " + strconv.Itoa(y) + ".1h.8v.8h-.8z")
	})
	return l.String(), d.String()
}
