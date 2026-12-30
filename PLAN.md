# SLEM (Source Live Emulated Mixer): plan

## Key decisions
- **Virtual mic: use VB-CABLE, don't write a driver.** Our own kernel driver needs Microsoft signing (certificate, Partner Center).
- As built: SLEM downloads VB-Audio's official package at setup (checksum pinned) instead of bundling it, since the package's readme is stricter than their website. Any other cable stays selectable.
- **Go**, with malgo (miniaudio) for audio, Wails v3 for the GUI and a bundled ffmpeg for decoding. C#/NAudio is the alternative.
- As built: `scripts/build-windows.sh` cross-builds on this Mac with mingw-w64; a GitHub Actions workflow is included but has not run.

## How it works
- Track + your real mic → SLEM mixer → CABLE Input → CABLE Output → Steam voice → TF2.
- Mic passthrough keeps you able to talk; it is muted or ducked while a track plays.
- Play key: the cfg alias starts `+voicerecord`, then signals SLEM through `host_writeconfig`, as SLAM does for track picks.
- No keyboard hooks or injection, so nothing for VAC to object to. A global hotkey is the fallback if this lags.
- Setup: pick CABLE Output as the voice mic, and turn off Steam's noise suppression, gain control and voice gate.

## SLAM compatibility
- Same console commands: `exec slam`, track numbers, tags, `list`, `slam_play`, per-track binds.
- Imports SLAM libraries and `TrackSettings.xml` (binds, volume curve, trims).
- As built: TF2 is found through Steam's library list, so the game need not be running. Other Source games are listed but untested.
- Left out: NAudio legacy mode, SLAM's update check and donate links. MIT credit to SLAM stays.

## Milestones
- **0. Proof for your friend:** console exe that plays a WAV into the cable and logs play-key signals.
  It answers: does TF2 hear it, how good is it, which mic setting applies, how long is the trigger delay.
- **1. Core:** import and convert, library, tags, cfg generation, relay, playback.
- **2. GUI:** track list, start/stop, binds, volume, rename, delete, settings, tray.
- **3. Comfort:** mic passthrough, guided VB-CABLE install and device check.
- **4. Parity:** trim editor, YouTube import (yt-dlp), release zip.

## Testing
- Unit tests on the Mac for cfg output, XML import, relay parsing and mixing.
- Each Windows build ships with a short checklist and a log file for your friend to send back.

## Sources
- [VB-Audio licensing](https://vb-audio.com/Services/licensing.htm)
- [Microsoft driver signing](https://learn.microsoft.com/en-us/windows-hardware/drivers/dashboard/driver-signing-offerings)
- [Virtual-Audio-Driver](https://github.com/VirtualDrivers/Virtual-Audio-Driver), an open-source option: no documented speaker-to-mic loopback.
