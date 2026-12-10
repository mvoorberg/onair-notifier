//go:build windows

package detect

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var iidIMFSensorActivitiesReportCallback = mustGUID("{DE5072EE-DBE3-46DC-8A87-B6F631194751}")

const (
	mfVersion     = 0x00020070
	mfStartupFull = 0
)

var (
	camMu   sync.Mutex
	camSeen = map[string]Event{} // symbolic link → last state reported

	// IMFSensorActivitiesReportCallback::OnActivitiesReport
	camCallback = newObject(vtable(iidIMFSensorActivitiesReportCallback,
		func(this uintptr, report unsafe.Pointer) uintptr {
			onCameraReport(report)
			return sOK
		},
	))
)

func runCamera(ready chan<- error) error {
	if r, _, _ := procMFStartup.Call(mfVersion, mfStartupFull); int32(r) < 0 {
		return windows.Errno(r)
	}
	if err := procMFCreateSAM.Find(); err != nil {
		return err // older than Windows 10 1703
	}
	var mon unsafe.Pointer
	if r, _, _ := procMFCreateSAM.Call(uintptr(camCallback), uintptr(unsafe.Pointer(&mon))); int32(r) < 0 {
		return windows.Errno(r)
	}
	if hr := call(mon, 3); hr < 0 { // Start
		return windows.Errno(uint32(hr))
	}
	ready <- nil
	select {} // keep the monitor (and this COM thread) alive
}

// onCameraReport runs on a Media Foundation thread. A report lists the cameras
// with activity and, for each, the processes using it. A camera left out of a
// report has none: when the last app lets go, Windows sends an empty report.
func onCameraReport(report unsafe.Pointer) {
	var n uint32
	call(report, 3, uintptr(unsafe.Pointer(&n))) // GetCount
	camMu.Lock()
	defer camMu.Unlock()
	inReport := map[string]bool{}
	for i := uint32(0); i < n; i++ {
		var act unsafe.Pointer
		if call(report, 4, uintptr(i), uintptr(unsafe.Pointer(&act))) < 0 { // GetActivityReport
			continue
		}
		name := reportString(act, 3) // GetFriendlyName
		link := reportString(act, 4) // GetSymbolicLink
		var procs uint32
		call(act, 5, uintptr(unsafe.Pointer(&procs))) // GetProcessCount
		inUse := false
		for j := uint32(0); j < procs; j++ {
			var pa unsafe.Pointer
			if call(act, 6, uintptr(j), uintptr(unsafe.Pointer(&pa))) < 0 { // GetProcessActivity
				continue
			}
			var streaming int32
			call(pa, 4, uintptr(unsafe.Pointer(&streaming))) // GetStreamingState
			if streaming != 0 {
				inUse = true
			}
			release(pa)
		}
		release(act)
		if link == "" {
			link = name
		}
		e := Event{Kind: Camera, ID: idOf(link), Name: name, InUse: inUse, Source: Listener}
		if p, ok := camSeen[link]; !ok || p.InUse != inUse {
			send(e)
		}
		camSeen[link] = e
		inReport[link] = true
	}
	for link, e := range camSeen {
		if !inReport[link] && e.InUse {
			e.InUse = false
			send(e)
			camSeen[link] = e
		}
	}
}

func reportString(obj unsafe.Pointer, idx int) string {
	buf := make([]uint16, 512)
	var written uint32
	if call(obj, idx, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&written))) < 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}
