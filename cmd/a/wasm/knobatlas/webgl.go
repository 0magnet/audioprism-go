//go:build js && wasm

package main

import (
	"image"
	"math"
	"syscall/js"
	"unsafe"

	"github.com/0magnet/audioprism-go/pkg/knobatlas"
	"github.com/0magnet/audioprism-go/pkg/knobgrid"
)

// A vertex is x, y in device pixels and u, v in atlas pixels; a sprite is
// two triangles of them.
const (
	vertexFloats  = 4
	spriteFloats  = 6 * vertexFloats
	verticesBytes = knobatlas.SpritesMax * spriteFloats * 4
)

const webglVertexShader = `
attribute vec4 vertex;
uniform vec2 viewSize;
uniform vec2 atlasSize;
varying vec2 atlasAt;
void main() {
	gl_Position = vec4(vertex.x / viewSize.x * 2.0 - 1.0, 1.0 - vertex.y / viewSize.y * 2.0, 0.0, 1.0);
	atlasAt = vertex.zw / atlasSize;
}`

// highp, since mediump's 10 bits cannot tell apart the pixels of a 1024
// pixel wide atlas.
const webglFragmentShader = `
precision highp float;
uniform sampler2D atlas;
varying vec2 atlasAt;
void main() { gl_FragColor = texture2D(atlas, atlasAt); }`

func webglShaderCompile(gl js.Value, kind js.Value, source string) js.Value {
	s := gl.Call("createShader", kind)
	gl.Call("shaderSource", s, source)
	gl.Call("compileShader", s)
	if !gl.Call("getShaderParameter", s, gl.Get("COMPILE_STATUS")).Bool() {
		panic("shader: " + gl.Call("getShaderInfoLog", s).String())
	}
	return s
}

// webglStart puts a canvas of the panel's size in the page, uploads the
// atlas to it as a texture once, and returns what draws a frame: every
// sprite into one vertex buffer, copied to the GPU and drawn in one call.
func webglStart(doc js.Value, atlas *knobatlas.Atlas) frameDrawer {
	canvas := doc.Call("createElement", "canvas")
	width := int(math.Round(knobgrid.Width * atlas.Scale))
	height := int(math.Round(knobgrid.Height * atlas.Scale))
	canvas.Set("width", width)
	canvas.Set("height", height)
	canvas.Get("style").Set("width", "1280px")
	canvas.Get("style").Set("height", "720px")
	canvas.Get("style").Set("display", "block")
	doc.Get("body").Call("appendChild", canvas)

	gl := canvas.Call("getContext", "webgl", map[string]any{"antialias": false, "alpha": false, "depth": false})
	program := gl.Call("createProgram")
	gl.Call("attachShader", program, webglShaderCompile(gl, gl.Get("VERTEX_SHADER"), webglVertexShader))
	gl.Call("attachShader", program, webglShaderCompile(gl, gl.Get("FRAGMENT_SHADER"), webglFragmentShader))
	gl.Call("linkProgram", program)
	if !gl.Call("getProgramParameter", program, gl.Get("LINK_STATUS")).Bool() {
		panic("program: " + gl.Call("getProgramInfoLog", program).String())
	}
	gl.Call("useProgram", program)
	gl.Call("viewport", 0, 0, width, height)
	bg := knobatlas.Background
	gl.Call("clearColor", float64(bg.R)/255, float64(bg.G)/255, float64(bg.B)/255, 1)
	gl.Call("enable", gl.Get("BLEND"))
	gl.Call("blendFunc", gl.Get("ONE"), gl.Get("ONE_MINUS_SRC_ALPHA"))

	size := atlas.Image.Bounds().Size()
	pix := js.Global().Get("Uint8Array").New(len(atlas.Image.Pix))
	js.CopyBytesToJS(pix, atlas.Image.Pix)
	texture := gl.Call("createTexture")
	textureTarget := gl.Get("TEXTURE_2D")
	gl.Call("bindTexture", textureTarget, texture)
	gl.Call("texImage2D", textureTarget, 0, gl.Get("RGBA"), size.X, size.Y, 0, gl.Get("RGBA"), gl.Get("UNSIGNED_BYTE"), pix)
	for _, p := range []string{"TEXTURE_MIN_FILTER", "TEXTURE_MAG_FILTER"} {
		gl.Call("texParameteri", textureTarget, gl.Get(p), gl.Get("NEAREST"))
	}
	for _, p := range []string{"TEXTURE_WRAP_S", "TEXTURE_WRAP_T"} {
		gl.Call("texParameteri", textureTarget, gl.Get(p), gl.Get("CLAMP_TO_EDGE"))
	}
	gl.Call("uniform1i", gl.Call("getUniformLocation", program, "atlas"), 0)
	gl.Call("uniform2f", gl.Call("getUniformLocation", program, "viewSize"), width, height)
	gl.Call("uniform2f", gl.Call("getUniformLocation", program, "atlasSize"), size.X, size.Y)

	arrayTarget := gl.Get("ARRAY_BUFFER")
	gl.Call("bindBuffer", arrayTarget, gl.Call("createBuffer"))
	gl.Call("bufferData", arrayTarget, verticesBytes, gl.Get("DYNAMIC_DRAW"))
	vertexAt := gl.Call("getAttribLocation", program, "vertex")
	gl.Call("enableVertexAttribArray", vertexAt)
	gl.Call("vertexAttribPointer", vertexAt, vertexFloats, gl.Get("FLOAT"), false, 0, 0)

	// The frame's vertices, the bytes behind them, and their JS copy. All
	// three are made once and reused, so a frame allocates nothing in Go.
	vertices := make([]float32, knobatlas.SpritesMax*spriteFloats)
	verticesAsBytes := unsafe.Slice((*byte)(unsafe.Pointer(&vertices[0])), verticesBytes) //nolint:gosec // the float32s' own bytes, for CopyBytesToJS
	verticesJS := js.Global().Get("Uint8Array").New(verticesBytes)
	used := 0
	spriteAppend := func(src image.Rectangle, x, y float64) {
		x0 := float32(math.Round(x * atlas.Scale))
		y0 := float32(math.Round(y * atlas.Scale))
		x1, y1 := x0+float32(src.Dx()), y0+float32(src.Dy())
		u0, v0, u1, v1 := float32(src.Min.X), float32(src.Min.Y), float32(src.Max.X), float32(src.Max.Y)
		q := vertices[used : used+spriteFloats]
		q[0], q[1], q[2], q[3] = x0, y0, u0, v0
		q[4], q[5], q[6], q[7] = x1, y0, u1, v0
		q[8], q[9], q[10], q[11] = x0, y1, u0, v1
		q[12], q[13], q[14], q[15] = x0, y1, u0, v1
		q[16], q[17], q[18], q[19] = x1, y0, u1, v0
		q[20], q[21], q[22], q[23] = x1, y1, u1, v1
		used += spriteFloats
	}
	// Every call's arguments are boxed once. The draw always covers every
	// sprite a frame can hold, the ones this frame leaves out zeroed into
	// empty triangles, so its count never changes either.
	var (
		bufferArgs = []any{arrayTarget, 0, verticesJS}
		clearArgs  = []any{gl.Get("COLOR_BUFFER_BIT")}
		drawArgs   = []any{gl.Get("TRIANGLES"), 0, len(vertices) / vertexFloats}
	)
	return func(seconds float64) {
		used = 0
		atlas.FrameSprites(seconds, spriteAppend)
		clear(vertices[used:])
		js.CopyBytesToJS(verticesJS, verticesAsBytes)
		gl.Call("bufferSubData", bufferArgs...)
		gl.Call("clear", clearArgs...)
		gl.Call("drawArrays", drawArgs...)
	}
}
