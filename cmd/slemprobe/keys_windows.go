package main

import (
	"log"
	"strconv"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Augiro/slem/internal/app"
)

var getAsyncKeyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

// virtualKey covers letters, digits and function keys.
func virtualKey(name string) uintptr {
	if len(name) == 1 && (name[0] >= 'A' && name[0] <= 'Z' || name[0] >= '0' && name[0] <= '9') {
		return uintptr(name[0])
	}
	if len(name) > 1 && name[0] == 'F' {
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 12 {
			return uintptr(0x70 + n - 1)
		}
	}
	return 0
}

// timeKeyPresses reports how long it takes from pressing the play key until
// the game's signal reaches SLEM. It only reads whether that one key is down.
func timeKeyPresses(a *app.App, key string, logger *log.Logger, stop <-chan struct{}) {
	vk := virtualKey(key)
	if vk == 0 {
		return
	}
	down, playing := false, a.Playing()
	var pressed time.Time
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		state, _, _ := getAsyncKeyState.Call(vk)
		if now := state&0x8000 != 0; now != down {
			down = now
			if down {
				pressed = time.Now()
			}
		}
		if now := a.Playing(); now != playing {
			playing = now
			if since := time.Since(pressed); !pressed.IsZero() && since < 2*time.Second {
				logger.Printf("TIMING: %d ms from pressing %s to SLEM hearing about it", since.Milliseconds(), key)
			}
		}
	}
}
