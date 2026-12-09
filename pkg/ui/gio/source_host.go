//go:build !js

package ui

import (
	"log"
	"net/url"
	"os"

	"github.com/jfreymuth/pulse"
	"golang.org/x/net/websocket"

	sg "github.com/0magnet/audioprism-go/pkg/spectrogram"
	"github.com/0magnet/audioprism-go/pkg/wsaudio/wscodec"
)

// exit ends the program when the window closes, as app.Main never returns.
func exit() { os.Exit(0) }

// PulseSource records from the sound server's default source.
func PulseSource(push func([]float32), stop <-chan struct{}) {
	c, err := pulse.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	stream, err := c.NewRecord(pulse.Float32Writer(func(p []float32) (int, error) {
		push(append([]float32(nil), p...))
		return len(p), nil
	}), pulse.RecordSampleRate(sg.SampleRate), pulse.RecordLatency(0.1))
	if err != nil {
		log.Fatal(err)
	}
	stream.Start()
	<-stop
	stream.Stop()
}

// WebSocketSource reads samples from an audioprism w server's /ws.
func WebSocketSource(wsURL string) Source {
	return func(push func([]float32), stop <-chan struct{}) {
		u, err := url.Parse(wsURL)
		if err != nil {
			log.Fatal("Invalid WebSocket URL:", err)
		}
		ws, err := websocket.Dial(wsURL, "", u.Scheme+"://"+u.Host)
		if err != nil {
			log.Fatal("WebSocket connection failed:", err)
		}
		go func() {
			<-stop
			if err := ws.Close(); err != nil {
				log.Println("Error closing WebSocket:", err)
			}
		}()
		for {
			var p []float32
			// Either encoding: binary from a current server, base64 text from an old one.
			if err := wscodec.Samples.Receive(ws, &p); err != nil {
				if err == websocket.ErrBadFrame {
					return
				}
				select {
				case <-stop:
					return
				default:
				}
				log.Println("Error receiving WebSocket data:", err)
				continue
			}
			push(p)
		}
	}
}
