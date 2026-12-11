# Phase 0 results: macOS detection

Fill this in while running `go run ./cmd/onair-spike`. For each case, start the spike, do the
thing, and note what it printed: whether the device showed **IN USE**, how quickly, whether the
change came from the **listener** or was **MISSED** (found only by the poll), and the apps line.

Mac: ______ (model, Apple silicon / Intel) · macOS: ______ · Go: ______

## Questions Phase 0 must answer
1. **Permission:** does anything prompt for Microphone or Camera access? (Reset the terminal's
   access first, as the README describes.) ______
2. **Listeners:** are mic and camera changes reported by the listener every time, or does the
   poll ever catch a MISSED change? ______
3. **Default mode:** "mic or camera" or "camera only", given the false positives below? ______
4. **Mic apps list (macOS 14.4+):** does it name the right apps? Worth an "ignore these apps" setting? ______
5. **Timings:** do 2 s on and 15 s off feel right? ______

## Calls (should go ON AIR)
| Case | Mic | Camera | Listener / MISSED | Apps line | Notes |
|---|---|---|---|---|---|
| Google Meet in Chrome, camera on | | | | | |
| Google Meet in Chrome, camera off (audio only) | | | | | |
| Google Meet in Safari | | | | | |
| Zoom desktop app | | | | | |
| Microsoft Teams desktop app | | | | | |
| Slack huddle | | | | | |
| FaceTime | | | | | |
| Call muted in the app (does the mic stay "in use"?) | | | | | |
| Switch AirPods ↔ built-in mic mid-call | | | | | |
| External USB webcam | | | | | |
| Continuity Camera (iPhone as webcam) | | | | | |

## Not calls (ideally ignored, or at least short)
| Case | Mic | Camera | Lasted | Would it light the sign? | Notes |
|---|---|---|---|---|---|
| Dictation (press the dictation key) | | | | | |
| Siri / "Hey Siri" listening | | | | | |
| Voice Memos recording | | | | | |
| Photo Booth open | | | | | |
| AirPods connecting / disconnecting | | | | | |
| An app that keeps the mic open (e.g. a voice chat app idling) | | | | | |
| Lid closed / sleep during a call, then wake | | | | | |

## Summary lines (paste from Ctrl-C)
```
```

## Decision
______

---

# Phase 0 results: Windows detection

Windows 11 Pro 26H2 (build 26300) · Go 1.27.5 · laptop with Realtek mic and Integrated Camera

**First finding:** the plan's registry privacy log (`HKCU\...\CapabilityAccessManager\ConsentStore`)
is no longer updated on this build. Recording from the mic created no usage entry at all (the
newest timestamps were weeks old). Usage now goes to an admin-only database under
`C:\ProgramData\Microsoft\Windows\CapabilityAccessManager`. The spike uses WASAPI audio sessions
(mic) and the Media Foundation sensor activity monitor (camera) instead.

## Questions
1. **Permission:** no prompt, and nothing in the privacy settings: the spike opens no device.
2. **Listeners:** mic and camera changes all came from the listener; the 2 s poll found nothing
   MISSED. Cameras have no poll (the monitor is callback-only). ______ (needs real calls)
3. **Default mode:** ______
4. **Mic apps list:** named the right process with its PID (`pwsh.exe (pid 20384)`). ______
5. **Timings:** ______

## Scripted checks (2026-12-10)
| Case | Mic | Camera | Listener / MISSED | Apps line | Notes |
|---|---|---|---|---|---|
| waveIn recording from PowerShell, 5 s | IN USE ~0.8 s after open, idle within 30 ms of close | | listener | `pwsh.exe (pid …)` | an opened but unstarted stream stays Inactive and doesn't count |
| Chrome `getUserMedia` (headless), 6–8 s | | IN USE, idle 0.3 s after Chrome quit | listener | n/a | an empty report means no camera is in use |
| Mic, then camera 2 s later | ✓ | ✓ | listener | | stayed ON AIR across both, then off 15 s later |
| Windows Camera app | | — | | | not tested: the app is set to Deny in camera privacy settings |

Still to try on Windows: Google Meet, Zoom, Teams, Slack huddle, muted calls, Bluetooth headset
switching, sleep/wake, and Voice Access / Windows+H dictation as false positives.

# Phase 0 results: Linux detection

Ubuntu-based, PipeWire 1.6.2 · Go 1.26 · ThinkPad L14 Gen 1 (AMD): Ryzen HD Audio mic and
Integrated Camera (`/dev/video0`–`video3`; PipeWire also lists it as two `Video/Source` nodes)

## Questions
1. **Permission:** none needed. PipeWire state and `/proc/*/fd` are readable for your own
   processes, and inotify watches the device files without opening them.
2. **Listeners:** after one fix (below), every mic and camera change came from the listener; the
   2 s poll found nothing MISSED, in the scripted checks and in a real Google Meet call (14 of 14).
3. **Default mode:** "mic or camera". In the Meet call the camera went off for the last 34 s
   while the mic stayed in use: "camera only" would have dropped the sign mid-call.
4. **Mic apps list:** named the capturing program (`pw-record`, `chrome (pid 6236)`,
   `open-whispr-app (pid 91817)`). Dictation lights the sign (below), and the app name is the
   only way to tell it from a call. **Decision:** live with it for now; an ignore list is deferred.
5. **Timings:** 2 s on filtered every one of Meet's short camera and mic opens before and while
   joining (0.05–0.5 s each); 15 s off ended exactly 15 s after leaving. ______ (more calls)

## Scripted checks (2026-12-10)
| Case | Mic | Camera | Listener / MISSED | Apps line | Notes |
|---|---|---|---|---|---|
| `pw-record /dev/null`, 3–4 s | IN USE ~0.1 s after start, idle when it ended | | listener | `pw-record` | the mic node goes `running`, then `idle` |
| `/dev/video0` held open by a process (`sleep 3 < /dev/video0`), ×4 | | IN USE at once, idle at close | listener (10 of 10 events, 0 MISSED) | n/a | the line names the holder: `by sleep (pid)` |
| Camera, then mic | ✓ | ✓ | listener | | ON AIR 1 s after each (shortened `-on 1s -off 2s`) |

## Google Meet in Chrome (2026-12-10)
Default settings (`mode=mic-or-camera on=2s off=15s poll=2s`). Log, trimmed:

```
15:18:17.852  camera "Integrated Camera: Integrated C (video0) by chrome (2537423)" IN USE  [listener]
15:18:17.901  camera "Integrated Camera: Integrated C (video0)" idle    [listener]
15:18:48.821  camera "… (video0) by chrome (2538820)" IN USE  [listener]     (pre-join checks)
15:18:48.934  camera "… (video0)" idle    [listener]
15:19:08.080  camera "… (video0) by chrome (2539589)" IN USE  [listener]     (joining)
15:19:08.232  mic    "Ryzen HD Audio Controller Analog Stereo" IN USE  [listener]  apps: chrome (pid 6236)
15:19:08.499  mic    "Ryzen HD Audio Controller Analog Stereo" idle    [listener]
15:19:08.603  camera "… (video0)" idle    [listener]
15:19:11.972  mic    "Ryzen HD Audio Controller Analog Stereo" IN USE  [listener]  apps: chrome (pid 6236)
15:19:12.005  camera "… (video0) by chrome (2539589)" IN USE  [listener]
15:19:12.089  camera "… (video0)" idle    [listener]
15:19:13.972  >>> ON AIR
15:19:31.349  camera "… (video0) by chrome (2540464)" IN USE  [listener]
15:20:53.797  camera "… (video0)" idle    [listener]                          (camera turned off)
15:21:27.311  mic    "Ryzen HD Audio Controller Analog Stereo" idle    [listener]   (left the call)
15:21:42.312  <<< off
summary after 3m39s: 14 listener events, 0 MISSED (found only by the poll), went ON AIR 1 times for 2m28s in total
```

| Case | Mic | Camera | Listener / MISSED | Apps line | Notes |
|---|---|---|---|---|---|
| Meet pre-join device checks | | 2 opens of 0.05–0.1 s | listener | | ignored by the 2 s settle: no ON AIR |
| Joining | 2 opens (0.27 s, then held) | 3 short opens | listener | `chrome (pid 6236)` | ON AIR 2.0 s after the mic was held |
| In the call: camera on then off, muted for a while | held throughout (2 min 15 s), muted included | 1 min 22 s | listener | | neither camera off nor muting ended the call |
| Leaving | idle at once | | listener | | off 15.0 s later |

Chrome's mic stays with one process (pid 6236); each camera open is a new process.

**Muting:** muted in Meet for a while during the call, and the mic stayed "in use" without a gap
(15:19:11 to 15:21:27). Chrome keeps the mic open while muted, so a muted call stays ON AIR.

## OpenWhispr dictation (2026-12-10)
Default settings. One dictation of about 21 s. Log:

```
15:26:08.233  camera "Integrated Camera: Integrated C (video0) by open-whispr-app (2555771)" IN USE  [listener]
15:26:08.302  camera "Integrated Camera: Integrated C (video0)" idle    [listener]
15:26:08.378  mic    "Ryzen HD Audio Controller Analog Stereo" IN USE  [listener]  apps: open-whispr-app (pid 91817)
15:26:10.379  >>> ON AIR
15:26:29.911  mic    "Ryzen HD Audio Controller Analog Stereo" idle    [listener]
15:26:31.393  camera "Integrated Camera: Integrated C (video0) by open-whispr-app (2556635)" IN USE  [listener]
15:26:31.500  camera "Integrated Camera: Integrated C (video0)" idle    [listener]
15:26:46.500  <<< off
summary after 2m3s: 6 listener events, 0 MISSED (found only by the poll), went ON AIR 1 times for 36s in total
```

| Case | Mic | Camera | Listener / MISSED | Apps line | Would it light the sign? |
|---|---|---|---|---|---|
| OpenWhispr dictation, ~21 s | held 21.5 s | 0.07 s and 0.1 s opens, at the start and the end | listener | `open-whispr-app (pid 91817)` | **yes: ON AIR for 36 s** (21.5 s + the 15 s off delay) |
| OpenWhispr, short phrase | | | | | not tested: under 2 s would be filtered, but dictation usually runs longer |

**False positive.** No on-delay short enough for calls can filter a 20-second dictation, but the
apps line names OpenWhispr as the only app on the mic. **Decision (2026-12-10):** a 36 s ON AIR
after dictating is acceptable, so the first version has no ignore list. If it becomes a nuisance,
add one later: mic use doesn't count when every app using it is on the list, with known dictation
apps on it by default and a menu item to add others. macOS 14.4+, Windows and Linux all name the
apps. OpenWhispr's short camera opens (device checks, probably) are already filtered by the 2 s
settle.

**Fix found:** the camera listener first waited 100 ms before rescanning, and the 2 s poll
sometimes got there first, showing a false MISSED. It now rescans at once.

Still to try on Linux: Meet in Firefox, audio-only calls, Zoom, Slack
huddle, Bluetooth headset (HFP mic) switching, a USB webcam being plugged in mid-call, sleep and
wake, and a short OpenWhispr phrase.
