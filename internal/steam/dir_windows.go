package steam

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// Dir returns the Steam install folder, or "" if it cannot be found.
func Dir() string {
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if s, _, err := k.GetStringValue("SteamPath"); err == nil && s != "" {
			return filepath.FromSlash(s)
		}
	}
	def := filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam")
	if _, err := os.Stat(def); err == nil {
		return def
	}
	return ""
}
