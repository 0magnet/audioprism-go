//go:build js && wasm

package framestats

import "syscall/js"

// PublishToPage logs rep to the console, leaves it in window.benchReport
// and posts it to /bench-report, where w writes it out for a script to read.
func (rep Report) PublishToPage() {
	line := rep.JSON()
	page := js.Global()
	page.Get("console").Call("log", line)
	page.Set("benchReport", line)
	request := page.Get("Object").New()
	request.Set("method", "POST")
	request.Set("body", line)
	page.Call("fetch", "/bench-report", request).Call("catch", page.Get("console").Get("debug"))
}
