# OnAir Notifier

A small menu bar app that lights your [OnAir](https://on-air.binaryops.net) sign whenever
this computer's microphone or camera is in use, so calls that aren't on your calendar still
count. It only ever learns *whether* a device is in use. It never records, listens or watches.

The full plan is `docs/plans/desktop-helper.md` in the `onair` repo.

**Status: Phase 0 (spike).** This repo holds a command-line experiment for macOS, Windows and
Linux that prints what the notifier would see. Nothing is sent to OnAir yet.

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

## Run the Phase 0 spike (Linux)

Pure Go, no cgo. You need Go 1.23+ and PipeWire, the default sound server on current Ubuntu,
Fedora, Debian 12+ and most others (`pw-dump` comes with it):

```sh
go run ./cmd/onair-spike
go run ./cmd/onair-spike -mode camera
```

No permissions or root needed. How it detects:

- **Microphones:** PipeWire. Each mic is an `Audio/Source` node, in use while its state is
  `running`. `pw-dump --monitor` streams every change; the poll runs a one-off `pw-dump`. The apps
  line names each capture stream's program and PID (`chrome (pid 1234)`). Apps recording what the
  speakers play (visualisers, screen recorders) are left out of that list.
- **Cameras:** `/dev/video*`. Browsers and most call apps open cameras directly, not through
  PipeWire. inotify reports every open and close of those files, and `/proc` shows which
  processes hold one, so each line names them (`… (video0) by chrome (1234)`). PipeWire
  `Video/Source` nodes count too, for libcamera cameras that only PipeWire opens.

Without PipeWire (PulseAudio only), cameras still work but microphones aren't watched yet.

## Layout

```
cmd/onair-spike/            the Phase 0 command-line experiment
internal/detect/            Detector: detect_darwin.m (Core Audio + CoreMediaIO, via cgo);
                            *_windows.go (WASAPI + Media Foundation, pure Go COM);
                            detect_linux.go (PipeWire + /dev/video* via inotify)
internal/debounce/          on/off settle times (tested: go test ./...)
```

## Tests

```sh
go test ./...    # runs anywhere; detection itself on macOS, Windows or Linux
```
