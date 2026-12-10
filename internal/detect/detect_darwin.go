//go:build darwin && cgo

package detect

/*
#cgo CFLAGS: -fobjc-arc -mmacosx-version-min=12.0
#cgo LDFLAGS: -mmacosx-version-min=12.0 -framework CoreAudio -framework CoreMediaIO -framework Foundation
#include <stdlib.h>
#include "detect_darwin.h"
*/
import "C"

import (
	"fmt"
	"strconv"
	"strings"
	"unsafe"
)

// Big enough that a burst of changes never blocks the Core Audio queue.
var events = make(chan Event, 256)

//export goDeviceState
func goDeviceState(kind C.int, id C.uint, name *C.char, inUse C.int, source C.int) {
	e := Event{
		Kind:   Kind(kind),
		ID:     uint32(id),
		Name:   C.GoString(name),
		InUse:  inUse == 1,
		Source: Source(source),
		Err:    inUse < 0,
	}
	select {
	case events <- e:
	default: // the reader is far behind; the next poll catches up
	}
}

// Start begins watching devices. Events arrive on the returned channel,
// starting with an Initial event for every microphone and camera.
func Start() (<-chan Event, error) {
	if status := C.onair_start(); status != 0 {
		return events, fmt.Errorf("couldn't watch the device lists (status %d)", int(status))
	}
	return events, nil
}

// Recheck re-reads every device (the backstop poll), sending a Poll event for each.
func Recheck() { C.onair_poll() }

// MicAppsSupported reports whether MicApps can answer (macOS 14.4 and later).
func MicAppsSupported() bool { return C.onair_mic_apps_supported() == 1 }

// MicApps lists the apps holding a microphone open, or nil where macOS can't say.
func MicApps() []App {
	p := C.onair_mic_apps()
	if p == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(p))
	var apps []App
	for _, line := range strings.Split(strings.TrimSpace(C.GoString(p)), "\n") {
		pid, bundle, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(pid)
		apps = append(apps, App{PID: n, BundleID: bundle})
	}
	return apps
}
