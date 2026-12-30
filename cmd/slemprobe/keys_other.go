//go:build !windows

package main

import (
	"log"

	"github.com/Augiro/slem/internal/app"
)

func timeKeyPresses(*app.App, string, *log.Logger, <-chan struct{}) {}
