// Package steam finds the Steam install and its libraries.
package steam

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var vdfPath = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)

// LibraryFolders lists every steamapps folder of the Steam install.
func LibraryFolders(steamDir string) []string {
	if steamDir == "" {
		return nil
	}
	main := filepath.Join(steamDir, "steamapps")
	folders := []string{main}
	b, err := os.ReadFile(filepath.Join(main, "libraryfolders.vdf"))
	if err != nil {
		return folders
	}
	for _, m := range vdfPath.FindAllStringSubmatch(string(b), -1) {
		dir := filepath.Join(strings.ReplaceAll(m[1], `\\`, `\`), "steamapps")
		if !strings.EqualFold(filepath.Clean(dir), filepath.Clean(main)) {
			folders = append(folders, dir)
		}
	}
	return folders
}

// Userdata returns the userdata folder of the Steam install.
func Userdata(steamDir string) string {
	if steamDir == "" {
		return ""
	}
	return filepath.Join(steamDir, "userdata")
}
