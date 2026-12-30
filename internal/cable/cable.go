// Package cable deals with VB-CABLE, the virtual audio cable SLEM plays into.
// VB-CABLE is donationware by VB-Audio (www.vb-cable.com).
package cable

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/Augiro/slem/internal/media"
	"github.com/Augiro/slem/internal/proc"
)

const (
	// The official package is downloaded from VB-Audio rather than shipped
	// with SLEM. The checksum pins the exact file.
	packageURL    = "https://download.vb-audio.com/Download_CABLE/VBCABLE_Driver_Pack46.zip"
	packageSHA256 = "bc44e8974191a5a2427d6c979e2dab08dbb09925f3f435dfa2f0ba3e45b6eb90"
	setupExe      = "VBCABLE_Setup_x64.exe"
)

// IsInput reports whether a playback device is the cable's input, the side
// SLEM plays into.
func IsInput(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "cable input") && strings.Contains(n, "vb-audio")
}

// IsOutput reports whether a capture device is the cable's output, the side
// the game records from.
func IsOutput(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "cable output") && strings.Contains(n, "vb-audio")
}

// IsAnyCable reports whether a device belongs to a virtual cable. Capturing
// one as the microphone would feed the cable back into itself.
func IsAnyCable(name string) bool {
	n := strings.ToLower(name)
	for _, mark := range []string{"vb-audio", "cable output", "cable input", "virtual cable", "virtual audio cable"} {
		if strings.Contains(n, mark) {
			return true
		}
	}
	return false
}

// Install downloads VB-Audio's package and starts its installer as
// administrator. The user finishes in VB-Audio's window and then reboots.
func Install(ctx context.Context, workDir string) error {
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(workDir, "vbcable-")
	if err != nil {
		return err
	}
	archive := filepath.Join(dir, "package.zip")
	if err := media.Fetch(ctx, packageURL, archive, packageSHA256); err != nil {
		return err
	}
	files := filepath.Join(dir, "files")
	if err := media.Unzip(archive, files, nil); err != nil {
		return err
	}
	return proc.RunElevated(filepath.Join(files, setupExe), files)
}
