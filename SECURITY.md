# Security

OnAir Notifier runs on your computer and watches whether its microphone and camera are in use,
so it should be held to a high standard. Thank you for helping.

## Reporting a vulnerability

Please report security problems privately, not in a public issue: on this repository's
**Security** tab, choose **Report a vulnerability**.

Include what you found, the version (in **About OnAir Notifier…**), your operating system, and
steps to reproduce it. You'll get a reply within a few days. Once a fix is released, the report
can be published with credit to you, unless you'd rather not be named.

Only the latest release is supported: fixes ship as a new version, and the notifier offers it in
its menu.

## What the notifier does and doesn't do

These are the claims to hold it to. If the code does anything else, that's a bug worth reporting.

**It only learns whether the microphone and camera are in use.** It asks the operating system
(Core Audio and Core Media I/O on macOS; audio sessions and Media Foundation's sensor activity
reports on Windows; PipeWire on Linux). It never opens either device, never records, and never reads audio or video.

**What it sends to the OnAir server** (`on-air.binaryops.net` unless you choose another):
- when pairing: this computer's name (its host name) and operating system;
- every few seconds: whether it's on a call (yes or no), and the menu's ON AIR / Turn off;
- once a day: a request for the latest version number.

Each request carries a User-Agent with the notifier's version and operating system. It never
sends which apps are using the devices, your files, or anything about your calendar.

**What it sends for diagnostics**, to LogMonster, in release builds only: start-up, errors,
crashes (with the stack trace), menu clicks and update notices, each tagged with the version,
operating system, host name and a random install ID (made up on first run, not read from the
hardware). At most 30 events an hour. Development builds send nothing.

**What it stores on this computer:**
- the token that links it to your sign, in the system keychain (macOS Keychain, Windows
  Credential Manager, or the Secret Service on Linux; a file only you can read where there's
  none). The token can report calls and switch the sign; it can't read your calendar or account;
- its settings, its log (calls starting and ending, sign changes and problems), and the install
  ID, in your user's config and cache folders.

**What it changes:** on Windows and Linux, with **Start at login** ticked, a login entry for
itself (the `HKCU\…\Run` key, or an XDG autostart file). It needs no administrator rights, and a
second copy only replaces the running one if you say so.

## Verifying a download

Each release lists the SHA-256 of every file in `SHA256SUMS`. The macOS app is signed with a
Developer ID (BinaryOps Software Inc., team 4AKTATYBSZ) and notarized by Apple; check it with
`spctl -a -vv "/Applications/OnAir Notifier.app"`. The Windows build isn't code-signed yet.

## Out of scope

The OnAir sign and server are a separate project: report problems with them the same way, and
they'll be passed on. Reports that need someone else to already control your computer or user
account aren't treated as vulnerabilities in the notifier.
