package commands

import (
	"bytes"
	"fmt"
	htmpl "html/template"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"

	"github.com/gin-gonic/gin"
)

// The benchmark pages besides the spectrogram at /:
//
//	/knobs          the knob grid drawn in the DOM from Go, as chaosrack draws its panel
//	/knobs-webgl    the knob grid from one atlas texture, every sprite in one WebGL draw
//	/knobs-sprites  the knob grid in the DOM, each part an element showing a
//	                piece of the same atlas by its background-position
//	/gio            the spectrogram drawn by Gio into a WebGL canvas, /gio?scene=knobs
//	                the knob grid; compiled from cmd/a/gio/wasm on request, --dev only
//
// Each takes ?bench=N and posts its frame statistics to /bench-report.

// gioWasmPackage is the Gio frontend's wasm build. It is about 14 MB, more
// than the rest of the binary's pages together, so it is compiled under
// --dev rather than embedded.
const gioWasmPackage = "./cmd/a/gio/wasm"

// knobAtlasPackage is the page of /knobs-webgl and /knobs-sprites.
const knobAtlasPackage = "./cmd/a/wasm/knobatlas"

// wasmCompile builds pkg for js/wasm and returns the module.
func wasmCompile(pkg string) ([]byte, error) {
	cmd := exec.Command("go", "build", "-ldflags", "-s -w", "-o", "/dev/stdout", pkg) //nolint:gosec // the package is this repository's own
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go build %s: %w\n%s", pkg, err, stderr.String())
	}
	return out, nil
}

// benchPageHtmpl loads a wasm module into a page that holds nothing else
// but the element Gio draws in, sized as the scene is.
const benchPageHtmpl = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>{{.Title}}</title>
<style>html,body{margin:0;background:#000;}#giowindow{width:{{.Width}}px;height:{{.Height}}px;}</style>
<script>{{.WasmExecJs}}</script>
<script>
const go = new Go();
WebAssembly.instantiateStreaming(fetch({{.WasmURL}}), go.importObject).then(r => go.run(r.instance));
</script></head><body>{{if .Gio}}<div id="giowindow"></div>{{end}}</body></html>
`

var benchPageTemplate = htmpl.Must(htmpl.New("bench").Parse(benchPageHtmpl))

type benchPage struct {
	Title         string
	WasmExecJs    htmpl.JS
	WasmURL       string
	Width, Height int
	Gio           bool
}

func benchPageServe(c *gin.Context, page benchPage) {
	page.WasmExecJs = htmpl.JS(wasmExecJs) //nolint:gosec // Go's own wasm_exec.js
	if devMode && wasmExecScript != "" {
		page.WasmExecJs = htmpl.JS(wasmExecScript) //nolint:gosec // Go's own wasm_exec.js
	}
	c.Header("Content-Type", "text/html;charset=utf-8")
	if err := benchPageTemplate.Execute(c.Writer, page); err != nil {
		log.Println(err)
	}
}

// benchReportsMu serializes writes of the posted reports.
var benchReportsMu sync.Mutex

func benchRoutesAdd(r *gin.Engine) {
	r.GET("/knobs", func(c *gin.Context) {
		benchPageServe(c, benchPage{Title: "audioprism knob grid (DOM)", WasmURL: "/knobs.wasm"})
	})
	r.GET("/knobs.wasm", func(c *gin.Context) {
		module := knobsWasm
		if devMode {
			var err error
			if module, err = wasmCompile("./cmd/a/wasm/knobs"); err != nil {
				c.String(http.StatusInternalServerError, err.Error())
				return
			}
		}
		c.Data(http.StatusOK, "application/wasm", module)
	})
	for path, title := range map[string]string{
		"/knobs-webgl":   "audioprism knob grid (WebGL atlas)",
		"/knobs-sprites": "audioprism knob grid (DOM sprites)",
	} {
		r.GET(path, func(c *gin.Context) {
			benchPageServe(c, benchPage{Title: title, WasmURL: "/knobatlas.wasm"})
		})
	}
	r.GET("/knobatlas.wasm", func(c *gin.Context) {
		module := knobAtlasWasm
		if devMode {
			var err error
			if module, err = wasmCompile(knobAtlasPackage); err != nil {
				c.String(http.StatusInternalServerError, err.Error())
				return
			}
		}
		c.Data(http.StatusOK, "application/wasm", module)
	})
	r.GET("/gio", func(c *gin.Context) {
		if !devMode {
			c.String(http.StatusNotFound, "the Gio page is compiled on request: run w with --dev from the repository root\n")
			return
		}
		page := benchPage{Title: "audioprism-gio", WasmURL: "/gio.wasm", Width: 640, Height: 480, Gio: true}
		if c.Query("scene") == "knobs" {
			page.Title, page.Width, page.Height = "audioprism-gio knob grid", 1280, 720
		}
		benchPageServe(c, page)
	})
	r.GET("/gio.wasm", func(c *gin.Context) {
		if !devMode {
			c.Status(http.StatusNotFound)
			return
		}
		module, err := wasmCompile(gioWasmPackage)
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.Data(http.StatusOK, "application/wasm", module)
	})
	r.POST("/bench-report", func(c *gin.Context) {
		line, err := io.ReadAll(io.LimitReader(c.Request.Body, 4096))
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		line = append(bytes.TrimSpace(line), '\n')
		benchReportsMu.Lock()
		defer benchReportsMu.Unlock()
		if benchOut == "" {
			_, err = os.Stdout.Write(line)
		} else {
			var f *os.File
			if f, err = os.OpenFile(benchOut, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil { //nolint:gosec // the file the operator named
				_, err = f.Write(line)
				f.Close() //nolint:errcheck,gosec // the write's error is the one that matters
			}
		}
		if err != nil {
			log.Println(err)
		}
		c.Status(http.StatusNoContent)
	})
}
