//go:build cgo

package commands

import (
	"github.com/0magnet/calvin"

	sdlui "github.com/0magnet/audioprism-go/cgo/commands"
	gioui "github.com/0magnet/audioprism-go/cmd/a/gio/commands"
)

// addCgoCommands registers the frontends that bind C: Gio's window on Linux
// (Wayland, X11, EGL) and the C spectrogram (SDL2, FFTW3, PulseAudio). A
// separate file is what lets the binary still build without cgo.
func addCgoCommands() {
	g := gioui.Command()
	g.Long = calvin.AsciiFont("gio") + "\n" + asv + " with Gio GUI"
	RootCmd.AddCommand(g, sdlui.RootCmd)
	sdlui.RootCmd.Long = calvin.AsciiFont("c") + "\n" + asv + " in C with SDL2, FFTW3 and PulseAudio"
}
