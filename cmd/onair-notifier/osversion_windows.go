package main

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// osVersion is like "Windows 10.0.26300 (26H2)". RtlGetVersion gives the
// true version (GetVersionEx lies to unmanifested apps); the registry gives
// the release name. ProductName isn't used: Windows 11 still says "Windows 10".
func osVersion() string {
	v := windows.RtlGetVersion()
	s := fmt.Sprintf("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return s
	}
	defer k.Close()
	if dv, _, err := k.GetStringValue("DisplayVersion"); err == nil && dv != "" {
		s += " (" + dv + ")"
	}
	return s
}
