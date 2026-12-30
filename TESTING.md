# Testing SLEM on Windows

Thanks for testing. A first tester reports that SLEM works, but it is still
early, so anything odd is worth reporting. Windows SmartScreen will warn
because the programs are not signed: More info → Run anyway.

## Part 1: does it work at all? (about 10 minutes)

1. Unzip everything. Run `slem.exe`, click **Install VB-CABLE**, restart.
2. Check Windows Sound settings: your headset should still be the default
   output. Set it back if the cable took over.
3. In Steam's voice settings pick **CABLE Output** as input. Turn off noise
   suppression, echo cancellation, automatic gain and the voice threshold.
4. Close SLEM. Run `slemprobe.exe` and follow what it says. You can also drag a
   song onto `slemprobe.exe` to add it as track 2.
5. Send back `slemprobe.log` (it lands next to the exe) and answer:
   - Did the cable test pass?
   - In game, did you hear the sound? Could someone else hear it?
   - How many of the five rising beeps did you hear?
   - How did the tune or song sound?
   - Which setting made TF2 use the cable: Steam's, or the Windows default input?

## Part 2: the app

Tick what works, note what does not.

- [ ] Import files (button and drag and drop), and Import from SLAM
- [ ] Start, `exec slam`, `list`, load by number and by tag
- [ ] Play key starts and stops; hold to play
- [ ] Your own voice reaches others; it is muted while a track is on
- [ ] Per track bind, volume, trim (with Play), rename, delete
- [ ] YouTube import
- [ ] Minimize to tray, open again, exit
- [ ] After closing SLEM, `tf\cfg` has no `slam*.cfg` or `slem.cfg` left

If your own voice is missing, check Windows Settings → Privacy → Microphone
and allow desktop apps.

If something fails, send `%APPDATA%\SLEM\slem.log` (Settings → Open data folder).
