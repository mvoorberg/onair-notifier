//go:build windows

package detect

// Windows detection uses two documented APIs, neither of which opens a device:
//
//   - Microphones: WASAPI audio sessions. Every app capturing from a mic has a
//     session on that capture endpoint, and the session is Active while it
//     streams. Windows calls us back when sessions appear or change state, and
//     when mics are plugged in or removed. Recheck re-reads every session.
//   - Cameras: Media Foundation's sensor activity monitor, which reports which
//     processes are streaming from each camera. It only reports by callback,
//     so cameras have no backstop poll.
//
// The plan's first choice, the privacy log under
// HKCU\...\CapabilityAccessManager\ConsentStore, is no longer written on
// recent Windows 11 builds (26H2 keeps it in an admin-only database), so it
// isn't used.

import (
	"errors"
	"fmt"
	"hash/fnv"
	"runtime"

	"golang.org/x/sys/windows"
)

var events = make(chan Event, 256)

func send(e Event) {
	select {
	case events <- e:
	default: // the reader is far behind; the next poll catches up
	}
}

func idOf(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

var (
	micWake  = make(chan struct{}, 1)
	micPoll  = make(chan struct{}, 1)
	micAppsQ = make(chan chan []App)
	micReady bool
)

// Start begins watching devices. Events arrive on the returned channel,
// starting with an Initial event for every microphone (cameras appear when
// Windows first reports on them).
func Start() (<-chan Event, error) {
	micErr := make(chan error, 1)
	go comThread(func() error { return runMic(micErr) }, micErr)
	camErr := make(chan error, 1)
	go comThread(func() error { return runCamera(camErr) }, camErr)

	var errs []error
	if err := <-micErr; err != nil {
		errs = append(errs, fmt.Errorf("microphones: %w", err))
	} else {
		micReady = true
	}
	if err := <-camErr; err != nil {
		errs = append(errs, fmt.Errorf("cameras: %w", err))
	}
	if len(errs) == 2 {
		return nil, errors.Join(errs...)
	}
	return events, errors.Join(errs...)
}

// comThread runs f on its own OS thread, in COM's multithreaded apartment.
func comThread(f func() error, ready chan<- error) {
	runtime.LockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
		ready <- err
		return
	}
	if err := f(); err != nil {
		select {
		case ready <- err:
		default:
		}
	}
}

// Recheck re-reads every microphone (the backstop poll), sending a Poll event
// for each. Cameras can't be polled.
func Recheck() {
	select {
	case micPoll <- struct{}{}:
	default:
	}
}

// MicAppsSupported: WASAPI names the process behind every capture session.
func MicAppsSupported() bool { return true }

// MicApps lists the processes streaming from a microphone right now. BundleID
// is the executable's name.
func MicApps() []App {
	if !micReady {
		return nil
	}
	reply := make(chan []App, 1)
	micAppsQ <- reply
	return <-reply
}

// processName returns the executable name for a process ID, or "".
func processName(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	full := windows.UTF16ToString(buf[:n])
	for i := len(full) - 1; i >= 0; i-- {
		if full[i] == '\\' {
			return full[i+1:]
		}
	}
	return full
}
