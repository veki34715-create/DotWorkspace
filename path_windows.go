package main

import (
	"os"
	"strings"
	"syscall"
)

func samePath(a, b string) bool { return strings.EqualFold(a, b) }
func unsafeNode(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return true
	}
	const hidden = 0x2
	const system = 0x4
	const reparse = 0x400
	const offline = 0x1000
	return attrs&(hidden|system|reparse|offline) != 0
}
