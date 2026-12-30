package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMainConfig(t *testing.T) {
	cfg := MainConfig(ByKey("tf2"), []Entry{
		{Name: "horn", Tags: []string{"horn"}, Hotkey: "F5"},
		{Name: `evil"; quit`, Hotkey: "X"},
	}, Options{PlayKey: "X", RelayKey: "=", Loopback: true})

	for _, want := range []string{
		`alias slam_play_on "alias slam_play slam_play_off; voice_loopback 1; +voicerecord; bind = slem_on; host_writeconfig slam_relay"`,
		`alias slam_play_off "-voicerecord; voice_loopback 0; alias slam_play slam_play_on; bind = slem_off; host_writeconfig slam_relay"`,
		`bind X slam_play`,
		`alias 1 "bind = 1; slam_updatecfg; echo Loaded: horn"`,
		`alias horn "bind = 1; slam_updatecfg; echo Loaded: horn"`,
		`bind F5 "bind = 1; slam_updatecfg; echo Loaded: horn"`,
		`voice_inputfromfile 0`,
		`voice_fadeouttime 0.0`,
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(cfg, `"; quit`) || strings.Contains(cfg, `; quit"`) {
		t.Error("a file name injected a command")
	}
	if strings.Contains(cfg, `bind X "bind`) {
		t.Error("a track bind replaced the play key")
	}
}

func TestHoldToPlay(t *testing.T) {
	cfg := MainConfig(ByKey("tf2"), nil, Options{PlayKey: "X", RelayKey: "=", HoldToPlay: true})
	if !strings.Contains(cfg, "bind X +slam_hold_play") || strings.Contains(cfg, "voice_loopback") {
		t.Fatal(cfg)
	}
}

func TestParseRelay(t *testing.T) {
	content := "unbindall\r\nbind \"-\" \"invprev\"\r\nbind \"=\" \"slem_on\"\r\nbind \"a\" \"+moveleft\"\r\n"
	if cmd, ok := ParseRelay(content, "="); !ok || cmd != CmdPlay {
		t.Fatal(cmd, ok)
	}
	if cmd, ok := ParseRelay(`bind "f5" "12"`, "F5"); !ok || cmd != "12" {
		t.Fatal(cmd, ok)
	}
	// Keys such as ] must not be read as regular expression syntax.
	if cmd, ok := ParseRelay(`bind "]" "3"`, "]"); !ok || cmd != "3" {
		t.Fatal(cmd, ok)
	}
	if _, ok := ParseRelay(`bind "=" "1`, "="); ok {
		t.Fatal("a half written line was accepted")
	}
}

func TestPollRelayRunsOnce(t *testing.T) {
	dir := t.TempDir()
	cloud := filepath.Join(dir, "userdata", "1234", "440", "local", "cfg")
	os.MkdirAll(cloud, 0o755)
	paths := RelayPaths(dir, filepath.Join(dir, "userdata"), 440)
	if len(paths) != 2 {
		t.Fatal(paths)
	}
	os.WriteFile(paths[1], []byte(`bind "=" "2"`), 0o644)
	if cmd, _, ok := PollRelay(paths, "="); !ok || cmd != "2" {
		t.Fatal(cmd, ok)
	}
	if _, _, ok := PollRelay(paths, "="); ok {
		t.Fatal("ran twice")
	}
}

func TestWriteAndRemoveConfigs(t *testing.T) {
	g := ByKey("tf2")
	if err := WriteConfigs(filepath.Join(t.TempDir(), "nope"), g, nil, Options{}); err == nil {
		t.Fatal("expected an error for a missing folder")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "autoexec.cfg"), []byte("mine"), 0o644)
	if err := WriteConfigs(dir, g, []Entry{{Name: "a"}}, Options{PlayKey: "X", RelayKey: "="}); err != nil {
		t.Fatal(err)
	}
	if err := WriteCurrentTrack(dir, "a"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveConfigs(dir); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 || left[0].Name() != "autoexec.cfg" {
		t.Fatal(left)
	}
}
