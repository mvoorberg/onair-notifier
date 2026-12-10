//go:build windows

package detect

import (
	"sort"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	clsidMMDeviceEnumerator  = mustGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator   = mustGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioSessionManager2 = mustGUID("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	iidIAudioSessionControl2 = mustGUID("{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}")
	iidIAudioSessionEvents   = mustGUID("{24918ACC-64B3-37C1-8CA9-74A66E9957A8}")
	iidIAudioSessionNotify   = mustGUID("{641DD20B-4D41-49CC-ABA3-174B9477BB08}")
	iidIMMNotificationClient = mustGUID("{7991EEC9-7E89-4D85-8390-6C703CEC60C0}")
	pkeyDeviceFriendlyName   = propertyKey{mustGUID("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}
)

type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

// PROPVARIANT, as far as a string value needs.
type propVariant struct {
	vt  uint16
	_   [3]uint16
	val *uint16
	_   uintptr
}

const (
	eCapture           = 1
	deviceStateActive  = 1
	audioSessionActive = 1
	stgmRead           = 0
	vtLPWSTR           = 31
)

// Every callback just wakes the mic thread, which re-reads everything: simple,
// and it never calls back into WASAPI from inside a notification.
func wakeMic() {
	select {
	case micWake <- struct{}{}:
	default:
	}
}

var (
	ignore2 = func(this, a uintptr) uintptr { wakeMic(); return sOK }
	// IAudioSessionEvents: display name, icon, volume, channel volume, grouping,
	// state, disconnected. Only state and disconnect matter, but any wake is cheap.
	sessionEvents = newObject(vtable(iidIAudioSessionEvents,
		func(this, a, b uintptr) uintptr { return sOK },
		func(this, a, b uintptr) uintptr { return sOK },
		func(this, a, b, c uintptr) uintptr { return sOK },
		func(this, a, b, c, d uintptr) uintptr { return sOK },
		func(this, a, b uintptr) uintptr { return sOK },
		ignore2, // OnStateChanged
		ignore2, // OnSessionDisconnected
	))
	// IAudioSessionNotification::OnSessionCreated
	sessionNotify = newObject(vtable(iidIAudioSessionNotify, ignore2))
	// IMMNotificationClient: state changed, added, removed, default changed, property changed.
	deviceNotify = newObject(vtable(iidIMMNotificationClient,
		func(this, id, state uintptr) uintptr { wakeMic(); return sOK },
		ignore2,
		ignore2,
		func(this, flow, role, id uintptr) uintptr { return sOK },
		func(this, id, key uintptr) uintptr { return sOK },
	))
)

type micDevice struct {
	key   string // endpoint ID
	name  string
	inUse bool
	pids  []uint32
}

type micWatcher struct {
	enum     unsafe.Pointer            // IMMDeviceEnumerator
	managers map[string]unsafe.Pointer // endpoint ID → IAudioSessionManager2, registered for new sessions
	sessions map[string]unsafe.Pointer // session instance ID → IAudioSessionControl, registered for state changes
}

func runMic(ready chan<- error) error {
	enum, err := coCreateInstance(&clsidMMDeviceEnumerator, &iidIMMDeviceEnumerator)
	if err != nil {
		return err
	}
	w := &micWatcher{enum: enum, managers: map[string]unsafe.Pointer{}, sessions: map[string]unsafe.Pointer{}}
	if hr := call(enum, 6, uintptr(deviceNotify)); hr < 0 { // RegisterEndpointNotificationCallback
		return windows.Errno(uint32(hr))
	}
	seen := map[string]micDevice{}
	for _, d := range w.scan(true) {
		seen[d.key] = d
		send(d.event(Initial))
	}
	ready <- nil

	for {
		select {
		case <-micWake:
			// Notifications come in bursts (one per session, per state); let it settle.
			time.Sleep(50 * time.Millisecond)
			select {
			case <-micWake:
			default:
			}
			cur := map[string]micDevice{}
			for _, d := range w.scan(true) {
				cur[d.key] = d
				if p, ok := seen[d.key]; !ok || p.inUse != d.inUse {
					send(d.event(Listener))
				}
			}
			for k, d := range seen {
				if _, ok := cur[k]; !ok {
					send(d.event(Removed))
					release(w.managers[k])
					delete(w.managers, k)
				}
			}
			seen = cur
		case <-micPoll:
			for _, d := range w.scan(false) {
				send(d.event(Poll))
			}
		case reply := <-micAppsQ:
			var apps []App
			for _, d := range w.scan(false) {
				for _, pid := range d.pids {
					apps = append(apps, App{PID: int(pid), BundleID: processName(pid)})
				}
			}
			reply <- apps
		}
	}
}

func (d micDevice) event(s Source) Event {
	return Event{Kind: Mic, ID: idOf(d.key), Name: d.name, InUse: d.inUse, Source: s}
}

// scan reads every active capture endpoint and its sessions. With register,
// it also signs up for notifications on any endpoint or session it hasn't
// seen before; the poll doesn't, so it stays independent of the listener.
func (w *micWatcher) scan(register bool) []micDevice {
	var coll unsafe.Pointer
	if call(w.enum, 3, eCapture, deviceStateActive, uintptr(unsafe.Pointer(&coll))) < 0 {
		return nil
	}
	defer release(coll)
	var n uint32
	call(coll, 3, uintptr(unsafe.Pointer(&n)))
	var out []micDevice
	for i := uint32(0); i < n; i++ {
		var dev unsafe.Pointer
		if call(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev))) < 0 {
			continue
		}
		d := w.readDevice(dev, register)
		release(dev)
		if d.key != "" {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

func (w *micWatcher) readDevice(dev unsafe.Pointer, register bool) micDevice {
	var idp *uint16
	if call(dev, 5, uintptr(unsafe.Pointer(&idp))) < 0 { // GetId
		return micDevice{}
	}
	d := micDevice{key: takeString(idp)}
	d.name = friendlyName(dev)

	mgr := w.managers[d.key]
	if mgr == nil {
		if call(dev, 3, uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), clsctxAll, 0, uintptr(unsafe.Pointer(&mgr))) < 0 {
			return d
		}
		if !register {
			defer release(mgr)
		}
	}
	// The session enumerator must be read before OnSessionCreated will fire.
	var se unsafe.Pointer
	if call(mgr, 5, uintptr(unsafe.Pointer(&se))) < 0 { // GetSessionEnumerator
		return d
	}
	defer release(se)
	if register && w.managers[d.key] == nil {
		call(mgr, 6, uintptr(sessionNotify)) // RegisterSessionNotification
		w.managers[d.key] = mgr
	}

	var count int32
	call(se, 3, uintptr(unsafe.Pointer(&count)))
	for i := int32(0); i < count; i++ {
		var ctl unsafe.Pointer
		if call(se, 4, uintptr(i), uintptr(unsafe.Pointer(&ctl))) < 0 {
			continue
		}
		var state uint32
		call(ctl, 3, uintptr(unsafe.Pointer(&state))) // GetState
		ctl2 := queryInterface(ctl, &iidIAudioSessionControl2)
		var pid uint32
		system := false
		var inst string
		if ctl2 != nil {
			call(ctl2, 14, uintptr(unsafe.Pointer(&pid))) // GetProcessId
			system = call(ctl2, 15) == sOK                // IsSystemSoundsSession
			var ip *uint16
			if call(ctl2, 13, uintptr(unsafe.Pointer(&ip))) >= 0 { // GetSessionInstanceIdentifier
				inst = takeString(ip)
			}
			release(ctl2)
		}
		if state == audioSessionActive && !system {
			d.inUse = true
			d.pids = append(d.pids, pid)
		}
		if register && inst != "" && w.sessions[inst] == nil {
			call(ctl, 10, uintptr(sessionEvents)) // RegisterAudioSessionNotification
			w.sessions[inst] = ctl                // keep it, so the registration lives
			continue
		}
		release(ctl)
	}
	return d
}

func friendlyName(dev unsafe.Pointer) string {
	var store unsafe.Pointer
	if call(dev, 4, stgmRead, uintptr(unsafe.Pointer(&store))) < 0 { // OpenPropertyStore
		return "?"
	}
	defer release(store)
	var pv propVariant
	if call(store, 5, uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&pv))) < 0 {
		return "?"
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	if pv.vt != vtLPWSTR || pv.val == nil {
		return "?"
	}
	return windows.UTF16PtrToString(pv.val)
}
