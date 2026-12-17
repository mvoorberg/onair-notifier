# OnAir Notifier

A small menu bar app that lights your [OnAir](https://on-air.binaryops.net) sign whenever
this computer's microphone or camera is in use, so calls that aren't on your calendar still
count. It only ever learns *whether* a device is in use. It never records, listens or watches.

It runs on macOS 12+, Windows 10 and 11, and Linux with PipeWire. Downloads are on the
[OnAir About page](https://on-air.binaryops.net/about.html#notifier). What it sends and stores is
listed in [SECURITY.md](SECURITY.md). Building it needs Go 1.24+.

## Run the tray app (Linux)

```sh
go build -o dist/onair-notifier ./cmd/onair-notifier
./dist/onair-notifier                                   # or -server http://localhost:3000
```

The OnAir logo appears in the tray. Once connected it matches the sign: grey when off, dim red
when a meeting is about to start, full red when ON AIR (whatever put it there). Before it's
connected it shows this computer's own call. A pause-bars badge means paused, an amber dot
means a problem (the mic and camera can't be watched, or the sign can't be reached). GNOME
needs the AppIndicator extension (Ubuntu has it on).

The menu shows what the sign shows, with its **Go ON AIR** / **Turn off** switch; this
computer's call state and the devices in use; **Pause for 1 hour**; **Detect microphone or
camera** / **Detect camera only**; **Start at login**; **Connect to OnAir…** (or **Disconnect
this computer**); **Open OnAir**; and **About** (version, commit, and where the settings and
log are; on Linux it needs `zenity` or `kdialog`).

Hanging up a call ends the calendar meeting it was for, so a meeting that finishes early stops
lighting the sign. The call has to have lasted 2 minutes and started no more than 5 minutes
before the meeting. Muting doesn't count, since call apps keep the mic open, and neither do
quitting, pausing or switching to camera only. A listen-only webinar never uses the mic or
camera, so it stays on the sign until its calendar end.

**Connect to OnAir…** opens the sign in the browser with a code (`?pair=XXX-XXX`); confirm it
there while signed in. The token goes in the Secret Service keyring (Windows: Credential
Manager), or a `0600` file if there is none.

Builds say "development build" plus the git commit they came from. To stamp a release version,
add `-ldflags "-X github.com/mvoorberg/onair-notifier/internal/api.Version=1.2.0"` (it also goes
in the User-Agent the sign sees).

- Settings: `~/.config/onair-notifier/config.json`. Log: `~/.cache/onair-notifier/notifier.log`.
- The first run turns on start at login (`~/.config/autostart/onair-notifier.desktop`), pointing
  at the binary you ran; `go run` builds are skipped. Untick it in the menu to remove it.
- Only one copy runs at a time. A second one (say, a newly downloaded version) asks whether to
  quit the running copy and take over; it finds older versions by program name. If it can't find
  the running copy, it says where to look for its icon.
- It tells the sign at once when a call starts or ends. It also keeps the server's event stream
  open, so a switch, skip or call made anywhere shows on the icon at once. Otherwise it checks in
  every 30 s, and as a meeting starts or ends. If the stream is down (or the server has none), it
  falls back to checking in every 5 s while the sign is lit, a meeting is near or it is on a call,
  else every 30 s.
- Release builds check the sign's server for a newer version (`/api/download/latest`) a minute
  after starting and then once a day. When there is one, the menu shows **Update available:
  version X…**, which opens the download for this computer (the `.deb` when installed in `/usr`,
  else the archive), and About mentions it. Nothing is installed automatically. Development builds
  don't check.
- Windows: `GOOS=windows go build -ldflags -H=windowsgui -o dist/onair-notifier.exe ./cmd/onair-notifier`
  (start at login uses the `HKCU\…\Run` key). macOS needs the cgo build on a Mac.

### Remote logging (LogMonster)

Builds with a LogMonster key send start-ups, menu clicks, problems (can't reach the sign,
detection or settings errors) and crashes. They use only LogMonster's own attributes: `app`,
`host` and `pid`; `instance` for a random device ID made on first run (`device-id` in the
settings folder), to tell computers apart; `agent` for the version, commit, OS and Go version;
`event` to group them (`started`, `menu click`, `crash`, `unclean exit`); `stack` for a crash;
`object` for the settings at start-up. Any other key is dropped. They never send call state or
which apps use the mic or camera. At most 30 events an hour; a build without a key sends
nothing.
The key is kept in the git-ignored `logmonster.key`:

```powershell
$key = (Get-Content logmonster.key -Raw).Trim()
go build -ldflags "-H=windowsgui -X github.com/mvoorberg/onair-notifier/internal/remotelog.Key=$key" -o dist/onair-notifier.exe ./cmd/onair-notifier
```

A crashed process can't report itself, so the next start does: a Go crash is written to
`crash.log` in the log folder and sent then; a run that vanished without one (killed, or a crash
in Windows code) is reported as "ended unexpectedly".

## Build the macOS app

```sh
scripts/build-macos.sh                 # dist/OnAir Notifier.app and dist/OnAir-Notifier-<version>.dmg
VERSION=1.0.0 scripts/build-macos.sh   # version defaults to the latest v* tag, else 0.0.0
```

It makes a universal (Apple silicon and Intel) menu bar app for macOS 12 and later, with the
LogMonster key from `logmonster.key` if there is one. It needs Go and Xcode's command-line
tools. Signing is ad-hoc by default: it runs on the Mac that built it, but Gatekeeper blocks it
once downloaded. A release is signed with a Developer ID certificate and notarized:

```sh
SIGN_IDENTITY="Developer ID Application: Name (TEAMID)" NOTARY_PROFILE=onair-notary \
  scripts/build-macos.sh
```

**Status:** the ad-hoc build works. The bundle ID `net.binaryops.onair-notifier` is registered
(explicit, no capabilities). The certificate exists (created 2026-12-11, expires 2028-01-10;
identity `Developer ID Application: BinaryOps Software Inc. (4AKTATYBSZ)`); the notary profile
isn't set up yet, so signing and notarizing are untried.

### Setting up release signing (once)

What it needs, from a paid Apple Developer Program membership:

- **Developer ID Application certificate.** Only the Account Holder can create one. Easiest in
  Xcode → Settings → Accounts → (team) → Manage Certificates → **+** → Developer ID Application,
  which puts the certificate and its key in the login keychain. Export both as a
  password-protected `.p12` and keep it safe: an account can only have a few. Check it's there:

  ```sh
  security find-identity -v -p codesigning   # want "Developer ID Application: Name (TEAMID)"
  ```

- **Notarization credentials**, saved in the keychain as the `onair-notary` profile. Make an
  app-specific password at account.apple.com, then:

  ```sh
  xcrun notarytool store-credentials onair-notary --apple-id <Apple ID> --team-id <TEAMID>
  ```

  For CI, an App Store Connect API key (Users and Access → Integrations, Developer role) works
  instead.

Not needed: a provisioning profile, App Sandbox, or microphone or camera entitlements. The
notifier only asks Core Audio and CoreMediaIO whether a device is running and never opens one.
Leave the bundle ID's capabilities off: turning one on can make a provisioning profile necessary.

The name in the signature, and in Gatekeeper's "downloaded from the internet" prompt, is the
name the membership is enrolled under: a person for an individual membership, the company for
an organization one (which needs a D-U-N-S number).

## Releasing

Push a version tag; `.github/workflows/release.yml` does the rest:

```sh
git tag v1.2.0 && git push origin v1.2.0
```

It tests, cross-compiles Windows and Linux on Ubuntu, builds, signs and notarizes the Mac app with
`scripts/build-macos.sh` on a macOS runner, then publishes a GitHub Release with
`OnAir-Notifier-<version>-mac.dmg`, `onair-notifier-<version>-windows-amd64.exe`,
`onair-notifier-<version>-linux-{amd64,arm64}.tar.gz`, Ubuntu/Debian packages
`onair-notifier_<version>_{amd64,arm64}.deb` (made by `scripts/build-deb.sh`: the binary in
`/usr/bin`, a menu entry and an icon) and `SHA256SUMS`. Running the workflow by hand builds
and notarizes without releasing (the files are the run's artifacts).

This repo is private, so people download through the OnAir server instead:
`https://on-air.binaryops.net/api/download/<mac|windows|linux-amd64|linux-arm64>` redirects to the
latest release's file, and `/api/download/latest` lists them (the server needs
`NOTIFIER_RELEASES_TOKEN`; see the `onair` server README). The sign's About page links them.

Repository secrets: `LOGMONSTER_KEY`; `MACOS_CERT_P12` (the Developer ID `.p12`, base64) and
`MACOS_CERT_PASSWORD`; `APPLE_API_KEY` (the `.p8` file's contents), `APPLE_API_KEY_ID` and
`APPLE_API_ISSUER`, from an App Store Connect API key (Users and Access → Integrations →
Team Keys, role Developer). The Mac job uses about 10–15 runner minutes, billed at 10× on a
private repo.

## How detection works

The notifier never opens a microphone or camera, so no system permission is needed and nothing
appears in the privacy settings' lists of apps using them. Each platform reports changes as they
happen; a check every 10 s backs that up where the system allows.

- **macOS:** Core Audio (is any input device running?) and CoreMediaIO (is any camera running?),
  through the cgo code in `internal/detect/detect_darwin.m`. Needs Xcode's command-line tools to
  build.
- **Windows** (pure Go, no cgo):
  - **Microphones:** WASAPI audio sessions. A mic is in use while any app's capture session on it
    is Active. Windows calls back on session and device changes.
  - **Cameras:** Media Foundation's sensor activity monitor (Windows 10 1703+), which reports which
    processes stream from each camera. It works only by callback, so cameras have no backstop
    check. The registry privacy log (`CapabilityAccessManager\ConsentStore`) isn't used: Windows 11
    26H2 no longer updates it.
- **Linux** (pure Go, no cgo; needs PipeWire, the default on current Ubuntu, Fedora and Debian 12+):
  - **Microphones:** each mic is a PipeWire `Audio/Source` node, in use while its state is
    `running`; `pw-dump --monitor` streams every change. Apps recording what the speakers play
    (visualisers, screen recorders) don't count.
  - **Cameras:** `/dev/video*`, since browsers and most call apps open cameras directly. inotify
    reports every open and close, and `/proc` shows which processes hold one. PipeWire
    `Video/Source` nodes count too, for libcamera cameras only PipeWire opens.
  - Without PipeWire (PulseAudio only), cameras still work but microphones aren't watched.

## Layout

```
cmd/onair-notifier/         the tray app: menu, pause, settings, reporting
internal/detect/            Detector: detect_darwin.m (Core Audio + CoreMediaIO, via cgo);
                            *_windows.go (WASAPI + Media Foundation, pure Go COM);
                            detect_linux.go (PipeWire + /dev/video* via inotify)
internal/debounce/          on/off settle times
internal/watch/             device events -> one debounced "on a call" answer, per mode
internal/config/            settings file
internal/autostart/         start at login (XDG autostart on Linux, Run key on Windows)
internal/instance/          one copy per user (flock; a named mutex on Windows)
internal/icon/              tray icons, drawn at startup
```

## Tests

```sh
go test ./...    # runs anywhere; detection itself on macOS, Windows or Linux
```

## License

MIT. See [LICENSE](LICENSE).
