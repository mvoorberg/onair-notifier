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
