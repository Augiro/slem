package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"sync/atomic"
)

// assetHandler lets the window be created before the app behind it.
func assetHandler(h *atomic.Value) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if next, ok := h.Load().(http.Handler); ok {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "starting", http.StatusServiceUnavailable)
	})
}

// trayIcon draws three level bars on an orange square.
func trayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	orange, dark := color.NRGBA{0xe8, 0x89, 0x2b, 0xff}, color.NRGBA{0x1d, 0x1f, 0x23, 0xff}
	for y := range size {
		for x := range size {
			img.Set(x, y, orange)
		}
	}
	for i, height := range []int{12, 22, 16} {
		left := 6 + i*8
		for x := left; x < left+4; x++ {
			for y := (size - height) / 2; y < (size+height)/2; y++ {
				img.Set(x, y, dark)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
