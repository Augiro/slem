// Package game describes the supported Source games and the console config
// that connects them to SLEM.
package game

import (
	"path/filepath"
	"slices"
	"strconv"
)

// Game is a supported Source game.
type Game struct {
	Key   string // library folder name, the same as SLAM's
	Name  string
	Dir   string // folder under steamapps/common
	Mod   string // folder inside Dir that holds cfg
	AppID int
	// FadeOut adds voice_fadeouttime 0.0, which some games do not have.
	FadeOut bool
	// Blacklist holds words that must not become tags, because an alias with
	// that name would replace a command the game needs.
	Blacklist []string
}

// CfgDir returns the cfg folder inside a steamapps folder.
func (g Game) CfgDir(steamapps string) string {
	return filepath.Join(steamapps, "common", g.Dir, g.Mod, "cfg")
}

// reserved are SLEM's own aliases plus commands no tag may shadow.
var reserved = []string{
	"slam", "slem", "slam_listtracks", "list", "tracks", "la", "slam_play", "slam_play_on",
	"slam_play_off", "slam_updatecfg", "slam_curtrack", "slam_saycurtrack",
	"slam_sayteamcurtrack", "slem_on", "slem_off",
	"alias", "bind", "unbind", "unbindall", "exec", "echo", "say", "say_team", "quit",
	"exit", "kill", "explode", "connect", "disconnect", "retry", "map", "play", "stop",
	"clear", "status", "host_writeconfig", "voice_loopback", "toggleconsole", "voicerecord",
}

// IsReserved reports whether word must not be used as a tag for this game.
func (g Game) IsReserved(lower string) bool {
	return slices.Contains(reserved, lower) || slices.Contains(g.Blacklist, lower)
}

var shooterBlacklist = []string{
	"attack", "attack2", "attack3", "back", "duck", "forward", "jump", "moveleft",
	"moveright", "invnext", "invprev", "pause", "reload", "showscores", "slot1", "slot2",
	"slot3", "slot4", "slot5", "slot6", "slot7", "slot8", "slot9", "slot10", "speed", "use",
	"drop", "messagemode", "messagemode2", "cancelselect", "screenshot",
}

var tf2Blacklist = append([]string{
	"build", "centerview", "changeclass", "changeteam", "disguiseteam", "grab", "klook",
	"lastdisguise", "lookdown", "lookup", "moveup", "showmapinfo", "showroundinfo", "strafe",
}, shooterBlacklist...)

// All lists the supported games. TF2 comes first and is the default.
var All = []Game{
	{Key: "tf2", Name: "Team Fortress 2", Dir: "Team Fortress 2", Mod: "tf", AppID: 440, FadeOut: true, Blacklist: tf2Blacklist},
	{Key: "css", Name: "Counter-Strike: Source", Dir: "Counter-Strike Source", Mod: "cstrike", AppID: 240, FadeOut: true, Blacklist: append([]string{"boom", "buyammo1", "buyammo2", "buyequip", "buymenu", "cheer", "chooseteam", "commandmenu", "showbriefing"}, shooterBlacklist...)},
	{Key: "gmod", Name: "Garry's Mod", Dir: "GarrysMod", Mod: "garrysmod", AppID: 4000, FadeOut: true, Blacklist: shooterBlacklist},
	{Key: "hl2dm", Name: "Half-Life 2 Deathmatch", Dir: "half-life 2 deathmatch", Mod: "hl2mp", AppID: 320, FadeOut: true, Blacklist: shooterBlacklist},
	{Key: "l4d", Name: "Left 4 Dead", Dir: "Left 4 Dead", Mod: "left4dead", AppID: 500, FadeOut: true, Blacklist: shooterBlacklist},
	{Key: "l4d2", Name: "Left 4 Dead 2", Dir: "Left 4 Dead 2", Mod: "left4dead2", AppID: 550, Blacklist: shooterBlacklist},
	{Key: "dods", Name: "Day of Defeat: Source", Dir: "day of defeat source", Mod: "dod", AppID: 300, FadeOut: true, Blacklist: shooterBlacklist},
	{Key: "insurgen", Name: "Insurgency", Dir: "insurgency2", Mod: "insurgency", AppID: 222880, FadeOut: true, Blacklist: shooterBlacklist},
}

// ByKey returns the game with the given key, or TF2 if there is none.
func ByKey(key string) Game {
	for _, g := range All {
		if g.Key == key {
			return g
		}
	}
	return All[0]
}

// Keys are the names accepted by the console's bind command.
var Keys = []string{
	"'", "-", ",", ".", "/", "[", "\\", "]", "`", "=",
	"0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
	"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M",
	"N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z",
	"F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
	"ALT", "BACKSPACE", "CAPSLOCK", "CTRL", "DEL", "DOWNARROW", "END", "ENTER", "ESCAPE",
	"HOME", "INS", "KP_5", "KP_DEL", "KP_DOWNARROW", "KP_END", "KP_ENTER", "KP_HOME",
	"KP_INS", "KP_LEFTARROW", "KP_MINUS", "KP_MULTIPLY", "KP_PGDN", "KP_PGUP", "KP_PLUS",
	"KP_RIGHTARROW", "KP_SLASH", "KP_UPARROW", "LEFTARROW", "LWIN", "MOUSE1", "MOUSE2",
	"MOUSE3", "MOUSE4", "MOUSE5", "MWHEELDOWN", "MWHEELUP", "NUMLOCK", "PGDN", "PGUP",
	"RCTRL", "RIGHTARROW", "RSHIFT", "RWIN", "SCROLLOCK", "SEMICOLON", "SHIFT", "SPACE",
	"TAB", "UPARROW",
}

// ValidKey reports whether name is a bindable key.
func ValidKey(name string) bool { return slices.Contains(Keys, name) }

func itoa(n int) string { return strconv.Itoa(n) }
