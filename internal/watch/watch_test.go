package watch

import (
	"testing"
	"time"

	"github.com/mvoorberg/onair-notifier/internal/detect"
)

const settle = 20 * time.Millisecond

func newTest(mode Mode) (*Watcher, chan bool) {
	calls := make(chan bool, 10)
	w := New(mode, settle, settle, func(v bool) { calls <- v }, nil)
	return w, calls
}

func expect(t *testing.T, calls chan bool, want bool) {
	t.Helper()
	select {
	case got := <-calls:
		if got != want {
			t.Fatalf("on call = %v, want %v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("no change reported, want %v", want)
	}
}

func expectNone(t *testing.T, calls chan bool) {
	t.Helper()
	select {
	case got := <-calls:
		t.Fatalf("unexpected change to %v", got)
	case <-time.After(5 * settle):
	}
}

func ev(kind detect.Kind, id uint32, inUse bool, src detect.Source) detect.Event {
	return detect.Event{Kind: kind, ID: id, Name: "dev", InUse: inUse, Source: src}
}

func TestMicStartsAndEndsACall(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Mic, 1, false, detect.Initial))
	w.Handle(ev(detect.Mic, 1, true, detect.Listener))
	expect(t, calls, true)
	if got := len(w.InUse()); got != 1 {
		t.Fatalf("InUse has %d devices, want 1", got)
	}
	w.Handle(ev(detect.Mic, 1, false, detect.Listener))
	expect(t, calls, false)
}

func TestCameraOnlyIgnoresTheMic(t *testing.T) {
	w, calls := newTest(CameraOnly)
	w.Handle(ev(detect.Mic, 1, true, detect.Listener))
	expectNone(t, calls)
	w.Handle(ev(detect.Camera, 2, true, detect.Listener))
	expect(t, calls, true)
}

func TestSwitchingModeReevaluates(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Mic, 1, true, detect.Listener))
	expect(t, calls, true)
	w.SetMode(CameraOnly)
	expect(t, calls, false)
	w.SetMode(MicOrCamera)
	expect(t, calls, true)
}

func TestRemovingADeviceInUseEndsTheCall(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Camera, 3, true, detect.Initial))
	expect(t, calls, true)
	w.Handle(ev(detect.Camera, 3, false, detect.Removed))
	expect(t, calls, false)
}

func TestPollDoesNotResurrectARemovedDevice(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Mic, 1, false, detect.Initial))
	w.Handle(ev(detect.Mic, 1, false, detect.Removed))
	w.Handle(ev(detect.Mic, 1, true, detect.Poll))
	expectNone(t, calls)
}

func TestPollCorrectsAKnownDevice(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Mic, 1, false, detect.Initial))
	w.Handle(ev(detect.Mic, 1, true, detect.Poll))
	expect(t, calls, true)
}

func TestUnreadableCountsAsIdle(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	e := ev(detect.Mic, 1, true, detect.Listener)
	e.Err = true
	w.Handle(e)
	expectNone(t, calls)
}

func TestAnyInUseIgnoresTheMode(t *testing.T) {
	w, calls := newTest(MicOrCamera)
	w.Handle(ev(detect.Mic, 1, true, detect.Listener))
	expect(t, calls, true)
	// Switching to camera only ends the call, but the mic is still in use:
	// that's not a hang-up.
	w.SetMode(CameraOnly)
	expect(t, calls, false)
	if !w.AnyInUse() {
		t.Fatal("AnyInUse = false with the mic in use")
	}
	w.Handle(ev(detect.Mic, 1, false, detect.Listener))
	if w.AnyInUse() {
		t.Fatal("AnyInUse = true with nothing in use")
	}
}
