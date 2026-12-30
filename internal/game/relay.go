package game

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// ParseRelay finds what the game last bound to the relay key.
func ParseRelay(content, relayKey string) (string, bool) {
	re := regexp.MustCompile(`(?im)^\s*bind\s+"?` + regexp.QuoteMeta(relayKey) + `"?\s+"([^"]*)"`)
	m := re.FindStringSubmatch(content)
	if m == nil || m[1] == "" {
		return "", false
	}
	return m[1], true
}

// RelayPaths returns every place the game may write the relay config: its own
// cfg folder, or the Steam Cloud folder of any user.
func RelayPaths(cfgDir, userdata string, appID int) []string {
	paths := []string{filepath.Join(cfgDir, RelayFile)}
	if userdata == "" {
		return paths
	}
	users, err := os.ReadDir(userdata)
	if err != nil {
		return paths
	}
	for _, u := range users {
		dir := filepath.Join(userdata, u.Name(), itoa(appID), "local", "cfg")
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			paths = append(paths, filepath.Join(dir, RelayFile))
		}
	}
	return paths
}

// PollRelay checks the relay files once and returns the command found, if any.
// A command is only returned once its file has been removed, so it cannot run
// twice. A file the game is still writing is left for the next poll.
func PollRelay(paths []string, relayKey string) (cmd string, written time.Time, ok bool) {
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		cmd, found := ParseRelay(string(b), relayKey)
		if !found {
			continue
		}
		if os.Remove(p) != nil {
			continue
		}
		return cmd, st.ModTime(), true
	}
	return "", time.Time{}, false
}

// WatchRelay polls until ctx ends, calling handle for each command.
func WatchRelay(ctx context.Context, paths []string, relayKey string, handle func(cmd string, written time.Time)) {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if cmd, written, ok := PollRelay(paths, relayKey); ok {
				handle(cmd, written)
			}
		}
	}
}
