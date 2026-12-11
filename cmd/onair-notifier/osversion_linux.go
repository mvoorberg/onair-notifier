package main

import (
	"bufio"
	"os"
	"strings"
)

// osVersion is like "Ubuntu 24.04.1 LTS (kernel 6.8.0-49-generic)".
func osVersion() string {
	name := "Linux"
	if f, err := os.Open("/etc/os-release"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
				name = strings.Trim(v, `"'`)
				break
			}
		}
		f.Close()
	}
	if k, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		name += " (kernel " + strings.TrimSpace(string(k)) + ")"
	}
	return name
}
