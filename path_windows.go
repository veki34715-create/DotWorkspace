package main

import (
	"os"
	"syscall"
)

func unsafeNode(path string, info os.FileInfo) bool     { return windowsNode(path, info, 0x6) }
func redirectedNode(path string, info os.FileInfo) bool { return windowsNode(path, info, 0) }
func windowsNode(path string, info os.FileInfo, extra uint32) bool {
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
	const reparse = 0x400
	const offline = 0x1000
	return attrs&(extra|reparse|offline) != 0
}
