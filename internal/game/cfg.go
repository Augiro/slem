package game

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The file names are SLAM's, so "exec slam" and existing habits keep working.
const (
	RelayFile = "slam_relay.cfg"

	mainFile      = "slam.cfg"
	aliasFile     = "slem.cfg"
	trackListFile = "slam_tracklist.cfg"
	curTrackFile  = "slam_curtrack.cfg"
	sayFile       = "slam_saycurtrack.cfg"
	sayTeamFile   = "slam_sayteamcurtrack.cfg"
)

// Values the config writes to the relay key to signal SLEM.
const (
	CmdPlay = "slem_on"
	CmdStop = "slem_off"
)

// Entry is a track as the console sees it.
type Entry struct {
	Name   string
	Tags   []string
	Hotkey string
}

// Options control the generated config.
type Options struct {
	PlayKey    string
	RelayKey   string
	HoldToPlay bool
	WriteTags  bool
	Loopback   bool // hear your own voice in game
}

// Clean removes characters that would end a console string or start a new
// command, so a file name can never inject commands into the config.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '"':
			return '\''
		case r == ';':
			return ','
		case r < 0x20 || r == 0x7f:
			return -1
		}
		return r
	}, s)
}

// MainConfig returns the contents of slam.cfg. Tracks are numbered from 1 in
// the given order.
func MainConfig(g Game, tracks []Entry, o Options) string {
	var b strings.Builder
	line := func(format string, a ...any) {
		fmt.Fprintf(&b, format, a...)
		b.WriteString("\r\n")
	}
	relay := o.RelayKey
	loopOn, loopOff := "", ""
	if o.Loopback {
		loopOn, loopOff = "voice_loopback 1; ", "voice_loopback 0; "
	}

	line(`alias slam_listtracks "exec slam_tracklist.cfg"`)
	line(`alias list slam_listtracks`)
	line(`alias tracks slam_listtracks`)
	line(`alias la slam_listtracks`)
	line(`alias slam_play slam_play_on`)
	// Recording starts before SLEM is told to play, so nothing is clipped.
	line(`alias slam_play_on "alias slam_play slam_play_off; %s+voicerecord; bind %s %s; host_writeconfig slam_relay"`, loopOn, relay, CmdPlay)
	line(`alias slam_play_off "-voicerecord; %salias slam_play slam_play_on; bind %s %s; host_writeconfig slam_relay"`, loopOff, relay, CmdStop)
	line(`alias slam_updatecfg "host_writeconfig slam_relay"`)
	if o.HoldToPlay {
		line(`alias +slam_hold_play slam_play_on`)
		line(`alias -slam_hold_play slam_play_off`)
		line(`bind %s +slam_hold_play`, o.PlayKey)
	} else {
		line(`bind %s slam_play`, o.PlayKey)
	}
	line(`alias slam_curtrack "exec slam_curtrack.cfg"`)
	line(`alias slam_saycurtrack "exec slam_saycurtrack.cfg"`)
	line(`alias slam_sayteamcurtrack "exec slam_sayteamcurtrack.cfg"`)

	for i, t := range tracks {
		n, name := i+1, Clean(t.Name)
		line(`alias %d "bind %s %d; slam_updatecfg; echo Loaded: %s"`, n, relay, n, name)
		for _, tag := range t.Tags {
			line(`alias %s "bind %s %d; slam_updatecfg; echo Loaded: %s"`, tag, relay, n, name)
		}
		if ValidKey(t.Hotkey) && t.Hotkey != o.PlayKey && t.Hotkey != relay {
			line(`bind %s "bind %s %d; slam_updatecfg; echo Loaded: %s"`, t.Hotkey, relay, n, name)
		}
	}

	settings := "voice_enable 1; voice_modenable 1; voice_forcemicrecord 0; voice_inputfromfile 0; con_enable 1"
	if g.FadeOut {
		settings += "; voice_fadeouttime 0.0"
	}
	line("%s", settings)
	line(`echo "SLEM loaded. Type list to see your tracks."`)
	return b.String()
}

// TrackList returns the contents of slam_tracklist.cfg.
func TrackList(tracks []Entry, o Options) string {
	var b strings.Builder
	b.WriteString("echo \"You can select tracks either by typing a tag, or their track number.\"\r\n")
	b.WriteString("echo \"--------------------Tracks--------------------\"\r\n")
	for i, t := range tracks {
		if o.WriteTags && len(t.Tags) > 0 {
			fmt.Fprintf(&b, "echo \"%d. %s ['%s']\"\r\n", i+1, Clean(t.Name), Clean(strings.Join(t.Tags, "', '")))
		} else {
			fmt.Fprintf(&b, "echo \"%d. %s\"\r\n", i+1, Clean(t.Name))
		}
	}
	b.WriteString("echo \"----------------------------------------------\"\r\n")
	return b.String()
}

// WriteConfigs writes the config files into cfgDir, which must exist.
func WriteConfigs(cfgDir string, g Game, tracks []Entry, o Options) error {
	if st, err := os.Stat(cfgDir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s has no cfg folder at %s", g.Name, cfgDir)
	}
	for name, content := range map[string]string{
		mainFile:      MainConfig(g, tracks, o),
		aliasFile:     "exec slam\r\n",
		trackListFile: TrackList(tracks, o),
	} {
		if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// WriteCurrentTrack updates the configs that name the loaded track.
func WriteCurrentTrack(cfgDir, name string) error {
	name = Clean(name)
	var errs []error
	for file, format := range map[string]string{
		curTrackFile: "echo \"[SLEM] Track name: %s\"\r\n",
		sayFile:      "say \"[SLEM] Track name: %s\"\r\n",
		sayTeamFile:  "say_team \"[SLEM] Track name: %s\"\r\n",
	} {
		errs = append(errs, os.WriteFile(filepath.Join(cfgDir, file), fmt.Appendf(nil, format, name), 0o644))
	}
	return errors.Join(errs...)
}

// RemoveConfigs deletes everything SLEM wrote into cfgDir.
func RemoveConfigs(cfgDir string) error {
	var errs []error
	for _, name := range []string{mainFile, aliasFile, trackListFile, curTrackFile, sayFile, sayTeamFile, RelayFile} {
		if err := os.Remove(filepath.Join(cfgDir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
