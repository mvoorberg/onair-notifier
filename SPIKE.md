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
   2 s poll found nothing MISSED. ______ (needs real calls)
3. **Default mode:** ______
4. **Mic apps list:** named the capturing program (`pw-record`). ______
5. **Timings:** ______

## Scripted checks (2026-12-10)
| Case | Mic | Camera | Listener / MISSED | Apps line | Notes |
|---|---|---|---|---|---|
| `pw-record /dev/null`, 3–4 s | IN USE ~0.1 s after start, idle when it ended | | listener | `pw-record` | the mic node goes `running`, then `idle` |
| `/dev/video0` held open by a process (`sleep 3 < /dev/video0`), ×4 | | IN USE at once, idle at close | listener (10 of 10 events, 0 MISSED) | n/a | the line names the holder: `by sleep (pid)` |
| Camera, then mic | ✓ | ✓ | listener | | ON AIR 1 s after each (shortened `-on 1s -off 2s`) |

**Fix found:** the camera listener first waited 100 ms before rescanning, and the 2 s poll
sometimes got there first, showing a false MISSED. It now rescans at once.

Still to try on Linux: Google Meet in Chrome and Firefox (camera on, audio only), Zoom, Slack
huddle, Bluetooth headset (HFP mic) switching, a USB webcam being plugged in mid-call, sleep and
wake, and dictation (OpenWhispr) as a false positive.
