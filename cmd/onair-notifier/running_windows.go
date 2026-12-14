package main

import (
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func trayName() string { return "taskbar's notification area (open the ^ arrow if it's hidden)" }

// otherCopies finds the other running copies by program name: the downloads
// are named onair-notifier-<version>-windows-amd64.exe and the installed copy
// onair-notifier.exe, so any version, installed or not, matches. The installer
// (OnAir-Notifier-<version>-windows-setup.exe, and its .tmp) is not a copy.
func otherCopies() []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	self := uint32(os.Getpid())
	var found []uint32
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		if entry.ProcessID != self && isNotifier(name) {
			found = append(found, entry.ProcessID)
		}
	}
	return found
}

// isNotifier reports whether a program name (lower case) is a copy of the notifier.
func isNotifier(name string) bool {
	return strings.HasPrefix(name, "onair-notifier") && strings.HasSuffix(name, ".exe") && !strings.Contains(name, "setup")
}

// stopCopy asks the copy to quit, as Windows does at sign-out (WM_CLOSE to its
// tray window), so it lets go of the sign and logs why it quit. It insists if
// the copy is still there after stopGrace.
const stopGrace = 6 * time.Second // its quit may take 2 s for the sign and 3 s for logs

// user32, procPostMessage and wmClose are in pairdialog_windows.go.
var procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")

func stopCopy(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if closeWindows(pid) > 0 {
		if ev, _ := windows.WaitForSingleObject(h, uint32(stopGrace/time.Millisecond)); ev == windows.WAIT_OBJECT_0 {
			return nil
		}
	}
	if err := windows.TerminateProcess(h, 0); err != nil {
		return err
	}
	_, err = windows.WaitForSingleObject(h, 5000)
	return err
}

// closeWindows posts WM_CLOSE to the process's top-level windows (the tray's
// is hidden, but still one) and says how many it found.
func closeWindows(pid uint32) int {
	found := 0
	cb := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var owner uint32
		procGetWindowThreadProcessId.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&owner)))
		if owner == pid {
			procPostMessage.Call(uintptr(hwnd), wmClose, 0, 0)
			found++
		}
		return 1 // keep going
	})
	windows.EnumWindows(cb, nil)
	return found
}

// confirm asks a yes/no question. A message box can't relabel its buttons,
// so Yes and No stand for yes and no.
func confirm(title, text, _, _ string) bool {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	const idYes = 6
	ret, err := windows.MessageBox(0, t, c, windows.MB_YESNO|windows.MB_ICONQUESTION|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
	return err == nil && ret == idYes
}
