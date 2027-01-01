# SLEM: Source Live Emulated Mixer

> **Disclaimer:** SLEM is made entirely by AI.

Play sounds over voice chat in Team Fortress 2 and other Source games, the way
[SLAM](https://github.com/SilentSys/SLAM) did. SLAM relied on the game reading a
WAV file (`voice_inputfromfile`). SLEM instead plays into a virtual microphone,
so it works with the Steam voice codec.

Windows 10/11, 64 bit, with the WebView2 runtime (part of Windows 11). 
Status: **early**. A first tester reports that it works (December 2026). Games
other than TF2 are untested.

## Setup

1. Unzip the whole folder and run `slem.exe`.
2. Click **Install VB-CABLE** and restart your PC. VB-CABLE is donationware by
   [VB-Audio](https://www.vb-cable.com); donations to them are welcome.
3. Keep your speakers or headset as the default output in Windows.
4. In Steam's voice settings, set the input device to **CABLE Output** and turn
   off noise suppression, echo cancellation, automatic gain and the voice
   activation threshold.
5. Import some tracks, click **Start**, and type `exec slam` in the game console.

Keep SLEM running while you play: your own voice reaches the game through it.

## In the console

The commands are SLAM's.

- `list`: show your tracks
- a number or a tag: load that track
- the play key (default `X`): start and stop
- `slam_curtrack`, `slam_saycurtrack`, `slam_sayteamcurtrack`: name the loaded track

## Coming from SLAM

Settings → **Import from SLAM…** and pick your SLAM folder. Tracks, binds,
volumes and trims come along. Do not run SLAM and SLEM at the same time.

## Where things are

Tracks, settings and `slem.log` are in `%APPDATA%\SLEM`. To keep them next to
the program instead, create a folder called `data` beside `slem.exe`.

## Anti-cheat

SLEM does not inject into the game or hook input. Like SLAM, it writes config
files and reads the one the game writes back.

## Building

Needs Go, git, make and mingw-w64 (`brew install mingw-w64`). The first build
compiles FFmpeg, which takes a few minutes.

    go test ./...
    ./scripts/build-windows.sh       # dist/slem-windows-x64.zip
    go run ./cmd/slemdev -data /tmp/slem-data   # the interface in a browser

## Credits

Based on SLAM (MIT). Uses [miniaudio](https://miniaud.io) via malgo,
[Wails](https://wails.io), [FFmpeg](https://ffmpeg.org) (LGPL), and optionally
yt-dlp and Deno. The download's `licenses` and `ffmpeg` folders hold their
licence texts.
