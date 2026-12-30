//go:build !windows

package steam

import "os"

// Dir is for development: SLEM_STEAM_DIR can point at a fake Steam folder.
func Dir() string { return os.Getenv("SLEM_STEAM_DIR") }
