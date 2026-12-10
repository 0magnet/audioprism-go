[![Go Report Card](https://goreportcard.com/badge/github.com/0magnet/audioprism-go)](https://goreportcard.com/report/github.com/0magnet/audioprism-go)

# audioprism-go

**Work In Progress**

A spectrogram viewer, inspired by [audioprism](https://github.com/vsergeev/audioprism)
and differing from it substantially in how it is built.

What is shared with audioprism is the idea and some of the vocabulary: a live
scrolling spectrogram, the same window functions by name, and a heat color
scheme that follows the same black-blue-green-yellow-red-white progression.

What is not: the DFT and window functions come from
[go-dsp](https://github.com/0magnet/go-dsp) rather than FFTW; there are six
color schemes here, three of them published perceptually uniform colormaps that
audioprism does not have; and the whole of the rest of this -- five live frontends
(Gio, Fyne, tcell, WebAssembly and Ebiten), audio over WebSocket and
WebTransport, the offline PNG renderer and the CLI -- has no counterpart in it,
which is built on SDL2, FFTW and ImageMagick with a thread-per-stage design.

## Frontends

Each is a subcommand of the root command, except the two Fyne ones, which are
in a binary of their own, `audioprism-fyne` (`go build ./cmd/audioprism-fyne`).
A first build with Fyne takes 10 to 15 minutes, and keeping it out lets
`go build .` skip it. The live ones take the same spectrogram
flags (`--colors`, `--window`, `--magnitude-scale`, `--magnitude-min`,
`--magnitude-max`, `--dft-size`, `--overlap`), plus `-x/--width` and
`-y/--height` (640x480 by default), `-u/--up` for the frame rate and `-s/--fps`
to show the rate. All but `g` also take `-b/--buf` for the audio buffer.

| command | frontend |
|---|---|
| `g` | [Gio](https://gioui.org), from the [0magnet/gio](https://github.com/0magnet/gio) fork; needs cgo on Linux, so it is absent from builds without it |
| `t` | [Tcell](https://github.com/gdamore/tcell), in the terminal |
| `w` | WebAssembly: serves a page that draws the spectrogram in the browser |
| `p` | not live: `p <WAV in> <image out>` renders a WAV file to a PNG or JPEG |
| `xy-ebiten` | an X-Y oscilloscope for stereo audio drawn with [Ebiten](https://ebitengine.org), described in [xy/README.md](xy/README.md) |
| `c` | the spectrogram in C (SDL2, FFTW3, PulseAudio); needs cgo and those libraries |
| `lorenz`, `testimg`, `testtxt` | test-signal generators that write PCM to stdout (below) |
| `audioprism-fyne f` | [Fyne](https://github.com/fyne-io/fyne) |
| `audioprism-fyne xy` | the X-Y scope drawn with Fyne, described in [cmd/xy/README.md](cmd/xy/README.md) |

`g`, `t` and `audioprism-fyne f` take `-k/--websocket` to read audio from a
WebSocket URL, such as the one `w` serves, instead of the local sound server.

### Benchmark mode

`g --bench N` and the `w` page's `?bench=N` draw the same test signal
(`pkg/benchsignal`: a log sweep, a 440 Hz tone and quiet noise, made in real
time), skip the first second, then report N seconds of frame statistics as one
line of JSON (`pkg/framestats`). `g` prints it and exits. A page logs it to the
console, leaves it in `window.benchReport` and posts it to `w`'s
`/bench-report`, which prints it or appends it to the `--bench-out` file.

A second scene measures what a control panel like
[chaosrack](https://github.com/0magnet/chaosrack)'s costs: 300 knobs, each with
a pointer, a ring of 15 LEDs and a dot-matrix readout, every value moving every
frame as a function of time alone (`pkg/knobgrid`). Open it with

    go run . g --scene knobs

It runs until the window is closed or Q is pressed, and needs no sound server.
`--bench N` measures it as it does the spectrogram.

Every contender but the DOM one at `/knobs` draws from the same atlas,
`pkg/knobatlas`: each part of the panel drawn once on the CPU into one image,
a knob for each whole degree, a ring for each count of LEDs lit, a readout's
window and each character's dots.

`w` serves the other contenders beside the spectrogram at `/`:

| path | what |
|---|---|
| `/knobs` | the knob grid in the DOM from Go, built as chaosrack builds its knobs (`cmd/a/wasm/knobs`, embedded, rebuilt by `w gen`) |
| `/knobs-webgl` | the knob grid from one atlas image (`pkg/knobatlas`) uploaded once as a WebGL texture: each frame fills one vertex buffer with every sprite and draws it in one call (`cmd/a/wasm/knobatlas`, embedded, rebuilt by `w gen`) |
| `/knobs-sprites` | the same atlas as a PNG behind a DOM panel: an element for each knob, ring, readout window and character, each showing its sprite by `background-position`, with no shadows, gradients, filters or masks (the same module) |
| `/gio` | `g`'s view built for the browser (`cmd/a/gio/wasm`), Gio drawing into WebGL; `?scene=knobs` for the knob grid. About 14 MB, so it is compiled on request and served only with `--dev`, from the repository root |

`scripts/bench-frontends.sh` runs every contender of both scenes, interleaved,
each in a session of its own, and reports fps, frame times, CPU and memory per
run and their medians. `-r` sets the runs, `-s` the seconds of each run.

`w` serves on port 8080 by default (`-p/--port`, `--bind` to limit the
address). `--dev` and `--tinygo` compile the wasm from source (`--wpath` names
it, the package `./cmd/a/wasm/wasm` by default) instead of using the embedded build, and
are offered only when `go` or `tinygo` is on the path; `-x` and `-y` set the
display size at that compilation. `--wt`, `--wt-port` and `--wt-path` control
the WebTransport endpoint, and `-s/--fps` shows the frame rate in the page.

`p` takes `--orientation` (horizontal or vertical) and `--quality` for JPEG
output, and spells the magnitude scale `logarithmic` where the live frontends
spell it `log`.

`lorenz` is a signal generator rather than a frontend: it writes a Lorenz
attractor as 48 kHz 32-bit float stereo PCM to stdout, to be piped into
ffmpeg and watched in `xy` (see `test2.sh`). `testimg` and `testtxt` write 16-bit mono test tones (`testimg` encodes `letter.png` as frequencies) for `aplay -f S16_LE -r 44100 -c 1`.

## Audio Source

By default the live frontends and `w` capture from the sound server through
PulseAudio (PipeWire's compatible server works) using
"[github.com/jfreymuth/pulse](https://github.com/jfreymuth/pulse)".

`w` has two other sources. `-D/--dir DIR` streams the audio files in a directory,
decoded and resampled by ffmpeg, instead of capturing; `-S/--shuffle` shuffles
that playlist. And whichever source is in use, `w` sends the audio to the page
over a WebSocket, which is the default, or over WebTransport (HTTP/3 over QUIC,
on UDP) when the page is opened with `?audio=wt`.

## Color schemes

`--colors` takes one of six.

| | |
|---|---|
| `heat` | black-blue-green-yellow-red-white, the default |
| `blue` | black-blue-white |
| `grayscale` | black-white |
| `turbo` | Google's turbo |
| `viridis` | matplotlib's viridis |
| `magma` | matplotlib's magma |

The first three are piecewise-linear ramps between corner colors. The last
three are lookup tables from maps designed to be **perceptually uniform** --
equal steps in magnitude look like equal steps in brightness, which a linear
ramp does not manage, so they neither invent banding where the data is smooth
nor flatten detail where it is not.

One surprise worth knowing: `turbo` and `viridis` do not start at black, so
silence is dark purple rather than black. That is the maps working as intended
-- reserving pure black would waste the darkest part of the range -- but if you
want a black floor, `magma`, `heat` or `grayscale` give you one.

## Test Signals

```
# Simple tones
speaker-test -t sine -f 440 -l 1        # 440Hz tone
speaker-test -t sine -f 1000 -l 1       # 1kHz tone
ffmpeg -f lavfi -i "sine=f=440:d=5" -f pulse default     # 440Hz for 5s
ffmpeg -f lavfi -i "sine=f=1000:d=5" -f pulse default    # 1kHz for 5s

# Noise (great for testing frequency distribution)
speaker-test -t pink -l 1               # Pink noise
ffmpeg -f lavfi -i "anoisesrc=d=5:c=pink" -f pulse default    # Pink noise
ffmpeg -f lavfi -i "anoisesrc=d=5:c=white" -f pulse default   # White noise

# Frequency sweep (100Hz to 5kHz over 10 seconds)
ffmpeg -f lavfi -i "aevalsrc=sin(2*PI*(100+490*t/10)*t):d=10" -f pulse default

# Multi-frequency chord (A440 + E660 + C523)
ffmpeg -f lavfi -i "aevalsrc=sin(2*PI*440*t)+sin(2*PI*660*t)+sin(2*PI*523.25*t):d=5" -f pulse default

# Square wave (rich harmonics)
ffmpeg -f lavfi -i "aevalsrc=sin(2*PI*440*t)+0.3*sin(6*PI*440*t)+0.2*sin(10*PI*440*t):d=5" -f pulse default

# Exponential sweep
ffmpeg -f lavfi -i "aevalsrc=sin(2*PI*100*exp(t/2)*t):d=10" -f pulse default
```

## Help Menus

Output of `--help` on both binaries and on each subcommand:

```
$ go run . --help
┌─┐┬ ┬┌┬┐┬┌─┐┌─┐┬─┐┬┌─┐┌┬┐
├─┤│ │ ││││ │├─┘├┬┘│└─┐│││
┴ ┴└─┘─┴┘┴└─┘┴  ┴└─┴└─┘┴ ┴
version v0.0.1-0.20261209191107-3d8b4260943e+dirty
built 2026-12-09T19:11:07Z
built with go1.27.3-X:nodwarf5

Audio Spectrogram Visualization

Usage:
  audioprism
  audioprism [command]

Available Commands:
  c                          spectrogram implemented in C (SDL2, FFTW3, PulseAudio)
  g                          with gio
  help                       Help about any command
  lorenz                     stream a Lorenz attractor as float32 stereo PCM on stdout
  p                          render a WAV file to a spectrogram image
  t                          with tcell
  testimg                    play letter.png as frequencies (16-bit PCM on stdout)
  testtxt                    sweep tones as 16-bit PCM on stdout
  w                          with wasm via websockets
  xy-ebiten                  X-Y Audio scope with Ebiten

Flags:
  -b, --bv[=true|false]     print the main module's version
  -d, --info[=true|false]   print runtime/debug.BuildInfo

Use "audioprism [command] --help" for more information about a command.

$ go run . c --help
┌─┐
│  
└─┘
Audio Spectrogram Visualization in C with SDL2, FFTW3 and PulseAudio

Usage:
  audioprism c

Flags:
      --colors string             color scheme: heat, blue, grayscale (this build is the C one; turbo, viridis and magma are Go-side only) (default "heat")
      --dft-size int              DFT size (power of 2) (default 1024)
      --fullscreen[=true|false]   start in fullscreen
      --height int                window height (default 480)
      --magnitude-max float       magnitude maximum (default 45)
      --magnitude-min float       magnitude minimum
      --magnitude-scale string    magnitude scale: log, linear (default "log")
      --overlap float             overlap ratio (0.05-0.95) (default 0.5)
      --sample-rate int           audio sample rate (default 24000)
      --width int                 window width (default 640)
      --window string             window function: hann, hamming, bartlett, rectangular (default "hann")

$ go run . g --help
┌─┐┬┌─┐
│ ┬││ │
└─┘┴└─┘
Audio Spectrogram Visualization with Gio GUI

Usage:
  audioprism g

Flags:
      --bench int                draw the benchmark signal for this many seconds, then print the frame statistics as JSON and exit
      --bench-chunk int          samples per chunk of the benchmark signal (default 512)
      --colors string            color scheme: heat, blue, grayscale, turbo, viridis, magma (default "heat")
      --dft-size int             DFT size (power of 2, 64-8192) (default 1024)
  -s, --fps[=true|false]         show fps
  -y, --height int               initial window height (default 480)
      --magnitude-max float      magnitude maximum (default 45)
      --magnitude-min float      magnitude minimum
      --magnitude-scale string   magnitude scale: log, linear (default "log")
      --overlap float            samples overlap percentage (5-95), or a ratio (0.05-0.95) (default 0.5)
      --scene string             what to draw: spectrogram, or knobs, a panel of 300 knobs with LED rings and readouts moving every frame (default "spectrogram")
  -u, --up int                   fps rate - 0 unlimits (default 60)
  -k, --websocket string         websocket url (i.e. 'ws://127.0.0.1:8080/ws')
  -x, --width int                initial window width (default 640)
      --window string            window function: hann, hamming, bartlett, rectangular (default "hann")

$ go run . lorenz --help
stream a Lorenz attractor as float32 stereo PCM on stdout

Usage:
  audioprism lorenz

$ go run . p --help
┌─┐┌┐┌┌─┐
├─┘││││ ┬
┴  ┘└┘└─┘
Audio Spectrogram Visualization from a WAV file to an image file

Usage:
  audioprism p

Flags:
      --colors string            color scheme: heat, blue, grayscale, turbo, viridis, magma (default "heat")
      --dft-size int             DFT size (power of 2, 64-8192) (default 1024)
  -y, --height int               height of spectrogram (default 480)
      --magnitude-max float      magnitude maximum (default 45)
      --magnitude-min float      magnitude minimum
      --magnitude-scale string   magnitude scale: logarithmic, linear (default "logarithmic")
      --orientation string       orientation: horizontal, vertical (default "vertical")
      --overlap float            samples overlap percentage (5-95), or a ratio (0.05-0.95) (default 0.5)
      --quality int              JPEG quality, when the output is a .jpg (default 95)
  -x, --width int                width of spectrogram (default 640)
      --window string            window function: hann, hamming, bartlett, rectangular (default "hann")

$ go run . t --help
┌┬┐┌─┐┌─┐┬  ┬  
 │ │  ├┤ │  │  
 ┴ └─┘└─┘┴─┘┴─┘
Audio Spectrogram Visualization with Tcell TUI

Usage:
  audioprism t

Flags:
  -b, --buf int                  size of audio buffer (default 32768)
      --colors string            color scheme: heat, blue, grayscale, turbo, viridis, magma (default "heat")
      --dft-size int             DFT size (power of 2, 64-8192) (default 1024)
  -s, --fps[=true|false]         show fps
  -y, --height int               initial window height (default 480)
      --magnitude-max float      magnitude maximum (default 45)
      --magnitude-min float      magnitude minimum
      --magnitude-scale string   magnitude scale: log, linear (default "log")
      --overlap float            samples overlap percentage (5-95), or a ratio (0.05-0.95) (default 0.5)
  -u, --up int                   fps rate - 0 unlimits (default 60)
  -k, --websocket string         websocket url (i.e. 'ws://127.0.0.1:8080/ws')
  -x, --width int                initial window width (default 640)
      --window string            window function: hann, hamming, bartlett, rectangular (default "hann")

$ go run . testimg --help
play letter.png as frequencies (16-bit PCM on stdout)

Usage:
  audioprism testimg

$ go run . testtxt --help
sweep tones as 16-bit PCM on stdout

Usage:
  audioprism testtxt

$ go run . w --help
┬ ┬┌─┐┌─┐┌┬┐
│││├─┤└─┐│││
└┴┘┴ ┴└─┘┴ ┴
Audio Spectrogram Visualization in Webassembly

Usage:
  audioprism w

Flags:
      --bench-out string        append the frame statistics the benchmark pages post to /bench-report to this file, one JSON line each; empty prints them
      --bind string             address to bind to; empty means every interface (e.g. 127.0.0.1 to serve only locally)
  -d, --dev[=true|false]        compile wasm from source
  -D, --dir string              stream audio files from this directory (via ffmpeg) instead of pulseaudio
  -s, --fps[=true|false]        show fps in wasm display
  -y, --height int              height of spectrogram display - set on wasm compilation (default 480)
      --og-description string   description for link previews, with --og-image
      --og-image string         image file for link previews, served at /og-card with og and twitter card tags
      --og-title string         title for link previews, with --og-image
  -p, --port int                port to serve on (default 8080)
  -S, --shuffle[=true|false]    shuffle the playlist (only with --dir)
  -t, --tinygo[=true|false]     compile wasm from source with tinygo
  -x, --width int               width of spectrogram display - set on wasm compilation (default 640)
  -w, --wpath string            package or file of the wasm source in dev mode (default "./cmd/a/wasm/wasm")
      --wt[=true|false]         also offer the audio over WebTransport (HTTP/3 over QUIC, UDP) for ?audio=wt; the WebSocket is unaffected and stays the default, and a WebTransport that fails to start is logged rather than fatal (default true)
      --wt-path string          WebTransport endpoint path (default "/wt")
      --wt-port int             UDP port for WebTransport (0 = the same number as --port; QUIC is UDP so the numbers can be shared, and sharing them keeps the browser's origin check happy)

$ go run . xy-ebiten --help
─┐ ┬┬ ┬   ┌─┐┌┐ ┬┌┬┐┌─┐┌┐┌
┌┴┬┘└┬┘───├┤ ├┴┐│ │ ├┤ │││
┴ └─ ┴    └─┘└─┘┴ ┴ └─┘┘└┘
X-Y Audio Oscilloscope with Ebiten

Usage:
  audioprism xy-ebiten

Flags:
  -f, --file string        log to file if specified
  -l, --log[=true|false]   enable print plot point logging

$ go run ./cmd/audioprism-fyne --help
┌─┐┬ ┬┌┬┐┬┌─┐┌─┐┬─┐┬┌─┐┌┬┐   ┌─┐┬ ┬┌┐┌┌─┐
├─┤│ │ ││││ │├─┘├┬┘│└─┐│││───├┤ └┬┘│││├┤ 
┴ ┴└─┘─┴┘┴└─┘┴  ┴└─┴└─┘┴ ┴   └   ┴ ┘└┘└─┘
version v0.0.1-0.20261209191107-3d8b4260943e+dirty
built 2026-12-09T19:11:07Z
built with go1.27.3-X:nodwarf5

audioprism with Fyne

Usage:
  audioprism-fyne
  audioprism-fyne [command]

Available Commands:
  f                          with fyne
  help                       Help about any command
  xy                         X-Y Audio scope

Flags:
  -b, --bv[=true|false]     print the main module's version
  -d, --info[=true|false]   print runtime/debug.BuildInfo

Use "audioprism-fyne [command] --help" for more information about a command.

$ go run ./cmd/audioprism-fyne f --help
┌─┐┬ ┬┌┐┌┌─┐
├┤ └┬┘│││├┤ 
└   ┴ ┘└┘└─┘
Audio Spectrogram Visualization with Fyne GUI

Usage:
  audioprism-fyne f

Flags:
  -b, --buf int                  size of audio buffer (default 32768)
      --colors string            color scheme: heat, blue, grayscale, turbo, viridis, magma (default "heat")
      --dft-size int             DFT size (power of 2, 64-8192) (default 1024)
  -s, --fps[=true|false]         show fps
  -y, --height int               initial window height (default 480)
      --magnitude-max float      magnitude maximum (default 45)
      --magnitude-min float      magnitude minimum
      --magnitude-scale string   magnitude scale: log, linear (default "log")
      --overlap float            samples overlap percentage (5-95), or a ratio (0.05-0.95) (default 0.5)
  -u, --up int                   fps rate - 0 unlimits (default 60)
  -k, --websocket string         websocket url (i.e. 'ws://127.0.0.1:8080/ws')
  -x, --width int                initial window width (default 640)
      --window string            window function: hann, hamming, bartlett, rectangular (default "hann")

$ go run ./cmd/audioprism-fyne xy --help
─┐ ┬┬ ┬
┌┴┬┘└┬┘
┴ └─ ┴ 
X-Y Audio Oscilloscope

Usage:
  audioprism-fyne xy
```

## Dependency Graph

Made with [goda](https://github.com/loov/goda):

```
# GOOS=js: the import edges of a wasm program live in js/wasm-tagged
# files and are invisible to a host-context run
GOOS=js GOARCH=wasm go run github.com/loov/goda@latest graph github.com/0magnet/audioprism-go/... | dot -Tsvg -o docs/audioprism-go-goda-graph.svg
```

![Dependency Graph](docs/audioprism-go-goda-graph.svg "github.com/0magnet/audioprism-go Dependency Graph")

## Lines of Code

Made with [gocloc](https://github.com/hhatto/gocloc) (excludes `vendor/`, `node_modules/`, `.git/`):

```
gocloc --not-match-d='(vendor|node_modules|\.git)' .
```

```
-------------------------------------------------------------------------------
Language                     files          blank        comment           code
-------------------------------------------------------------------------------
Go                              47            817           1658           6735
JavaScript                       1             61             36            478
Markdown                         3            118              0            367
Makefile                         1             21             52            111
YAML                             1              0              7             98
BASH                             4             22             38             83
Bourne Shell                     1              8             16             30
JSON                             2              0              0             21
-------------------------------------------------------------------------------
TOTAL                           60           1047           1807           7923
-------------------------------------------------------------------------------
```
