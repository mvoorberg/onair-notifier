package main

import "golang.org/x/sys/windows"

func showAbout(title, text string) error {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return err
	}
	// No owner window: the tray has none. Topmost and foreground, or it can
	// open behind whatever had focus.
	_, err = windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONINFORMATION|windows.MB_TOPMOST|windows.MB_SETFOREGROUND)
	return err
}
