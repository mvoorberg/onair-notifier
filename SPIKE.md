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
