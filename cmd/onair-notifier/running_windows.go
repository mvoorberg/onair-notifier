package main

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func trayName() string { return "taskbar's notification area (open the ^ arrow if it's hidden)" }

// otherCopies finds the other running copies by program name: the downloads
// are named onair-notifier-<version>-windows-amd64.exe and the installed copy
// onair-notifier.exe, so any version, installed or not, matches.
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
		if entry.ProcessID != self && strings.HasPrefix(name, "onair-notifier") && strings.HasSuffix(name, ".exe") {
			found = append(found, entry.ProcessID)
		}
	}
	return found
}

func stopCopy(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 0); err != nil {
		return err
	}
	_, err = windows.WaitForSingleObject(h, 5000)
	return err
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
