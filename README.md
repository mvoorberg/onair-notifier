# OnAir Notifier

A small menu bar app that lights your [OnAir](https://on-air.binaryops.net) sign whenever
this computer's microphone or camera is in use, so calls that aren't on your calendar still
count. It only ever learns *whether* a device is in use. It never records, listens or watches.

The full plan is `docs/plans/desktop-helper.md` in the `onair` repo.

**Status: Phase 0 (spike).** This repo holds a command-line experiment for macOS that prints
what the notifier would see. Nothing is sent to OnAir yet.

## Run the Phase 0 spike (macOS)

You need Go 1.23+ and Apple's command-line tools:

```sh
brew install go            # or the installer from go.dev
xcode-select --install     # clang and the macOS SDK, for the cgo part
```

Then:

```sh
go run ./cmd/onair-spike                    # mic or camera; 2s to go on, 15s to go off
go run ./cmd/onair-spike -mode camera       # camera only
go run ./cmd/onair-spike -poll 0            # trust the listeners alone (no backstop poll)
go run ./cmd/onair-spike -on 0 -off 0       # see the raw, undebounced decision
```

Press Ctrl-C for a summary. Record what you see in [`SPIKE.md`](SPIKE.md).

**Before the first run, check the permission question properly.** If your terminal app already
has Microphone or Camera access (System Settings → Privacy & Security), macOS would never show a
prompt, and the test proves nothing. Reset it first:

```sh
tccutil reset Microphone com.apple.Terminal   # or com.googlecode.iterm2, etc.
tccutil reset Camera com.apple.Terminal
```

## Run the Phase 0 spike (Windows)

Pure Go, no cgo or C compiler needed. You need Go 1.23+ (`winget install GoLang.Go`), then the
same commands work in PowerShell:

```powershell
go run ./cmd/onair-spike
go run ./cmd/onair-spike -mode camera
```

Windows needs no permission to watch: the spike never opens a device, so nothing appears under
Settings → Privacy & security → Microphone / Camera. How it detects:

- **Microphones:** WASAPI audio sessions. A mic is in use while any app's capture session on it is
  Active. Windows calls back on session and device changes; the poll re-reads every session. The
  apps line names each process (`chrome.exe (pid 1234)`).
- **Cameras:** Media Foundation's sensor activity monitor (Windows 10 1703+), which reports which
  processes stream from each camera. It works only by callback, so **cameras have no backstop poll**.

The plan's registry privacy log (`CapabilityAccessManager\ConsentStore`) is not used. Windows 11
26H2 no longer updates it: usage moved to an admin-only database.

## Layout

```
cmd/onair-spike/            the Phase 0 command-line experiment
internal/detect/            Detector: detect_darwin.m (Core Audio + CoreMediaIO, via cgo);
                            *_windows.go (WASAPI + Media Foundation, pure Go COM)
internal/debounce/          on/off settle times (tested: go test ./...)
```

## Tests

```sh
go test ./...    # runs anywhere; detection itself only on a Mac
```
