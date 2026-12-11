package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW = user32.NewProc("FindWindowW")
	procPostMessage = user32.NewProc("PostMessageW")
)

const (
	wmClose  = 0x0010
	idCancel = 2 // MessageBox's answer for Cancel (or the window closed)
)

// pairDialogDelay lets the browser open the sign first. The box is topmost,
// but focus could still go to the browser if the box came first.
const pairDialogDelay = time.Second

// pairDialog shows text in a message box, as About does. A message box can't
// relabel its buttons, so the text says what OK and Cancel do. When done
// closes, the box is found by its title and sent WM_CLOSE.
func pairDialog(title, text string, _ time.Duration, done <-chan struct{}) (cancelled bool, err error) {
	t, err := windows.UTF16PtrFromString(text + "\n\nOK hides this window; Cancel stops connecting.")
	if err != nil {
		return false, err
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false, err
	}
	type result struct {
		ret int32
		err error
	}
	answered := make(chan result, 1)
	go func() {
		ret, err := windows.MessageBox(0, t, c, windows.MB_OKCANCEL|windows.MB_ICONINFORMATION|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
		answered <- result{ret, err}
	}()
	select {
	case r := <-answered:
		return r.ret == idCancel, r.err
	case <-done:
	}
	// Close it. Retry until it's gone, in case it hadn't opened yet.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		// #32770 is the dialog window class: a browser tab with the same title isn't one.
		if h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("#32770"))), uintptr(unsafe.Pointer(c))); h != 0 {
			procPostMessage.Call(h, wmClose, 0, 0)
		}
		select {
		case <-answered:
			return false, nil
		case <-tick.C:
		}
	}
}
