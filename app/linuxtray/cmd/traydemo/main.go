//go:build linux

// Command traydemo is a manual test for the linuxtray package. Run it inside
// a KDE Plasma session, then click the icon and menu items.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ollama/ollama/app/linuxtray"
)

func circle(c color.NRGBA) []byte {
	const n = 64
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx, dy := float64(x)-31.5, float64(y)-31.5
			if dx*dx+dy*dy <= 28*28 {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)
	quit := make(chan struct{})
	t, err := linuxtray.New(circle(color.NRGBA{R: 40, G: 40, B: 40, A: 255}), circle(color.NRGBA{R: 230, G: 120, B: 0, A: 255}),
		linuxtray.Callbacks{
			Show:     func() { fmt.Println("callback: Show") },
			Settings: func() { fmt.Println("callback: Settings") },
			Update:   func() { fmt.Println("callback: Update") },
			Quit:     func() { fmt.Println("callback: Quit"); close(quit) },
		})
	if err != nil {
		fmt.Fprintln(os.Stderr, "New:", err)
		os.Exit(1)
	}
	defer t.Close()
	if err := t.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "Start:", err)
		os.Exit(1)
	}
	fmt.Println("tray running; update icon/menu item will appear in 15s. Ctrl-C or Quit to exit.")
	go func() {
		time.Sleep(15 * time.Second)
		if err := t.UpdateAvailable("9.9.9"); err != nil {
			fmt.Println("UpdateAvailable:", err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sig:
	case <-quit:
	}
}
