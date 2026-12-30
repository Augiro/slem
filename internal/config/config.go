// Package config stores SLEM's settings.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/game"
)

// Settings are the user's choices.
type Settings struct {
	Game            string        `json:"game"`
	PlayKey         string        `json:"playKey"`
	RelayKey        string        `json:"relayKey"`
	HoldToPlay      bool          `json:"holdToPlay"`
	WriteTags       bool          `json:"writeTags"`
	Loopback        bool          `json:"loopback"`
	StartEnabled    bool          `json:"startEnabled"`
	StartMinimized  bool          `json:"startMinimized"`
	MinimizeToTray  bool          `json:"minimizeToTray"`
	OverrideFolders bool          `json:"overrideFolders"`
	SteamappsDir    string        `json:"steamappsDir"`
	UserdataDir     string        `json:"userdataDir"`
	OutputDevice    string        `json:"outputDevice"` // name; "" finds VB-CABLE
	MicDevice       string        `json:"micDevice"`    // name; "" is the default mic
	MicEnabled      bool          `json:"micEnabled"`
	MicMode         audio.MicMode `json:"micMode"`
	StartDelayMs    int           `json:"startDelayMs"`
}

// Default returns the settings of a new install.
func Default() Settings {
	return Settings{
		Game: "tf2", PlayKey: "X", RelayKey: "=",
		WriteTags: true, Loopback: true, MinimizeToTray: true,
		MicEnabled: true, MicMode: audio.MicMute, StartDelayMs: 100,
	}
}

// Validate repairs values that would produce a broken game config.
func (s *Settings) Validate() {
	d := Default()
	s.Game = game.ByKey(s.Game).Key
	if !game.ValidKey(s.PlayKey) {
		s.PlayKey = d.PlayKey
	}
	if !game.ValidKey(s.RelayKey) || s.RelayKey == s.PlayKey {
		s.RelayKey = d.RelayKey
		if s.PlayKey == s.RelayKey {
			s.RelayKey = "-"
		}
	}
	switch s.MicMode {
	case audio.MicMute, audio.MicDuck, audio.MicKeep:
	default:
		s.MicMode = d.MicMode
	}
	s.StartDelayMs = min(max(s.StartDelayMs, 0), 2000)
}

// Load reads path. A missing file gives the defaults.
func Load(path string) (Settings, error) {
	s := Default()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return Default(), err
	}
	s.Validate()
	return s, nil
}

// Save writes path atomically.
func Save(path string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
